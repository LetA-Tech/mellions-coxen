// Mellions Engineer
// Built and maintained by LetA Tech Ltd.
// Contact: leta@letatech.ca

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestPublishedSourceIsThePublicRepository(t *testing.T) {
	if publishedSource != "LetA-Tech/mellions-coxen" {
		t.Fatalf("publishedSource = %q, want the permanent public repository", publishedSource)
	}
}

// TestInstallingClearsWhatIsThereBeforeAddingTheSource.
//
// Both runtimes cache a plugin under the version in its manifest and will not
// re-read the source while that version is unchanged — `claude plugin update`
// answers "already at the latest version (0.1.0)" and refreshes nothing. A
// deployment from a local checkout found this the expensive way: the binary
// updated, the plugin did not, and both runtimes reported success.
//
// The plugin and the marketplace are two objects and both have to go. Clearing
// only the plugin left the marketplace bound to its old source, so installing
// from anywhere else failed outright.
//
// Clearing may fail — removing something that was never there is not an error.
// Adding may not: a silent failure there is an install that reports success over
// the previous content, which is the one outcome an installer must not have.
func TestInstallingClearsWhatIsThereBeforeAddingTheSource(t *testing.T) {
	clearing := func(s string) bool {
		return strings.Contains(s, "remove") || strings.Contains(s, "uninstall")
	}
	for _, a := range adapters {
		steps := a.steps("/some/checkout")
		var cleared, added []string
		seenAdd := false
		for _, st := range steps {
			line := strings.Join(st.args, " ")
			if clearing(line) {
				if seenAdd {
					t.Errorf("%s: %q clears after something was added", a.name, line)
				}
				if !st.spent {
					t.Errorf("%s: %q would fail the install when there is nothing to clear",
						a.name, line)
				}
				cleared = append(cleared, line)
				continue
			}
			seenAdd = true
			if st.spent {
				t.Errorf("%s: %q may not fail silently", a.name, line)
			}
			added = append(added, line)
		}

		if a.direct {
			if len(cleared) != 1 {
				t.Errorf("%s clears %v; want one plugin uninstall step", a.name, cleared)
			}
			if len(added) != 1 {
				t.Errorf("%s adds %v; want one plugin install step", a.name, added)
			}
			continue
		}
		if len(cleared) < 2 {
			t.Errorf("%s clears %v — the plugin and the marketplace are two objects and both "+
				"have to go, or a new source cannot replace an old one", a.name, cleared)
		}
		if !strings.Contains(strings.Join(cleared, " "), "marketplace") {
			t.Errorf("%s never drops the marketplace, so installing from a different source "+
				"fails with the marketplace still bound to the old one", a.name)
		}
		if len(added) < 2 {
			t.Errorf("%s adds %v; expected the marketplace and the plugin", a.name, added)
		}
	}
}

const (
	runs      = ""
	cannotRun = "echo \"env: 'node': No such file or directory\" >&2\nexit 127\n"
	// what `codex plugin list` does when a registered marketplace's directory is gone
	brokenRegistry = "case \"$*\" in \"plugin list\") echo 'Error: failed to load configured " +
		"marketplace snapshot(s)' >&2; exit 1;; esac\n"
)

// stubRuntimes puts a claude and a codex on PATH that record every command they
// are given, one line each, then run the shell body named for them.
func stubRuntimes(t *testing.T, bodies map[string]string) (logs string) {
	t.Helper()
	bin, logs := t.TempDir(), t.TempDir()
	for name, body := range bodies {
		script := fmt.Sprintf("#!/bin/sh\n[ \"$1\" = __warm ] && exit 0\necho \"$*\" >> %q\n", filepath.Join(logs, name)) + body
		path := filepath.Join(bin, name)
		if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		// macOS can take seconds to first exec a newly written file; paid here,
		// it stays out of every bound a test times.
		if err := exec.Command(path, "__warm").Run(); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HOME", t.TempDir())
	t.Setenv("MELLIONS_CONFIG", "")
	return logs
}

func stubCalls(t *testing.T, logs, name string) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(logs, name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
}

func marketplaceDir(t *testing.T) string {
	t.Helper()
	src := t.TempDir()
	if err := os.MkdirAll(filepath.Join(src, ".claude-plugin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, ".claude-plugin", "marketplace.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	return src
}

// TestARuntimeThatCannotRunKeepsItsRegistration: a runtime found on disk that
// exits 127 on every command — Codex as a node script on a PATH without node —
// is asked only its version; clearing it first would leave it with no Mellions.
// The other runtime still installs, and the command still fails, naming why.
func TestARuntimeThatCannotRunKeepsItsRegistration(t *testing.T) {
	src := marketplaceDir(t)
	if err := os.WriteFile(filepath.Join(src, "hooks.json"),
		[]byte(`{"s":{"SessionStart":[{"type":"command","command":"true"}]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	agyOK := fmt.Sprintf("case \"$*\" in \"plugin list --json\") printf '[{\"name\":\"mellions\",\"enabled\":true,\"version\":\"0.1.0\",\"path\":\"%s\",\"skills\":[\"s\"]}]\\n';; esac\n", src)
	logs := stubRuntimes(t, map[string]string{"claude": runs, "codex": cannotRun, "agy": agyOK})

	var err error
	out := captureStdout(t, func() { err = cmdInstall(context.Background(), []string{"-from", src}) })

	if got := stubCalls(t, logs, "codex"); !reflect.DeepEqual(got, []string{"--version"}) {
		t.Errorf("codex was given %q; a runtime that does not run must be given its version probe and nothing else", got)
	}
	wantClaude := []string{
		"--version",
		"plugin uninstall mellions@mellions",
		"plugin marketplace remove mellions",
		"plugin marketplace add " + src,
		"plugin install mellions@mellions",
	}
	if got := stubCalls(t, logs, "claude"); !reflect.DeepEqual(got, wantClaude) {
		t.Errorf("claude was given %q, want %q", got, wantClaude)
	}
	wantAgy := []string{
		"--version",
		"plugin uninstall mellions",
		"plugin install " + src,
		"plugin list --json",
	}
	if got := stubCalls(t, logs, "agy"); !reflect.DeepEqual(got, wantAgy) {
		t.Errorf("agy was given %q, want %q", got, wantAgy)
	}
	if err == nil || !strings.Contains(err.Error(), "Codex") || !strings.Contains(err.Error(), "exit status 127") {
		t.Errorf("err = %v; want a failure naming Codex and its exit status", err)
	}
	if !strings.Contains(out, "skipped: Codex does not run here (exit status 127") {
		t.Errorf("output does not report Codex skipped with its exit status:\n%s", out)
	}
}

// TestADryRunRunsNotEvenTheProbe: -dry-run says what would run and runs
// nothing, the read-only probe included.
func TestADryRunRunsNotEvenTheProbe(t *testing.T) {
	logs := stubRuntimes(t, map[string]string{"claude": runs, "codex": cannotRun, "agy": cannotRun})
	out := captureStdout(t, func() {
		_ = cmdInstall(context.Background(), []string{"-from", marketplaceDir(t), "-dry-run"})
	})
	for _, name := range []string{"claude", "codex", "agy"} {
		if got := stubCalls(t, logs, name); got != nil {
			t.Errorf("a dry run gave %s %q", name, got)
		}
	}
	if !strings.Contains(out, "would run: ") || !strings.Contains(out, " --version") {
		t.Errorf("a dry run does not say it would probe first:\n%s", out)
	}
}

func TestInstallAntigravityDirectStepsAndLocalRequirement(t *testing.T) {
	src := marketplaceDir(t)
	if err := os.WriteFile(filepath.Join(src, "hooks.json"),
		[]byte(`{"s":{"SessionStart":[{"type":"command","command":"true"}]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	agyOK := fmt.Sprintf("case \"$*\" in \"plugin list --json\") printf '[{\"name\":\"mellions\",\"enabled\":true,\"version\":\"0.1.0\",\"path\":\"%s\",\"skills\":[\"a\",\"b\"]}]\\n';; esac\n", src)
	logs := stubRuntimes(t, map[string]string{"agy": agyOK})

	var err error
	out := captureStdout(t, func() {
		err = cmdInstall(context.Background(), []string{"-runtime", "antigravity", "-from", src})
	})
	if err != nil {
		t.Fatalf("install -runtime antigravity failed: %v\n%s", err, out)
	}
	want := []string{
		"--version",
		"plugin uninstall mellions",
		"plugin install " + src,
		"plugin list --json",
	}
	if got := stubCalls(t, logs, "agy"); !reflect.DeepEqual(got, want) {
		t.Errorf("agy was given %q, want %q", got, want)
	}

	err = nil
	captureStdout(t, func() {
		err = cmdInstall(context.Background(), []string{"-runtime", "antigravity", "-from", "LetA-Tech/mellions-coxen"})
	})
	if err == nil || !strings.Contains(err.Error(), "requires a local checkout") {
		t.Errorf("owner/repo install err = %v; want local checkout requirement", err)
	}
}

// TestABrokenRegistrationIsStillRepaired: a runtime that starts but whose
// plugin list fails — Codex with a registered marketplace directory deleted —
// gets the full clear-and-add sequence, which is what repairs it.
func TestABrokenRegistrationIsStillRepaired(t *testing.T) {
	logs := stubRuntimes(t, map[string]string{"codex": brokenRegistry})
	src := marketplaceDir(t)
	out := captureStdout(t, func() {
		_ = cmdInstall(context.Background(), []string{"-runtime", "codex", "-from", src})
	})
	want := []string{
		"--version",
		"plugin remove mellions@mellions",
		"plugin marketplace remove mellions",
		"plugin marketplace add " + src,
		"plugin add mellions@mellions",
	}
	if got := stubCalls(t, logs, "codex"); !reflect.DeepEqual(got, want) {
		t.Errorf("codex was given %q, want %q", got, want)
	}
	if strings.Contains(out, "skipped") {
		t.Errorf("a runtime that starts was reported skipped:\n%s", out)
	}
}

// TestAHungRuntimeIsSkippedWithinItsBound: a probe that never answers, from a
// runtime whose child holds the output pipe after the runtime itself is killed,
// ends at the probe's bound and is skipped, with nothing cleared. The stub was
// run once when written, so the probe starts it at once and its child holds the
// pipe well inside the bound.
func TestAHungRuntimeIsSkippedWithinItsBound(t *testing.T) {
	probe, wait := probeTimeout, waitDelay
	probeTimeout, waitDelay = time.Second, 300*time.Millisecond
	t.Cleanup(func() { probeTimeout, waitDelay = probe, wait })
	logs := stubRuntimes(t, map[string]string{"codex": "sleep 6 &\nwait\n"})

	began := time.Now()
	var err error
	captureStdout(t, func() {
		err = cmdInstall(context.Background(), []string{"-runtime", "codex", "-from", marketplaceDir(t)})
	})
	if took := time.Since(began); took > 4*time.Second {
		t.Errorf("install took %v; the probe's bound did not end the wait", took)
	}
	if got := stubCalls(t, logs, "codex"); !reflect.DeepEqual(got, []string{"--version"}) {
		t.Errorf("a hung runtime was given %q", got)
	}
	if err == nil || !strings.Contains(err.Error(), "Codex") {
		t.Errorf("err = %v; want Codex named as skipped", err)
	}
}

// TestARuntimeThatExitsCleanlyWithAChildHoldingItsOutputSucceeds: a command
// that exits 0 while a child it started still holds the output pipe is a
// success, for the probe and for every step, not a skip or a failed install.
func TestARuntimeThatExitsCleanlyWithAChildHoldingItsOutputSucceeds(t *testing.T) {
	wait := waitDelay
	waitDelay = 200 * time.Millisecond
	t.Cleanup(func() { waitDelay = wait })
	logs := stubRuntimes(t, map[string]string{"codex": "sleep 2 &\nexit 0\n"})
	src := marketplaceDir(t)
	out := captureStdout(t, func() {
		_ = cmdInstall(context.Background(), []string{"-runtime", "codex", "-from", src})
	})
	want := []string{
		"--version",
		"plugin remove mellions@mellions",
		"plugin marketplace remove mellions",
		"plugin marketplace add " + src,
		"plugin add mellions@mellions",
	}
	if got := stubCalls(t, logs, "codex"); !reflect.DeepEqual(got, want) {
		t.Errorf("codex was given %q, want %q", got, want)
	}
	if strings.Contains(out, "skipped") || strings.Contains(out, "did not complete") {
		t.Errorf("a runtime whose commands exited 0 was reported as not installed:\n%s", out)
	}
}
