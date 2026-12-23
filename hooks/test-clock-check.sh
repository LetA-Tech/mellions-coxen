#!/usr/bin/env bash
# Mellions Engineer | LetA Tech Ltd. | leta@letatech.ca
# Proves the wiring around the stamp comparison, which cmd/mellions/clockcheck_test.go
# cannot see: the payload shape the runtime sends for SendMessage, one line of
# JSON out carrying a warning and no decision, and silence for everything else.
# A refusal here would cut a session off from every other, so none may appear.
# The clock is MELLIONS_CLOCK_NOW, which only the hook reads.
set -uo pipefail
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
hook="$root/hooks/clock-check.sh"
fail=0
bad() { printf 'FAIL %s\n' "$*"; fail=1; }

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM HUP

bin="$tmp/mellions"
if ! (cd "$root" && go build -o "$bin" ./cmd/mellions) 2>/dev/null; then
  bad "the binary the hook calls does not build"
  exit 1
fi
export HOME="$tmp/home"; mkdir -p "$HOME"
export MELLIONS_CONFIG="$tmp/config.json"
printf '{"owner":"test"}\n' > "$MELLIONS_CONFIG"
export MELLIONS_BIN="$bin"

# The hook reads its payload from a file, never a pipe: a writer the hook
# outlives takes SIGPIPE, which pipefail makes the status this test reads.
run() { printf '%s' "$2" >"$tmp/stdin"; MELLIONS_CLOCK_NOW="$1" bash "$hook" <"$tmp/stdin" 2>/dev/null; }
send() { printf '{"tool_name":"SendMessage","tool_input":{"to":"lead-68","message":"%s"}}' "$1"; }
# A warning is context and nothing else: any permission decision would stop the
# message or approve it.
is_warning() { [[ "$1" == *'"additionalContext":"'* && "$1" != *ecision* ]]; }

# warned <label> <clock> <payload>; silent <label> <clock> <payload>
warned() { local out; out=$(run "$2" "$3"); is_warning "$out" || bad "$1 was not warned about: ${out:-<silence>}"; }
silent() { local out; out=$(run "$2" "$3"); [[ -z "$out" ]] || bad "$1 was not silent: $out"; }

# The positive control every silence below is read against, and the warning's content.
out=$(run 01:14:00 "$(send 'f56 to lead-68, 01:19Z (date -u): hello')")
is_warning "$out" || bad "ahead by 5 min was not warned about: ${out:-<silence>}"
for want in 01:19Z 01:14:00Z 'the right stamp is 01:14Z' '`date -u`' 'did not stop'; do
  [[ "$out" == *"$want"* ]] || bad "the warning does not say $want: $out"
done
warned "ahead by 5 min, HH:MM:SSZ" 01:14:00 "$(send '01:19:00Z hello')"
silent "ahead by 30 s" 01:14:00 "$(send '01:14:30Z hello')"
silent "behind by 10 min" 01:14:00 "$(send 'lead-68 to f51 (01:04Z): hello')"
silent "no stamp" 01:14:00 "$(send 'hello')"

# The stamp is the first time in the header: the first line up to its first ": ",
# or up to its first ", " when the line has none.
# A time that is content is never judged, and each of these is under twelve hours
# ahead of the clock, so it would be named if it were read.
warned "a stamp in parentheses after date -u" 01:14:00 "$(send 'lead-68 WORD (date -u 01:19Z): hello')"
warned "a stamp in parentheses before by date -u" 01:14:00 "$(send 'f60 to lead-68 (01:19Z by date -u): hello')"
warned "a stamp after a name, before the colon" 01:14:00 "$(send 'lead-68 01:19Z: hello')"
warned "a stamp before the first comma, no colon" 01:14:00 "$(send 'f59 01:19Z, answer on the PR')"
silent "a deadline after the first colon" 01:14:00 "$(send 'lead-68: GO to review. Valid until 03:00Z by date -u')"
silent "a time on a later line" 01:14:00 "$(send 'hello\n03:00Z is the plan')"
silent "a time on a later line after a stamp that is behind" 01:14:00 "$(send 'lead-68 (01:10Z): hello\nvalid until 03:00Z')"
silent "a later time after an earlier stamp in the header" 01:14:00 "$(send 'lead-68 01:10Z by 03:00Z: hello')"
silent "a time after the first comma when the line has no colon" 01:14:00 "$(send 'f59 01:10Z, answer by 03:00Z')"
silent "a deadline after the first comma when the line has no colon or stamp" 01:14:00 "$(send 'lead-68 GO, valid until 03:00Z')"

silent "midnight wrap, stamp 23:59Z at 00:00:30Z" 00:00:30 "$(send '23:59Z hello')"
warned "midnight wrap, stamp 00:05Z at 23:58Z" 23:58:00 "$(send '00:05Z hello')"
silent "another tool" 01:14:00 '{"tool_name":"Bash","tool_input":{"command":"echo 01:19Z"}}'

# Nothing but a confirmed ahead-of-clock stamp is spoken about.
silent "malformed JSON" 01:14:00 '{"tool_name":"SendMessage","tool_input":{"message":"01:19Z hel'
silent "text that is not JSON" 01:14:00 '01:19Z hello'
silent "an empty payload" 01:14:00 ''
silent "no message field" 01:14:00 '{"tool_name":"SendMessage","tool_input":{"to":"x"}}'
silent "a message that is not text" 01:14:00 '{"tool_name":"SendMessage","tool_input":{"message":{"text":"01:19Z"}}}'
silent "an unreadable clock" noon "$(send '01:19Z hello')"

# No binary, a binary that is not this one, or one that prints something else:
# each is silence.
out=$(MELLIONS_BIN="$tmp/absent" run 01:14:00 "$(send '01:19Z hello')")
[[ -z "$out" ]] || bad "the hook spoke with no binary: $out"
printf '#!/bin/sh\necho "not a decision"\n' >"$tmp/liar"; chmod +x "$tmp/liar"
out=$(MELLIONS_BIN="$tmp/liar" run 01:14:00 "$(send '01:19Z hello')")
[[ -z "$out" ]] || bad "the hook forwarded output that is not a warning: $out"
printf '#!/bin/sh\nexit 3\n' >"$tmp/broken"; chmod +x "$tmp/broken"
out=$(MELLIONS_BIN="$tmp/broken" run 01:14:00 "$(send '01:19Z hello')")
[[ -z "$out" ]] || bad "the hook spoke for a binary that failed: $out"

# The hook's own status is 0 whatever it said: a non-zero one could stop the call.
printf '%s' "$(send '01:19Z hello')" >"$tmp/stdin"
MELLIONS_CLOCK_NOW=01:14:00 bash "$hook" <"$tmp/stdin" >/dev/null 2>&1 || bad "the hook exited non-zero on a warning"

# A descriptor the runtime closed must not hang the tool call.
out=$(timeout 10 bash -c "bash '$hook' <&-" 2>/dev/null) || bad "the hook did not return on a closed stdin"
[[ -z "$out" ]] || bad "the hook spoke with no payload: $out"

# The host clock, with MELLIONS_CLOCK_NOW unset: a stamp 10 min ahead is named
# and one 10 min behind is not. Seconds of day, so it holds across midnight.
hms=$(date -u +%H:%M:%S)
sod=$(( 10#${hms:0:2} * 3600 + 10#${hms:3:2} * 60 + 10#${hms:6:2} ))
stamp() { local s=$(( (sod + $1 + 86400) % 86400 )); printf '%02d:%02d:%02dZ' $((s / 3600)) $((s % 3600 / 60)) $((s % 60)); }
out=$(printf '%s' "$(send "$(stamp 600) hello")" >"$tmp/stdin"; env -u MELLIONS_CLOCK_NOW bash "$hook" <"$tmp/stdin" 2>/dev/null)
is_warning "$out" || bad "a stamp 10 min ahead of the host clock was not warned about: ${out:-<silence>}"
out=$(printf '%s' "$(send "$(stamp -600) hello")" >"$tmp/stdin"; env -u MELLIONS_CLOCK_NOW bash "$hook" <"$tmp/stdin" 2>/dev/null)
[[ -z "$out" ]] || bad "a stamp 10 min behind the host clock was not silent: $out"

if [[ $fail -eq 0 ]]; then printf 'ok  hooks/test-clock-check.sh\n'; fi
exit $fail
