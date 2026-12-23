// Mellions Engineer
// Built and maintained by LetA Tech Ltd.
// Contact: leta@letatech.ca

package prbody

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// nowhere is a working directory whose default branch cannot be read.
const nowhere = "/nowhere"

func stub(cwd, repo string) string {
	if cwd == nowhere {
		return ""
	}
	return "main"
}

func payload(t *testing.T, cwd, tool, command string) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"session_id": "t",
		"cwd":        cwd,
		"tool_name":  tool,
		"tool_input": map[string]string{"command": command},
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func write(t *testing.T, path, body string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestWarn is the whole predicate through the shape the runtime sends: a body
// that closes an issue in a pull request into the default branch is named, and
// every neighbouring case (a quotation of the rule, another command's text, a
// base that cannot be read) is not. The same calls into any other branch are
// silent, every one of them.
func TestWarn(t *testing.T) {
	dir := t.TempDir()
	bodyFile := write(t, filepath.Join(dir, "body.md"), "Closes #7\n\nproof follows\n")
	priorFile := write(t, filepath.Join(dir, "prior.md"), "Not a revert\nCloses #7\n")
	wrapFile := write(t, filepath.Join(dir, "wrap.md"), "This closes\n#7 for good.\n")
	wrapNeg := write(t, filepath.Join(dir, "wrapneg.md"), "The migration does not close\n#7 here.\n")
	plainFile := write(t, filepath.Join(dir, "plain.md"), "Refs #7\n\nWhy this is not a close.\n")
	gone := filepath.Join(dir, "gone.md")
	unwritten := filepath.Join(dir, "unwritten.md")

	cases := []struct {
		name    string
		cwd     string
		command string
		warn    bool
	}{
		// A body that declares a close, through every input path and spelling.
		{"inline --body", "", `gh pr create --base main --title "x" --body "Closes #103

## Established
..."`, true},
		{"lowercase closes", "", `gh pr create --base main --body "closes #7"`, true},
		{"fixes", "", `gh pr create --base=main --body "Fixes #7 by rewriting the parser"`, true},
		{"resolved", "", `gh pr create -B main --body "Resolved #7"`, true},
		{"pr edit", "", `gh pr edit 12 --base main --body "Closes #7"`, true},
		{"short body flag", "", `gh pr create --base main -b "Closes #7"`, true},
		{"glued short flag", "", `gh pr create --base main -bCloses' '#7`, true},
		{"glued long flag", "", `gh pr create --base main --body=Closes' '#7`, true},
		{"environment prefix", "", `GH_TOKEN=x gh pr create --base main --body "Closes #7"`, true},
		{"heredoc body-file -", "", `gh pr create --base main --body-file - <<EOF
Closes #7
EOF`, true},
		{"--body-file path", "", "gh pr create --base main --body-file " + bodyFile, true},
		{"--body-file short flag", "", "gh pr create --base main -F " + bodyFile, true},

		// GitHub's own grammar for the reference, which is wider than a bare
		// number and is what actually closes an issue.
		{"colon after the keyword", "", `gh pr create --base main --body "Closes: #7"`, true},
		{"owner/repo reference", "", `gh pr create --base main --body "Closes example-org/other#7"`, true},
		{"issue URL", "", `gh pr create --base main --body "Closes https://github.com/example-org/other/issues/7"`, true},
		{"emphasised keyword", "", `gh pr create --base main --body "**Closes** #7"`, true},

		// A keyword and its number on either side of a soft wrap is a close.
		// It reads the same on both input paths, which is the point: the body
		// is JSON-decoded before it is read, so a newline is a newline.
		{"wrapped keyword, --body-file", "", "gh pr create --base main --body-file " + wrapFile, true},
		{"wrapped keyword, --body", "", `gh pr create --base main --body "This closes
#7 for good."`, true},
		{"unwrapped control", "", `gh pr create --base main --body "This closes #7 for good."`, true},

		// GitHub reads a negated keyword as a close, so a negator excuses nothing.
		{"negated", "", `gh pr create --base main --body "Does **not** close #715, its acceptance rule is runtime-proof."`, true},
		{"negated across a wrap, --body-file", "", "gh pr create --base main --body-file " + wrapNeg, true},
		{"prior line, --body-file", "", "gh pr create --base main --body-file " + priorFile, true},

		// A quotation of this rule is not a use of it, at every delimiter
		// width Markdown offers.
		{"quoted in a code span", "", "gh pr create --base main --body \"PR #83 merged with `Closes #75` in its body and #75 stayed open.\"", false},
		{"quoted in a doubled span", "", "gh pr create --base main --body \"Opening a pull request whose Scope read ``Does **not** close #715 — its acceptance rule is `runtime-proof` and push delivery is dark``, with `Refs #715` at the bottom.\"", false},
		{"plain close in a doubled span", "", "gh pr create --base main --body \"The denial named ``Closes #75 with `Refs #75` beneath it`` and that is the shape.\"", false},
		{"quoted in a fence", "", "gh pr create --base main --body \"```\nCloses #75\n```\nthat is what not to write.\"", false},
		{"quoted in a tilde fence", "", "gh pr create --base main --body \"~~~\nCloses #75\n~~~\nthat is what not to write.\"", false},
		{"quoted in a blockquote", "", "gh pr create --base main --body \"The denial named:\n\n> Closes #75\n\nand that is what not to write.\"", false},
		{"unmatched backtick", "", "gh pr create --base main --body \"a stray ` and then Closes #7\"", true},

		// Nothing to resolve.
		{"refs", "", `gh pr create --base main --body "Refs #103

## Established
..."`, false},
		{"no issue number", "", `gh pr create --base main --body "this closes the gap"`, false},
		{"not a keyword", "", `gh pr create --base main --body "lands without closing #7"`, false},

		// The base decides, because GitHub does.
		{"pr edit without --base", "", `gh pr edit 12 --body "Closes #7"`, false},

		// Whose text it is. A command that opens no pull request has no pull
		// request body, however much of one it carries.
		{"gh pr list", "", `gh pr list --state all --json body | grep -i "Closes #"`, false},
		{"gh pr view", "", `gh pr view 89 --json body`, false},
		{"not a pr command", "", `git commit -m "Refs #7"`, false},
		{"echo of a pr command", "", `echo 'gh pr create --base main --body "Closes #7"'`, false},
		{"commit chained with a create", "", `git add -A && git commit -m "Refs #7 in the fixtures" && git push -u origin HEAD && gh pr create --base main --body-file ` + plainFile, false},
		{"heredoc writing a probe script", "", `cat > ` + filepath.Join(dir, "probe.sh") + ` <<'SH'
gh pr create --base main --body "closes #7"
gh pr create --base main --body "Does not close #7"
SH`, false},
		// The heredoc that writes the body has not run when this is decided,
		// so the body is read where the command line is about to put it.
		{"heredoc into a body-file", "", `cat > ` + unwritten + ` <<'EOF'
Closes #7
EOF
gh pr create --base main --body-file ` + unwritten, true},
		{"missing --body-file", "", "gh pr create --base main --body-file " + gone, false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cwd := c.cwd
			if cwd == "" {
				cwd = dir
			}
			warning := Warn(payload(t, cwd, "Bash", c.command), stub)
			if (warning != "") != c.warn {
				t.Fatalf("warned=%v, want %v\ncommand: %s\nwarning: %s", warning != "", c.warn, c.command, warning)
			}
			if into := strings.NewReplacer("--base main", "--base dev", "--base=main", "--base=dev", "-B main", "-B dev").Replace(c.command); into != c.command {
				if w := Warn(payload(t, cwd, "Bash", into), stub); w != "" {
					t.Errorf("a pull request into dev was warned about:\ncommand: %s\nwarning: %s", into, w)
				}
			}
			if !c.warn {
				return
			}
			for _, want := range []string{"Refs ", "into main, the default branch: GitHub closes ", allowed} {
				if !strings.Contains(warning, want) {
					t.Errorf("the warning does not say %q:\n%s", want, warning)
				}
			}
			if strings.Contains(warning, "\n\"") || strings.HasPrefix(warning, "\"\"") {
				t.Errorf("the warning names no keyword:\n%s", warning)
			}
		})
	}
}

// TestWarnOnTheDefaultBranch: there the keyword is live, and it closes the
// issue at the merge, before any deploy or proof comment. A promotion listing
// what each merged pull request fixed is the shape that does it. Only a body
// that declares the diff is the whole proof keeps its keyword.
func TestWarnOnTheDefaultBranch(t *testing.T) {
	dir := t.TempDir()
	promote := write(t, filepath.Join(dir, "promote.md"), "Promote dev to main for v0.5.19.\n\n- #1612 (fixes #1611)\n- #1609 FinAI repin\n")
	const into = "into main, the default branch: GitHub closes "
	cases := []struct {
		name    string
		cwd     string
		command string
		warn    bool
		want    string
	}{
		{"promotion body, --base main", "", "gh pr create --base main --head dev --title release --body-file " + promote, true, into + "#1611"},
		{"promotion body, no --base", "", "gh pr create --head dev --body-file " + promote, true, "into the default branch: GitHub closes #1611"},
		{"promotion body, pr edit --base main", "", "gh pr edit 1613 --base main --body-file " + promote, true, into + "#1611"},
		{"--base is the default", "", `gh pr create --base main --body "Closes #7"`, true, into + "#7"},
		{"no --base", "", `gh pr create --body "Closes #7"`, true, "into the default branch: GitHub closes #7"},
		{"--base=main, glued", "", `gh pr create --base=main --body "Fixes #7 by rewriting the parser"`, true, into + "#7"},
		{"no --base, default unreadable", nowhere, `gh pr create --body "Closes #7"`, true, "into the default branch: GitHub closes #7"},
		{"no --base, --repo elsewhere", "", `gh pr create --repo example-org/other --body "Closes #7"`, true, "into the default branch: GitHub closes #7"},

		// The one close the closure Skill lets a merge make.
		{"whole proof declared", "", `gh pr create --base main --body "Fixes the typo in README. Closes #7

The diff is the whole proof."`, false, ""},
		{"whole proof, no --base", "", `gh pr create --body "Closes #7; this diff was the **whole** proof"`, false, ""},
		{"whole proof wrapped", "", `gh pr create --base main --body "Closes #7. The diff is the
whole proof."`, false, ""},
		// A quotation of the declaration declares nothing.
		{"whole proof quoted in a span", "", "gh pr create --base main --body \"Closes #7. Never write `the diff is the whole proof` on a promotion.\"", true, into + "#7"},
		{"whole proof quoted in a blockquote", "", "gh pr create --base main --body \"Closes #7\n\n> the diff is the whole proof\n\"", true, into + "#7"},
		{"a weaker claim", "", `gh pr create --base main --body "Closes #7. The diff is most of the proof."`, true, into + "#7"},

		// Nothing declared, nothing to say.
		{"refs on main", "", `gh pr create --base main --body "- #1612 (Refs #1611)"`, false, ""},
		// GitHub reads a negated keyword on the default branch as a close.
		{"negated on main", "", `gh pr create --base main --body "This promotion does not close #1611"`, true, into + "#1611"},
		{"negated heading, no --base", "", `gh pr create --body "## Does not close #113

Refs #113"`, true, "GitHub closes #113"},

		// The declaration covers this pull request's own diff, in the body
		// that carries the keyword, and never a promotion's list.
		{"whole proof beside a promotion list", "", `gh pr create --base main --body "- #1612 (fixes #1611)
- #1610 README typo: the diff is the whole proof."`, true, into + "#1611"},
		{"whole proof, squash-subject order", "", `gh pr create --base main --head dev --body "Promote dev.
- fix(etl): keep attested rows, fixes #1611 (#1612)
- docs: README typo (#1610). The diff is the whole proof."`, true, into + "#1611"},
		{"whole proof, pull request on the line above", "", `gh pr create --base main --body "### #1612
Fixes #1611.
### #1610
The diff is the whole proof."`, true, into + "#1611"},
		{"whole proof, reference across a wrap", "", `gh pr create --base main --body "Carries #1612, which
fixes #1611. The diff is the whole proof."`, true, into + "#1611"},
		{"whole proof closing two issues", "", `gh pr create --base main --body "Closes #7, fixes #8. The diff is the whole proof."`, false, ""},
		{"whole proof in another --body", "", `gh pr create --base main --body "The diff is the whole proof." --body "Closes #7"`, true, into + "#7"},
		{"whole proof negated", "", `gh pr create --base main --body "Closes #7. Do not write that the diff is the whole proof."`, true, into + "#7"},
		{"quoted on main", "", "gh pr create --base main --body \"PR #1613 carried `fixes #1611` and closed it early.\"", false, ""},
		{"pr edit without --base", "", `gh pr edit 1613 --body "- #1612 (fixes #1611)"`, false, ""},
		{"--base main, default unreadable", nowhere, `gh pr create --base main --body "Closes #7"`, true, into + "#7"},
		{"--base dev, default unreadable", nowhere, `gh pr create --base dev --title "Closes #7" --body "Closes #7"`, false, ""},
		{"a base the shell has yet to expand", "", `B=main; gh pr create --base "$B" --body "Closes #7"`, false, ""},
		{"a title on such a base", "", `B=main; gh pr create --base "$B" --title "Closes #7"`, true, "in a pull request title"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cwd := c.cwd
			if cwd == "" {
				cwd = dir
			}
			warning := Warn(payload(t, cwd, "Bash", c.command), stub)
			if (warning != "") != c.warn {
				t.Fatalf("warned=%v, want %v\ncommand: %s\nwarning: %s", warning != "", c.warn, c.command, warning)
			}
			if !c.warn {
				return
			}
			for _, want := range []string{c.want, "Refs #"} {
				if !strings.Contains(warning, want) {
					t.Errorf("the warning does not say %q:\n%s", want, warning)
				}
			}
		})
	}
}

// TestNoBaseLooksNothingUp: a create with no --base is on the default branch
// by definition, so the decision costs no tracker call.
func TestNoBaseLooksNothingUp(t *testing.T) {
	looked := false
	warning := Warn(payload(t, "/repo", "Bash", `gh pr create --body "Closes #7"`), func(string, string) string {
		looked = true
		return "main"
	})
	if warning == "" || looked {
		t.Fatalf("warned=%v looked=%v, want a warning and no lookup", warning != "", looked)
	}
}

// TestOnlyABashPayloadIsRead: another tool's payload carrying the same words is
// not a pull request body.
func TestOnlyABashPayloadIsRead(t *testing.T) {
	for _, tool := range []string{"Write", "Edit", "Task"} {
		if r := Warn(payload(t, "/repo", tool, `gh pr create --base main --body "Closes #7"`), stub); r != "" {
			t.Errorf("%s payload warned about: %s", tool, r)
		}
	}
	if r := Warn([]byte("not json"), stub); r != "" {
		t.Errorf("unreadable payload warned about: %s", r)
	}
	if r := Warn(nil, stub); r != "" {
		t.Errorf("empty payload warned about: %s", r)
	}
}

// TestTheWarningNamesTheReferenceItFound, because the warning is what the session
// has to act on and "write Refs #NN instead" is useless without the number.
func TestTheWarningNamesTheReferenceItFound(t *testing.T) {
	for _, c := range []struct{ body, ref string }{
		{"Closes #103", "#103"},
		{"Fixes example-org/other#12", "example-org/other#12"},
		{"Resolves https://github.com/example-org/other/issues/9", "https://github.com/example-org/other/issues/9"},
	} {
		warning := Warn(payload(t, "/repo", "Bash", `gh pr create --base main --body "`+c.body+`"`), stub)
		if !strings.Contains(warning, "Refs "+c.ref) {
			t.Errorf("body %q: the warning does not offer %q:\n%s", c.body, "Refs "+c.ref, warning)
		}
	}
}

// A body reaches gh through a quoted heredoc captured by a substitution, and
// that is the form the guards must read. Where the substitution is lexed as
// bytes, the document's own punctuation closes the quote around it: --body
// takes a prefix, the rest of the document becomes other arguments, and a
// citation or a closing keyword past that point is in nothing the guards see.
func TestABodyArrivesWholeThroughASubstitutedHeredoc(t *testing.T) {
	const command = `gh pr create --base dev --title "t" --body "$(cat <<'BODY'
The route is "absent and disabled", which was an absence rather than a check.

` + "`internal/x/y.go:12`" + ` refuses it before admission (and the sibling does too).

Closes #7
BODY
)"`
	calls := Publishing(command, "")
	if len(calls) != 1 {
		t.Fatalf("Publishing returned %d calls, want 1", len(calls))
	}
	if len(calls[0].Bodies) != 1 {
		t.Fatalf("call carries %d bodies, want 1", len(calls[0].Bodies))
	}
	body := calls[0].Bodies[0]
	for _, want := range []string{`"absent and disabled"`, "internal/x/y.go:12", "Closes #7"} {
		if !strings.Contains(body, want) {
			t.Errorf("the body does not carry %q; it is %q", want, body)
		}
	}
	if calls[0].Base != "dev" {
		t.Errorf("base = %q, want dev — the substitution swallowed the flags after it", calls[0].Base)
	}
	if live, _ := bodyCloses(calls[0].Bodies); len(live) != 1 || live[0].Ref != "#7" {
		t.Errorf("bodyCloses = %+v; want the close on #7 seen", live)
	}
}

// Nothing is refused, so the call is read here once: every text that carries a
// keyword is named, and every issue in each.
func TestEveryKeywordIsNamed(t *testing.T) {
	got := Warn(payload(t, "/repo", "Bash", `git commit -m "Fixes #1" && gh pr create --base main --title "Closes #2" `+
		`--body "Fixes #3, resolves #4, fixes #3" && gh pr merge 5 --subject "Closes #6"`), stub)
	for _, want := range []string{
		"\"Fixes #1\" in a git commit or merge message", "\"Closes #2\" in a pull request title",
		"\"Fixes #3\", \"resolves #4\" in a pull request into main", "Refs #3, #4",
		"\"Closes #6\" in a gh pr merge",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the warning does not say %q:\n%s", want, got)
		}
	}
	if n := strings.Count(got, allowed); n != 4 {
		t.Errorf("%d of 4 notes say so:\n%s", n, got)
	}
}

// The declaration that keeps a keyword quiet is read by clause: a negator in the
// same clause denies it, and one in a clause before it does not.
func TestClaimsProof(t *testing.T) {
	for body, want := range map[string]bool{
		"The diff is the whole proof.":                           true,
		"No runtime change. This diff was the **whole** proof.":  true,
		"This is not a workaround, the diff is the whole proof.": true,
		"It does not build and the diff is the whole proof.":     true,
		"Do not write that the diff is the whole proof.":         false,
		"It doesn't follow that the diff is the whole proof.":    false,
		"Never the diff is the whole proof.":                     false,
		"The diff is most of the proof.":                         false,
		"`the diff is the whole proof`":                          false,
		"> the diff is the whole proof":                          false,
	} {
		if got := claimsProof(body); got != want {
			t.Errorf("claimsProof(%q) = %v, want %v", body, got, want)
		}
	}
}
