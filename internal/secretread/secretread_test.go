// Mellions Engineer
// Built and maintained by LetA Tech Ltd.
// Contact: leta@letatech.ca

package secretread

import "testing"

// A key-name parse is still a content read when the file can contain a bare URI.
func TestScanBash_DangerousCredentialReads(t *testing.T) {
	for _, cmd := range []string{
		`awk '/^[[:space:]]*#/ {print NR": "$0}' .db_connection`,
		`awk '!/^[[:space:]]*#/ && NF {split($0,a,"="); print NR": "a[1]"=<withheld>"}' .db_connection`,
		`cd /home/you/workspace/payments-api/migrations/postgres; awk '{print $0}' .db_connection`,
	} {
		got := ScanBash(cmd)
		if len(got) == 0 {
			t.Fatalf("ScanBash(%q) returned no finding — this is the leak", cmd)
		}
		if got[0].Path != ".db_connection" {
			t.Errorf("ScanBash(%q) path = %q, want .db_connection", cmd, got[0].Path)
		}
	}
}

func TestScanBash(t *testing.T) {
	tests := []struct {
		name string
		cmd  string
		deny bool
	}{
		// Reads that reach the transcript.
		{"cat", `cat .db_connection`, true},
		{"bare tail prints", `tail -1 .db_connection`, true},
		{"head an env file", `head -20 /opt/deploy/payments/.env`, true},
		{"grep a key out", `grep POSTGRES_MIN_IDLE_CONNS .env`, true},
		{"sed redaction idiom", `sed -E 's/=.*/=<redacted>/' .db_connection`, true},
		{"private key", `cat ~/.ssh/id_ed25519`, true},
		{"pem", `openssl rsa -in server.key -text`, true},
		{"sudo does not launder", `sudo cat /root/.pgpass`, true},
		{"redirect is still a read", `cat .db_connection > /tmp/x`, true},
		{"secret yaml", `cat k8s/secrets.yaml`, true},
		{"aws credentials", `cat ~/.aws/credentials`, true},

		// The idiom the guard steers toward, and ordinary use of the value.
		{"capture into a variable", `DATABASE_URL="$(tail -1 .db_connection)"`, false},
		{"capture then use", "URL=\"$(tail -1 .db_connection)\"\npsql \"$URL\" -c 'select 1'", false},
		{"substitution as an argument", `psql "$(tail -1 .db_connection)" -c 'select 1'`, false},
		{"source", `source /opt/deploy/payments/.env`, false},
		{"dot form", `. ./.env`, false},

		// The follow-on leak: captured safely, then printed.
		{"echo the captured variable", "URL=\"$(tail -1 .db_connection)\"\necho \"$URL\"", true},
		{"printf the captured variable", "U=\"$(cat .pgpass)\"\nprintf '%s' \"${U}\"", true},

		// A build tool's argument is a package path. The directory holding
		// this guard is named for what it guards, so its own test command was
		// the first false denial.
		{"go test on this package", `go test ./internal/secretread/`, false},
		{"go test on a secrets package", `go test ./internal/secrets/... -run TestX`, false},
		{"make a target named for it", `make secret-check`, false},
		{"cat is still cat", `cat ./internal/secretread/.db_connection`, true},

		// Metadata about the file is not its content.
		{"wc", `wc -c .db_connection`, false},
		{"wc lines", `wc -l migrations/postgres/.db_connection`, false},
		{"stat", `stat -c %a .env`, false},
		{"ls", `ls -la ~/.ssh/id_ed25519`, false},
		{"chmod", `chmod 0600 .db_connection`, false},
		{"test", `test -f .db_connection && echo present`, false},
		{"cp", `cp .env .env.bak`, false},

		// Published-on-purpose files, and source that merely discusses secrets.
		{"env example", `cat .env.example`, false},
		{"deploy env example", `sed -n '120,130p' deploy/.env.example`, false},
		{"public key", `cat ~/.ssh/id_ed25519.pub`, false},
		{"source file named secret", `cat internal/secret/secret.go`, false},
		{"test file", `cat internal/partner/partner_test.go`, false},
		{"a doc about credentials", `cat docs/operator-database-credential-custody.md`, false},

		// Prose that names a credential file is not a command that reads one.
		{"a sentence mentioning the file", `printf -- '- [.db_connection is a bare URI](x.md)\n' >> MEMORY.md`, false},
		{"unrelated", `go test ./...`, false},
		{"empty", ``, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ScanBash(tt.cmd)
			if tt.deny && len(got) == 0 {
				t.Errorf("ScanBash(%q) allowed; want denied", tt.cmd)
			}
			if !tt.deny && len(got) != 0 {
				t.Errorf("ScanBash(%q) denied on %+v; want allowed", tt.cmd, got)
			}
		})
	}
}

// TestScanBash_HeredocBodyIsData guards the property that makes the check
// survivable: a session writes documents that name credential files by path,
// and denying those would train it to reach for the override.
func TestScanBash_HeredocBodyIsData(t *testing.T) {
	cmd := "cat > memory/note.md <<'EOF'\nThe real .db_connection is a bare URI, so `cat .db_connection` prints it.\nUse `wc -c` instead.\nEOF"
	if got := ScanBash(cmd); len(got) != 0 {
		t.Errorf("a heredoc discussing .db_connection was denied: %+v", got)
	}
}

// TestScanBash_Bypasses collects the shapes an adversarial pass over the first
// implementation found it allowed. Each is a spelling of "open this file" that
// the whole-word path match did not see.
func TestScanBash_Bypasses(t *testing.T) {
	for _, tt := range []struct {
		name string
		cmd  string
	}{
		{"python one-liner", `python3 -c "print(open('.db_connection').read())"`},
		{"perl one-liner", `perl -e 'open(F,".pgpass");print<F>'`},
		{"node one-liner", `node -e "console.log(require('fs').readFileSync('.env','utf8'))"`},
		{"glob stem", `cat .db_conn*`},
		{"glob on env", `cat .env*`},
		{"path held in a variable", `F=.db_connection; cat "$F"`},
		{"path in a variable, awk", `F=.db_connection
awk '{print}' "$F"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := ScanBash(tt.cmd); len(got) == 0 {
				t.Errorf("ScanBash(%q) allowed a credential read", tt.cmd)
			}
		})
	}
}

// TestScanBash_ProseIsNotACommand pins the property the fragment scan must not
// cost: a message or a document that names a credential file is text, and
// denying it would put the guard in the way of writing this down.
func TestScanBash_ProseIsNotACommand(t *testing.T) {
	for _, cmd := range []string{
		`git commit -m "fix .env handling in the deploy path"`,
		`git commit -m "cat .db_connection prints the password"`,
		`gh issue comment 338 --body "the file at migrations/postgres/.db_connection is a bare URI"`,
		`echo "documented in .env.example"`,
	} {
		if got := ScanBash(cmd); len(got) != 0 {
			t.Errorf("ScanBash(%q) denied prose: %+v", cmd, got)
		}
	}
}

func TestIsSecretPath(t *testing.T) {
	secret := []string{
		".db_connection", "migrations/postgres/.db_connection", ".env",
		"/opt/deploy/payments/.env", ".env.production", "~/.ssh/id_ed25519",
		"server.pem", "tls.key", ".pgpass", ".netrc", "k8s/secrets.yaml",
		"~/.aws/credentials", "cluster.kubeconfig", "service-account.json",
		".git-credentials", "~/.docker/config.json",
	}
	for _, p := range secret {
		if !IsSecretPath(p) {
			t.Errorf("IsSecretPath(%q) = false, want true", p)
		}
	}
	ordinary := []string{
		".env.example", ".env.sample", "deploy/.env.example", "id_ed25519.pub",
		"internal/secret/secret.go", "secrets_test.go", "credential-custody.md",
		"go.mod", "README.md", "main.go", "", "-", "--body-file", ".", "..",
		"package-lock.json",
	}
	for _, p := range ordinary {
		if IsSecretPath(p) {
			t.Errorf("IsSecretPath(%q) = true, want false", p)
		}
	}
}

func TestScanPath(t *testing.T) {
	if got := ScanPath("/home/you/workspace/payments-api/migrations/postgres/.db_connection"); len(got) != 1 {
		t.Fatalf("ScanPath on a credential returned %d findings, want 1", len(got))
	}
	if got := ScanPath("cmd/mellions/main.go"); len(got) != 0 {
		t.Errorf("ScanPath on source returned %+v, want none", got)
	}
}

// A prefix command carries operands before the real command word. Without
// accounting for them the reader resolves to `timeout`'s duration, and a guard
// that has to be worked around is one that gets turned off. The Mellions cases
// are the opposite control: this first-party CLI has file-reading subcommands,
// so resolving through the prefix must not exonerate it.
func TestScanBash_PrefixOperandsAndFirstPartyCLI(t *testing.T) {
	tests := []struct {
		name string
		cmd  string
		deny bool
	}{
		{"timeout reaches the build tool", `timeout 600 go test -list '.*' ./internal/guard/...`, false},
		{"timeout with options", `timeout -k 5s --foreground 600 go test -list '.*' ./...`, false},
		{"timeout with a float duration", `timeout 1.5m go build ./...`, false},
		// `mellions` is NOT exonerated. An independent read built the binary and
		// watched this print a fixture's DATABASE_URL and AWS_SECRET_ACCESS_KEY
		// back out, so the shape is locked closed here rather than left to the
		// next reader to rediscover.
		{"a first-party CLI that reads a named file", `mellions report write -id d -file .env`, true},
		{"and behind a prefix", `timeout 60 mellions report write -id d -file .git-credentials`, true},

		// The same command shapes must still deny a real credential read.
		{"timeout does not launder cat", `timeout 5 cat .env`, true},
		{"timeout does not launder tail", `timeout -k 1s 5 tail -1 .db_connection`, true},
		{"mellions does not launder a pipe into cat", `mellions assign get x; cat .pgpass`, true},
		// A malformed timeout does not run at all — `timeout: invalid time
		// interval` — but the scan must not step past the command word on the
		// way to finding that out, or it reports a clean read of nothing.
		{"no duration at all", `timeout cat .env`, true},
		{"a separator where the duration should be", `timeout -- cat .env`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ScanBash(tt.cmd)
			if tt.deny && len(got) == 0 {
				t.Fatalf("ScanBash(%q) returned no finding — a real credential read went unguarded", tt.cmd)
			}
			if !tt.deny && len(got) > 0 {
				t.Fatalf("ScanBash(%q) = %+v, want no finding — this denies a correct command", tt.cmd, got)
			}
		})
	}
}

// The reader named in the refusal must be the command that would do the
// printing. `timeout 5 cat .env` denied before this change, but blamed
// `timeout`, so the message told the reader to stop using the wrong tool.
func TestScanBash_TimeoutBlamesTheRealReader(t *testing.T) {
	got := ScanBash(`timeout 5 cat .env`)
	if len(got) != 1 {
		t.Fatalf("ScanBash = %+v, want exactly one finding", got)
	}
	if got[0].Reader != "cat" {
		t.Errorf("Reader = %q, want cat — the refusal must name what prints", got[0].Reader)
	}
}

// TestScanBash_FalseDenials collects commands that read no credential and were
// denied anyway. Each was measured in one session's real work; the last one is
// the command that opened the lane for this fix, refused because the assignment
// id named the package.
//
// A denial is not free. It costs the whole tool call — a heredoc paired with the
// publish that consumes it never runs — and a guard that has to be worked around
// is one that gets turned off, which this package already says of the go/make
// case.
func TestScanBash_FalseDenials(t *testing.T) {
	for _, tt := range []struct {
		name string
		cmd  string
	}{
		// ssh consumes the identity file. It is handed to the crypto and
		// written nowhere.
		{"ssh identity file", `ssh -fN -i ~/.ssh/obsdebug_ed25519 -L 9428:127.0.0.1:9428 obsdebug@159.203.55.241`},
		{"scp identity file", `scp -i ~/.ssh/id_ed25519 build.tar deploy@host:/srv`},

		// `.*` is a regex, not a glob. Split out of a larger word its stem is
		// ".", which prefixes every dotted name in exactSecretNames.
		{"sed script with a wildcard", `git blame -L 110,122 -- goal_pace.go | sed 's/(\(.\{1,22\}\).*[0-9]\{4\})/(\1)/'`},
		{"a series matcher", `curl -sf http://127.0.0.1:8428/api/v1/series --data-urlencode 'match[]={__name__=~".*ratio_not_representable.*"}'`},

		// The two words appear inside an identifier, not a filename.
		{"the words inside a match pattern", `grep -ln -i 'credential\|secret' hooks/*.sh`},
		{"an assignment id naming the package", `mellions assign open cx-secretread-false-denials -repo mellions-coxen`},
		// `git` is deliberately not a safe reader — `git show` prints file
		// content — so this one turns on the name, not on the command word.
		{"git add on the package directory", `git add internal/secretread/`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := ScanBash(tt.cmd); len(got) != 0 {
				t.Errorf("ScanBash(%q) denied a command that reads no credential: %+v", tt.cmd, got)
			}
		})
	}
}

// TestScanBash_NarrowingDidNotWiden is the other direction, and the one that
// decides whether the change above is safe. A revert arm shows what the fix now
// admits; only these show what it must still catch. Each is a shape adjacent to
// something newly allowed.
func TestScanBash_NarrowingDidNotWiden(t *testing.T) {
	for _, tt := range []struct {
		name string
		cmd  string
	}{
		// The operand is exonerated, never the reader.
		{"ssh runs a printer on the far side", `ssh host cat .env`},
		{"ssh with an identity AND a remote read", `ssh -i ~/.ssh/id_ed25519 host cat /opt/app/.env`},

		// A glob is still a glob when the SHELL is the one expanding it. `.*`
		// as a whole word reads every dotfile, .env among them.
		{"a bare dot-star word", `cat .*`},
		{"the stem that started this", `cat .db_conn*`},
		{"a glob inside a substitution", `echo "$(cat .db_conn*)"`},

		// The subject word as a whole SEGMENT of the name, with or without an
		// extension. A reviewer who never saw the diff predicted the dotless
		// half of this family as the place a narrowing would go wrong, and the
		// first attempt did: `app-secret` was caught before and was not after.
		{"a file named secret", `cat secret`},
		{"a file named secrets", `tail -5 secrets`},
		{"a dotless hyphenated name", `cat app-secret`},
		{"the singular, dotless", `head -1 prod-credential`},
		{"an underscore separator", `cat app_secrets`},
		{"still caught with an extension", `cat my-secrets.yaml`},
		{"and in a directory", `head -1 deploy/app-credentials.json`},

		// A flag letter means what the READER says it means. `-i` is an
		// identity file to ssh and an in-place edit to sed, so the exoneration
		// is keyed by reader and does not travel with the letter.
		{"the same flag on a printer", `sed -i 's/x/y/' .env`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := ScanBash(tt.cmd); len(got) == 0 {
				t.Errorf("ScanBash(%q) allowed a credential read", tt.cmd)
			}
		})
	}
}

// Two spellings of a credential file that its basename alone does not show: a
// file in a deployed secrets folder is named for what it opens, and git names an
// old version as `<rev>:<path>`.
func TestScanBash_SecretsFoldersAndOldVersions(t *testing.T) {
	for _, tt := range []struct {
		name string
		cmd  string
		deny bool
	}{
		{"a mounted secret", `cat /run/secrets/db_password`, true},
		{"its older mount point", `head -c 40 /var/run/secrets/kubernetes.io/serviceaccount/token`, true},
		{"a service manager's folder", `cat /run/credentials/api.service/db`, true},
		{"every file in it", `cat /run/secrets/*`, true},
		{"a bracket spells the folder", `cat /run/[s]ecrets/db.sql`, true},
		{"doubled slashes", `cat //run//secrets//x.sql`, true},
		{"a file URL", `curl -s file:///run/secrets/x`, true},
		{"a glob onto a deployment's folder", `cat /opt/deploy/payments/secre*/api`, true},
		{"a glob onto the folder", `cat /run/secr*/db_password`, true},
		{"a glob onto the folder, walked", `grep -r . /run/s*`, true},
		{"a longer spelling of the path", `cat /run/./app/..//secrets/db_password`, true},
		{"no suffix excuses a mounted file", `cat /run/secrets/bootstrap.sql`, true},
		{"through a process's root", `cat /proc/1/root/run/secrets/db_password`, true},
		{"a deployment's own folder", `cat /opt/deploy/payments/secrets/api`, true},
		{"a relative one", `cat secrets/api/token`, true},
		{"a hidden one", `cat ~/.secrets/api`, true},
		{"on stdin", `docker login --password-stdin < /run/secrets/registry`, true},
		{"inside a container", `docker exec api cat /run/secrets/db_password`, true},
		{"in a container's shell", `docker exec api sh -c 'cat /run/secrets/db_password'`, true},
		{"in another language", `python3 -c "print(open('/run/secrets/db').read())"`, true},
		{"the folder held in a variable", `D=/run/secrets; cat "$D/db_password"`, true},
		{"the folder held in a variable, braced", `D=/run/secrets; cat "${D}/db_password"`, true},
		{"the file held in a variable", `F=/run/secrets/db_password; cat "$F"`, true},
		{"captured, then printed", `P="$(cat /run/secrets/db_password)"; echo "$P"`, true},

		{"an old version", `git show HEAD:.env`, true},
		{"an older one", `git show main~3:.env.production`, true},
		{"by commit", `git show 0a1b2c3:.pgpass`, true},
		{"from the index", `git show :.env`, true},
		{"from a merge stage", `git show :2:.env`, true},
		{"from a stash", `git show stash@{0}:.env`, true},
		{"from the reflog, spaces and all", `git show 'HEAD@{2 days ago}:.env'`, true},
		{"relative to here", `git show HEAD:./.env`, true},
		{"cat-file", `git -C /srv/app cat-file -p HEAD:.db_connection`, true},
		{"in a secrets folder at the root", `git show HEAD:secrets/db_password`, true},
		{"a file named only secrets", `git show HEAD:secrets`, true},
		{"at a computed revision", `git show "$(git rev-parse HEAD):.env"`, true},
		{"at a computed revision, unquoted", "git cat-file -p `git rev-parse HEAD`:.env", true},
		{"at a revision found by its message", `git show 'HEAD^{/fix bug}:.env'`, true},
		{"at one found from the top", `git show ':/fix bug:.env'`, true},
		{"from inside a container", `docker exec app git show HEAD:.env`, true},
		{"captured on another host, then printed", `E="$(ssh host 'git show HEAD:.env')"; echo "$E"`, true},
		{"from a new container", `docker run -v .:/w -w /w alpine/git show HEAD:.env`, true},
		{"from a new container's own git", `docker run app git show HEAD:.env`, true},
		{"from a new container, in a secrets folder", `docker run app git show HEAD:secrets/db`, true},
		{"a folder named in a brace expansion", `echo secrets/{a,b}`, true},
		{"a variable that held a credential's path first", `F=.env; F=/run/secrets/a; docker run -e X=$F app`, true},
		{"read after going into the folder", `cd /var/run/secrets/kubernetes.io/serviceaccount && cat token`, true},
		{"read after going into a deployment's folder", `cd /srv/app/secrets/prod && cat db_password`, true},
		{"read by a container's interpreter", `docker compose run --rm app python3 -c "print(open('/run/secrets/db_password').read())"`, true},
		{"read by a container's interpreter, by -e", `docker run app node -e "x=require('fs').readFileSync('/run/secrets/db')"`, true},
		{"read by a container's program", `docker run app dd if=/run/secrets/db`, true},
		{"read by a container's entry", `docker run --rm --entrypoint=cat app /run/secrets/db_password`, true},
		{"copied out of a container", `docker cp app:/run/secrets/db_password - | tar -xO`, true},
		{"as a compose file's values", `docker compose --env-file config/secrets/prod config`, true},
		{"in a container named test", `kubectl exec test -- dd if=/run/secrets/db_password`, true},
		{"fetched from a repository", `gh api repos/o/r/contents/secrets/db_password --jq .content`, true},
		{"published in a pull request", `gh pr create --title x --body-file secrets/db_password`, true},
		{"listed into a reader", `git ls-files config/secrets/prod | xargs cat`, true},
		{"as a patch", `git checkout -p secrets/db_password`, true},
		{"as a patch to add", `git add -p secrets/db_password`, true},
		{"a listing handed to a reader", `cat $(git ls-files secrets/db)`, true},
		{"a name grouped into a reader", `{ echo /run/secrets/db; } | xargs cat`, true},
		{"a name handed to a reader", `cat $(echo /run/secrets/db)`, true},
		{"copied to the screen", `scp h:/run/secrets/db /dev/stdout`, true},
		{"edited in place", `sed -i s/a/b/ secrets/db`, true},
		{"by a git and its options, in a loop", `G="git -C /app"; for r in main dev; do $G show $r:.env; done`, true},
		{"by a git and its options, in a test", `G="git -C /app"; if $G show HEAD:.env; then true; fi`, true},
		{"fetched from a repository's environment folder", `gh api repos/o/r/contents/environments/prod/secrets/db_password --jq .content`, true},
		{"fetched from a folder named like an address", `gh api repos/o/r/contents/.github/actions/secrets/x`, true},
		{"fetched by its URL", `gh api https://api.github.com/repos/o/r/contents/secrets/db_password`, true},
		{"fetched raw", `curl -s https://raw.githubusercontent.com/o/r/main/secrets/db_password`, true},
		{"a setting a container's shell reads", `docker run --rm -e F=/run/secrets/db app sh -c 'cat $F'`, true},
		{"a mount a container prints", `docker run --rm --mount type=bind,src=/run/secrets/db,dst=/x alpine cat /x`, true},
		{"a mount a container's entry prints", `docker run --rm -v /run/secrets/db:/x --entrypoint=cat alpine /x`, true},
		{"as a patch, options clustered", `git checkout -qp secrets/db`, true},
		{"as a message", `git commit -F secrets/db`, true},
		{"a folder that looks like a sed script", `sed -n 1,5p s-app/secrets/db`, true},
		{"a grep's second operand", `grep -h -- '-----BEGIN' secrets/tls app.log`, true},
		{"a mount an image prints, by its tag", `docker run --rm --mount type=bind,src=/run/secrets/db,dst=/x mikefarah/yq:4 . /x`, true},
		{"a setting an image reads, by its tag", `docker run --rm -e F=/run/secrets/db node:20 -p 'require("fs").readFileSync(process.env.F,"utf8")'`, true},
		{"for each revision", `git rev-list --all | xargs -I{} git show {}:.env`, true},
		{"an old version, captured, then printed", `E="$(git show HEAD:.env)"; echo "$E"`, true},
		{"an old version through a shell", `bash -c 'git show HEAD:.env'`, true},

		{"in a subshell", `(cd /srv/app && git show HEAD:.env)`, true},
		{"in a subshell alone", `(git show HEAD:.env) | head`, true},
		{"in a process substitution", `cat <(git show HEAD:.env)`, true},
		{"compared with a file", `diff <(git show HEAD:.env) x`, true},
		{"fed to a loop", `while read l; do echo $l; done < <(git show HEAD:.env)`, true},
		{"in bare backquotes", "echo `git show HEAD:.env`", true},
		{"a subshell in a shell", `bash -c '(cd /srv/app && git show HEAD:.env)'`, true},
		{"after a harmless git, on another host", `E="$(ssh host 'cd /srv/app && git pull -q && git show HEAD:.env')"; echo "$E"`, true},
		{"a range of its lines", `git log -L1,20:.env`, true},
		{"a range of its lines, apart", `git log -L 1,20:.env`, true},
		{"by its object's name", `git cat-file -p $(git rev-parse HEAD:.env)`, true},
		{"by its object's name, quoted", `git show "$(git rev-parse HEAD:.env)"`, true},
		{"by its object's name, in backquotes", "git show `git rev-parse HEAD:.env`", true},
		{"by its object's name, held", `O=$(git rev-parse HEAD:.env); git cat-file -p $O`, true},
		{"by its object's name, piped", `git rev-parse HEAD:.env | git cat-file --batch`, true},
		{"by its name, piped", `echo HEAD:.env | git cat-file --batch`, true},
		{"by its name, piped to xargs", `printf 'HEAD:.env' | xargs git show`, true},
		{"held in a variable", `R=HEAD:.env; git show "$R"`, true},
		{"by a loop", `for r in HEAD:.env HEAD~1:.env; do git show $r; done`, true},
		{"by a git held in a variable", `G=git; $G show HEAD:.env`, true},
		{"by an inherited git", `$GIT show HEAD:.env`, true},
		{"in a brace expansion", `git show HEAD:.env{,.local}`, true},
		{"as a configuration", `git config --blob=HEAD:.my.cnf -l`, true},
		{"by git's own program", `/usr/lib/git-core/git-show HEAD:.env`, true},
		{"a deployment's folder under an ordinary name", `cat /opt/deploy/internal/secrets/db_password`, true},
		{"a run folder under an ordinary name", `cat /srv/internal/run/secrets/db_password`, true},
		{"a run folder in a home", `cat /tmp/deploy/docs/run/secrets/db_password`, true},
		{"a path beside a captured secret", `KEY=$(cat /run/secrets/key) CFG=/app/.env; bat "$CFG"`, true},
		{"a path beside a captured old version", `V=$(git show HEAD:.env) F=.env.local; python3 load.py "$F"`, true},

		{"by a git and its options, held in a variable", `G="git -C /app"; $G show HEAD:.env`, true},
		{"by a git and its options, in a subshell", `(G="git --no-pager"; $G show HEAD:.env)`, true},
		{"by a git held in an array", `G=(git -C /app); "${G[@]}" show HEAD:.env`, true},
		{"by a git with a default", `${GIT:-git} show HEAD:.env`, true},
		{"by a function", `g() { git -C x "$@"; }; g show HEAD:.env`, true},
		{"at a revision in bare backquotes with options", "git show `git log -1 --format=%h`:.env", true},
		{"by a loop in a loop", `for d in a; do for r in HEAD:.env; do git show $r; done; done`, true},
		{"by its name, in a heredoc", "git cat-file --batch <<EOF\nHEAD:.env\nEOF", true},
		{"a command held before a loop reused its name", `C='cat .env'; for C in HEAD:.env x; do git rev-parse $C; done | head -1; $C`, true},
		{"a deployment under a repository's address", `cat /repos/infra/environments/prod/secrets/db_password`, true},
		{"a name echoed into a reader", `echo /run/secrets/db | xargs cat`, true},
		{"read by grep", `grep -rn . /run/secrets/db`, true},
		{"read by grep, the pattern an option", `grep -e x /run/secrets/db`, true},
		{"a container that prints it", `docker run -v ./db:/run/secrets/db alpine cat /run/secrets/db`, true},
		{"compared by git", `git diff -- secrets/db_password`, true},
		{"moved into a container's reader", `docker exec app dd if=/run/secrets/db`, true},

		// Capturing the value without printing it stays the idiom, and what
		// holds no secret stays readable.
		{"a mounted secret, read by the shell, captured", `P=$(</run/secrets/db_password); psql "$P"`, false},
		{"an old version, captured, then used", `E="$(git show HEAD:.env)"; deploy "$E"`, false},
		{"two pushes", `git fetch origin && (git push origin HEAD:secret-fix)`, false},
		{"a listing of an old folder", `git ls-tree HEAD:secrets`, false},
		{"a stash's message", `git stash push -m wip:secret`, false},
		{"a checkout's package", `cat /tmp/repo/internal/secrets/Makefile`, false},
		{"another repository secret's name", `gh api repos/o/r/dependabot/secrets/FOO`, false},
		{"an environment secret's name", `gh api repos/o/r/environments/prod/secrets/FOO`, false},
		{"a branch", `git checkout -b secrets/rotate && git push -u origin secrets/rotate`, false},
		{"a pushed branch", `git push origin HEAD:refs/heads/fix/secrets/abc`, false},
		{"a pull request's branch", `gh pr create --head secrets/rotate --base dev --title x`, false},
		{"whether an old version is there", `git cat-file -e HEAD:.env && echo tracked`, false},
		{"a mount", `docker run -d -v ./db.txt:/run/secrets/db app`, false},
		{"a setting", `docker run -e DB_PASSWORD_FILE=/run/secrets/db_password postgres`, false},
		{"a setting, exported", `export DB_PASSWORD_FILE=/run/secrets/db`, false},
		{"a setting, written", `echo DB_FILE=/run/secrets/db >> settings`, false},
		{"a setting, held then passed on", `F=/run/secrets/db; docker run -e DB_FILE=$F app`, false},
		{"a copy to a host", `scp ./db h:/opt/app/secrets/db`, false},
		{"an exclusion", `rsync -a --exclude 'secrets/*' a/ b/ && tar -czf a.tgz --exclude=./secrets/x .`, false},
		{"a search that leaves it out", `find . -type f -not -path './secrets/*'`, false},
		{"a search for its path", `grep -rn /run/secrets/db deploy/`, false},
		{"an edit of its path", `sed -i 's#/run/secrets/a#/run/secrets/b#' compose.yml`, false},
		{"a package pattern", `golangci-lint run ./services/secrets/...`, false},
		{"a module file in a package", `cat pkg/secrets/go.mod`, false},
		{"a cluster's object", `kubectl delete secrets/db`, false},
		{"a repository secret's name, captured", `N="$(gh api repos/o/r/actions/secrets/FOO)"; echo "$N"`, false},
		{"a branch pushed, its output cut", `git push origin secrets/rotate 2>&1 | tail -3`, false},
		{"a pull request's branch, glued", `gh pr create --head=secrets/rotate --title x`, false},
		{"a repository secret's address", `curl -s https://api.github.com/repos/o/r/actions/secrets/FOO`, false},
		{"a mounted secret, captured", `P="$(cat /run/secrets/db_password)"; psql "postgres://app:$P@db/app" -c 'select 1'`, false},
		{"an old version, captured", `E="$(git show HEAD:.env)"`, false},
		{"metadata", `stat -c %a /run/secrets/db_password && wc -c /run/secrets/db_password`, false},
		{"a listing", `ls -la /run/secrets/`, false},
		{"another folder in run", `cat /run/app/pid`, false},
		{"source in a package of that name", `cat internal/secrets/loader.go`, false},
		{"a document in one", `cat docs/secrets/rotation.md`, false},
		{"a template in one", `cat deploy/secrets/db_password.example`, false},
		{"an old version of source", `git show HEAD:internal/secret/secret.go`, false},
		{"an old version of a template", `git show HEAD:.env.example`, false},
		{"an old version of an ordinary file", `git show HEAD:config/app.yaml`, false},
		{"a push", `git push origin HEAD:secret-fix`, false},
		{"an object's name", `git rev-parse HEAD:.env`, false},
		{"a label", `gh issue edit 5 --add-label area:credentials`, false},
		{"a script's name", `npm run lint:secret-scan`, false},
		{"an image", `docker pull registry.example.com/app:secret-fix`, false},
		{"a package's folder", `cd internal/secrets/store && go test .`, false},
		{"a fixture", `cat internal/secrets/testdata/golden.json`, false},
		{"a fixtures folder", `cat scripts/fixtures/secrets/response.txt`, false},
		{"a repository secret's name", `gh api repos/o/r/actions/secrets/FOO`, false},
		{"a URL", `curl -s https://docs.example.com/secrets/overview`, false},
		{"a message that names one", `git commit -m "read HEAD:.env and /run/secrets/db at boot"`, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := ScanBash(tt.cmd)
			if tt.deny && len(got) == 0 {
				t.Errorf("ScanBash(%q) allowed; want denied", tt.cmd)
			}
			if !tt.deny && len(got) != 0 {
				t.Errorf("ScanBash(%q) denied on %+v; want allowed", tt.cmd, got)
			}
		})
	}
	// Nothing a name showed before may stop showing.
	for _, p := range []string{"/run/secrets/db_password", "/opt/deploy/payments/secrets/api", "/x/@{/id_rsa}"} {
		if len(ScanPath(p)) != 1 {
			t.Errorf("ScanPath(%q) found nothing", p)
		}
	}
}
