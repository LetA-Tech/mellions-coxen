// Mellions Engineer
// Built and maintained by LetA Tech Ltd.
// Contact: leta@letatech.ca

// Package secretread decides whether a tool call would read the content of a
// credential-bearing file into the transcript.
//
// A parser that assumes KEY=value can print a bare credential URI unchanged.
// The check therefore classifies the command and path at the point before any
// file content can enter the transcript.
//
// The classification is deliberately asymmetric. A denial costs one rewritten
// command; a miss puts a live credential in a transcript that is already sent.
// So a command shape this package cannot prove non-printing is denied.
package secretread

import (
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/LetA-Tech/mellions-coxen/internal/shellsplit"
)

// Finding is one credential-bearing path a tool call would read.
type Finding struct {
	// Path is the path as the command wrote it.
	Path string
	// Reader is the command word that would print it — "cat", "awk" — or
	// "" when the tool reads the file directly rather than through a shell.
	Reader string
	// Value is true when Path names a variable assigned a word that contains
	// `$(` or a backtick and a credential file's name.
	Value bool
	// Substituted is true when one of the reader's arguments contains `$(` or a
	// backtick and the credential file name in Path.
	Substituted bool
	// Held is true when Path names a variable assigned a credential's path
	// earlier on the same command line.
	Held bool
	// Unread is true when the command holds more nested script than the guard
	// reads, so nothing about what it runs was established.
	Unread bool
}

// Reason is the sentence a denial gives for f. The scan matches names — of
// files, of programs, of variables — and never models what a command does with
// an argument, so the sentence states the names it matched and no more.
func (f Finding) Reason() string {
	switch {
	case f.Unread:
		return "this command nests more script than the guard reads, and what it cannot read it refuses."
	case f.Reader == "":
		return "`" + f.Path + "` " + called(f.Path, "credential-bearing") + ", and this tool " +
			"can return a file's content."
	case f.Value:
		return "`" + f.Path + "` was assigned, earlier on this command line, a word " +
			"containing `$(` or a backtick and a credential file's name, and `" + f.Reader + "` is on the " +
			"guard's list of programs that can print what they are given."
	case f.Substituted:
		return "an argument to `" + f.Reader + "` contains `$(` or a backtick and the " +
			"credential file name `" + f.Path + "`, and `" + f.Reader + "` is on the guard's list of programs that can " +
			"print what they are given."
	case f.Held:
		return "`" + f.Path + "` was assigned a path named like a credential file earlier on " +
			"this command line, and `" + f.Reader + "` is not on the guard's list of programs " +
			"that never print a file's content."
	}
	return "`" + f.Reader + " … " + f.Path + "` — `" + f.Path + "` " + called(f.Path, "credential") +
		", and `" + f.Reader + "` is not on the guard's list of programs " +
		"that never print a file's content."
}

// called says what about a path made it a finding.
func called(p, kind string) string {
	switch {
	case ownName(p):
	case oldVersion(p) != "":
		return "names an old version of a credential file"
	case inSecretsFolder(strings.ToLower(p)):
		return "stands under a folder named for secrets"
	}
	return "is named like a " + kind + " file"
}

// safeReaders are the command words that take a path and never write its
// content to stdout. The list is short on purpose: a word is here only when
// reading the bytes out is not among the things it does.
//
// Deliberately absent, and each for a reason a session will otherwise argue
// with: `git`, because `git diff` and `git show` print file content; `find`,
// because `-exec cat` is a command word this scan never sees; `xargs` and
// `env` for the same reason; `diff`, `sort`, `uniq`, `tee` and `jq`, which are
// all printers people think of as inspectors.
var safeReaders = map[string]bool{
	"wc": true, "stat": true, "ls": true, "test": true, "[": true,
	"chmod": true, "chown": true, "chgrp": true, "touch": true,
	"mkdir": true, "cp": true, "mv": true, "rm": true, "shred": true,
	"install": true, "ln": true, "realpath": true, "dirname": true,
	"basename": true, "mktemp": true, "truncate": true,
	// A build tool's arguments are package and module paths, not files it
	// prints. `go test ./internal/secretread/` was denied on the directory's
	// own name, which is a refusal a session can only get past by rephrasing a
	// correct command — and a guard that has to be worked around is one that
	// gets turned off.
	"go": true, "gofmt": true, "make": true,
	// `mellions` is deliberately NOT here, and the reason is worth the line: it
	// looks like a CLI whose arguments are identifiers, and it carries three
	// `-file` flags that read a caller-named path, one of which stores the bytes
	// in a report `mellions report latest` prints straight back out. Exonerating
	// a binary is a claim about every subcommand it will ever have.
}

// consumers read a file into the shell rather than onto stdout.
var consumers = map[string]bool{"source": true, ".": true}

// printers write their input back out. This list gates the two shapes where a
// credential travels as a value rather than as a path — a variable holding it,
// and a substitution that read it — and there the default is the opposite of
// the one above: capturing a credential is the idiom this guard steers toward,
// so ordinary use of the value must stay silent and only printing it is the
// leak. `psql "$DATABASE_URL"` and `psql "$(tail -1 .db_connection)"` expose
// the value identically, to an argument vector and not to the transcript;
// denying one and allowing the other would teach a distinction that is not
// there.
var printers = map[string]bool{
	"echo": true, "printf": true, "print": true, "cat": true, "less": true,
	"more": true, "head": true, "tail": true, "awk": true, "gawk": true,
	"sed": true, "grep": true, "egrep": true, "fgrep": true, "rg": true,
	"ag": true, "cut": true, "tr": true, "xxd": true, "od": true,
	"strings": true, "base64": true, "jq": true, "tee": true, "column": true,
	"fold": true, "nl": true, "rev": true, "sort": true, "uniq": true,
	"diff": true, "yq": true, "hexdump": true,
}

// consumedFlags names, per reader, the option whose operand the command uses
// as a key rather than printing. `ssh -i <key> host` hands the file to the
// crypto and writes it nowhere, so the denial it drew could only be got past by
// rewriting a correct command.
//
// This narrows to the operand and deliberately does NOT exonerate the reader:
// `ssh host cat .env` still prints one, and putting `ssh` in safeReaders would
// miss it.
var consumedFlags = map[string]map[string]bool{
	"ssh":  {"-i": true},
	"scp":  {"-i": true},
	"sftp": {"-i": true},
}

// wrappers stand in front of the real command word without changing what it
// does with its arguments.
var wrappers = map[string]bool{"sudo": true, "command": true, "builtin": true, "nohup": true, "time": true}

// keywords open a body. One stands in the reader's place unless what follows it
// is a program that never prints: `then wc -c .env` is that program.
var keywords = map[string]bool{"if": true, "then": true, "elif": true, "else": true,
	"while": true, "until": true, "do": true, "{": true, "!": true}

// declarers assign the NAME=value words they are given.
var declarers = map[string]bool{"export": true, "declare": true, "typeset": true, "readonly": true, "local": true}

// prefixOperands reports how many words a prefix command consumes before the
// real command word begins, for the wrappers that take operands of their own.
// Without this the command word resolves to the prefix's own argument — a bare
// duration — which is in no allowlist, so every argument behind it is scanned
// as though a stranger were printing it. Returning the count rather than
// stripping in place keeps the caller's loop able to see a second wrapper.
func prefixOperands(base string, rest []string) (int, bool) {
	if base != "timeout" {
		return 0, false
	}
	// timeout [OPTION]... DURATION COMMAND [ARG]...
	n := 1
	for n < len(rest) && strings.HasPrefix(rest[n], "-") {
		// Only the exact spellings take their value as a separate word;
		// `-k5s` and `--kill-after=5s` carry it inside the option.
		switch rest[n] {
		case "-k", "--kill-after", "-s", "--signal":
			n++
		}
		n++
	}
	// Consume the DURATION only when it looks like one. Skipping a word that
	// is not a duration would step PAST the real command word and resolve the
	// reader to one of its arguments, which is how a scan finds nothing and
	// reports it as clean.
	if n < len(rest) && durationWord.MatchString(rest[n]) {
		n++
	}
	return n, true
}

// durationWord is timeout's DURATION operand: a number with an optional unit.
var durationWord = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?[smhd]?$`)

var assignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// exactSecretNames are basenames that are a credential by their name alone.
var exactSecretNames = map[string]bool{
	".db_connection": true, ".pgpass": true, ".netrc": true, ".my.cnf": true,
	".npmrc": true, ".pypirc": true, ".htpasswd": true, ".dockercfg": true,
	".git-credentials": true, ".env": true, "credentials": true,
	"kubeconfig": true, ".pgservicefile": true, ".pg_service.conf": true,
	"secring.gpg": true,
}

var secretPrefixes = []string{".env.", "id_rsa", "id_dsa", "id_ecdsa", "id_ed25519", "credentials.", "service-account"}

var secretSuffixes = []string{".pem", ".key", ".p12", ".pfx", ".jks", ".keystore", ".kubeconfig", ".ovpn", "_ed25519", "_rsa", "_ecdsa", ".asc"}

// notSecretSuffixes win over every rule above. A template is published on
// purpose, and a public key is public — refusing to read either would train a
// session to reach for the override.
var notSecretSuffixes = []string{".example", ".sample", ".template", ".dist", ".pub", ".lock"}

// codeSuffixes are where the words "secret" and "credential" name a subject
// rather than hold one. internal/secret/secret.go is source, not a credential.
var codeSuffixes = []string{
	".go", ".py", ".ts", ".tsx", ".js", ".jsx", ".rs", ".java", ".rb", ".c",
	".h", ".cc", ".cpp", ".cs", ".php", ".swift", ".kt", ".scala", ".md",
	".rst", ".proto", ".sql", ".sh", ".bash", ".tf", ".html",
}

// subjectWords are the words that name a credential when one of them IS a
// segment of the basename. `app-secret` and `secrets.yaml` are files; the same
// letters inside a longer identifier are not, and `secretread`, an assignment id
// and a match pattern were all denied for carrying them as a substring.
//
// Equality per segment, not a prefix: `secretread` starts with one of these and
// is a package. The cost of that line is a file named `secret1`, which no rule
// here catches and no rule here caught before.
var subjectWords = map[string]bool{
	"secret": true, "secrets": true, "credential": true, "credentials": true,
}

// namesTheSubject reports whether a basename carries a subject word as a whole
// segment, splitting on the punctuation that separates words inside a filename.
func namesTheSubject(base string) bool {
	for _, seg := range strings.FieldsFunc(base, func(r rune) bool {
		return r == '-' || r == '_' || r == '.'
	}) {
		if subjectWords[seg] {
			return true
		}
	}
	return false
}

// IsSecretPath reports whether a word names a file whose content is a
// credential. It is a judgement about the name, which is all a PreToolUse hook
// has: the file need not exist, because a command that is about to read one
// that does not exist yet is the same command.
func IsSecretPath(word string) bool {
	return secretByName(word) || secretByGlob(word)
}

// basename returns the lowered basename to classify, or "" when the word is not
// a candidate at all.
func basename(word string) string {
	if word == "" || strings.ContainsAny(word, " \t\n") {
		return ""
	}
	if strings.HasPrefix(word, "-") {
		return ""
	}
	base := strings.ToLower(path.Base(strings.TrimSuffix(word, "/")))
	if base == "." || base == ".." {
		return ""
	}
	return base
}

// secretByName classifies a word by the name it spells out, with no shell
// expansion in between. This is the half that is as true of a fragment carved
// out of another language as it is of a shell word.
func secretByName(word string) bool {
	base := basename(word)
	if base == "" {
		return false
	}
	if secretBase(base) {
		return true
	}
	// A path that names the file by its directory rather than its basename.
	lower := strings.ToLower(word)
	return strings.HasSuffix(lower, ".docker/config.json") || strings.HasSuffix(lower, ".aws/config") ||
		inSecretsFolder(lower)
}

// secretBase classifies a lowered basename.
func secretBase(base string) bool {
	if hasAnySuffix(base, notSecretSuffixes) {
		return false
	}
	if exactSecretNames[base] || hasAnySuffix(base, secretSuffixes) {
		return true
	}
	for _, p := range secretPrefixes {
		if strings.HasPrefix(base, p) {
			return true
		}
	}
	return namesTheSubject(base) && !hasAnySuffix(base, codeSuffixes)
}

func hasAnySuffix(base string, suffixes []string) bool {
	return slices.ContainsFunc(suffixes, func(s string) bool { return strings.HasSuffix(base, s) })
}

// oldVersion returns word when it names a credential in an old commit or in the
// index, `HEAD:.env`, `:0:.env` or `-L1,9:.env`, and "" when it does not. What
// stands before the last colon is the revision, which may be a substitution or
// hold spaces. A substitution's own words are read one by one: the object's name
// that `$(git rev-parse HEAD:.env)` leaves is the file to the git it is given to.
func oldVersion(word string) string {
	// `-1 --format=%h`:.env` is the end of a backquoted revision, split at its spaces.
	if strings.HasPrefix(word, "-") && !strings.HasPrefix(word, "-L") && !strings.HasPrefix(word, "--blob=") &&
		!strings.Contains(word, "`") {
		return ""
	}
	if namesVersion(word) {
		return word
	}
	if strings.Contains(word, "$(") || strings.Contains(word, "`") {
		if slices.ContainsFunc(strings.Fields(word), namesVersion) {
			return word
		}
	}
	return ""
}

// namesVersion reports whether what follows a word's last colon names a
// credential, alone or in the punctuation of a subshell or a brace expansion.
func namesVersion(word string) bool {
	i := strings.LastIndexByte(word, ':')
	return i >= 0 && slices.ContainsFunc(strings.FieldsFunc(word[i+1:], wrapsAPath), secretByName)
}

// namesNoContent are the git subcommands that take a word with a colon in it and
// print no file: a refspec, a remote, an object's name, a message.
var namesNoContent = map[string]bool{
	"push": true, "fetch": true, "pull": true, "clone": true, "remote": true,
	"ls-remote": true, "ls-tree": true, "rev-parse": true, "commit": true, "stash": true,
}

// readsVersions reports whether the words run a git that could print an old
// version of a file: itself, through whatever runs it (`xargs git show`,
// `docker exec app git show`), inside a subshell's punctuation, or under a name
// only the shell knows (`$GIT show`, `"${G[@]}" show`, a function). One harmless
// git does not excuse the next.
func readsVersions(words []string) bool {
	if len(words) > 1 && (words[1] == "show" || words[1] == "cat-file") && path.Base(words[0]) != "git" {
		return true
	}
	for i := 0; i < len(words); i++ {
		program := path.Base(lastPart(words[i]))
		if sub, ok := strings.CutPrefix(program, "git-"); ok && !namesNoContent[sub] {
			return true
		}
		if !strings.EqualFold(program, "git") && program != "git.exe" {
			continue
		}
		j := i + 1 + subcommandAt(words[i+1:])
		if j < len(words) {
			sub := strings.TrimRightFunc(words[j], wrapsAPath)
			// These say whether an object is there, its type or its size.
			asks := sub == "cat-file" && j+1 < len(words) &&
				(words[j+1] == "-e" || words[j+1] == "-t" || words[j+1] == "-s")
			if !namesNoContent[sub] && !asks {
				return true
			}
		}
		i = j - 1
	}
	return false
}

// subcommandAt returns the index of git's subcommand among its arguments, or
// their number.
func subcommandAt(args []string) int {
	i := 0
	for ; i < len(args) && strings.HasPrefix(args[i], "-"); i++ {
		switch args[i] {
		case "-C", "-c", "--git-dir", "--work-tree", "--namespace":
			i++
		}
	}
	return min(i, len(args))
}

func gitSubcommand(args []string) string {
	if i := subcommandAt(args); i < len(args) {
		return args[i]
	}
	return ""
}

// lastPart returns the last piece of a word between a shell's punctuation: the
// `git` of `(git`, `<(git`, `X=$(git` and `${GIT}`.
func lastPart(word string) string {
	word = strings.TrimRightFunc(word, wrapsAPath)
	return word[strings.LastIndexFunc(word, wrapsAPath)+1:]
}

// secretsFolders are the directories whose files are secrets whatever they are
// called: a deployment mounts or copies one file per secret and names it for
// what it opens, so `/run/secrets/db_password` carries nothing a basename shows.
var secretsFolders = map[string]bool{"secrets": true, ".secrets": true}

// mountedFolders are the ones a container runtime or systemd fills under /run.
// Nothing but a secret is ever in them, so no suffix excuses a file there.
var mountedFolders = map[string]bool{"secrets": true, "credentials": true}

// ordinaryFolders hold a package, a document or a fixture that is about secrets.
var ordinaryFolders = map[string]bool{
	"internal": true, "pkg": true, "src": true, "docs": true, "testdata": true, "fixtures": true,
}

// workFolders are where an absolute path to somebody's checkout begins. Anywhere
// else an absolute path is a deployment's, and no folder there is ordinary.
var workFolders = map[string]bool{"home": true, "users": true, "tmp": true}

// inSecretsFolder reports whether a lowered path stands inside a folder of
// secrets. Elsewhere than under a run folder, code and published names in one
// stay readable, and so does one inside an ordinary folder of a checkout. A URL
// is no path, but for the two GitHub hosts read here.
func inSecretsFolder(lower string) bool {
	if !strings.Contains(lower, "/") || strings.Contains(lower, "://") && !strings.HasPrefix(lower, "file://") &&
		!strings.Contains(lower, "://api.github.com/") && !strings.Contains(lower, "://raw.githubusercontent.com/") {
		return false
	}
	segments := strings.Split(path.Clean(lower), "/")
	last := len(segments) - 1
	for i := 1; i <= last; i++ {
		if segments[i-1] != "run" {
			continue
		}
		for name := range mountedFolders {
			if segments[i] == name && i < last || globs(segments[i], name) {
				return true
			}
		}
	}
	// `./pkg/secrets/...` is a package pattern, and no file has that name.
	if segments[last] == "..." {
		return false
	}
	checkout := segments[0] != "" || last > 0 && workFolders[segments[1]]
	for _, s := range segments[:last] {
		if checkout && ordinaryFolders[s] {
			return false
		}
		if secretsFolders[s] || len(s) > 3 && strings.HasPrefix(s, "sec") && globs(s, "secrets") {
			return !hasAnySuffix(segments[last], codeSuffixes) && !hasAnySuffix(segments[last], notSecretSuffixes)
		}
	}
	return false
}

// ownName reports whether a word is a credential's path by the name of the file,
// or by one of the two files a tool keeps its credentials in.
func ownName(word string) bool {
	lower := strings.ToLower(word)
	base := basename(word)
	return base != "" && (secretBase(base) || strings.HasSuffix(lower, ".docker/config.json") ||
		strings.HasSuffix(lower, ".aws/config")) || secretByGlob(word)
}

// folderOnly reports whether nothing in a word is a credential by its own name, so
// that a finding in it rests on the folder the file stands in alone.
func folderOnly(word string) bool {
	return !ownName(word) && !slices.ContainsFunc(strings.FieldsFunc(word, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\n' || wrapsAPath(r)
	}), ownName)
}

// gitRefs are the git subcommands whose operands are branches and revisions, and
// which print no file unless a patch is asked for.
var gitRefs = map[string]bool{
	"checkout": true, "switch": true, "merge": true, "branch": true, "worktree": true, "rebase": true,
	"cherry-pick": true, "push": true, "fetch": true, "pull": true, "commit": true,
}

// mounts are the options of a container's start whose operand names a path inside
// it or hands one over: `-v ./db:/run/secrets/db`, `-e DB_FILE=/run/secrets/db`.
var mounts = map[string]bool{"-v": true, "--volume": true, "--mount": true, "-e": true, "--env": true}

// secretAddress is GitHub's address for a secret's name. It never has the value.
// Under `contents/` the same words are folders of a repository, whose files it has.
var secretAddress = regexp.MustCompile(`^(https://api\.github\.com)?/?(repos/[^/]+/[^/]+|orgs/[^/]+|user)/` +
	`(actions|dependabot|codespaces|environments/[^/]+)/secrets/[^/]*$`)

// substitutes reports whether a word is a sed script that is one s command, with a
// delimiter a path is not made of. Such a script opens no file.
func substitutes(word string) bool {
	if len(word) < 2 || word[0] != 's' || !strings.ContainsRune("#|,@%!~", rune(word[1])) {
		return false
	}
	parts := strings.Split(word[2:], word[1:2])
	return len(parts) == 3 && strings.Trim(parts[2], "gIi0123456789") == ""
}

// interpreters run a program that may open what a setting or a mount names.
var interpreters = map[string]bool{
	"python": true, "node": true, "ruby": true, "perl": true, "php": true, "deno": true, "bun": true,
}

// runsAReader reports whether one of a container's words could print a file in it.
func runsAReader(args []string) bool {
	return slices.ContainsFunc(args, func(w string) bool {
		_, entry, glued := strings.Cut(w, "--entrypoint=")
		if glued {
			w = entry
		}
		base := path.Base(w)
		// An image is a program too, whatever its tag: `mikefarah/yq:4`.
		if i := strings.IndexAny(base, ":@"); i > 0 {
			base = base[:i]
		}
		return printers[base] || interpreters[strings.TrimRight(base, "0123456789.")] || runsShell(base)
	})
}

// asksForPatch reports whether git's words ask it for a patch, or name a file it
// takes a message from: `-p`, `-av`, `--patch`, `-F secrets/note`.
func asksForPatch(args []string) bool {
	return slices.ContainsFunc(args, func(w string) bool {
		if strings.HasPrefix(w, "--") {
			return strings.HasPrefix(w, "--patch") || strings.HasPrefix(w, "--verbose") ||
				strings.HasPrefix(w, "--file") || strings.HasPrefix(w, "--template")
		}
		return strings.HasPrefix(w, "-") && strings.ContainsAny(w, "pvFt")
	})
}

// namesTheFolder reports whether args[ai] stands where the reader takes a name and
// opens nothing: a branch, a mount, a setting, a copy's far target, a pattern. It
// judges the position and never the program alone, so that a word it does not
// place keeps the default. caught says the command's output goes on to another
// command, which may open the name. A word that is a credential's path by its own
// name is never one of these.
//
// It walks the arguments, and spends the bound for it.
func (r *scanner) namesTheFolder(reader string, args []string, ai int, caught bool) bool {
	a := args[ai]
	if r.left -= len(args) + len(a)/4; r.left < 0 || !folderOnly(a) {
		return false
	}
	before := func(n int) string {
		if ai < n {
			return ""
		}
		return args[ai-n]
	}
	if strings.HasPrefix(a, "--exclude=") || before(1) == "--exclude" ||
		(before(1) == "-path" || before(1) == "-wholename") && (before(2) == "-not" || before(2) == "!") {
		return true
	}
	plain := !strings.ContainsAny(a, " \t\n()'\"`;<>|&")
	switch reader {
	case "export":
		return plain && assignment.MatchString(a)
	case "echo", "printf":
		return plain && !caught
	case "scp", "rsync":
		return plain && ai == len(args)-1 && ai > 0 && strings.Contains(a, ":")
	case "gh":
		return secretAddress.MatchString(strings.ToLower(a)) || args[0] == "pr" &&
			(before(1) == "--head" || before(1) == "-H" || before(1) == "--base" || before(1) == "-B" ||
				strings.HasPrefix(a, "--head=") || strings.HasPrefix(a, "--base="))
	case "curl":
		return secretAddress.MatchString(strings.ToLower(a))
	case "sed":
		return substitutes(a)
	case "git":
		return gitRefs[gitSubcommand(args)] && !asksForPatch(args)
	case "docker", "podman":
		option, _, glued := strings.Cut(a, "=")
		return plain && !runsAReader(args) && (slices.Contains(args[:ai], "run") || slices.Contains(args[:ai], "create")) &&
			(mounts[before(1)] && (strings.Contains(a, ":") || strings.Contains(a, "=")) ||
				glued && strings.HasPrefix(option, "--") && mounts[option])
	case "kubectl":
		return args[0] == "delete"
	case "grep", "egrep", "fgrep":
		return grepPattern(args) == ai
	}
	return false
}

// grepPattern returns the index of a grep's pattern where another operand is the
// file it searches, or -1: with -e or -f, every plain operand is a file.
func grepPattern(args []string) int {
	at, options := -1, true
	for i, w := range args {
		switch {
		case options && w == "--":
			options = false
			continue
		case options && (strings.HasPrefix(w, "--reg") || strings.HasPrefix(w, "--file") ||
			strings.HasPrefix(w, "-") && !strings.HasPrefix(w, "--") && strings.ContainsAny(w, "ef")):
			return -1
		case options && strings.HasPrefix(w, "-"):
			continue
		case at >= 0:
			return at
		}
		at = i
	}
	return -1
}

// globs reports whether s is a pattern a shell expands onto name.
func globs(s, name string) bool {
	if !strings.ContainsAny(s, "*?[") {
		return false
	}
	ok, err := path.Match(s, name)
	return ok && err == nil
}

// secretByGlob reports whether a word is a pattern the SHELL will expand onto a
// credential's name. `cat .db_conn*` reads the same bytes as naming the file,
// so the stem before the wildcard is tested as a prefix of the names above.
//
// It applies to shell words only. A fragment carved out of another language is
// not something the shell expands, and taking its stem is how `.*` — in a sed
// script, a regex, a series matcher — came to match every dotted name in
// exactSecretNames and deny commands that open no file at all.
func secretByGlob(word string) bool {
	base := basename(word)
	if base == "" {
		return false
	}
	i := strings.IndexAny(base, "*?")
	if i <= 0 {
		return false
	}
	stem := base[:i]
	for name := range exactSecretNames {
		if strings.HasPrefix(name, stem) {
			return true
		}
	}
	for _, p := range secretPrefixes {
		if strings.HasPrefix(p, stem) || strings.HasPrefix(stem, p) {
			return true
		}
	}
	return false
}

// secretsInWord returns the credential paths a single word names.
//
// A word is scanned as a whole first. Where that finds nothing and the word
// carries no whitespace, it is split at the punctuation that wraps a path
// inside another language — `python3 -c "print(open('.db_connection').read())"`
// is one shell word, and the path inside it is read exactly as if it had been
// an argument.
//
// The whitespace condition is what keeps this off prose. A commit message or a
// document that says `cat .db_connection prints it` is a word with spaces in
// it, so it is never fragmented and never matches, while a one-liner that
// actually opens the file is not.
func secretsInWord(word string) []string {
	if secretByGlob(word) {
		return []string{word}
	}
	return namesInWord(word)
}

// namesInWord is secretsInWord without the reading that a shell expands the
// word: the credential names the word spells out, whole or wrapped.
func namesInWord(word string) []string {
	if secretByName(word) {
		return []string{word}
	}
	if word == "" || strings.ContainsAny(word, " \t\n") {
		return nil
	}
	var out []string
	for _, f := range strings.FieldsFunc(word, func(r rune) bool {
		switch r {
		// `|` is deliberately absent. shellsplit has already cut the command at
		// every unquoted pipe, so one that survives into a word is quoted — it is
		// regex alternation, and splitting on it turns `credential\|secret` into
		// the word `secret`, which exactSecretNames closes on purpose.
		case '(', ')', '\'', '"', '`', ',', '=', ';', '{', '}', '[', ']', '<', '>', '$':
			return true
		}
		return false
	}) {
		if secretByName(f) {
			out = append(out, f)
		}
	}
	return out
}

// grepReaders and sed open a word as it is spelled: a quoted * in one is no glob,
// whichever operand it is, unless an option globs its value.
var grepReaders = map[string]bool{"grep": true, "egrep": true, "fgrep": true}

// globValue reports whether the option before a word may glob it: a long option
// with no glued value (`--include '.env*'`), or the -g of the Bash tool's grep.
func globValue(option string) bool {
	if option == "--" {
		return false
	}
	return strings.HasPrefix(option, "--") && !strings.Contains(option, "=") ||
		strings.HasPrefix(option, "-") && strings.HasSuffix(option, "g")
}

// spelled reports whether reader opens or matches args[ai] as it is written.
func spelled(c *shellsplit.Command, reader string, args []string, ai int) bool {
	return (grepReaders[reader] || reader == "sed") && !expands(c, args[ai]) &&
		(ai == 0 || !globValue(args[ai-1]))
}

// ScanPath classifies a path a tool reads directly, with no shell in between —
// Read's file_path, Grep's path. There is no command word to exonerate it, so
// naming a credential is the whole finding.
func ScanPath(p string) []Finding {
	if !IsSecretPath(p) {
		return nil
	}
	return []Finding{{Path: p}}
}

// ScanBash returns every credential-bearing path the command would print.
//
// What is not a finding: a path captured into a variable
// (`URL="$(tail -1 .db_connection)"`), a path consumed by `source`, and a path
// handed to a command that does not emit content. What is: everything else,
// including shapes this scan cannot classify.
//
// A heredoc body is data unless a shell reads it as its script or bash runs what
// is live in it, so writing a document that discusses a credential file by name
// is silent, which is what makes the guard survivable.
func ScanBash(command string) []Finding {
	r := &scanner{left: maxScript + 8*len(command), inside: map[string]string{}}
	found := r.scan(command, held{value: map[string]bool{}, path: map[string]bool{}, text: map[string]string{}, loop: map[string]string{}}, nil)
	if r.left < 0 {
		found = append(found, Finding{Path: "a nested script", Reader: "sh", Unread: true})
	}
	return found
}

// maxScript bounds how many bytes of nested script one command costs, on top of
// a multiple of its own length. It bounds time against the hook's timeout, and
// the command is refused past it.
const maxScript = 1 << 20

// lexCost is what lexing text spends: the lexer copies a substitution's text once
// for each substitution around it.
func lexCost(text string) int {
	depth, deepest := 0, 0
	for i := range len(text) {
		switch {
		case text[i] == '$' && i+1 < len(text) && text[i+1] == '(':
			depth++
			deepest = max(deepest, depth)
		case text[i] == ')' && depth > 0:
			depth--
		}
	}
	return len(text) * (1 + deepest)
}

// What reading costs beyond the bytes it lexes: a scan's own work, a step back
// along a pipeline, and a variable copied into a child shell.
const (
	scanFloor = 256
	pipeStep  = 16
	cloneStep = 64
)

// scanner is one reading of a command line.
type scanner struct {
	left   int
	inside map[string]string
}

// held is what the variables of one shell hold: a credential's value, read by a
// substitution, or its path, assigned literally. Using the value is the idiom and
// printing it is the leak. The path carries the path default: `F=.db_connection;
// cat "$F"` opens the file exactly as `cat .db_connection` does. path is true for
// one that is a credential's by its own name and false for one that is only by its
// folder. text is each variable's assigned word, which a lone `$X` runs. loop is
// the old version of a credential a for gives a variable; the word it held before
// may still be live.
type held struct {
	value, path map[string]bool
	text        map[string]string
	loop        map[string]string
}

func (r *scanner) scan(command string, vars held, stdin []string) []Finding {
	if r.left -= lexCost(command) + scanFloor; r.left < 0 {
		return nil
	}
	return shellsplit.Each(command, func(cmds []*shellsplit.Command) []Finding {
		return r.read(cmds, vars, stdin)
	})
}

func (r *scanner) read(cmds []*shellsplit.Command, vars held, stdin []string) []Finding {
	var out []Finding
	holdsValue, holdsPath := vars.value, vars.path
	inherited := append(slices.Clip(stdin), groupInput(cmds)...)
	for ci, c := range cmds {
		if r.left < 0 {
			break
		}
		words, argc := commandFirst(c)
		if len(words) == 0 {
			continue
		}

		// A word's text is a heredoc's body where its substitution has one, so
		// what the substitution also runs is read from where the lexer keeps it.
		ran := r.commands(c.Runs)

		// Leading NAME=value assignments. One whose value reads a credential is
		// the safe capture form; remember the name so a later print of it in the
		// same command line is still caught.
		assign := func(word string) {
			name, value, _ := strings.Cut(word, "=")
			if ran != "" || r.readsSecret(value) {
				holdsValue[name] = true
			}
			if holdsAPath(value) {
				holdsPath[name] = holdsPath[name] || !folderOnly(value)
			}
			vars.text[name] = value
		}
		i := 0
		for ; i < len(words) && assignment.MatchString(words[i]); i++ {
			assign(words[i])
		}
		if i < len(words) && declarers[words[i]] {
			for _, w := range words[i+1:] {
				if assignment.MatchString(w) {
					assign(w)
				}
			}
		}

		// Everything from here is an ordinary command. Wrappers do not change
		// what it does with its arguments.
		i = pastWrappers(words, i)
		if i >= len(words) {
			continue
		}
		reader := path.Base(strings.TrimLeft(words[i], "("))
		for k := i; keywords[path.Base(strings.TrimLeft(words[k], "("))] && k+1 < len(words); k++ {
			if next := path.Base(words[k+1]); safeReaders[next] {
				reader, i = next, k+1
				break
			}
		}
		args := words[i+1:]

		out = append(out, r.handed(c, cmds[:ci], vars, inherited)...)

		if consumers[reader] {
			continue
		}

		// A variable holding a credential, printed back out. The capture was
		// safe; handing it to a printer is the same leak one step later.
		consumed := consumedFlags[reader]
		loopWords(words[i:], vars)
		line := r.resolved(words[i:], vars)
		// `do $G show` runs what stands behind the keyword, and with
		// `G="git -C /srv/app"` that is the words the variable holds.
		at := 0
		for at+1 < len(line) && keywords[strings.TrimLeft(line[at], "(")] {
			at++
		}
		if past := pastWrappers(line, at); past < len(line) {
			at = past
		}
		versions := readsVersions(line[at:])
		if program := strings.Fields(line[at]); !versions && len(program) > 1 {
			versions = readsVersions(append(program, line[at+1:]...))
		}
		if versions && slices.Contains(line, "cat-file") {
			for _, text := range c.Input {
				for _, w := range strings.Fields(text) {
					if old := oldVersion(w); old != "" {
						out = append(out, Finding{Path: old, Reader: reader})
					}
				}
			}
		}
		if versions && c.Piped {
			if old := r.versionPiped(cmds[:ci]); old != "" {
				out = append(out, Finding{Path: old, Reader: reader})
			}
		}
		for ai, a := range args {
			if r.left -= (len(holdsValue) + len(holdsPath)) / 4; r.left < 0 {
				break
			}
			for name := range holdsValue {
				if printers[reader] && names(a, name) {
					out = append(out, Finding{Path: "$" + name, Reader: reader, Value: true})
				}
			}
			for name, own := range holdsPath {
				// `$D/name` is a file in the folder D holds.
				if !safeReaders[reader] && (names(a, name) || strings.Contains(a, "$"+name+"/")) &&
					!(!own && i+1+ai < argc && r.namesTheFolder(reader, args, ai, r.pipedOn(cmds[ci+1:]))) {
					out = append(out, Finding{Path: "$" + name, Reader: reader, Held: true})
				}
			}
			// An option operand the reader consumes rather than prints. A stdin
			// operand is never one, wherever it was written.
			if ai > 0 && consumed[args[ai-1]] && i+1+ai < argc {
				continue
			}
			found := secretsInWord(a)
			// A name stays read: a grep may walk without saying so, as a directory
			// operand does under the Bash tool's grep, and `grep secret .` prints
			// a .env's lines, while a sed script can name a file it reads.
			if spelled(c, reader, args, ai) {
				found = namesInWord(a)
			}
			old := ""
			if versions && len(found) == 0 {
				if old = oldVersion(line[ai+1]); old != "" {
					found = []string{old}
				}
			}
			if len(found) > 0 {
				// A path, however it is spelled: the command opens the file
				// itself. Only the enumerated non-emitters are exonerated.
				if !safeReaders[reader] {
					if old == "" && i+1+ai < argc && r.namesTheFolder(reader, args, ai, r.pipedOn(cmds[ci+1:])) {
						continue
					}
					for _, f := range found {
						out = append(out, Finding{Path: f, Reader: reader})
					}
				}
				continue
			}
			if f := r.secretInside(a); f != "" && printers[reader] {
				out = append(out, Finding{Path: f, Reader: reader, Substituted: true})
			}
		}
		if ran != "" && (printers[reader] || strings.HasPrefix(words[i], "$(") || strings.HasPrefix(words[i], "`")) {
			out = append(out, Finding{Path: ran, Reader: reader, Substituted: true})
		}
		// What a heredoc's body runs lands in the text this command prints. It
		// gets the verdict it would get typed, so a word a document backquotes
		// is no read.
		if printers[reader] {
			out = append(out, r.read(c.Body, vars, nil)...)
		}
	}
	return dedupe(out)
}

// holdsAPath reports whether an assigned word is a credential's path. A word that
// substitutes is the text it reads, whatever folder it reads it from, unless what
// follows the substitution names the file.
func holdsAPath(value string) bool {
	if strings.Contains(value, "$(") || strings.Contains(value, "`") {
		base := basename(value)
		return base != "" && secretBase(base) || secretByGlob(value)
	}
	return IsSecretPath(value)
}

// loopWords notes the old version of a credential that a for among the words, also
// one behind `do` or `then`, gives its variable.
func loopWords(words []string, vars held) {
	k := 0
	for k+1 < len(words) && keywords[strings.TrimLeft(words[k], "(")] {
		k++
	}
	if strings.TrimLeft(words[k], "(") != "for" || len(words) < k+4 {
		return
	}
	for _, w := range words[k+3:] {
		if old := oldVersion(w); old != "" {
			vars.loop[words[k+1]] = old
			return
		}
	}
}

// resolved returns words with each lone variable of this command line replaced by
// what it holds, whatever subshell's punctuation the word carries.
func (r *scanner) resolved(words []string, vars held) []string {
	var out []string
	for i, w := range words {
		name := loneVariable(strings.TrimRight(strings.TrimLeft(w, "(<`"), ")`;"))
		text, ok := vars.loop[name]
		if !ok {
			text, ok = vars.text[name]
		}
		if !ok {
			continue
		}
		if r.left -= len(text)/4 + 1; r.left < 0 {
			break
		}
		if out == nil {
			out = slices.Clone(words)
		}
		out[i] = text
	}
	if out == nil {
		return words
	}
	return out
}

// pipedOn reports whether what is printed before cmds may be another command's
// input: a pipe behind a loop or a group carries all of its output.
func (r *scanner) pipedOn(cmds []*shellsplit.Command) bool {
	r.left -= len(cmds)
	return slices.ContainsFunc(cmds, func(c *shellsplit.Command) bool { return c.Piped })
}

// versionPiped returns an old version of a credential named earlier in the
// pipeline that ends at the last of cmds, for a git that reads names on stdin.
func (r *scanner) versionPiped(cmds []*shellsplit.Command) string {
	for j := len(cmds) - 1; j >= 0; j-- {
		for _, w := range cmds[j].Words {
			if r.left -= len(w)/4 + 1; r.left < 0 {
				return ""
			}
			if old := oldVersion(w); old != "" {
				return old
			}
		}
		if !cmds[j].Piped {
			break
		}
	}
	return ""
}

// handed reads the scripts c runs through a local shell or eval: where one is the
// program; where a program in runsOperands has one among its operands; and, since a
// wrapper this list does not know costs a read, where any other program has a
// shell given -c among its operands. What a printer prints is data, and what ssh
// runs on the far side is not read here. Each script gets the verdict it would
// get typed directly.
func (r *scanner) handed(c *shellsplit.Command, earlier []*shellsplit.Command, vars held, inherited []string) []Finding {
	words := shellsplit.Program(c.Args())
	if len(words) == 0 {
		return nil
	}
	if words[0] == "#" {
		return nil
	}
	in := c.Input
	if len(in) == 0 && c.Piped {
		r.left -= pipeStep * len(earlier)
		in = printedInto(earlier)
	}
	if len(in) == 0 {
		in = inherited
	}
	if runsShell(words[0]) {
		return r.handedTo(words, in, vars)
	}
	if text, ok := vars.text[loneVariable(words[0])]; ok && len(words) == 1 {
		return r.handedTo([]string{"eval", text}, in, vars)
	}
	program := path.Base(words[0])
	if printers[program] || program == "ssh" {
		return nil
	}
	if script := unnamedScript(words); script != "" {
		return r.handedTo([]string{"sh", "-c", script}, in, vars)
	}
	execs := runsOperands(words)
	if program == "xargs" {
		in = nil
	}
	for k := 1; k < len(words); k++ {
		if words[k] == "#" {
			return nil
		}
		if !runsShell(words[k]) {
			continue
		}
		if r.left -= len(words) - k; r.left < 0 {
			return nil
		}
		script, fromStdin := shellsplit.Script(words[k:])
		if execs && (script != nil || fromStdin) || script != nil && path.Base(words[k]) != "eval" {
			return r.handedTo(words[k:], in, vars)
		}
	}
	return nil
}

// handedTo reads what the shell or eval at words[0] runs. eval shares this
// shell's variables. A child shell reads a copy: a word it is given was expanded
// here, and what it assigns stays with it.
func (r *scanner) handedTo(words, in []string, vars held) []Finding {
	script, fromStdin := shellsplit.Script(words)
	if fromStdin {
		script, in = in, nil
	}
	if path.Base(words[0]) != "eval" {
		r.left -= cloneStep * (len(vars.text) + len(vars.loop) + 1)
		vars = held{value: maps.Clone(vars.value), path: maps.Clone(vars.path), text: maps.Clone(vars.text), loop: maps.Clone(vars.loop)}
	}
	var out []Finding
	for _, s := range script {
		out = append(out, r.scan(s, vars, in)...)
	}
	return out
}

// scriptTakers run the operand of -c as a shell command line.
var scriptTakers = map[string]bool{"su": true, "runuser": true, "flock": true, "script": true}

// unnamedScript returns the script of a program that runs one other than by being
// a shell: a scriptTakers -c, a word watch hands to sh whole, or -c to a program
// only the shell can name.
func unnamedScript(words []string) string {
	program := path.Base(words[0])
	if strings.ContainsAny(words[0], " \t\n") && !strings.Contains(words[0], "$(") && !strings.Contains(words[0], "`") {
		return words[0]
	}
	if !scriptTakers[program] && !strings.HasPrefix(words[0], "$") && !strings.HasPrefix(words[0], "`") {
		return ""
	}
	for k, w := range words[:len(words)-1] {
		if w == "--command" || strings.HasPrefix(w, "-") && !strings.HasPrefix(w, "--") && strings.HasSuffix(w, "c") {
			return words[k+1]
		}
	}
	return ""
}

// loneVariable returns the name a word is nothing but a reference to, or "".
func loneVariable(word string) string {
	name := strings.TrimPrefix(word, "$")
	if name == word {
		return ""
	}
	return strings.TrimSuffix(strings.TrimPrefix(name, "{"), "}")
}

func runsShell(word string) bool {
	base := path.Base(word)
	return base == "eval" || shellsplit.Shells[base]
}

// runsOperands reports whether a program execs a command held in its operands.
func runsOperands(words []string) bool {
	switch path.Base(words[0]) {
	case "find", "xargs", "parallel":
		return true
	case "docker", "podman", "nerdctl", "kubectl", "oc":
		return slices.Contains(words[1:], "exec") || slices.Contains(words[1:], "run")
	}
	return false
}

// printedInto returns what the pipeline ending at the last of cmds writes where
// the words say: an echo's operands and what its redirections feed it. A filter
// between them may keep any of it.
func printedInto(cmds []*shellsplit.Command) []string {
	var out []string
	for j := len(cmds) - 1; j >= 0; j-- {
		out = append(out, cmds[j].Input...)
		words := shellsplit.Program(cmds[j].Args())
		if len(words) > 1 && (words[0] == "echo" || words[0] == "printf") {
			out = append(out, strings.ReplaceAll(strings.Join(words[1:], " "), `\n`, "\n"))
		}
		if !cmds[j].Piped {
			break
		}
	}
	return out
}

// groupInput returns what a compound's closing word feeds every command in it:
// `{ sh; } <<EOF`, `(sh; true) <<EOF`, `while …; done <<EOF`.
func groupInput(cmds []*shellsplit.Command) []string {
	var out []string
	for _, c := range cmds {
		args := c.Args()
		if len(c.Input) == 0 || len(args) == 0 {
			continue
		}
		switch args[0] {
		case "}", "done", "fi", "esac":
			out = append(out, c.Input...)
			continue
		}
		if strings.HasSuffix(args[len(args)-1], ")") {
			out = append(out, c.Input...)
		}
	}
	return out
}

// pastWrappers returns the index of the command word at or after i.
func pastWrappers(words []string, i int) int {
	for i < len(words) {
		trimmed := strings.TrimLeft(words[i], "(")
		w := path.Base(trimmed)
		if trimmed == "" || wrappers[w] {
			i++
			continue
		}
		if n, ok := prefixOperands(w, words[i:]); ok {
			i += n
			continue
		}
		break
	}
	return i
}

// expands reports whether the word is written anywhere in the command with an
// unquoted expansion character.
func expands(c *shellsplit.Command, a string) bool {
	for _, i := range c.Globs {
		if c.Words[i] == a {
			return true
		}
	}
	return false
}

// commandFirst returns a command's words with its stdin operands moved after
// the rest, and how many words precede them. `<wc cat .pgpass` runs cat, not
// wc, and the file it reads on stdin stays an operand the command opens.
func commandFirst(c *shellsplit.Command) ([]string, int) {
	if len(c.Stdin) == 0 {
		return c.Words, len(c.Words)
	}
	stdin := map[int]bool{}
	for _, i := range c.Stdin {
		stdin[i] = true
	}
	var head, tail []string
	for i, w := range c.Words {
		if stdin[i] {
			tail = append(tail, w)
		} else {
			head = append(head, w)
		}
	}
	return append(head, tail...), len(head)
}

// readsSecret reports whether a word embeds a command substitution that reads a
// credential — the `$(tail -1 .db_connection)` inside an assignment.
func (r *scanner) readsSecret(word string) bool {
	return r.secretInside(word) != ""
}

// secretInside returns the credential path a command substitution in the word
// reads, or "".
//
// Each substitution is lexed as the shell will run it, and its words are
// classified as a bare argument is, then searched as text: a quoted sed
// script, grep pattern, `sh -c` or `python3 -c` program or a path with a space
// is one word the shell hands over whole. Text outside every substitution is
// searched where it may be code the lexer did not read: past a ) that closed one
// early, at a case arm or inside ${…}, or between backquotes that nest. So is
// text glued to a substitution, whose output may split it into a word of its own.
//
// A word is read once, and each reading spends the bound.
func (r *scanner) secretInside(word string) string {
	if !strings.Contains(word, "$(") && !strings.Contains(word, "`") {
		return ""
	}
	if r.left -= len(word)/16 + 1; r.left < 0 {
		return ""
	}
	if found, ok := r.inside[word]; ok {
		return found
	}
	if r.left -= lexCost(word); r.left < 0 {
		return ""
	}
	found := r.searchInside(word)
	r.inside[word] = found
	return found
}

func (r *scanner) searchInside(word string) string {
	var outside strings.Builder
	for i := 0; i < len(word); {
		switch {
		case strings.HasPrefix(word[i:], "$("):
			cmds, next := shellsplit.Substitution(word, i)
			if f := r.commands(cmds); f != "" {
				return f
			}
			// Arithmetic runs nothing itself, but a substitution inside it runs.
			if cmds == nil && strings.HasPrefix(word[i:], "$((") {
				if f := r.secretInside(word[i+3 : next]); f != "" {
					return f
				}
			}
			outside.WriteString(substituted)
			i = next
		case word[i] == '`':
			// The lexer does not group a backquoted command, so each pair of
			// backquotes encloses one.
			body, tail, _ := strings.Cut(word[i+1:], "`")
			for _, cmds := range shellsplit.Readings(body) {
				if f := r.commands(cmds); f != "" {
					return f
				}
			}
			outside.WriteString(substituted)
			i = len(word) - len(tail)
		default:
			outside.WriteByte(word[i])
			i++
		}
	}
	text := outside.String()
	if strings.Contains(text, ")") || strings.Count(word, "`") > 2 {
		return secretInText(strings.ReplaceAll(text, substituted, " "))
	}
	for _, tok := range strings.Fields(text) {
		if strings.Contains(tok, substituted) {
			if f := secretInText(strings.ReplaceAll(tok, substituted, " ")); f != "" {
				return f
			}
		}
	}
	return ""
}

// substituted marks where a substitution stood in a word's outside text.
const substituted = "\x00"

// commands returns the first credential path the commands' words name,
// including one read by a substitution nested in a word. A grep's words are read
// for names alone, since grep runs no text. A sed script is searched in full: its
// e command runs the shell.
func (r *scanner) commands(cmds []*shellsplit.Command) string {
	for _, c := range cmds {
		words, argc := commandFirst(c)
		at := 0
		for at < len(words) && assignment.MatchString(words[at]) {
			at++
		}
		at = pastWrappers(words, at)
		grep := at < len(words) && grepReaders[path.Base(words[at])]
		versions := readsVersions(words[at:])
		for wi, w := range words {
			if versions {
				if old := oldVersion(w); old != "" {
					return old
				}
			}
			if wi > at && wi < argc && len(namesInWord(w)) > 0 &&
				r.namesTheFolder(path.Base(words[at]), words[at+1:], wi-at-1, true) {
				if f := r.secretInside(w); f != "" {
					return f
				}
				continue
			}
			if _, v, ok := strings.Cut(w, "="); grep && ok && strings.HasPrefix(w, "--") && secretByGlob(v) {
				return v
			}
			if grep && wi > at && !strings.HasPrefix(w, "-") && spelled(c, path.Base(words[at]), words[at+1:], wi-at-1) {
				if found := namesInWord(w); len(found) > 0 {
					return found[0]
				}
				if f := nameInText(w); f != "" {
					return f
				}
			} else {
				if found := secretsInWord(w); len(found) > 0 {
					return found[0]
				}
				if f := secretInText(w); f != "" {
					return f
				}
			}
			if f := r.secretInside(w); f != "" {
				return f
			}
		}
		if f := r.commands(c.Runs); f != "" {
			return f
		}
		if program := shellsplit.Program(c.Args()); len(program) > 0 && runsShell(program[0]) {
			for _, script := range c.Input {
				if f := secretInText(script); f != "" {
					return f
				}
			}
		}
	}
	return ""
}

// secretInText returns a credential path named inside a word's text, or "".
//
// The word is split at whitespace into tokens, and each token at the
// punctuation that wraps a path. A fragment is a credential by name, or by a
// glob stem: the program the text runs may glob it, as `sh -c 'cat .db_conn*'`
// and `find -name '.env*'` do. Two fragments are not:
//   - a subject word that is not itself a credential's name, the `credential`
//     in `grep 'a credential file'`;
//   - a stem of dots in a fragment ending in a backslash, the `.*\` the sed
//     script `s/\(.*\)/\1/` splits into, which is a regex and not a pattern
//     any program expands. Any other `.*` stays a glob: `sh -c 'cat .*;'`
//     prints every dotfile.
func secretInText(word string) string {
	if f := nameInText(word); f != "" {
		return f
	}
	for _, tok := range strings.Fields(word) {
		// A glob is cut at quotes, parentheses, backquotes and the operators a
		// program's shell ends a word at. Not at >, so a stem keeps it: `>.*` in
		// a sed script names no file.
		for _, f := range strings.FieldsFunc(tok, func(r rune) bool {
			switch r {
			case '(', ')', '`', '"', '\'', '<', '|', '&', ';':
				return true
			}
			return false
		}) {
			if secretByGlob(f) && !regexDots(f) {
				return f
			}
		}
	}
	return ""
}

// nameInText returns a credential's name inside a word's text, or "". A subject
// word that is not itself a credential's name is none.
func nameInText(word string) string {
	words := strings.Fields(word)
	versions := strings.Contains(word, ":") && readsVersions(words)
	for _, tok := range words {
		if versions {
			if old := oldVersion(strings.TrimLeftFunc(tok, wrapsAPath)); old != "" {
				return old
			}
		}
		for _, f := range strings.FieldsFunc(tok, wrapsAPath) {
			lower := strings.ToLower(f)
			if subjectWords[lower] && !exactSecretNames[lower] {
				continue
			}
			if secretByName(f) {
				return f
			}
		}
	}
	return ""
}

// wrapsAPath reports whether a rune is punctuation that wraps a path inside
// another language's text.
func wrapsAPath(r rune) bool {
	switch r {
	case '(', ')', '\'', '"', '`', ',', '=', ';', '{', '}', '[', ']', '<', '>', '$', '|', '&':
		return true
	}
	return false
}

// regexDots reports whether a fragment is a regex's dot-star rather than a
// glob: its stem is nothing but dots and it ends in the backslash of an
// escaped group, as `\(.*\)` splits into. A backslash before a letter is
// dropped by the shell, so `.*\n` is the glob `.*n`.
func regexDots(f string) bool {
	base := basename(f)
	i := strings.IndexAny(base, "*?")
	return i > 0 && strings.Trim(base[:i], ".") == "" && strings.HasSuffix(f, `\`)
}

// names reports whether an argument references the shell variable.
func names(arg, v string) bool {
	return strings.Contains(arg, "$"+v+" ") || strings.HasSuffix(arg, "$"+v) ||
		arg == "$"+v || strings.Contains(arg, "${"+v+"}")
}

func dedupe(in []Finding) []Finding {
	type key struct{ path, reader string }
	seen := map[key]bool{}
	var out []Finding
	for _, f := range in {
		k := key{f.Path, f.Reader}
		if f.Path == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, f)
	}
	return out
}
