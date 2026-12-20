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
	"testing"

	"github.com/LetA-Tech/mellions-coxen/internal/assignment"
)

// The verbs a session types delete the finished lane's folder, against a
// tracker that answers "no pull request".
func TestAssignCloseAbandonAndSweepDeleteTheFolder(t *testing.T) {
	bin, home := t.TempDir(), t.TempDir()
	gh := "#!/bin/sh\ncase \"$1 $2\" in \"pr list\") echo '[]' ;; *) echo \"unexpected: $*\" >&2; exit 1 ;; esac\n"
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
	if err := cmdAssign(ctx, []string{"sweep", "-config", cfg, "-apply"}); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	gone("earlier")
}
