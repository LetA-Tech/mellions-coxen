// Mellions Engineer
// Built and maintained by LetA Tech Ltd.
// Contact: leta@letatech.ca

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LetA-Tech/mellions-coxen/internal/assignment"
	"github.com/LetA-Tech/mellions-coxen/internal/pluginreg"
	"github.com/LetA-Tech/mellions-coxen/internal/presence"
)

func pipeString(t *testing.T, body string) *os.File {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.WriteString(body); err != nil {
		r.Close()
		w.Close()
		t.Fatal(err)
	}
	w.Close()
	t.Cleanup(func() { r.Close() })
	return r
}

func makeAntigravityPluginDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for rel, content := range map[string]string{
		"agents/mellions.md":         "You are Mellions test identity.\n",
		"config/session-workflow.md": "# Working rules\nTest workflow.\n",
	} {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func writeTestConfig(t *testing.T, root string, repos []string) string {
	t.Helper()
	cfg := map[string]any{
		"owner":            "o",
		"repos":            repos,
		"work_root":        filepath.Join(root, "work"),
		"assignments_root": filepath.Join(root, "assignments"),
		"reports_dir":      filepath.Join(root, "reports"),
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(root, "mellions.json")
	if err := os.WriteFile(p, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAntigravitySessionStartInjectsIdentityWorkflowPresenceAndDigest(t *testing.T) {
	root := t.TempDir()
	pluginDir := makeAntigravityPluginDir(t)
	t.Setenv("HOME", root)
	t.Setenv("MELLIONS_HOME", filepath.Join(root, ".mellions"))
	t.Setenv("PLUGIN_ROOT", pluginDir)
	t.Setenv("MELLIONS_HOOK", "1")
	t.Setenv("MELLIONS_DEADLINE", "")
	cfgPath := writeTestConfig(t, root, nil)

	// Seed a report so digest emits an owner section.
	repDir := filepath.Join(root, "reports")
	if err := os.MkdirAll(repDir, 0o755); err != nil {
		t.Fatal(err)
	}
	rep := "# 2026-12-19 10:00 UTC — test\n\n## Needs you\n\nDecide something.\n\n## What I did\n\nChecked.\n"
	if err := os.WriteFile(filepath.Join(repDir, "20261219-100000-test.md"), []byte(rep), 0o644); err != nil {
		t.Fatal(err)
	}

	payload := `{"conversationId":"conv-start-1","cwd":"` + root + `","workspacePaths":["` + root + `"]}`
	var out bytes.Buffer
	if err := antigravitySessionStart(cfgPath, pipeString(t, payload), &out); err != nil {
		t.Fatal(err)
	}
	var res antigravityInjectResult
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("invalid protojson: %v\n%s", err, out.String())
	}
	if len(res.InjectSteps) < 4 {
		t.Fatalf("got %d injectSteps, want identity + workflow + work + digest:\n%s", len(res.InjectSteps), out.String())
	}
	joined := out.String()
	for _, want := range []string{"# Who you are", "Mellions test identity", "Test workflow.", "Nothing is in flight", "# For the owner"} {
		if !strings.Contains(joined, want) {
			t.Errorf("SessionStart output missing %q:\n%s", want, joined)
		}
	}

	store := presence.Store{Root: filepath.Join(root, "sessions")}
	sessions := store.All()
	if len(sessions) != 1 || sessions[0].Runtime != "antigravity" || sessions[0].ID != "conv-start-1" {
		t.Fatalf("registered sessions = %+v, want antigravity conv-start-1", sessions)
	}

	// With MELLIONS_DEADLINE set, digest must not be emitted or consume the marker.
	t.Setenv("MELLIONS_DEADLINE", "9999999999")
	os.Remove(filepath.Join(root, ".mellions", "digest-seen"))
	out.Reset()
	if err := antigravitySessionStart(cfgPath, pipeString(t, payload), &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "# For the owner") {
		t.Errorf("SessionStart emitted owner digest when MELLIONS_DEADLINE was set:\n%s", out.String())
	}
}

func TestAntigravityPreInvocationGatesOnInvocationZeroAndDeduplicates(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("MELLIONS_HOME", filepath.Join(root, ".mellions"))
	t.Setenv("MELLIONS_HOOK", "1")
	t.Setenv("MELLIONS_DEADLINE", "")
	cfgPath := writeTestConfig(t, root, nil)
	if err := os.MkdirAll(filepath.Join(root, ".mellions"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".mellions", "away.json"),
		[]byte(`{"away":true,"since":"2026-12-19T10:00:00Z","because":"testing"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	// Follow-up invocation inside the same turn must emit {}.
	var out bytes.Buffer
	followup := `{"conversationId":"conv-pre-1","cwd":"` + root + `","invocationNum":1}`
	if err := antigravityPreInvocation(cfgPath, pipeString(t, followup), &out); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(out.String()); got != "{}" {
		t.Errorf("invocationNum=1 returned %s, want {}", got)
	}

	// Start of turn emits once, unescaped HTML tags.
	out.Reset()
	turnStart := `{"conversationId":"conv-pre-1","cwd":"` + root + `","invocationNum":0}`
	if err := antigravityPreInvocation(cfgPath, pipeString(t, turnStart), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "<mellions-state>") {
		t.Errorf("invocationNum=0 missing <mellions-state>:\n%s", out.String())
	}

	// Second start of turn for same conversation must not repeat the same note.
	out.Reset()
	if err := antigravityPreInvocation(cfgPath, pipeString(t, turnStart), &out); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(out.String()); got != "{}" {
		t.Errorf("repeated invocationNum=0 returned %s, want {}", got)
	}
}

func TestAntigravityPreToolUseGuardsAndFailureModes(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "work")
	repoDir := filepath.Join(work, "demo")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit := func(args ...string) {
		t.Helper()
		c := exec.Command("git", append([]string{"-C", repoDir}, args...)...)
		c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	runGit("init", "-b", "main")
	if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "README.md")
	runGit("commit", "-m", "init")
	runGit("symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")

	t.Setenv("HOME", root)
	t.Setenv("MELLIONS_HOME", filepath.Join(root, ".mellions"))
	t.Setenv("MELLIONS_HOOK", "1")
	t.Setenv("MELLIONS_SECRET_CHECK", "on")
	t.Setenv("MELLIONS_CLOCK_NOW", "12:00:00")
	cfgPath := writeTestConfig(t, root, []string{"demo"})

	// Create an active assignment so edit_file/write_file into the shared checkout is denied.
	laneDir := filepath.Join(root, "assignments", "lane-1")
	laneTree := filepath.Join(laneDir, "tree")
	if err := os.MkdirAll(laneTree, 0o755); err != nil {
		t.Fatal(err)
	}
	laneJSON := `{"id":"lane-1","repo":"demo","branch":"feat/lane-1","objective":"test","state":"active",` +
		`"worktree":"` + laneTree + `","sessions":[{"runtime":"antigravity","id":"conv-guard-1",` +
		`"first":"2026-12-19T10:00:00Z","last":"2026-12-19T10:00:00Z"}]}`
	if err := os.WriteFile(filepath.Join(laneDir, "assignment.json"), []byte(laneJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	// A live exact-hash entry for cat .env must not reach this adapter, which has
	// no audit channel: "secret run_command" still denies.
	secretTable(t, beforeExpiry, entryFor("cat .env", "2026-12-19"))

	cases := []struct {
		name    string
		payload string
		envOff  bool
		deny    bool
	}{
		{"secret run_command", `{"conversationId":"conv-guard-1","cwd":"` + repoDir + `","toolCall":{"name":"run_command","args":{"CommandLine":"cat .env"}}}`, false, true},
		{"secret off still denies tmpglob", `{"conversationId":"conv-guard-1","cwd":"` + repoDir + `","toolCall":{"name":"run_command","args":{"CommandLine":"rm -rf /tmp/tmp.*"}}}`, true, true},
		{"secret off allows cat .env", `{"conversationId":"conv-guard-1","cwd":"` + repoDir + `","toolCall":{"name":"run_command","args":{"CommandLine":"cat .env"}}}`, true, false},
		{"patternkill denied", `{"conversationId":"conv-guard-1","cwd":"` + repoDir + `","toolCall":{"name":"run_command","args":{"CommandLine":"pkill -f demo-worker"}}}`, false, true},
		{"pr closing keyword on non-default base", `{"conversationId":"conv-guard-1","cwd":"` + repoDir + `","toolCall":{"name":"run_command","args":{"CommandLine":"gh pr create --base dev --title fix --body \"Closes #12\""}}}`, false, true},
		{"safe run_command", `{"conversationId":"conv-guard-1","cwd":"` + repoDir + `","toolCall":{"name":"run_command","args":{"CommandLine":"echo hello"}}}`, false, false},
		{"secret read_file", `{"conversationId":"conv-guard-1","cwd":"` + repoDir + `","toolCall":{"name":"read_file","args":{"Path":"` + filepath.Join(repoDir, ".env") + `"}}}`, false, true},
		{"safe read_file", `{"conversationId":"conv-guard-1","cwd":"` + repoDir + `","toolCall":{"name":"read_file","args":{"Path":"` + filepath.Join(repoDir, "README.md") + `"}}}`, false, false},
		{"shared checkout edit_file", `{"conversationId":"conv-guard-1","cwd":"` + repoDir + `","toolCall":{"name":"edit_file","args":{"Path":"` + filepath.Join(repoDir, "README.md") + `"}}}`, false, true},
		{"shared checkout write_file", `{"conversationId":"conv-guard-1","cwd":"` + repoDir + `","toolCall":{"name":"write_file","args":{"Path":"` + filepath.Join(repoDir, "new.txt") + `"}}}`, false, true},
		{"clock ahead send_message", `{"conversationId":"conv-guard-1","cwd":"` + repoDir + `","toolCall":{"name":"send_message","args":{"Message":"12:05Z: status update"}}}`, false, true},
		{"clock ok send_message", `{"conversationId":"conv-guard-1","cwd":"` + repoDir + `","toolCall":{"name":"send_message","args":{"Message":"12:00Z: status update"}}}`, false, false},
		{"clock malformed fails open", `{"conversationId":"conv-guard-1","cwd":"` + repoDir + `","toolCall":{"name":"send_message","args":{"Message":["12:05Z"]}}}`, false, false},
		{"unrecognized tool allowed", `{"conversationId":"conv-guard-1","cwd":"` + repoDir + `","toolCall":{"name":"list_resources","args":{"ServerName":"x"}}}`, false, false},
		{"malformed JSON fails closed", `{"toolCall":{"name":"run_command","args":{"CommandLine":"ec`, false, true},
		{"empty payload fails closed", ``, false, true},
		{"missing tool name fails closed", `{"toolCall":{"args":{"CommandLine":"echo hi"}}}`, false, true},
		{"CommandLine wrong type fails closed", `{"toolCall":{"name":"run_command","args":{"CommandLine":42}}}`, false, true},
		{"Path wrong type fails closed", `{"toolCall":{"name":"read_file","args":{"Path":["/tmp/a"]}}}`, false, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.envOff {
				t.Setenv("MELLIONS_SECRET_CHECK", "off")
			} else {
				t.Setenv("MELLIONS_SECRET_CHECK", "on")
			}
			var out bytes.Buffer
			if err := antigravityPreToolUse(context.Background(), cfgPath, pipeString(t, tc.payload), &out); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			var res antigravityToolResult
			if err := json.Unmarshal(out.Bytes(), &res); err != nil {
				t.Fatalf("invalid protojson: %v\n%s", err, out.String())
			}
			gotDeny := res.Decision == "deny"
			if gotDeny != tc.deny {
				t.Errorf("deny = %v, want %v (output=%s)", gotDeny, tc.deny, strings.TrimSpace(out.String()))
			}
			if gotDeny && res.Reason == "" {
				t.Errorf("deny response had empty reason")
			}
		})
	}
}

func TestReadAntigravityHooksAndDoctorState(t *testing.T) {
	dir := t.TempDir()
	hf := filepath.Join(dir, "hooks.json")
	raw := `{
  "enabled-hook": {"SessionStart": [{"type":"command","command":"run-start"}]},
  "disabled-hook": {"enabled": false, "SessionStart": [{"type":"command","command":"skip-me"}]},
  "guard-only": {"PreToolUse": [{"matcher":"run_command","hooks":[{"command":"guard"}]}]}
}`
	if err := os.WriteFile(hf, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := pluginreg.ReadAntigravityHooks(hf)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != "run-start" {
		t.Fatalf("hooks = %v, want [run-start]", got)
	}

	stub := func(t *testing.T, body string) string {
		t.Helper()
		p := filepath.Join(t.TempDir(), "agy")
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	t.Run("present", func(t *testing.T) {
		state, detail := pluginState("antigravity", stub(t, `printf '[{"name":"mellions","enabled":true,"version":"0.1.0","path":"`+dir+`","skills":["a"]}]\n'`))
		if state != "present" || !strings.Contains(detail, "1 SessionStart hooks") {
			t.Fatalf("got %q %q", state, detail)
		}
	})
	t.Run("disabled", func(t *testing.T) {
		state, _ := pluginState("antigravity", stub(t, `printf '[{"name":"mellions","enabled":false,"version":"0.1.0","path":"`+dir+`","skills":["a"]}]\n'`))
		if state != "partial" {
			t.Fatalf("got %q, want partial", state)
		}
	})
	t.Run("missing hooks", func(t *testing.T) {
		empty := t.TempDir()
		state, _ := pluginState("antigravity", stub(t, `printf '[{"name":"mellions","enabled":true,"version":"0.1.0","path":"`+empty+`","skills":["a"]}]\n'`))
		if state != "partial" {
			t.Fatalf("got %q, want partial", state)
		}
	})
	t.Run("absent", func(t *testing.T) {
		state, _ := pluginState("antigravity", stub(t, `printf '[]\n'`))
		if state != "absent" {
			t.Fatalf("got %q, want absent", state)
		}
	})
	t.Run("unknown on error", func(t *testing.T) {
		state, _ := pluginState("antigravity", stub(t, `echo boom >&2; exit 1`))
		if state != "unknown" {
			t.Fatalf("got %q, want unknown", state)
		}
	})
}

func TestAntigravityResumeCommands(t *testing.T) {
	if got := (presence.Session{Runtime: "antigravity", ID: "abc-123"}).Resume(); got != "agy --conversation abc-123" {
		t.Errorf("presence.Resume() = %q", got)
	}
	if got := (assignment.Session{Runtime: "antigravity", ID: "abc-123"}).Resume(); got != "agy --conversation abc-123" {
		t.Errorf("assignment.Resume() = %q", got)
	}
}
