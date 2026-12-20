// Mellions Engineer
// Built and maintained by LetA Tech Ltd.
// Contact: leta@letatech.ca

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func dispatchRun(ctx context.Context, cfg *Config, store runStore, run *nativeRun) error {
	if run.Budget <= 0 || math.IsNaN(run.Budget) || math.IsInf(run.Budget, 0) {
		return errors.New("--budget requires a positive finite USD amount")
	}
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR"} {
		if _, set := os.LookupEnv(name); set {
			return fmt.Errorf("unset %s before selecting a worktree", name)
		}
	}
	selectedTree, selectedGit, selectedProfile := run.Worktree, run.GitDir, run.Profile
	var err error
	run.Worktree, err = runDir(run.Worktree)
	if err != nil {
		return fmt.Errorf("--worktree: %w", err)
	}
	top := strings.TrimSpace(gitOut(run.Worktree, "rev-parse", "--show-toplevel"))
	run.GitDir = strings.TrimSpace(gitOut(run.Worktree, "rev-parse", "--absolute-git-dir"))
	if !sameRunDir(top, run.Worktree) || !filepath.IsAbs(run.GitDir) {
		return errors.New("--worktree must name the root of a Git checkout or worktree")
	}
	run.Profile, err = runDir(run.Profile)
	if err != nil {
		return fmt.Errorf("--profile: %w", err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	if run.Resumes != "" && (run.Worktree != selectedTree || run.GitDir != selectedGit || run.Profile != selectedProfile) {
		return errors.New("the recorded worktree or Claude profile now resolves to a different location")
	}
	if sameRunDir(run.Profile, filepath.Join(home, ".claude")) {
		return errors.New("--profile must be separate from the default Claude login directory")
	}
	run.Prompt, err = filepath.Abs(run.Prompt)
	if err != nil {
		return err
	}
	info, err := os.Stat(run.Prompt)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return errors.New("--prompt requires a readable, nonempty instruction file")
	}
	prompt, err := os.Open(run.Prompt)
	if err != nil {
		return err
	}
	defer prompt.Close()

	env, err := claudeRunEnv(cfg, store, run.Profile)
	if err != nil {
		return err
	}
	lock, err := os.OpenFile(run.lockPath(), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	run.ID = newRunID()
	if err := lockWorktree(ctx, store, lock, run.ID); err != nil {
		return err
	}
	for _, session := range cfg.presences().Live() {
		if sameRunDir(treeOf(session.Cwd), run.Worktree) || (session.Runtime == "claude" && session.ID == run.Session) {
			return fmt.Errorf("live %s session %s already holds this worktree or conversation", session.Runtime, session.Short())
		}
	}

	if err := checkClaudeBillingSettings(run.Profile, run.Worktree); err != nil {
		return err
	}
	run.Version, err = checkClaudeRunAuth(ctx, run, env)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(string(store), 0o700); err != nil {
		return err
	}
	info, err = os.Lstat(string(store))
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode().Perm()&0o077 != 0 {
		return errors.New("the Mellions runs directory must be private (mode 0700)")
	}
	if run.Session == "" {
		run.Session = run.ID
	}
	run.Billing = "api-key"
	run.Started = time.Now().UTC()
	run.ActivityAt, run.Activity = run.Started, "dispatch accepted"
	if err := store.write(run); err != nil {
		return err
	}
	self, err := os.Executable()
	if err == nil {
		cmd := exec.Command(self, "run", "_supervise", string(store), run.ID)
		cmd.Dir, cmd.Env = run.Worktree, env
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		cmd.ExtraFiles = []*os.File{lock, prompt}
		err = cmd.Start()
		if err == nil {
			return cmd.Process.Release()
		}
	}
	run.Ended = time.Now().UTC()
	run.Problem = "could not start the detached supervisor"
	return errors.Join(fmt.Errorf("run %s: %w", run.ID, err), store.write(run))
}

// endedRunRelease bounds how long a dispatch waits for a run whose record has
// ended to release the worktree lock.
const endedRunRelease = 5 * time.Second

// lockWorktree takes the worktree lock and stamps it with id. The stamp names
// the holder: a holder whose run has ended is waited for, a holder whose run
// has not ended is checked once more before a refusal, and any other is refused.
func lockWorktree(ctx context.Context, store runStore, lock *os.File, id string) error {
	const inFlight = "this worktree already has a Mellions run in flight"
	deadline := time.Now().Add(endedRunRelease)
	rechecked := false
	for {
		err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			_, err = lock.WriteAt([]byte(id), 0)
			return err
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return err
		}
		stamp := make([]byte, 36)
		if _, err := lock.ReadAt(stamp, 0); err != nil || !runID.Match(stamp) {
			return errors.New(inFlight)
		}
		holder, err := store.read(string(stamp))
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%s: run %s is starting (dispatch in progress)", inFlight, stamp)
		}
		if err != nil {
			return fmt.Errorf("%s: run %s, whose record cannot be read: %w", inFlight, stamp, err)
		}
		pause := 50 * time.Millisecond
		if holder.Ended.IsZero() {
			// Status, list and watch take the lock briefly to probe a run.
			if rechecked {
				return fmt.Errorf("%s: run %s is %s", inFlight, holder.ID, holder.state(true))
			}
			rechecked, pause = true, 20*time.Millisecond
		} else if time.Now().After(deadline) {
			return fmt.Errorf("%s: run %s ended (%s), but a process it started still holds the worktree",
				inFlight, holder.ID, holder.state(false))
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%s: stopped waiting for run %s to release the worktree: %w", inFlight, holder.ID, ctx.Err())
		case <-time.After(pause):
		}
	}
}

func runDir(path string) (string, error) {
	if path == "" {
		return "", errors.New("a directory must be selected explicitly")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	path, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", errors.New("expected a directory")
	}
	return path, nil
}

func sameRunDir(a, b string) bool {
	left, err1 := os.Stat(a)
	right, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(left, right)
}

var alternateBillingEnv = []string{
	"ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_PROFILE",
	"ANTHROPIC_CUSTOM_HEADERS", "CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX",
	"CLAUDE_CODE_USE_FOUNDRY", "CLAUDE_CODE_USE_GATEWAY",
}

func checkClaudeBillingSettings(profile, tree string) error {
	for _, path := range []string{filepath.Join(profile, "settings.json"),
		filepath.Join(tree, ".claude", "settings.json"), filepath.Join(tree, ".claude", "settings.local.json")} {
		raw, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		var settings struct {
			Env          map[string]json.RawMessage
			APIKeyHelper string
		}
		if json.Unmarshal(raw, &settings) != nil {
			return fmt.Errorf("could not verify Claude billing settings in %q", path)
		}
		if settings.APIKeyHelper != "" {
			return fmt.Errorf("apiKeyHelper in %q conflicts with direct ANTHROPIC_API_KEY authentication", path)
		}
		for _, name := range append(slices.Clone(alternateBillingEnv), "ANTHROPIC_API_KEY", "ANTHROPIC_BASE_URL", "CLAUDE_CONFIG_DIR") {
			if _, set := settings.Env[name]; set {
				return fmt.Errorf("%s in %q conflicts with direct ANTHROPIC_API_KEY authentication", name, path)
			}
		}
	}
	return nil
}

func claudeRunEnv(cfg *Config, store runStore, profile string) ([]string, error) {
	if strings.TrimSpace(os.Getenv("ANTHROPIC_API_KEY")) == "" {
		return nil, errors.New("export the linked Console workspace ANTHROPIC_API_KEY before dispatch or resume")
	}
	for _, name := range alternateBillingEnv {
		value := os.Getenv(name)
		if value != "" && !(strings.HasPrefix(name, "CLAUDE_CODE_USE_") && (value == "0" || value == "false")) {
			return nil, fmt.Errorf("%s conflicts with direct Anthropic API authentication", name)
		}
	}
	switch os.Getenv("ANTHROPIC_BASE_URL") {
	case "", "https://api.anthropic.com", "https://api.anthropic.com/":
	default:
		return nil, errors.New("ANTHROPIC_BASE_URL must use the direct Anthropic API")
	}
	cfgPath, err := filepath.Abs(cfg.path)
	if err != nil {
		return nil, err
	}
	env := os.Environ()
	env = slices.DeleteFunc(env, func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		switch name {
		case "CLAUDECODE", "CLAUDE_PID", "CLAUDE_CODE_SESSION_ID", "CODEX_SESSION_ID",
			"MELLIONS_DEADLINE", "MELLIONS_HOME", "MELLIONS_CONFIG", "CLAUDE_CONFIG_DIR":
			return true
		}
		return false
	})
	return append(env, "CLAUDE_CONFIG_DIR="+profile, "MELLIONS_HOME="+filepath.Dir(string(store)), "MELLIONS_CONFIG="+cfgPath), nil
}

var claudeVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+`)

func checkClaudeRunAuth(ctx context.Context, run *nativeRun, env []string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	version := exec.CommandContext(ctx, "claude", "--version")
	version.Dir, version.Env, version.WaitDelay = run.Worktree, env, time.Second
	raw, err := version.Output()
	if err != nil {
		return "", errors.New("could not read the installed Claude Code version")
	}
	release := claudeVersion.FindString(strings.TrimSpace(string(raw)))
	var major, minor, patch int
	if _, err := fmt.Sscanf(release, "%d.%d.%d", &major, &minor, &patch); err != nil ||
		major < 2 || (major == 2 && (minor == 0 || (minor == 1 && patch < 259))) {
		return "", errors.New("headless runs require Claude Code 2.1.259 or later")
	}

	auth := exec.CommandContext(ctx, "claude", "auth", "status", "--json")
	auth.Dir, auth.Env, auth.WaitDelay = run.Worktree, env, time.Second
	raw, err = auth.Output()
	var status struct {
		LoggedIn        bool
		AuthMethod      string
		APIProvider     string
		APIKeySource    string
		ConfigDirectory string
	}
	if err != nil || json.Unmarshal(raw, &status) != nil || !status.LoggedIn ||
		status.AuthMethod != "api_key" || status.APIProvider != "firstParty" ||
		status.APIKeySource != "ANTHROPIC_API_KEY" || !sameRunDir(status.ConfigDirectory, run.Profile) {
		return "", errors.New("Claude auth status did not confirm the selected profile and direct ANTHROPIC_API_KEY authentication")
	}
	return release, nil
}

func superviseRun(store runStore, id string) error {
	run, err := store.read(id)
	if err != nil {
		return err
	}
	syscall.CloseOnExec(3)
	syscall.CloseOnExec(4)
	lock, prompt := os.NewFile(3, "worktree lock"), os.NewFile(4, "instruction file")
	defer lock.Close()
	defer prompt.Close()
	stamp := make([]byte, len(id))
	if _, err := prompt.Stat(); err != nil {
		return err
	}
	if _, err := lock.ReadAt(stamp, 0); err != nil || string(stamp) != id || run.PID != 0 || !run.Ended.IsZero() {
		return errors.New("invalid supervisor handoff")
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return err
	}

	sessionFlag := "--session-id"
	if run.Resumes != "" {
		sessionFlag = "--resume"
	}
	cmd := exec.Command("claude", "-p", "--output-format", "stream-json", "--verbose", "--permission-prompts", "none",
		"--settings", `{"permissions":{"disableBypassPermissionsMode":"disable"}}`, "--max-budget-usd", strconv.FormatFloat(run.Budget, 'f', -1, 64), sessionFlag, run.Session)
	cmd.Dir, cmd.Stdin, cmd.WaitDelay = run.Worktree, prompt, 2*time.Second
	// Claude retains the worktree lock if the supervisor dies before Claude exits.
	cmd.ExtraFiles = []*os.File{lock}
	reader, writer := io.Pipe()
	defer reader.Close()
	cmd.Stdout = writer
	if err := cmd.Start(); err != nil {
		run.Ended, run.Problem = time.Now().UTC(), "could not start Claude Code"
		return store.write(&run)
	}
	run.PID = cmd.Process.Pid
	startErr := store.write(&run)
	eventsDone := make(chan error, 1)
	go func() {
		eventsDone <- followRunEvents(reader, &run, store, cmd.Process)
	}()
	waitErr := cmd.Wait()
	writer.Close()
	eventsErr := <-eventsDone

	run.Ended = time.Now().UTC()
	if status, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		run.Signal = status.Signal().String()
	} else if code := cmd.ProcessState.ExitCode(); code >= 0 {
		run.ExitCode = &code
	}
	if run.Problem == "" && (startErr != nil || eventsErr != nil || errors.Is(waitErr, exec.ErrWaitDelay)) {
		run.Problem = "Claude event observation ended with an error"
	}
	return store.write(&run)
}

func followRunEvents(src io.Reader, run *nativeRun, store runStore, process *os.Process) error {
	reader := bufio.NewReaderSize(src, 1<<20)
	var writeErr error
	for {
		line, err := reader.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			// Ignore oversized records while continuing to drain the native stream.
			for errors.Is(err, bufio.ErrBufferFull) {
				_, err = reader.ReadSlice('\n')
			}
		} else if run.observe(line) {
			if run.Problem != "" {
				_ = process.Signal(syscall.SIGTERM)
			}
			if err := store.write(run); err != nil {
				writeErr = err
			}
		}
		if errors.Is(err, io.EOF) {
			return writeErr
		}
		if err != nil {
			return err
		}
	}
}
