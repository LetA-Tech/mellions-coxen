// Mellions Engineer
// Built and maintained by LetA Tech Ltd.
// Contact: leta@letatech.ca

package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/LetA-Tech/mellions-coxen/internal/durable"
)

type nativeRun struct {
	ID         string        `json:"id"`
	Session    string        `json:"session_id"`
	Resumes    string        `json:"resumes_run,omitempty"`
	Worktree   string        `json:"worktree"`
	GitDir     string        `json:"git_dir"`
	Profile    string        `json:"profile"`
	Prompt     string        `json:"prompt_file"`
	Version    string        `json:"claude_version"`
	Billing    string        `json:"billing"`
	Budget     float64       `json:"budget_usd"`
	Started    time.Time     `json:"started_at"`
	Ended      time.Time     `json:"ended_at,omitzero"`
	Activity   string        `json:"activity"`
	ActivityAt time.Time     `json:"activity_at"`
	PID        int           `json:"pid,omitempty"`
	Confirmed  bool          `json:"session_observed"`
	ExitCode   *int          `json:"exit_code,omitempty"`
	Signal     string        `json:"signal,omitempty"`
	Problem    string        `json:"problem,omitempty"`
	Result     *nativeResult `json:"result,omitempty"`
}

type runStore string

var runID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func newRunID() string {
	var b [16]byte
	rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func (s runStore) path(id string) string { return filepath.Join(string(s), id+".json") }

func (s runStore) read(id string) (nativeRun, error) {
	var run nativeRun
	if !runID.MatchString(id) {
		return run, errors.New("expected a complete run ID from mellions run list")
	}
	raw, err := os.ReadFile(s.path(id))
	if err != nil {
		return run, err
	}
	if err := json.Unmarshal(raw, &run); err != nil {
		return run, err
	}
	if run.ID != id || !runID.MatchString(run.Session) {
		return run, errors.New("run record has an invalid identity")
	}
	return run, nil
}

func (s runStore) write(run *nativeRun) error {
	raw, err := json.Marshal(run)
	if err != nil {
		return err
	}
	return durable.Write(s.path(run.ID), append(raw, '\n'), 0o600)
}

func (run nativeRun) lockPath() string { return filepath.Join(run.GitDir, "mellions-run.lock") }

func (run nativeRun) holdsLock() (bool, error) {
	f, err := os.Open(run.lockPath())
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer f.Close()
	stamp := make([]byte, len(run.ID))
	n, err := f.ReadAt(stamp, 0)
	if n != len(stamp) || string(stamp) != run.ID {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == nil {
		return false, nil
	}
	if !errors.Is(err, syscall.EWOULDBLOCK) {
		return false, err
	}
	// The lock may now belong to a newer invocation.
	n, err = f.ReadAt(stamp, 0)
	return err == nil && n == len(stamp) && string(stamp) == run.ID, err
}

func (s runStore) snapshot(id string) (nativeRun, string, error) {
	run, err := s.read(id)
	if err != nil || !run.Ended.IsZero() {
		return run, run.state(false), err
	}
	active, err := run.holdsLock()
	if err != nil {
		return run, "", err
	}
	if !active {
		run, err = s.read(id)
	}
	return run, run.state(active), err
}

func (s runStore) list() error {
	entries, err := os.ReadDir(string(s))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	type line struct {
		start time.Time
		text  string
	}
	var lines []line
	for _, ent := range entries {
		id, ok := strings.CutSuffix(ent.Name(), ".json")
		if !ok || !runID.MatchString(id) {
			continue
		}
		run, state, err := s.snapshot(id)
		if err != nil {
			return err
		}
		lines = append(lines, line{run.Started, run.summary(state)})
	}
	sort.Slice(lines, func(i, j int) bool { return lines[i].start.After(lines[j].start) })
	for _, line := range lines {
		fmt.Println(line.text)
	}
	return nil
}

func (run nativeRun) state(active bool) string {
	switch {
	case run.Ended.IsZero() && active && run.PID == 0:
		return "starting"
	case run.Ended.IsZero() && active:
		return "running"
	case run.Ended.IsZero():
		return "interrupted"
	case run.Problem != "":
		return "failed"
	case run.Signal != "":
		return "interrupted"
	case run.Result != nil && run.Result.Kind == "budget limit":
		return "budget-limited"
	case run.ExitCode == nil || *run.ExitCode != 0:
		return "failed"
	case run.Result == nil:
		return "interrupted"
	case run.Result.Kind != "success":
		return "failed"
	default:
		return "finished"
	}
}

func (run nativeRun) outcome() string {
	if run.Signal != "" {
		return "signal " + run.Signal
	}
	if run.ExitCode != nil {
		return fmt.Sprintf("exit %d", *run.ExitCode)
	}
	return "unavailable"
}

func (run nativeRun) summary(state string) string {
	cost := "cost unknown"
	if run.Result != nil && run.Result.Cost != nil {
		cost = fmt.Sprintf("reported $%.4f", *run.Result.Cost)
	}
	end, elapsed := run.Ended, ""
	if end.IsZero() {
		if state == "interrupted" {
			end, elapsed = run.ActivityAt, "at least "
		} else {
			end = time.Now()
		}
	}
	return fmt.Sprintf("%s  %s  claude/%s  %q  %s%s  %s  %s %s",
		run.ID, state, run.Billing, run.Worktree, elapsed, end.Sub(run.Started).Round(time.Second),
		cost, run.ActivityAt.Local().Format("15:04:05"), run.Activity)
}
