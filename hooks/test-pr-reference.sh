#!/usr/bin/env bash
# Mellions Engineer | LetA Tech Ltd. | leta@letatech.ca
# The hook warns about a pull request into the default branch that closes an issue
# by keyword, and about a commit or merge message that does. It never refuses one,
# and stays silent on every neighbouring case, among them a pull request into any
# other branch and a body that quotes the rule.
#
# The predicate itself is a table in internal/prbody, which is where a case
# about grammar belongs. What is proven here is the wiring the table cannot
# see: the payload shape the runtime sends, a real checkout's origin/HEAD, a
# body on disk, a descriptor the runtime closed, and one line of JSON out.
set -uo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
hook="$root/hooks/pr-reference.sh"
fail=0
note() { printf '  %s\n' "$*"; }
bad() { printf 'FAIL %s\n' "$*"; fail=1; }

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM HUP

# The hook is a wrapper over the binary, so the binary is what is under test
# and it is built here rather than taken from PATH. Before HOME is pinned,
# which the Go build cache wants real.
bin="$tmp/mellions"
if ! (cd "$root" && go build -o "$bin" ./cmd/mellions) 2>/dev/null; then
  bad "the binary the hook calls does not build"
  exit 1
fi

# The binary resolves a config, and the resolution ends at $HOME. Left
# inherited, this reads whichever config the operator has, so its result would
# depend on the machine and it would fail on a host that has none.
export HOME="$tmp/home"
export MELLIONS_CONFIG="$tmp/config.json"
mkdir -p "$HOME"
cat > "$MELLIONS_CONFIG" <<JSON
{"owner":"test","assignments_root":"$tmp/state/assignments","report_root":"$tmp/state"}
JSON

# A checkout whose origin/HEAD says the default branch is main, so the hook can
# read it without the tracker; and a directory that is no checkout at all.
repo="$tmp/repo"; mkdir -p "$repo"
git -C "$repo" init -q && git -C "$repo" symbolic-ref refs/remotes/origin/HEAD refs/remotes/origin/main
nowhere="$tmp/nowhere"; mkdir -p "$nowhere"
cwd="$repo"

# payload <command> — the shape the runtime sends, with the command JSON-escaped
# and the working directory the command runs in.
payload() {
  local c=${1//\\/\\\\}
  c=${c//\"/\\\"}
  c=${c//$'\n'/\\n}
  printf '{"session_id":"t","cwd":"%s","tool_name":"Bash","tool_input":{"command":"%s"}}' "$cwd" "$c"
}
# The hook reads its payload from a file, never a pipe: a writer the hook
# outlives takes SIGPIPE, which pipefail makes the status this test reads.
run() { payload "$1" >"$tmp/stdin"; MELLIONS_BIN="$bin" bash "$hook" <"$tmp/stdin"; }

# A warning is context and nothing else: any permission decision would stop the
# call or approve it.
is_warning() { [[ "$1" == *'"additionalContext":"'* && "$1" != *ecision* ]]; }

# warns <label> <command>: named, and silent once the same call goes into dev.
warns() {
  local out; out=$(run "$2")
  if is_warning "$out"; then
    grep -q 'Refs #' <<<"$out" || bad "$1: warned without saying what to write instead"
  else
    bad "$1: not warned about: ${out:-<silence>}"
  fi
  [[ "$2" == *"--base main"* ]] || return 0
  out=$(run "${2/--base main/--base dev}")
  [[ -z "$out" ]] || bad "$1: spoke about a pull request into dev: $out"
}
silent() {
  local out; out=$(run "$2")
  [[ -z "$out" ]] || bad "$1: spoke, and should not have: $out"
}

warns "inline --body"        'gh pr create --base main --title "x" --body "Closes #103

## Established
..."'
warns "title"                'gh pr create --base main --title "Fixes #7" --body "Refs #7"'
warns "pr edit"              'gh pr edit 12 --base main --body "Closes #7"'
warns "heredoc body-file -"  'gh pr create --base main --body-file - <<EOF
Closes #7
EOF'

printf 'Closes #7\n\nproof follows\n' >"$tmp/body.md"
warns "--body-file path"     "gh pr create --base main --body-file $tmp/body.md"

# On the default branch the keyword is live and closes the issue at the merge,
# before any deploy or proof comment: a promotion listing what each merged pull
# request fixed is the shape that does it. Only a body declaring the diff is
# the whole proof keeps its keyword quiet.
printf 'Promote dev to main.\n\n- #1612 (fixes #1611)\n' >"$tmp/promote.md"
warns "promotion into main"   "gh pr create --base main --head dev --body-file $tmp/promote.md"
warns "no --base"             'gh pr create --body "Closes #7"'
warns "--base is the default" 'gh pr create --base main --body "Closes #7"'
warns "negated on main"       'gh pr create --base main --body "This promotion does not close #1611"'
silent "whole proof declared"  'gh pr create --base main --body "Closes #7. The diff is the whole proof."'
silent "refs on main"          'gh pr create --base main --body "- #1612 (Refs #1611)"'
silent "pr edit without --base" 'gh pr edit 12 --body "Closes #7"'

# Where the default branch cannot be read, the body's keyword may do nothing.
cwd="$nowhere"
silent "unknown default branch" 'gh pr create --base dev --body "Closes #7"'
cwd="$repo"

# The case that must not fire: a pull request documenting this very rule, whose
# body carries the keyword inside a quotation.
silent "quoted in a code span" 'gh pr create --base main --body "PR #83 merged with `Closes #75` in its body and #75 stayed open."'
silent "quoted in a doubled span" 'gh pr create --base main --body "Opening a pull request whose Scope read ``Does **not** close #715 — its acceptance rule is `runtime-proof` and push delivery is dark``, with `Refs #715` at the bottom."'
silent "plain close in a doubled span" 'gh pr create --base main --body "The denial named ``Closes #75 with `Refs #75` beneath it`` and that is the shape."'
silent "quoted in a fence"     'gh pr create --base main --body "```
Closes #75
```
that is what not to write."'
silent "quoted in a blockquote" 'gh pr create --base main --body "The denial named:

> Closes #75

and that is what not to write."'
silent "refs"                  'gh pr create --base main --body "Refs #103

## Established
..."'
silent "no issue number"       'gh pr create --base main --body "this closes the gap"'
silent "gh pr list"            'gh pr list --state all --json body | grep -i "Closes #"'
silent "gh pr view"            'gh pr view 89 --json body'

# Whose text it is. A command that opens no pull request has no pull request
# body, however much of one it carries.
silent "not a pr command"      'git commit -m "Refs #7"'
silent "echo of a pr command"  'echo '"'"'gh pr create --base main --body "Closes #7"'"'"''
printf 'Refs #7\n\nWhy this is not a close.\n' >"$tmp/plain.md"
silent "commit then create"    "git add -A && git commit -m \"Refs #7 in the fixtures\" && git push -u origin HEAD && gh pr create --base main --body-file $tmp/plain.md"

# A commit message reaches the default branch at a push or a promotion, and
# GitHub closes the issue then, so its keyword is named on every branch.
warns "commit message"        'git commit -m "fix(parser): one lexer (Fixes #7)"'
warns "commit then create, keyword in the commit" "git add -A && git commit -m \"Closes #7 in the fixtures\" && gh pr create --base dev --body-file $tmp/plain.md"
warns "commit message heredoc" "git commit -m \"\$(cat <<'EOF'
fix(parser): one lexer

Closes #7
EOF
)\""
silent "heredoc writing a probe" "cat > $tmp/probe.sh <<'SH'
gh pr create --base main --body \"closes #7\"
SH"
# The heredoc that writes the body has not run when this is decided, so the
# body is read where the command line is about to put it.
warns "heredoc into a body-file" "cat > $tmp/unwritten.md <<'EOF'
Closes #7
EOF
gh pr create --base main --body-file $tmp/unwritten.md"

# A body-file that is named but absent must not make the hook fail or hang.
silent "missing --body-file"   "gh pr create --base main --body-file $tmp/gone.md"

# Another tool's payload carrying the same words is not this hook's business.
printf '{"tool_name":"Write","tool_input":{"file_path":"/tmp/b.md","content":"gh pr create --body Closes #7"}}' >"$tmp/stdin"
out=$(MELLIONS_BIN="$bin" bash "$hook" <"$tmp/stdin")
[[ -z "$out" ]] || bad "fires on a non-Bash tool"

# A closed descriptor carries no payload. The hook returns rather than waits,
# and refuses rather than reads as allow; hooks/test-guard-payload.sh has the rest.
out=$(MELLIONS_BIN="$bin" bash "$hook" <&- 2>&1); rc=$?
[[ $rc -eq 0 && "$out" == *'"permissionDecision":"deny"'* ]] || bad "closed stdin: rc=$rc out=$out"

# Deployment: the plugin travels with a checkout and the binary does not, so a
# host that has one without the other must fall silent rather than fail.
payload 'gh pr create --base main --body "Closes #7"' >"$tmp/stdin"
out=$(MELLIONS_BIN="$tmp/no-such-binary" bash "$hook" <"$tmp/stdin" 2>&1); rc=$?
[[ $rc -eq 0 && -z "$out" ]] || bad "without the binary: rc=$rc out=$out"

# The warning has to be one line of parseable JSON, or the runtime ignores it.
one=$(run 'gh pr create --base main --body "Closes #103"')
[[ $(printf '%s' "$one" | wc -l | tr -d ' ') -le 1 ]] || bad "the warning spans more than one line"
if command -v python3 >/dev/null 2>&1; then
  printf '%s' "$one" | python3 -c 'import json,sys; d=json.load(sys.stdin); h=d["hookSpecificOutput"]; assert h["hookEventName"]=="PreToolUse"; assert set(h)=={"hookEventName","additionalContext"}; assert set(d)=={"hookSpecificOutput"}; assert "Refs #103" in h["additionalContext"]' \
    || bad "the warning is not the JSON the runtime reads"
  note "the warning parses, names Refs #103"
fi

# hooks.json has to actually run it, or every assertion above is about a file
# nothing invokes.
grep -q 'pr-reference.sh' "$root/hooks/hooks.json" || bad "hooks.json does not run pr-reference.sh"

[[ $fail -eq 0 ]] && echo "ok  pr-reference"
exit $fail
