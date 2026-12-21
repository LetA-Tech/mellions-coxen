package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/LetA-Tech/mellions-coxen/internal/presence"
)

func TestHeadlessRun(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "mellions")
	sh := func(exe string, args ...string) string {
		t.Helper()
		out, err := exec.Command(exe, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v: %v\n%s", exe, args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	sh("go", "build", "-o", bin, ".")
	write := func(path, text string, mode os.FileMode) string {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, path), []byte(text), mode); err != nil {
			t.Fatal(err)
		}
		return filepath.Join(root, path)
	}
	dir := func(name string) string {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	tree, unrelated, profile := dir("checkout"), dir("other-checkout"), dir("claude-profile")
	sh("git", "-C", tree, "init", "-q")
	sh("git", "-C", unrelated, "init", "-q")
	dir(".claude")
	t.Setenv("HOME", root)
	t.Setenv("PATH", root+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("MELLIONS_HOME", root)
	t.Setenv("MELLIONS_CONFIG", write("mellions.json", fmt.Sprintf(`{"report_root":%q}`, root), 0o600))
	for _, name := range []string{"ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_PROFILE",
		"ANTHROPIC_BASE_URL", "ANTHROPIC_CUSTOM_HEADERS", "CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX",
		"CLAUDE_CODE_USE_FOUNDRY", "CLAUDE_CODE_USE_GATEWAY"} {
		t.Setenv(name, "")
	}
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("CLAUDE_CODE_SESSION_ID", "foreign-session")
	t.Setenv("RUN_TEST_DIR", root)
	t.Setenv("RUN_TEST_PROFILE", profile)
	t.Setenv("RUN_TEST_WORKTREE", tree)
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(root, ".claude"))
	write("claude", claudeRunFixture, 0o700)
	first := write("mission.md", "wait\n", 0o600)
	next := write("next.md", "resume\n", 0o600)
	start := func(path, prompt string) []string {
		return []string{"run", "start", "--worktree", tree, "--profile", path, "--prompt", prompt, "--budget", "0.25"}
	}
	refuse := func(args []string, hint string) time.Duration {
		t.Helper()
		began := time.Now()
		out, err := exec.Command(bin, args...).CombinedOutput()
		if err == nil || !strings.Contains(string(out), hint) {
			t.Fatalf("wanted refusal %q, got %v %s", hint, err, out)
		}
		return time.Since(began)
	}
	refuseRunning := func(args []string, holder string) {
		t.Helper()
		took := refuse(args, "this worktree already has a Mellions run in flight: run "+holder+" is running")
		if took >= endedRunRelease/2 {
			t.Fatalf("refusal for running run %s took %v", holder, took)
		}
	}
	// A second open file description holds the flock as a process of the run would.
	hold := func(run nativeRun) (release func()) {
		t.Helper()
		f, err := os.Open(run.lockPath())
		if err == nil {
			err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		}
		if err != nil {
			t.Fatal(err)
		}
		return func() { f.Close() }
	}
	// releasedLater dispatches while a hold is released after 300 ms, and
	// requires the dispatch to have waited for the release.
	releasedLater := func(release func(), args ...string) string {
		t.Helper()
		began := time.Now()
		time.AfterFunc(300*time.Millisecond, release)
		out := sh(bin, args...)
		if took := time.Since(began); took < 250*time.Millisecond {
			t.Fatalf("%v returned after %v, before the held worktree was released", args, took)
		}
		return out
	}
	refuse(start(profile, first), "ANTHROPIC_API_KEY")
	t.Setenv("ANTHROPIC_API_KEY", "secret-sentinel")
	refuse(start(filepath.Join(root, ".claude"), first), "separate from the default")
	refuse(start(dir("wrong-profile"), first), "auth status did not confirm")
	settings := write("claude-profile/settings.json", `{"env":{"ANTHROPIC_API_KEY":"profile-secret-sentinel"}}`, 0o600)
	refuse(start(profile, first), "conflicts with direct ANTHROPIC_API_KEY")
	if err := os.Remove(settings); err != nil {
		t.Fatal(err)
	}
	dir("checkout/.claude")
	settings = write("checkout/.claude/settings.local.json", `{"env":{"ANTHROPIC_BASE_URL":"https://elsewhere.invalid"}}`, 0o600)
	refuse(start(profile, first), "conflicts with direct ANTHROPIC_API_KEY")
	if err := os.Remove(settings); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ANTHROPIC_BASE_URL", "https://elsewhere.invalid")
	refuse(start(profile, first), "direct Anthropic API")
	t.Setenv("ANTHROPIC_BASE_URL", "")

	reg := presence.Store{Root: filepath.Join(root, "sessions")}
	register := func(id, cwd string) {
		t.Helper()
		err := reg.Register(presence.Session{ID: id, Runtime: "claude", PID: os.Getpid(), Cwd: cwd, Seen: time.Now()})
		if err != nil {
			t.Fatal(err)
		}
	}
	register("existing", tree)
	refuse(start(profile, first), "live claude session existing")
	register("existing", unrelated)

	store := runStore(filepath.Join(root, "runs"))
	waitFor := func(id, state, activity string) nativeRun {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			run, got, err := store.snapshot(id)
			if err != nil {
				t.Fatal(err)
			}
			// The supervisor writes the final record before it releases the worktree
			// lock, so an ended run is waited for until the next start can take it.
			held := false
			if got == state && !run.Ended.IsZero() {
				if held, err = run.holdsLock(); err != nil {
					t.Fatal(err)
				}
			}
			if got == state && !held && (activity == "" || activity == run.Activity) {
				return run
			}
			if time.Now().After(deadline) {
				t.Fatalf("run %s wanted %q %q, got %q (lock held %v) %+v", id, state, activity, got, held, run)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	id := sh(bin, start(profile, first)...)
	run := waitFor(id, "running", "Claude requested a tool (Bash)")
	if run.Session != id || !run.Confirmed || run.Result != nil {
		t.Fatalf("initial observation = %+v", run)
	}
	if out := sh(bin, "run", "list"); !strings.Contains(out, id) || !strings.Contains(out, "cost unknown") {
		t.Fatalf("run list = %q", out)
	}
	resume := []string{"run", "resume", id, "--prompt", next, "--budget", "0.25"}
	refuseRunning(start(profile, first), id)
	refuseRunning(resume, id)
	if err := syscall.Kill(run.PID, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	run = waitFor(id, "interrupted", "")
	if run.Signal == "" || run.Result != nil {
		t.Fatalf("interrupted run = %+v", run)
	}

	release := hold(run)
	if status := sh(bin, "run", "status", id); !strings.Contains(status, "Worktree still held by a process of this run") {
		t.Fatalf("status of an ended run whose worktree is held = %q", status)
	}
	resumed := releasedLater(release, resume...)
	run = waitFor(resumed, "budget-limited", "")
	if resumed == id || run.Resumes != id || run.Session != id || !run.Confirmed ||
		run.ExitCode == nil || *run.ExitCode != 1 || run.Result == nil || run.Result.Cost == nil || *run.Result.Cost != 0.26 ||
		run.Result.Denials != 1 || run.Result.Usage.Output != 7 {
		t.Fatalf("resumed run = %+v, result %+v", run, run.Result)
	}
	status := sh(bin, "run", "status", resumed)
	raw, err := os.ReadFile(store.path(resumed))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw)+status, "secret-sentinel") || !strings.Contains(status, "exit 1") ||
		strings.Contains(status, "Worktree still held") {
		t.Fatalf("unexpected run metadata: %s", status)
	}
	if info, err := os.Stat(store.path(resumed)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("record must be mode 0600: %v %v", info, err)
	}

	noResult := sh(bin, start(profile, write("empty-result.md", "no-result\n", 0o600))...)
	run = waitFor(noResult, "interrupted", "")
	if run.ExitCode == nil || *run.ExitCode != 0 {
		t.Fatalf("Claude exit without a result = %+v", run)
	}

	release = hold(run)
	took := refuse(start(profile, first), "this worktree already has a Mellions run in flight: run "+noResult+
		" ended (interrupted), but a process it started still holds the worktree")
	if took < endedRunRelease || took > endedRunRelease+3*time.Second {
		t.Fatalf("refusal for an ended run still holding the worktree took %v, want about %v", took, endedRunRelease)
	}
	// Ctrl-C ends the wait for an ended run's worktree.
	waiting := exec.Command(bin, start(profile, first)...)
	var refused strings.Builder
	waiting.Stdout, waiting.Stderr = &refused, &refused
	began := time.Now()
	if err := waiting.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	_ = waiting.Process.Signal(os.Interrupt)
	err = waiting.Wait()
	if took = time.Since(began); err == nil || took > endedRunRelease/2 ||
		!strings.Contains(refused.String(), "stopped waiting for run "+noResult+" to release the worktree: context canceled") {
		t.Fatalf("interrupted wait for run %s took %v: %v %s", noResult, took, err, refused.String())
	}
	crash := releasedLater(release, start(profile, write("crash.md", "crash\n", 0o600))...)
	waitFor(crash, "running", "Claude initialized")
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(root, "supervisor-killed")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("supervisor crash was not exercised")
		}
		time.Sleep(20 * time.Millisecond)
	}
	refuseRunning(start(profile, first), crash)
	write("release-crashed-child", "", 0o600)
	if run := waitFor(crash, "interrupted", ""); run.ExitCode != nil || !run.Ended.IsZero() {
		t.Fatalf("supervisor crash fabricated an outcome: %+v", run)
	}

	success := sh(bin, start(profile, write("success.md", "success\n", 0o600))...)
	run = waitFor(success, "finished", "")

	// A dispatch stamps the lock as it takes it, before its slower checks.
	write("hold-version", "", 0o600)
	pending := exec.Command(bin, start(profile, write("again.md", "success\n", 0o600))...)
	var printed strings.Builder
	pending.Stdout = &printed
	if err := pending.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pending.Process.Kill() })
	deadline = time.Now().Add(5 * time.Second)
	var stamp []byte
	for {
		if stamp, err = os.ReadFile(run.lockPath()); err != nil {
			t.Fatal(err)
		}
		if string(stamp) != success {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("a dispatch holding the worktree left the previous run's stamp in the lock")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if status := sh(bin, "run", "status", success); strings.Contains(status, "Worktree still held") {
		t.Fatalf("an ended run read as holding a worktree a new dispatch holds: %s", status)
	}
	refuse(start(profile, first), "run "+string(stamp)+" is starting (dispatch in progress)")
	corrupt := write("runs/"+string(stamp)+".json", "{", 0o600)
	refuse(start(profile, first), "run "+string(stamp)+", whose record cannot be read")
	if err := os.Remove(corrupt); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "hold-version")); err != nil {
		t.Fatal(err)
	}
	if err := pending.Wait(); err != nil {
		t.Fatal(err)
	}
	waitFor(strings.TrimSpace(printed.String()), "finished", "")

	// A lock that cannot be probed does not hide an ended run's record.
	run.ID, run.GitDir = newRunID(), first
	if err := store.write(&run); err != nil {
		t.Fatal(err)
	}
	if status := sh(bin, "run", "status", run.ID); !strings.Contains(status, run.ID+"  finished") ||
		!strings.Contains(status, "Worktree lock state unknown: ") || !strings.Contains(status, "not a directory") {
		t.Fatalf("status of an ended run whose lock cannot be probed = %q", status)
	}
}

func TestLockWorktreeRecheck(t *testing.T) {
	dir := t.TempDir()
	store, path := runStore(dir), filepath.Join(dir, "mellions-run.lock")
	holder := newRunID()
	if err := os.WriteFile(path, []byte(holder), 0o600); err != nil {
		t.Fatal(err)
	}
	probe, err := os.Open(path)
	if err == nil {
		err = syscall.Flock(int(probe.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	}
	if err == nil {
		err = syscall.Mkfifo(store.path(holder), 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
	// The holder's record is served once the dispatch has found the lock held,
	// and the probe releases the lock before serving it.
	go func() {
		record, err := os.OpenFile(store.path(holder), os.O_WRONLY, 0)
		probe.Close()
		if err == nil {
			fmt.Fprintf(record, `{"id":%q,"session_id":%q}`, holder, holder)
			record.Close()
		}
	}()
	lock, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	id := newRunID()
	if err := lockWorktree(context.Background(), store, lock, id); err != nil {
		t.Fatalf("a brief hold by a run that has not ended was refused: %v", err)
	}
	if stamp, err := os.ReadFile(path); err != nil || string(stamp) != id {
		t.Fatalf("lock stamp = %q, %v, want %s", stamp, err, id)
	}

	other, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if _, err := lock.WriteAt([]byte("not a run ID"), 0); err != nil {
		t.Fatal(err)
	}
	err = lockWorktree(context.Background(), store, other, newRunID())
	if err == nil || err.Error() != "this worktree already has a Mellions run in flight" {
		t.Fatalf("a holder the lock does not name = %v", err)
	}
}

const claudeRunFixture = `#!/bin/sh
set -eu
case "$1" in
    --version)
        while [ -e "$RUN_TEST_DIR/hold-version" ]; do sleep 0.05; done
        printf '%s\n' '2.1.332 (Claude Code)'; exit ;;
    auth)
        [ "$2 $3" = "status --json" ]
        if [ "$CLAUDE_CONFIG_DIR" = "$RUN_TEST_PROFILE" ]; then
            printf '{"loggedIn":true,"authMethod":"api_key","apiProvider":"firstParty","apiKeySource":"ANTHROPIC_API_KEY","configDirectory":"%s"}\n' "$CLAUDE_CONFIG_DIR"
        else
            printf '{"loggedIn":true,"authMethod":"claude.ai","apiProvider":"firstParty","configDirectory":"%s"}\n' "$CLAUDE_CONFIG_DIR"
        fi
        exit ;;
esac
[ "$#" -eq 12 ]
[ "$1 $2 $3 $4 $5 $6 $7" = "-p --output-format stream-json --verbose --permission-prompts none --settings" ]
[ "$8" = '{"permissions":{"disableBypassPermissionsMode":"disable"}}' ]
shift 8
[ "$1 $2" = "--max-budget-usd 0.25" ]
session=$4
[ "$(pwd -P)" = "$(cd "$RUN_TEST_WORKTREE" && pwd -P)" ]
[ "$CLAUDE_CONFIG_DIR" = "$RUN_TEST_PROFILE" ]
[ "$ANTHROPIC_API_KEY" = "secret-sentinel" ]
[ -z "${CLAUDE_CODE_SESSION_ID:-}" ]
read -r prompt
printf '{"type":"system","subtype":"init","session_id":"%s"}\n' "$session"
case "$prompt" in
    wait)
        [ "$3" = "--session-id" ]
        printf '%s\n' "$session" > "$RUN_TEST_DIR/first-session"
        printf '{"type":"assistant","session_id":"%s","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"secret-sentinel"}}]}}\n' "$session"
        exec sleep 15 ;;
    resume)
        [ "$3" = "--resume" ]
        [ "$session" = "$(cat "$RUN_TEST_DIR/first-session")" ]
        printf '{"type":"result","subtype":"error_max_budget_usd","session_id":"%s","is_error":true,"total_cost_usd":0.26,"usage":{"output_tokens":7},"permission_denials":[{"tool_input":"secret-sentinel"}]}\n' "$session"
        printf '%s\n' 'secret-sentinel' >&2
        exit 1 ;;
    no-result) exit ;;
    crash)
        n=0
        while [ "$n" -lt 200 ] && ! grep -q '"session_observed":true' "$MELLIONS_HOME/runs/$session.json"; do
            sleep 0.05
            n=$((n+1))
        done
        supervisor=$PPID
        kill -KILL "$supervisor"
        n=0
        while kill -0 "$supervisor" 2>/dev/null && [ "$n" -lt 60 ]; do
            sleep 0.05
            n=$((n+1))
        done
        ! kill -0 "$supervisor" 2>/dev/null
        : > "$RUN_TEST_DIR/supervisor-killed"
        n=0
        while [ "$n" -lt 200 ] && [ ! -e "$RUN_TEST_DIR/release-crashed-child" ]; do
            sleep 0.05
            n=$((n+1))
        done ;;
    success)
        printf '{"type":"result","subtype":"success","session_id":"%s","is_error":false,"total_cost_usd":0.01,"result":"secret-sentinel"}\n' "$session" ;;
    *) exit 42 ;;
esac
`

func TestClaudeMissingSessionEvent(t *testing.T) {
	session := "f016e6fe-f889-4b94-b888-79d9d0dc77f4"
	run := nativeRun{Session: session}
	// Claude 2.1.332, omitting unrelated fields from the zero-cost result.
	event := `{"type":"result","subtype":"error_during_execution","is_error":true,"session_id":"f016e6fe-f889-4b94-b888-79d9d0dc77f4","total_cost_usd":0,"errors":["No conversation found with session ID: f016e6fe-f889-4b94-b888-79d9d0dc77f4"]}`
	if !run.observe([]byte(event)) || run.Result == nil || run.Result.Kind != "session unavailable" {
		t.Fatalf("missing session result = %+v", run)
	}
	run = nativeRun{Session: newRunID()}
	if !run.observe([]byte(event)) || run.Problem == "" || run.Confirmed || run.Result != nil {
		t.Fatalf("different native session accepted: %+v", run)
	}
}
