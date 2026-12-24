// Mellions Engineer
// Built and maintained by LetA Tech Ltd.
// Contact: leta@letatech.ca

// Package prbody decides whether a Bash tool call opens, edits or merges a pull
// request whose body, title or merge commit message closes an issue by keyword,
// and whether a git commit or merge message does, so the session can be told.
//
// It warns and never refuses. A keyword is sometimes meant, a body or title can
// be edited after the call, and a commit can be amended before it is pushed.
//
// GitHub resolves a closing keyword in a body only when the pull request merges
// into the repository's default branch, and there it closes the issue the second
// the merge lands: before any deploy, and before the proof comment
// mellions-issue-closure requires is on the record. A promotion lists what each
// merged pull request fixed, so its body is where that happens. GitHub reads a
// negated keyword there as a close too, so every keyword outside code is named,
// unless the body declares that the diff is the whole proof, which is the one
// close that Skill lets a merge make.
//
// A pull request into any other branch is not warned about at all.
//
// The question is three smaller ones, and each is a parse rather than a search:
// which commands in the payload open a pull request, what text each one hands
// GitHub as the body, and which of that text is prose rather than quotation. A
// search over the payload answers none of them, since it cannot see a command
// boundary, a code span or a line wrap, so all three are parsed here.
package prbody

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LetA-Tech/mellions-coxen/internal/ghcmd"
	"github.com/LetA-Tech/mellions-coxen/internal/shellsplit"
)

// bodyLimit bounds a --body-file read. A body past this is not a body.
const bodyLimit = 1 << 20

// Call is one `gh pr create`, `gh pr edit` or `gh pr merge` in a command,
// with the text it hands GitHub as the body and title and the base and
// repository it names.
type Call struct {
	// Verb is the gh pr or gh issue subcommand: create, edit, merge, comment,
	// review.
	Verb   string
	Base   string
	Repo   string
	Bodies []string
	// Titles is every --title the call passes, and for gh pr merge every
	// --subject (-t there). A merge commit's message carries the title or the
	// subject, and GitHub resolves a closing keyword in a commit message once
	// that commit reaches the default branch.
	Titles []string
	// Dir is the directory this call runs in: the session's, or wherever the
	// command's own `cd` moved to before it. A citation is a claim about the
	// tree the body is published FROM, and `cd <worktree> && gh pr create` is
	// how a lane publishes, so a checker reading the session directory reads a
	// different tree and endorses lines that are wrong for the branch (#27).
	Dir string
}

// Close is a closing declaration a body makes.
type Close struct {
	// Text is the keyword and its reference as written, on one line.
	Text string
	// Ref is the reference alone: #7, owner/repo#7, or an issue URL.
	Ref string
}

// Warn returns what to tell the session about the closing keywords a PreToolUse
// payload hands GitHub, or "" to stay silent. Every text that carries one is
// named, since nothing is refused and the call is read here only once.
//
// defaultBranch answers with the repository's default branch, or "" where it
// cannot be read. A create with no --base is on the default branch whatever its
// name. Where the command does not say the base, a title is named, since it
// closes on every base sooner or later, and a body is not.
func Warn(payload []byte, defaultBranch func(cwd, repo string) string) string {
	var ev struct {
		ToolName string `json:"tool_name"`
		Cwd      string `json:"cwd"`
		Input    struct {
			Command string `json:"command"`
		} `json:"tool_input"`
	}
	if json.Unmarshal(payload, &ev) != nil || ev.ToolName != "Bash" {
		return ""
	}
	var out []string
	add := func(w string) {
		if w != "" && !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	add(warnCommitMessage(CommitMessages(ev.Input.Command, ev.Cwd)))
	for _, call := range Calls(ev.Input.Command, ev.Cwd) {
		if call.Verb == "merge" {
			add(warnMergeMessage(call))
			continue
		}
		title := literalCloses(call.Titles)
		body, quiet := bodyCloses(call.Bodies)
		if len(title) == 0 && len(body) == 0 {
			continue
		}
		base := unknownBase
		switch {
		case call.Base != "":
			// Looked up only for a call that carries a keyword: this runs on
			// every Bash call and the lookup may ask the tracker.
			base = resolve(call.Base, func() string { return defaultBranch(ev.Cwd, call.Repo) })
		case call.Verb == "create":
			base = defaultBase
		}
		if base == otherBase {
			continue
		}
		add(warnTitle(call, title, base))
		if base == defaultBase && !quiet {
			add(warnBody(call, body))
		}
	}
	return strings.Join(out, "\n\n")
}

// base is what is known about the branch a pull request merges into. A `gh pr
// edit` without --base keeps whatever base the pull request already has, and the
// command does not say which.
type base int

const (
	unknownBase base = iota
	defaultBase
	otherBase
)

// allowed is how every warning ends, so that a session does not read the note as a
// refusal and run the command again.
const allowed = "This check did not stop the call."

// resolve compares a named base with the default branch. Where that cannot be
// read, main and master are taken as one and any other name as another branch. A
// name the shell has yet to expand says nothing.
func resolve(name string, defaultBranch func() string) base {
	if strings.ContainsAny(name, "$`") {
		return unknownBase
	}
	def := defaultBranch()
	if name == def || def == "" && (name == "main" || name == "master") {
		return defaultBase
	}
	return otherBase
}

// warnBody is the note for closing keywords in a body that merges into the
// default branch, where they are live.
func warnBody(call Call, live []Close) string {
	if len(live) == 0 {
		return ""
	}
	into := "the default branch"
	if call.Base != "" {
		into = call.Base + ", the default branch"
	}
	refs := references(live)
	return quoted(live) + " in a pull request into " + into + ": GitHub closes " + refs +
		" the moment this merges, before any deploy and before the proof comment " +
		"mellions-issue-closure requires is on the record. A negation does not stop it: GitHub reads " +
		"\"does not close " + live[0].Ref + "\" as a close.\n\n" +
		"Unless that is meant, edit the body to say \"Refs " + refs + "\" before the merge, and close " + refs +
		" by hand once its acceptance is met. A merge that is itself the whole proof, never a promotion " +
		"carrying other pull requests' work, says \"the diff is the whole proof\" in its body. " + allowed
}

// warnTitle is the note for closing keywords in a title, or "". A merge commit
// puts the title in its message, so the keyword closes the issue when that commit
// reaches the default branch, negated or not. A commit message is not Markdown,
// so a code span or blockquote excuses nothing here. Only a merge into the
// default branch whose body (the last --body, which is the one gh sends)
// declares the diff is the whole proof keeps the keyword.
func warnTitle(call Call, live []Close, into base) string {
	if len(live) == 0 {
		return ""
	}
	if into == defaultBase && len(call.Bodies) > 0 {
		body := call.Bodies[len(call.Bodies)-1]
		if claimsProof(body) && wholeProof(strings.Join(call.Titles, "\n\n")+"\n\n"+body) {
			return ""
		}
	}
	refs := references(live)
	return quoted(live) + " in a pull request title: a merge commit carries the title in its message, and " +
		"GitHub closes " + refs + " when that commit reaches the default branch, before any deploy and before " +
		"the proof comment mellions-issue-closure requires is on the record.\n\n" +
		"Unless that is meant, edit the title to say \"Refs " + refs + "\" before the merge, and close " + refs +
		" by hand once its acceptance is met. " + allowed
}

// warnMergeMessage is the note for a closing keyword in the commit message
// gh pr merge writes, or "". Its --subject and --body become the merge or squash
// commit's message, which reaches the default branch at this merge or the next
// promotion, and the command does not say which base that is.
func warnMergeMessage(call Call) string {
	live := literalCloses(append(append([]string{}, call.Titles...), call.Bodies...))
	if len(live) == 0 {
		return ""
	}
	refs := references(live)
	return quoted(live) + " in a gh pr merge --subject or --body: that text is the merge commit's message, and " +
		"GitHub closes " + refs + " when the commit reaches the default branch, at this merge if the base is the " +
		"default branch and at the next promotion if it is not, before the proof comment " +
		"mellions-issue-closure requires is on the record.\n\n" +
		"If " + refs + " closes before its acceptance is met, reopen it and say why. A merge message says \"Refs " +
		refs + "\"; a close that is meant belongs in the pull request's body. " + allowed
}

// quoted lists the declarations as written.
func quoted(live []Close) string {
	var out []string
	for _, c := range live {
		out = append(out, "\""+c.Text+"\"")
	}
	return strings.Join(out, ", ")
}

// references lists the issues the declarations name.
func references(live []Close) string {
	var out []string
	for _, c := range live {
		out = append(out, c.Ref)
	}
	return strings.Join(out, ", ")
}

// Calls returns every pull-request call the command makes. A command line that
// mixes them with other work — a `git commit` whose message quotes a body, an
// `echo` or a heredoc that writes text about opening a pull request — yields
// only the `gh pr create` (or `gh pr new`), `gh pr edit` and `gh pr merge`
// commands themselves, so a keyword belonging to some other command's text is
// not read as a pull request body.
//
// cwd resolves a relative --body-file. A body-file the same command line is
// about to write does not exist yet when PreToolUse runs, so the heredoc that
// writes it is read instead of the stale file.
func Calls(command, cwd string) []Call {
	return calls(command, cwd, func(noun, verb string) bool {
		return noun == "pr" && (verb == "create" || verb == "edit" || verb == "merge")
	})
}

// Publishing returns every call the command makes that hands GitHub a body a
// person will read: a pull request or issue opened, edited, commented on, or
// reviewed. It is the wider set Calls narrows — a closing keyword only means
// anything on a pull request, but a citation is a claim about code wherever it
// is published, and three of the five citations #149 records were published on
// an issue rather than in a pull request body.
func Publishing(command, cwd string) []Call {
	return calls(command, cwd, func(noun, verb string) bool {
		switch noun {
		case "pr":
			return verb == "create" || verb == "edit" || verb == "comment" || verb == "review"
		case "issue":
			return verb == "create" || verb == "edit" || verb == "comment"
		}
		return false
	})
}

func calls(command, cwd string, accept func(noun, verb string) bool) []Call {
	return shellsplit.Each(command, func(cmds []*shellsplit.Command) []Call {

		written := map[string]string{}
		for _, c := range cmds {
			if c.Out != "" && len(c.Heredocs) > 0 {
				written[c.Out] = strings.Join(c.Heredocs, "")
			}
		}

		var out []Call
		dir := cwd
		for _, c := range cmds {
			if moved, ok := chdir(c.Args(), cwd, dir); ok {
				dir = moved
				continue
			}
			var verb string
			args, ok := ghcmd.Args(c.Args(), func(noun, v string) bool {
				// gh pr new and gh issue new are gh's own aliases of create.
				if v == "new" && (noun == "pr" || noun == "issue") {
					v = "create"
				}
				verb = v
				return accept(noun, v)
			})
			if !ok {
				continue
			}
			call := Call{Verb: verb, Dir: dir}
			for i := 0; i < len(args); i++ {
				name, glued, hasGlued := ghcmd.SplitFlag(args[i])
				var v string
				switch name {
				case "--body", "-b", "--body-file", "-F", "--base", "-B", "--repo", "-R", "--title", "-t", "--subject":
					if hasGlued {
						v = glued
					} else if i+1 < len(args) {
						i++
						v = args[i]
					}
				default:
					continue
				}
				switch name {
				case "--body", "-b":
					call.Bodies = append(call.Bodies, v)
				case "--body-file", "-F":
					call.Bodies = append(call.Bodies, bodyFile(v, c, written, dir))
				case "--title", "-t", "--subject":
					call.Titles = append(call.Titles, v)
				case "--base", "-B":
					if call.Base == "" {
						call.Base = v
					}
				case "--repo", "-R":
					if call.Repo == "" {
						call.Repo = v
					}
				}
			}
			out = append(out, call)
		}
		return out
	})
}

// Chdir is chdir for a guard that reads another gh verb in the same command:
// where a `cd` earlier in the line moves the directory a call runs in.
func Chdir(words []string, cwd, dir string) (string, bool) { return chdir(words, cwd, dir) }

// chdir reports the directory a `cd` moves to, and whether the command was a
// `cd` at all. A target this cannot establish — no argument, `cd -`, a `~user`
// form — resets to the session directory rather than guessing: the whole point
// of #27 is that resolving a body against the wrong tree reads exactly like
// resolving it against the right one, so an unknown target must degrade to the
// old behaviour and never to a fabricated path.
//
// Operators are not visible here (shellsplit yields simple commands), so a `cd`
// guarded by `||` or confined to a subshell is followed anyway. That is the
// safe direction: the dominant form by far is `cd <worktree> && gh ...`, and
// being wrong the other way is the defect.
func chdir(words []string, cwd, dir string) (string, bool) {
	if len(words) == 0 || words[0] != "cd" {
		return "", false
	}
	target := ""
	for _, w := range words[1:] {
		if strings.HasPrefix(w, "-") && w != "-" {
			continue // an option such as -P, not the destination
		}
		target = w
		break
	}
	switch {
	case target == "", target == "-":
		return cwd, true
	case target == "~":
		if home, err := os.UserHomeDir(); err == nil {
			return home, true
		}
		return cwd, true
	case strings.HasPrefix(target, "~/"):
		home, err := os.UserHomeDir()
		if err != nil {
			return cwd, true
		}
		return filepath.Join(home, target[2:]), true
	case strings.HasPrefix(target, "~"):
		return cwd, true // ~otheruser: not ours to expand
	case filepath.IsAbs(target):
		return filepath.Clean(target), true
	}
	return filepath.Join(dir, target), true
}

// bodyFile reads what --body-file names: the command's own heredoc for "-",
// the heredoc this command line is about to write to that path, else the file
// as it stands. Text arriving on stdin from another process is not visible to
// a PreToolUse hook and is not read.
func bodyFile(spec string, c *shellsplit.Command, written map[string]string, cwd string) string {
	switch {
	case spec == "":
		return ""
	case spec == "-":
		return strings.Join(c.Heredocs, "")
	}
	if b, ok := written[spec]; ok {
		return b
	}
	path := spec
	if !filepath.IsAbs(path) && cwd != "" {
		path = filepath.Join(cwd, path)
	}
	// A regular file and nothing else: a path in the payload is not this
	// hook's to trust, and opening a fifo would hang the tool call.
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, bodyLimit))
	if err != nil {
		return ""
	}
	return string(b)
}
