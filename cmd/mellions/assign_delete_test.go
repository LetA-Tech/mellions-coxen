// Mellions Engineer
// Built and maintained by LetA Tech Ltd.
// Contact: leta@letatech.ca

package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/LetA-Tech/mellions-coxen/internal/assignment"
)

// The verbs a session types delete the finished lane's folder, against a
// tracker that answers "no pull request".
func TestAssignCloseAbandonAndSweepDeleteTheFolder(t *testing.T) {
	// What else runs on this machine is not what is tested: the listing shows
	// this process and nothing in a lane.
	storeHook = func(s *assignment.Store) {
		s.ListOpen = func() ([]assignment.OpenFile, error) {
			wd, _ := os.Getwd()
			return []assignment.OpenFile{{PID: os.Getpid(), Command: "test", Path: wd}}, nil
		}
	}
	t.Cleanup(func() { storeHook = nil })
	bin, home := t.TempDir(), t.TempDir()
	// One lane's branch has a merged pull request; everything else has none.
	gh := "#!/bin/sh\n" +
		"case \"$1\" in\n" +
		"api) echo '[]' ;;\n" +
		"pr) case \"$*\" in\n" +
		"*\"--head mellions/later \"*) echo '[{\"number\":7,\"state\":\"MERGED\",\"mergedAt\":\"2026-08-28T19:54:26Z\"}]' ;;\n" +
		"*) echo '[]' ;; esac ;;\n" +
		"*) echo \"unexpected: $*\" >&2; exit 1 ;;\n" +
		"esac\n"
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(gh), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	root := filepath.Join(home, "assignments")
	cfg := filepath.Join(home, "config.json")
	if err := os.WriteFile(cfg, []byte(`{"owner":"example-org","assignments_root":`+strconv.Quote(root)+
		`,"report_root":`+strconv.Quote(home)+`}`), 0o644); err != nil {
		t.Fatal(err)
	}
	store, _, err := assignStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	repo := claimRepo(t)
	open := func(id string) {
		t.Helper()
		if _, err := store.Open(assignment.OpenOptions{ID: id, Repo: "probe-repo", Source: repo,
			Objective: "the work", Because: "the owner asked for it"}); err != nil {
			t.Fatalf("Open %s: %v", id, err)
		}
		if err := store.Handoff(id, "where it stands"); err != nil {
			t.Fatalf("Handoff %s: %v", id, err)
		}
	}
	gone := func(id string) {
		t.Helper()
		if _, err := os.Lstat(filepath.Join(root, id)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s's folder survived: %v", id, err)
		}
	}
	ctx := context.Background()

	open("closed")
	if err := cmdAssign(ctx, []string{"close", "-config", cfg, "closed"}); err != nil {
		t.Fatalf("close: %v", err)
	}
	gone("closed")

	open("dropped")
	if err := cmdAssign(ctx, []string{"abandon", "-config", cfg, "-discarding", "superseded", "dropped"}); err != nil {
		t.Fatalf("abandon: %v", err)
	}
	gone("dropped")

	open("earlier")
	if err := store.Close("earlier"); err != nil {
		t.Fatal(err)
	}
	open("later")

	// The preview counts the folder of the lane it would close as well as the
	// one already closed, and deletes neither.
	out := captureStdout(t, func() {
		if err := cmdAssign(ctx, []string{"sweep", "-config", cfg}); err != nil {
			t.Errorf("dry run: %v", err)
		}
	})
	if !strings.Contains(out, "A dry run: 1 closable;") || !strings.Contains(out, "would delete 2 folder(s)") {
		t.Errorf("the dry run's summary does not count both folders:\n%s", out)
	}
	for _, id := range []string{"earlier", "later"} {
		if _, err := os.Lstat(filepath.Join(root, id)); err != nil {
			t.Errorf("the dry run deleted %s: %v", id, err)
		}
	}

	out = captureStdout(t, func() {
		if err := cmdAssign(ctx, []string{"sweep", "-config", cfg, "-apply"}); err != nil {
			t.Errorf("sweep: %v", err)
		}
	})
	if !strings.Contains(out, "1 closed") || !strings.Contains(out, "2 folder(s) deleted") {
		t.Errorf("the apply's summary: %s", out)
	}
	gone("earlier")
	gone("later")
}
