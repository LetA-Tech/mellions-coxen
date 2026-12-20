// Mellions Engineer
// Built and maintained by LetA Tech Ltd.
// Contact: leta@letatech.ca

package assignment

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LetA-Tech/mellions-coxen/internal/claim"
)

func put(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// lane is one finished lane and what surrounds it.
type lane struct {
	s      *Store
	tr     *fakeTracker
	a      *Assignment
	repo   string // the source checkout
	dir    string // the lane's folder
	remote string // a bare repository outside the folder
}

func newLane(t *testing.T) *lane {
	t.Helper()
	repo := realRepo(t)
	s := newStore(t)
	a := handedOff(t, s, "l-1", "rates-service", repo, "Done.")
	remote := filepath.Join(t.TempDir(), "remote.git")
	gitIn(t, repo, "clone", "-q", "--bare", repo, remote)
	return &lane{s: s, tr: trackerOf(t, s), a: a, repo: repo, dir: s.dir("l-1"), remote: remote}
}

func (l *lane) close(t *testing.T) {
	t.Helper()
	if err := l.s.Close("l-1"); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

// clone is a clean clone in the lane's scratch with everything on its remote.
func (l *lane) clone(t *testing.T) string {
	t.Helper()
	c := filepath.Join(l.dir, "scratch", "clone")
	gitIn(t, l.repo, "clone", "-q", l.remote, c)
	return c
}

// editRecord changes the lane's record on disk, as an older version left it.
func editRecord(t *testing.T, l *lane, edit func(map[string]any)) {
	t.Helper()
	p := filepath.Join(l.dir, "assignment.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	edit(m)
	raw, err = json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	put(t, p, string(raw))
}

// quietHost lists this process and nothing in any lane, whatever else runs on
// the machine the tests run on.
func quietHost() ([]OpenFile, error) {
	wd, _ := os.Getwd()
	return []OpenFile{{os.Getpid(), "test", wd}}, nil
}

// working starts a process whose working directory is dir and returns it.
func working(t *testing.T, dir string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command("sleep", "120")
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	return cmd
}

// holdOpen starts a process working in dir and has the store's listing show it,
// so what a test finds does not depend on what else runs on the host.
func holdOpen(t *testing.T, s *Store, dir string) (stop func()) {
	t.Helper()
	cmd, live, prev := working(t, dir), true, s.ListOpen
	s.ListOpen = func() ([]OpenFile, error) {
		paths, err := prev()
		if live {
			paths = append(paths, OpenFile{cmd.Process.Pid, "sleep", resolvePath(dir)})
		}
		return paths, err
	}
	return func() { live = false; cmd.Process.Kill(); cmd.Wait() }
}

func TestRemoveDeletesAFinishedLanesFolderAndKeepsTheBranch(t *testing.T) {
	l := newLane(t)
	l.tr.prs[l.a.Branch] = []claim.PullRequest{{Number: 4, State: "MERGED"}}
	l.close(t)

	// Everything here can be had again from somewhere else, or was never work
	// in a repository.
	scratch := filepath.Join(l.dir, "scratch")
	put(t, filepath.Join(scratch, "gate.log"), "ok\n")
	put(t, filepath.Join(scratch, "arm", "main.go"), "package main // mutated\n")
	put(t, filepath.Join(scratch, "modcache", "m@v1", "go.mod"), "module m\n")
	if err := os.Chmod(filepath.Join(scratch, "modcache", "m@v1"), 0o555); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside")
	put(t, filepath.Join(outside, "keep.txt"), "not the lane's\n")
	if err := os.Symlink(outside, filepath.Join(scratch, "link")); err != nil {
		t.Fatal(err)
	}
	l.clone(t)
	arm := filepath.Join(scratch, "worktree-arm")
	gitIn(t, l.repo, "worktree", "add", "-q", "--detach", arm)
	// git may record the pointer back to a worktree as a relative path.
	gitIn(t, l.repo, "-c", "worktree.useRelativePaths=true", "worktree", "add", "-q", "--detach",
		filepath.Join(scratch, "worktree-relative"))

	kept, err := l.s.Remove(context.Background(), "l-1", false)
	if err != nil || kept != "" {
		t.Fatalf("dry run: kept %q, %v; want nothing holding the folder", kept, err)
	}
	for _, p := range []string{filepath.Join(l.dir, "assignment.json"), filepath.Join(scratch, "gate.log"), arm} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("a dry run removed %s: %v", p, err)
		}
	}

	kept, err = l.s.Remove(context.Background(), "l-1", true)
	if err != nil || kept != "" {
		t.Fatalf("apply: kept %q, %v; want the folder gone", kept, err)
	}
	if _, err := os.Lstat(l.dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the lane's folder survived: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outside, "keep.txt")); err != nil {
		t.Errorf("a symlink in the lane was followed: %v", err)
	}
	gitIn(t, l.repo, "rev-parse", "--verify", "--quiet", "refs/heads/"+l.a.Branch)
	if list := gitIn(t, l.repo, "worktree", "list"); strings.Contains(list, "worktree-arm") || strings.Contains(list, "worktree-relative") {
		t.Errorf("the source still registers a worktree the folder held:\n%s", list)
	}

	// Every reader of the store reads it as a lane that is not there.
	if _, err := l.s.Get("l-1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get: %v, want ErrNotFound", err)
	}
	if err := l.s.Record("l-1", "note", "late"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Record: %v, want ErrNotFound", err)
	}
	if all, damaged, err := l.s.ListWithDamage(true); err != nil || len(all)+len(damaged) != 0 {
		t.Errorf("ListWithDamage: %d listed, %v damaged, %v", len(all), damaged, err)
	}
	if sw := mustSweep(t, l.s, SweepOptions{Apply: true, PullRequests: l.tr.PullRequests}); len(sw) != 0 {
		t.Errorf("sweep still reads a deleted lane: %+v", sw)
	}
	_, err = l.s.Open(OpenOptions{ID: "l-1", Repo: "rates-service", Source: l.repo, Objective: "o", Because: "asked"})
	if err == nil || !strings.Contains(err.Error(), "branch kept") {
		t.Errorf("reopening the id: %v, want a refusal saying a finished lane keeps its branch", err)
	}
}

// Each row is one reason a finished lane's folder stays. before arranges it
// while the lane is open to closing, after once it is closed.
func TestRemoveKeepsAFolderItMustNot(t *testing.T) {
	cases := []struct {
		name          string
		want          string
		before, after func(t *testing.T, l *lane)
	}{
		{name: "open pull request", want: "pull request #5 is open", after: func(t *testing.T, l *lane) {
			l.tr.prs[l.a.Branch] = []claim.PullRequest{{Number: 4, State: "MERGED"}, {Number: 5, State: "OPEN"}}
		}},
		{name: "pull request closed unmerged", want: "pull request #5 closed without merging", after: func(t *testing.T, l *lane) {
			l.tr.prs[l.a.Branch] = []claim.PullRequest{{Number: 4, State: "MERGED"}, {Number: 5, State: "CLOSED"}}
		}},
		{name: "tracker unreadable", want: "cannot be read: gh: HTTP 502", after: func(t *testing.T, l *lane) {
			l.tr.fail = errors.New("gh: HTTP 502")
		}},
		{name: "no tracker", want: "no tracker is configured", after: func(t *testing.T, l *lane) {
			l.s.Tracker = nil
		}},
		{name: "claimed pull request on another branch", want: "pull request #9 is open", before: func(t *testing.T, l *lane) {
			l.tr.prs["someone-else"] = []claim.PullRequest{{Number: 9, State: "OPEN"}}
			if err := l.s.ClaimPullRequest(context.Background(), "l-1", "9"); err != nil {
				t.Fatal(err)
			}
			if err := l.s.ClaimPullRequest(context.Background(), "l-1", "10"); err != nil {
				t.Fatal(err)
			}
			l.tr.prs["another"] = []claim.PullRequest{{Number: 10, State: "MERGED"}}
		}},
		{name: "pull request from a branch the worktree switched to", want: "pull request #6 is open", before: func(t *testing.T, l *lane) {
			gitIn(t, l.a.Worktree, "checkout", "-q", "-b", "renamed-for-review")
			l.tr.prs["renamed-for-review"] = []claim.PullRequest{{Number: 6, State: "OPEN"}}
		}},
		{name: "pull request opened from a name the branch was pushed under", want: "pull request #11 is open", before: func(t *testing.T, l *lane) {
			commitIn(t, l.a.Worktree, "work.go")
			gitIn(t, l.a.Worktree, "push", "-q", l.remote, "HEAD:review/rename")
			l.tr.commits[gitIn(t, l.a.Worktree, "rev-parse", "HEAD")] = []claim.PullRequest{{Number: 11, State: "OPEN"}}
		}},
		{name: "pull request closed unmerged under a name the branch was pushed under", want: "pull request #12 closed without merging", before: func(t *testing.T, l *lane) {
			commitIn(t, l.a.Worktree, "work.go")
			l.tr.commits[gitIn(t, l.a.Worktree, "rev-parse", "HEAD")] = []claim.PullRequest{{Number: 12, State: "CLOSED"}}
		}},
		{name: "tip never pushed, an earlier commit in an open pull request", want: "pull request #13 is open", before: func(t *testing.T, l *lane) {
			gitIn(t, l.repo, "remote", "add", "origin", l.remote)
			commitIn(t, l.a.Worktree, "pushed.go")
			gitIn(t, l.a.Worktree, "push", "-q", "origin", "HEAD:review/x")
			l.tr.commits[gitIn(t, l.a.Worktree, "rev-parse", "HEAD")] = []claim.PullRequest{{Number: 13, State: "OPEN"}}
			commitIn(t, l.a.Worktree, "local-only.go")
		}},
		{name: "commits whose pull requests cannot be read", want: "cannot be read: gh: HTTP 502", before: func(t *testing.T, l *lane) {
			commitIn(t, l.a.Worktree, "work.go")
		}, after: func(t *testing.T, l *lane) {
			l.tr.failCommits = errors.New("gh: HTTP 502")
		}},
		{name: "commits that cannot be found", want: "its commits cannot be found", before: func(t *testing.T, l *lane) {
			commitIn(t, l.a.Worktree, "work.go")
		}, after: func(t *testing.T, l *lane) {
			// A lane from before tips were recorded, whose branch has since gone.
			editRecord(t, l, func(m map[string]any) { delete(m, "tips") })
			gitIn(t, l.repo, "branch", "-q", "-D", l.a.Branch)
		}},
		{name: "branch deleted after close, its tip recorded", want: "pull request #15 is open", before: func(t *testing.T, l *lane) {
			commitIn(t, l.a.Worktree, "work.go")
			gitIn(t, l.a.Worktree, "push", "-q", l.remote, "HEAD:review/gone")
			l.tr.commits[gitIn(t, l.a.Worktree, "rev-parse", "HEAD")] = []claim.PullRequest{{Number: 15, State: "OPEN"}}
		}, after: func(t *testing.T, l *lane) {
			gitIn(t, l.repo, "branch", "-q", "-D", l.a.Branch)
		}},
		{name: "lane closed before commits were recorded", want: "pull request #14 is open", before: func(t *testing.T, l *lane) {
			commitIn(t, l.a.Worktree, "work.go")
			gitIn(t, l.a.Worktree, "push", "-q", l.remote, "HEAD:review/old")
			l.tr.commits[gitIn(t, l.a.Worktree, "rev-parse", "HEAD")] = []claim.PullRequest{{Number: 14, State: "OPEN"}}
		}, after: func(t *testing.T, l *lane) {
			editRecord(t, l, func(m map[string]any) {
				delete(m, "tips")
				delete(m, "claimed")
				delete(m, "tree_branch")
			})
		}},
		{name: "locked worktree whose path is gone", want: "the locked checkout", after: func(t *testing.T, l *lane) {
			c, wt := l.clone(t), filepath.Join(t.TempDir(), "wt")
			gitIn(t, c, "worktree", "add", "-q", "-b", "away", wt)
			gitIn(t, c, "worktree", "lock", wt)
			if err := os.RemoveAll(wt); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "uncommitted change in a repository inside", want: "uncommitted changes", after: func(t *testing.T, l *lane) {
			put(t, filepath.Join(l.clone(t), "main.go"), "package main // edited\n")
		}},
		{name: "untracked file the repository hides from status", want: "uncommitted changes", after: func(t *testing.T, l *lane) {
			c := l.clone(t)
			gitIn(t, c, "config", "status.showUntrackedFiles", "no")
			put(t, filepath.Join(c, "new.go"), "package main\n")
		}},
		{name: "unpushed commit", want: "exists on no remote", after: func(t *testing.T, l *lane) {
			commitIn(t, l.clone(t), "only-here")
		}},
		{name: "stash", want: "exists on no remote", after: func(t *testing.T, l *lane) {
			c := l.clone(t)
			put(t, filepath.Join(c, "main.go"), "package main // stashed\n")
			gitIn(t, c, "stash", "-q")
		}},
		{name: "commit only the reflog holds", want: "exists on no remote", after: func(t *testing.T, l *lane) {
			c := l.clone(t)
			commitIn(t, c, "reset-away")
			gitIn(t, c, "reset", "-q", "--hard", "HEAD~1")
		}},
		{name: "remote that is gone", want: "exists on no remote", after: func(t *testing.T, l *lane) {
			l.clone(t)
			if err := os.RemoveAll(l.remote); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "bare repository holding the only copy", want: "exists on no remote", after: func(t *testing.T, l *lane) {
			c := l.clone(t)
			commitIn(t, c, "pushed-in-lane")
			bare := filepath.Join(l.dir, "scratch", "origin.git")
			gitIn(t, l.repo, "clone", "-q", "--bare", l.remote, bare)
			gitIn(t, bare, "remote", "remove", "origin")
			gitIn(t, c, "push", "-q", bare, "HEAD:main")
			if err := os.RemoveAll(c); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "detached commit in a linked worktree", want: "which no branch holds", after: func(t *testing.T, l *lane) {
			arm := filepath.Join(l.dir, "scratch", "arm")
			gitIn(t, l.repo, "worktree", "add", "-q", "--detach", arm)
			commitIn(t, arm, "detached")
		}},
		{name: "locked worktree", want: "is locked", after: func(t *testing.T, l *lane) {
			arm := filepath.Join(l.dir, "scratch", "arm")
			gitIn(t, l.repo, "worktree", "add", "-q", "--detach", arm)
			gitIn(t, l.repo, "worktree", "lock", arm)
		}},
		{name: "another checkout depends on a repository inside", want: "depends on the repository", after: func(t *testing.T, l *lane) {
			gitIn(t, l.clone(t), "worktree", "add", "-q", "-b", "elsewhere", filepath.Join(t.TempDir(), "wt"))
		}},
		{name: "another lane works from a repository inside", want: "lane l-2 works from", after: func(t *testing.T, l *lane) {
			c := l.clone(t)
			// A lane cut from the clone whose tree has since been removed: only
			// its record still names the clone.
			b := mustOpen(t, l.s, OpenOptions{ID: "l-2", Repo: "rates-service", Source: c, Objective: "o", Because: "asked"})
			gitIn(t, c, "worktree", "remove", "--force", b.Worktree)
			gitIn(t, c, "branch", "-q", "-D", b.Branch)
		}},
		{name: "git bundle", want: "git bundle", after: func(t *testing.T, l *lane) {
			gitIn(t, l.repo, "bundle", "create", "-q", filepath.Join(l.dir, "scratch", "work.bundle"), "HEAD")
		}},
		{name: "process working inside", want: "is working inside it", after: func(t *testing.T, l *lane) {
			holdOpen(t, l.s, filepath.Join(l.dir, "scratch"))
		}},
		{name: "damaged repository", want: "cannot be read", after: func(t *testing.T, l *lane) {
			put(t, filepath.Join(l.dir, "scratch", "salvage", ".git", "objects", "pack", "p.pack"), "PACK")
		}},
		{name: "directory that cannot be read", want: "cannot all be read", after: func(t *testing.T, l *lane) {
			if os.Getuid() == 0 {
				t.Skip("root reads every directory")
			}
			d := filepath.Join(l.dir, "scratch", "locked")
			put(t, filepath.Join(d, "x"), "x")
			if err := os.Chmod(d, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.Chmod(d, 0o755) })
		}},
		{name: "claim not released", want: "claim is still on the tracker", before: func(t *testing.T, l *lane) {
			if err := l.s.ClaimPullRequest(context.Background(), "l-1", "9"); err != nil {
				t.Fatal(err)
			}
			l.tr.prs["x"] = []claim.PullRequest{{Number: 9, State: "MERGED"}}
			l.tr.fail = errors.New("gh: HTTP 403")
		}, after: func(t *testing.T, l *lane) {
			l.tr.fail = nil
		}},
		{name: "folder that is a symlink", want: "not a directory of its own", after: func(t *testing.T, l *lane) {
			moved := filepath.Join(t.TempDir(), "moved")
			if err := os.Rename(l.dir, moved); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(moved, l.dir); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "record naming another lane", want: "names another lane", after: func(t *testing.T, l *lane) {
			p := filepath.Join(l.dir, "assignment.json")
			raw, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			put(t, p, strings.Replace(string(raw), `"id": "l-1"`, `"id": ""`, 1))
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := newLane(t)
			if c.before != nil {
				c.before(t, l)
			}
			l.close(t)
			if c.after != nil {
				c.after(t, l)
			}
			for _, apply := range []bool{false, true} {
				kept, err := l.s.Remove(context.Background(), "l-1", apply)
				if err != nil {
					t.Fatalf("apply=%v: %v", apply, err)
				}
				if !strings.Contains(kept, c.want) {
					t.Errorf("apply=%v: kept %q, want a reason containing %q", apply, kept, c.want)
				}
			}
			if _, err := os.Stat(filepath.Join(l.dir, "assignment.json")); err != nil {
				t.Errorf("the folder was deleted: %v", err)
			}
		})
	}
}

func TestRemoveNeverTouchesAnUnfinishedLane(t *testing.T) {
	l := newLane(t)
	for _, state := range []string{StateHandedOff, StateActive, StateBlocked, StateSuspended} {
		if err := l.s.SetState("l-1", state); err != nil {
			t.Fatal(err)
		}
		kept, err := l.s.Remove(context.Background(), "l-1", true)
		if err != nil || !strings.Contains(kept, "not finished") {
			t.Errorf("%s: kept %q, %v", state, kept, err)
		}
		if _, err := os.Stat(l.a.Worktree); err != nil {
			t.Fatalf("%s: the worktree is gone: %v", state, err)
		}
	}
}

// An adopted tree is never removed, wherever it is.
func TestRemoveKeepsAnAdoptedTreeInsideTheFolder(t *testing.T) {
	repo := realRepo(t)
	s := newStore(t)
	tree := filepath.Join(s.dir("ad-1"), "mine")
	gitIn(t, repo, "worktree", "add", "-q", "-b", "mine", tree)
	mustOpen(t, s, OpenOptions{ID: "ad-1", Repo: "rates-service", Source: repo, Worktree: tree, Objective: "o", Because: "asked"})
	if err := s.Handoff("ad-1", "done"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close("ad-1"); err != nil {
		t.Fatal(err)
	}
	kept, err := s.Remove(context.Background(), "ad-1", true)
	if err != nil || !strings.Contains(kept, "adopted") {
		t.Errorf("kept %q, %v; want the adopted tree named", kept, err)
	}
	if _, err := os.Stat(tree); err != nil {
		t.Errorf("the adopted tree is gone: %v", err)
	}
}

// The worktree a lane cut goes at close, except over something removing it
// would destroy that the unsaved-work check does not count.
func TestCloseLeavesAWorktreeRemovalWouldDamage(t *testing.T) {
	cases := []struct {
		name, want string
		arrange    func(t *testing.T, l *lane) (release func())
	}{
		{"ignored clone with a commit of its own", "exists on no remote", func(t *testing.T, l *lane) func() {
			put(t, filepath.Join(l.repo, ".git", "info", "exclude"), "vendor/\n")
			c := filepath.Join(l.a.Worktree, "vendor", "clone")
			gitIn(t, l.repo, "clone", "-q", l.remote, c)
			commitIn(t, c, "only-here")
			return func() { gitIn(t, c, "push", "-q", "origin", "HEAD:kept") }
		}},
		{"detached commit", "which no branch holds", func(t *testing.T, l *lane) func() {
			gitIn(t, l.a.Worktree, "checkout", "-q", "--detach")
			commitIn(t, l.a.Worktree, "detached")
			return func() { gitIn(t, l.a.Worktree, "branch", "rescued") }
		}},
		{"submodule commit on a branch of its own", "the submodule at", func(t *testing.T, l *lane) func() {
			gitIn(t, l.a.Worktree, "-c", "protocol.file.allow=always", "submodule", "add", "-q", l.remote, "dep")
			gitIn(t, l.a.Worktree, "commit", "-q", "-m", "add dep")
			dep := filepath.Join(l.a.Worktree, "dep")
			commitIn(t, dep, "only-here")
			gitIn(t, l.a.Worktree, "commit", "-q", "-a", "-m", "move dep")
			return func() { gitIn(t, dep, "push", "-q", "origin", "HEAD:kept") }
		}},
		{"process working in it", "is working inside it", func(t *testing.T, l *lane) func() {
			return holdOpen(t, l.s, l.a.Worktree)
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := newLane(t)
			release := c.arrange(t, l)
			l.close(t)
			if _, err := os.Stat(filepath.Join(l.a.Worktree, "main.go")); err != nil {
				t.Fatalf("close removed the worktree: %v", err)
			}
			kept, err := l.s.Remove(context.Background(), "l-1", true)
			if err != nil || !strings.Contains(kept, c.want) {
				t.Errorf("kept %q, %v; want %q", kept, err, c.want)
			}
			// Once nothing holds it, the worktree and the folder both go.
			release()
			kept, err = l.s.Remove(context.Background(), "l-1", true)
			if err != nil || kept != "" {
				t.Fatalf("after release: kept %q, %v", kept, err)
			}
			if _, err := os.Lstat(l.dir); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("the folder survived: %v", err)
			}
			if list := gitIn(t, l.repo, "worktree", "list"); strings.Contains(list, l.a.Worktree) {
				t.Errorf("the worktree is still registered:\n%s", list)
			}
		})
	}
}

// The sweep deletes the folders of lanes closed before it, and of those it
// closes, and names why it keeps the rest.
func TestSweepDeletesFinishedFolders(t *testing.T) {
	repo := realRepo(t)
	s := newStore(t)
	tr := trackerOf(t, s)
	old := handedOff(t, s, "old", "rates-service", repo, "done")
	now := handedOff(t, s, "now", "rates-service", repo, "done")
	held := handedOff(t, s, "held", "rates-service", repo, "done")
	handedOff(t, s, "gone", "rates-service", repo, "done")
	for _, id := range []string{"old", "held"} {
		if err := s.Close(id); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Abandon("gone", "superseded", nil); err != nil {
		t.Fatal(err)
	}
	tr.prs[old.Branch] = []claim.PullRequest{{Number: 1, State: "MERGED"}}
	tr.prs[now.Branch] = []claim.PullRequest{{Number: 2, State: "MERGED"}}
	tr.prs[held.Branch] = []claim.PullRequest{{Number: 3, State: "OPEN"}}

	dry := verdicts(mustSweep(t, s, SweepOptions{PullRequests: tr.PullRequests}))
	// The dry run gives a lane it would close the folder verdict the apply gives
	// it, or the preview undercounts what the apply deletes.
	for id, folder := range map[string]string{"old": "removable", "held": "kept", "gone": "removable", "now": "removable"} {
		if dry[id].Folder != folder {
			t.Errorf("dry run %s: %+v, want folder %q", id, dry[id], folder)
		}
		if _, err := s.Get(id); err != nil {
			t.Errorf("a dry run deleted %s: %v", id, err)
		}
	}
	if v := dry["now"]; v.Verdict != "closable" || !strings.Contains(v.Why, "nothing holds its folder") {
		t.Errorf("dry run now: %+v, want closable and its folder deleted by the apply", v)
	}
	got := verdicts(mustSweep(t, s, SweepOptions{Apply: true, PullRequests: tr.PullRequests}))
	if v := got["now"]; v.Verdict != "closed" || v.Folder != "removed" {
		t.Errorf("now: %+v, want closed and its folder removed", v)
	}
	for _, id := range []string{"old", "now", "gone"} {
		if got[id].Folder != "removed" {
			t.Errorf("%s: %+v, want its folder removed", id, got[id])
		}
		if _, err := os.Lstat(s.dir(id)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s's folder survived: %v", id, err)
		}
	}
	if v := got["held"]; v.Folder != "kept" || !strings.Contains(v.Why, "pull request #3 is open") {
		t.Errorf("held: %+v, want kept naming the open pull request", v)
	}
	if _, err := s.Get("held"); err != nil {
		t.Errorf("held was deleted: %v", err)
	}
}

// Linux has no lsof to rely on; the same question is read from /proc.
func TestProcPathsReadsWorkingDirectoriesAndOpenFiles(t *testing.T) {
	root := t.TempDir()
	put(t, filepath.Join(root, "42", "comm"), "make\n")
	put(t, filepath.Join(root, "self", "comm"), "not a pid\n")
	if err := os.Mkdir(filepath.Join(root, "42", "fd"), 0o755); err != nil {
		t.Fatal(err)
	}
	for link, target := range map[string]string{"cwd": "/w", "exe": "/bin/make", "fd/3": "/w/gate.log"} {
		if err := os.Symlink(target, filepath.Join(root, "42", link)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := procPaths(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []OpenFile{{42, "make", "/w"}, {42, "make", "/bin/make"}, {42, "make", "/w/gate.log"}}
	if len(got) != len(want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got %+v, want %+v", got[i], want[i])
		}
	}
}

// A real `lsof -n -P -l -w -F pcn` listing from macOS, paths changed: a process
// opens with p and c, then each file it holds is an f line and an n line.
func TestParseLsofReadsEachProcessAndItsPaths(t *testing.T) {
	raw := "p71833\nczsh\nfcwd\nn/private/tmp\nftxt\nn/bin/zsh\nf1\nn/private/tmp/lane/scratch/gate.log\n" +
		"p42\ncmake\nfcwd\nn/lane dir/tree\n"
	want := []OpenFile{
		{71833, "zsh", "/private/tmp"}, {71833, "zsh", "/bin/zsh"},
		{71833, "zsh", "/private/tmp/lane/scratch/gate.log"}, {42, "make", "/lane dir/tree"},
	}
	got := parseLsof([]byte(raw))
	if len(got) != len(want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("entry %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

// A lane's own commits are never pushed anywhere the tracker can see: nothing
// contains them, and the lane has none to be open.
func TestRemoveDeletesAFolderWhoseCommitsWereNeverPushed(t *testing.T) {
	l := newLane(t)
	commitIn(t, l.a.Worktree, "work.go")
	tip := gitIn(t, l.a.Worktree, "rev-parse", "HEAD")
	l.close(t)
	kept, err := l.s.Remove(context.Background(), "l-1", true)
	if err != nil || kept != "" {
		t.Fatalf("kept %q, %v; want the folder gone, nothing contains an unpushed commit", kept, err)
	}
	if !slices.Contains(l.tr.askedCommits, tip) {
		t.Errorf("the tracker was never asked about the lane's tip %s; asked %v", tip, l.tr.askedCommits)
	}
}

// A lane with no commit of its own holds only what the base holds, and the
// pull requests of the base's commit are other lanes'.
func TestRemoveDoesNotAskAboutACommitTheBaseHolds(t *testing.T) {
	l := newLane(t)
	l.tr.commits[l.a.Base] = []claim.PullRequest{{Number: 99, State: "OPEN"}}
	l.close(t)
	kept, err := l.s.Remove(context.Background(), "l-1", true)
	if err != nil || kept != "" {
		t.Fatalf("kept %q, %v; want the folder gone", kept, err)
	}
	if slices.Contains(l.tr.askedCommits, l.a.Base) {
		t.Errorf("the tracker was asked about the base commit, which another lane's pull request contains")
	}
}

// Every path guard compares absolute paths, so a store on a relative root
// makes its root absolute, or a process working in a lane goes unseen.
func TestANewStoreOnARelativeRootKeepsItsGuards(t *testing.T) {
	repo := realRepo(t)
	t.Chdir(t.TempDir())
	s, err := NewStore("assignments")
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(s.Root) {
		t.Fatalf("the root is %q, which a guard cannot compare with an absolute path", s.Root)
	}
	s.Tracker, s.ListOpen = newFakeTracker(), quietHost
	handedOff(t, s, "rel-1", "rates-service", repo, "done")
	if err := s.Close("rel-1"); err != nil {
		t.Fatal(err)
	}
	holdOpen(t, s, filepath.Join(s.dir("rel-1"), "scratch"))
	kept, err := s.Remove(context.Background(), "rel-1", true)
	if err != nil || !strings.Contains(kept, "is working inside it") {
		t.Errorf("kept %q, %v; want the process working in the lane's scratch seen", kept, err)
	}
}

// A mount below the folder is deleted into: the folder stays.
func TestRemoveKeepsAFolderWithAnotherFilesystemInside(t *testing.T) {
	l := newLane(t)
	l.close(t)
	if err := os.MkdirAll(filepath.Join(l.dir, "scratch", "mnt"), 0o755); err != nil {
		t.Fatal(err)
	}
	l.s.devOf = func(info os.FileInfo) (uint64, bool) {
		dev, ok := deviceOf(info)
		if info.Name() == "mnt" {
			dev++
		}
		return dev, ok
	}
	kept, err := l.s.Remove(context.Background(), "l-1", true)
	if err != nil || !strings.Contains(kept, "another filesystem is mounted at") || !strings.Contains(kept, filepath.Join("scratch", "mnt")+",") {
		t.Errorf("kept %q, %v; want the mount named", kept, err)
	}
	if _, err := os.Stat(filepath.Join(l.dir, "assignment.json")); err != nil {
		t.Errorf("the folder was deleted: %v", err)
	}
}

// What the mount check compares: two directories on one filesystem agree, and
// the device filesystem is another.
func TestDeviceOfTellsFilesystemsApart(t *testing.T) {
	dir := t.TempDir()
	inner := filepath.Join(dir, "inner")
	if err := os.Mkdir(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	dev := func(p string) uint64 {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		d, ok := deviceOf(info)
		if !ok {
			t.Skip("no device numbers on this platform")
		}
		return d
	}
	if dev(dir) != dev(inner) {
		t.Errorf("a directory and its child read as different filesystems")
	}
	if dev("/dev") == dev(dir) {
		t.Skip("/dev is on the temporary directory's filesystem here")
	}
}

// A listing that does not show this process cannot be trusted to show another.
func TestRemoveKeepsAFolderWhenTheProcessListingCannotBeTrusted(t *testing.T) {
	l := newLane(t)
	l.close(t)
	l.s.ListOpen = func() ([]OpenFile, error) { return []OpenFile{{1, "init", "/"}}, nil }
	kept, err := l.s.Remove(context.Background(), "l-1", true)
	if err != nil || !strings.Contains(kept, "does not show this process's own working directory") {
		t.Errorf("a listing without this process: kept %q, %v", kept, err)
	}
	l.s.ListOpen = func() ([]OpenFile, error) { return nil, errors.New("lsof: killed") }
	kept, err = l.s.Remove(context.Background(), "l-1", true)
	if err != nil || !strings.Contains(kept, "lsof: killed") {
		t.Errorf("a listing that failed: kept %q, %v", kept, err)
	}
	// A process found working inside outranks a listing that is incomplete.
	l.s.ListOpen = func() ([]OpenFile, error) {
		return []OpenFile{{42, "make", filepath.Join(resolvePath(l.dir), "scratch")}}, errors.New("process 9 (codex) is yours and its files cannot be read")
	}
	kept, err = l.s.Remove(context.Background(), "l-1", true)
	if err != nil || !strings.Contains(kept, "process 42 (make) is working inside it") {
		t.Errorf("an occupant in a listing that is also incomplete: kept %q, %v", kept, err)
	}
	// The control: a listing that shows this process, and nothing inside.
	wd, _ := os.Getwd()
	l.s.ListOpen = func() ([]OpenFile, error) { return []OpenFile{{os.Getpid(), "test", wd}}, nil }
	kept, err = l.s.Remove(context.Background(), "l-1", true)
	if err != nil || kept != "" {
		t.Errorf("a listing that shows this process and nothing inside: kept %q, %v", kept, err)
	}
}

// The lock this process holds while it removes a folder is not an occupant;
// the same lock held by another process, waiting to write the record, is.
func TestRemoveIgnoresTheLockThisProcessHolds(t *testing.T) {
	l := newLane(t)
	l.close(t)
	lock := filepath.Join(resolvePath(l.dir), "assignment.json.lock")
	l.s.ListOpen = func() ([]OpenFile, error) {
		paths, _ := quietHost()
		return append(paths, OpenFile{os.Getpid(), "test", lock}), nil
	}
	kept, err := l.s.Remove(context.Background(), "l-1", false)
	if err != nil || kept != "" {
		t.Fatalf("with this process holding the lock: kept %q, %v; want nothing holding the folder", kept, err)
	}
	l.s.ListOpen = func() ([]OpenFile, error) {
		paths, _ := quietHost()
		return append(paths, OpenFile{os.Getpid() + 1, "mellions", lock}), nil
	}
	kept, err = l.s.Remove(context.Background(), "l-1", false)
	if err != nil || !strings.Contains(kept, "is working inside it") {
		t.Errorf("with another process holding the lock: kept %q, %v; want it counted", kept, err)
	}
}

// A worktree of an in-folder repository that is itself in the folder goes with
// it, locked or not.
func TestRemoveDeletesAFolderWhoseLockedWorktreeIsInsideIt(t *testing.T) {
	l := newLane(t)
	l.close(t)
	c, wt := l.clone(t), filepath.Join(l.dir, "scratch", "wt")
	gitIn(t, c, "worktree", "add", "-q", "-b", "inside", wt)
	gitIn(t, c, "worktree", "lock", wt)
	kept, err := l.s.Remove(context.Background(), "l-1", true)
	if err != nil || kept != "" {
		t.Errorf("kept %q, %v; want the folder gone with its own locked worktree", kept, err)
	}
}

// The release a failed close left behind is retried for 24 hours; after that
// nothing obeys the claim and the record is not needed.
func TestRemoveDeletesAFolderWhoseStrandedClaimIsStale(t *testing.T) {
	l := newLane(t)
	if err := l.s.ClaimPullRequest(context.Background(), "l-1", "9"); err != nil {
		t.Fatal(err)
	}
	l.tr.prs["elsewhere"] = []claim.PullRequest{{Number: 9, State: "MERGED"}}
	l.tr.fail = errors.New("gh: HTTP 403")
	l.close(t)
	l.tr.fail = nil
	kept, err := l.s.Remove(context.Background(), "l-1", false)
	if err != nil || !strings.Contains(kept, "its claim is still on the tracker") {
		t.Fatalf("a fresh stranded claim: kept %q, %v", kept, err)
	}
	l.s.now = func() time.Time { return time.Now().Add(claim.StaleAfter + time.Hour) }
	kept, err = l.s.Remove(context.Background(), "l-1", true)
	if err != nil || kept != "" {
		t.Errorf("a stranded claim older than %v: kept %q, %v; want the folder gone", claim.StaleAfter, kept, err)
	}
}

// Another user's processes are not seen, but one of yours whose files cannot be
// read is an unknown and not an absence, unless it is a daemon known to refuse
// inspection and never to work in a folder.
func TestProcPathsRefusesAProcessOfYoursItCannotRead(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads every directory")
	}
	root := t.TempDir()
	put(t, filepath.Join(root, "6", "comm"), "make\n")
	if err := os.Symlink("/lane/tree", filepath.Join(root, "6", "cwd")); err != nil {
		t.Fatal(err)
	}
	// The same refusal from an agent, which may be working anywhere, and from
	// the ssh session and the service manager, which are not.
	for pid, comm := range map[string]string{"7": "codex\n", "8": "sshd-session\n", "9": "(sd-pam)\n"} {
		put(t, filepath.Join(root, pid, "comm"), comm)
		fd := filepath.Join(root, pid, "fd")
		if err := os.Mkdir(fd, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(fd, 0o755) })
	}
	got, err := procPaths(root)
	if err == nil || !strings.Contains(err.Error(), "process 7 (codex)") {
		t.Fatalf("an unreadable agent of this user read as nothing: %v", err)
	}
	if strings.Contains(err.Error(), "process 8") || strings.Contains(err.Error(), "process 9") {
		t.Errorf("a daemon known to refuse inspection was treated as unknown: %v", err)
	}
	if len(got) != 1 || got[0] != (OpenFile{6, "make", "/lane/tree"}) {
		t.Errorf("what was read beside the refusal was dropped: %+v", got)
	}
	// A process that left while it was read is not unreadable.
	gone := t.TempDir()
	if err := os.Mkdir(filepath.Join(gone, "8"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := procPaths(gone); err != nil || len(got) != 0 {
		t.Errorf("a process with nothing to read: %+v, %v", got, err)
	}
}

// The listing this host gives, not a stand-in: a process working in the folder
// is found, whatever else on the machine refuses to be read.
func TestRemoveSeesARealProcessWorkingInside(t *testing.T) {
	l := newLane(t)
	l.close(t)
	l.s.ListOpen = nil
	working(t, filepath.Join(l.dir, "scratch"))
	kept, err := l.s.Remove(context.Background(), "l-1", true)
	if err != nil || !strings.Contains(kept, "is working inside it") {
		t.Errorf("kept %q, %v; want the real process seen", kept, err)
	}
}
