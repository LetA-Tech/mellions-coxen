// Mellions Engineer
// Built and maintained by LetA Tech Ltd.
// Contact: leta@letatech.ca

package assignment

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LetA-Tech/mellions-coxen/internal/claim"
)

// ghSays is a faked gh: it answers `pr list --head <branch>` from a script
// and records what it was asked.
type ghSays struct {
	byBranch map[string]string
	err      error
	asked    [][]string
}

func (g *ghSays) run(_ context.Context, args ...string) ([]byte, error) {
	g.asked = append(g.asked, args)
	if g.err != nil {
		return nil, g.err
	}
	for i, a := range args {
		if a == "--head" && i+1 < len(args) {
			if out, ok := g.byBranch[args[i+1]]; ok {
				return []byte(out), nil
			}
		}
	}
	return []byte("[]"), nil
}

// fakePullRequests uses the same runner boundary as the GitHub claim tracker.
func fakePullRequests(g *ghSays) PullRequests {
	tr := &claim.Tracker{Owner: "example-org", Host: "here", Run: g.run}
	return tr.PullRequests
}

func handedOff(t *testing.T, s *Store, id, repo, source, handoff string) *Assignment {
	t.Helper()
	a := mustOpen(t, s, OpenOptions{ID: id, Repo: repo, Source: source,
		Objective: "finish " + id, Because: "the owner asked for it"})
	if err := s.Handoff(id, handoff); err != nil {
		t.Fatal(err)
	}
	return a
}

func verdicts(sw []Swept) map[string]Swept {
	out := map[string]Swept{}
	for _, v := range sw {
		out[v.ID] = v
	}
	return out
}

// TestSweepClosesOnlyWhatTheTrackerEstablishes is the sweep's whole contract
// on one store: a merged pull request closes the lane and its folder goes, an
// open one and a missing one keep the lane, and an active lane is never
// touched. The dry run and the apply read the same evidence; only the apply
// acts on it. A lane something holds is closed and its folder kept, record
// included.
func TestSweepClosesOnlyWhatTheTrackerEstablishes(t *testing.T) {
	repo := realRepo(t)
	s := newStore(t)
	merged := handedOff(t, s, "fx-merged", "rates-service", repo, "Done and merged as PR #7.")
	held := handedOff(t, s, "fx-held", "rates-service", repo, "Done and merged as PR #6.")
	holdOpen(t, s, filepath.Join(s.dir("fx-held"), "scratch"))
	open := handedOff(t, s, "fx-open", "rates-service", repo, "Draft PR #8 is up for review.")
	none := handedOff(t, s, "fx-none", "rates-service", repo, "Branch pushed; no PR yet.")
	active := mustOpen(t, s, OpenOptions{ID: "fx-active", Repo: "rates-service", Source: repo,
		Objective: "still working", Because: "the owner asked for it"})

	gh := &ghSays{byBranch: map[string]string{
		merged.Branch: `[{"number":7,"state":"MERGED","mergedAt":"2026-08-28T19:54:26Z"}]`,
		held.Branch:   `[{"number":6,"state":"MERGED","mergedAt":"2026-08-28T18:00:00Z"}]`,
		open.Branch:   `[{"number":8,"state":"OPEN","mergedAt":null}]`,
		none.Branch:   `[]`,
		// The tracker would say merged; the lane is active, so it must not matter.
		active.Branch: `[{"number":9,"state":"MERGED","mergedAt":"2026-08-28T19:54:26Z"}]`,
	}}

	dry, err := s.Sweep(context.Background(), SweepOptions{PullRequests: fakePullRequests(gh)})
	if err != nil {
		t.Fatal(err)
	}
	got := verdicts(dry)
	if v := got["fx-merged"]; v.Verdict != "closable" || v.Folder != "removable" {
		t.Errorf("dry run merged: %+v, want closable with its folder removable", v)
	}
	if v := got["fx-held"]; v.Verdict != "closable" || v.Folder != "kept" || !strings.Contains(v.Why, "is working inside it") {
		t.Errorf("dry run held: %+v, want closable with its folder kept and why", v)
	}
	if len(got) != 5 {
		t.Fatalf("dry run printed %d lines for 5 open lanes: %+v", len(got), dry)
	}
	if v := got["fx-merged"]; v.Verdict != "closable" || !strings.Contains(v.Why, "pull request #7 merged 2026-08-28 19:54 UTC") {
		t.Errorf("merged PR: %+v, want closable naming #7 and when it merged", v)
	}
	if v := got["fx-open"]; v.Verdict != "kept" || !strings.Contains(v.Why, "pull request #8 is open") {
		t.Errorf("open PR: %+v, want kept naming the open #8", v)
	}
	if v := got["fx-none"]; v.Verdict != "kept" || !strings.Contains(v.Why, "no pull request for "+none.Branch) {
		t.Errorf("no PR: %+v, want kept saying there is none", v)
	}
	if v := got["fx-active"]; v.Verdict != StateActive || !strings.Contains(v.Why, "`mellions assign handoff fx-active` first") {
		t.Errorf("active lane: %+v, want its state and the handoff nudge", v)
	}
	// A dry run acts on nothing.
	for _, id := range []string{"fx-merged", "fx-held", "fx-open", "fx-none"} {
		if a, err := s.Get(id); err != nil || a.State != StateHandedOff {
			t.Errorf("dry run changed %s: %+v, %v", id, a, err)
		}
	}
	if a, _ := s.Get("fx-active"); a.State != StateActive {
		t.Errorf("dry run changed the active lane to %s", a.State)
	}
	// The faked gh was asked the question the sweep says it asks, per lane.
	askedFor := func(branch string) bool {
		for _, call := range gh.asked {
			if len(call) > 1 && call[0] == "pr" && call[1] == "list" && strings.Contains(strings.Join(call, " "),
				"--repo example-org/rates-service --head "+branch+" --state all") {
				return true
			}
		}
		return false
	}
	for _, a := range []*Assignment{merged, held, open, none} {
		if !askedFor(a.Branch) {
			t.Errorf("gh was never asked `pr list --repo example-org/rates-service --head %s --state all`; asked: %v", a.Branch, gh.asked)
		}
	}
	if askedFor(active.Branch) {
		t.Errorf("the tracker was asked about an active lane, whose answer cannot matter")
	}

	applied, err := s.Sweep(context.Background(), SweepOptions{PullRequests: fakePullRequests(gh), Apply: true})
	if err != nil {
		t.Fatal(err)
	}
	got = verdicts(applied)
	if v := got["fx-merged"]; v.Verdict != "closed" || v.Folder != "removed" || !strings.Contains(v.Why, "pull request #7 merged") {
		t.Errorf("apply on the merged lane: %+v, want closed with its folder removed", v)
	}
	if _, err := s.Get("fx-merged"); !errors.Is(err, ErrNotFound) {
		t.Errorf("the merged lane's record after the sweep: %v, want it deleted with its folder", err)
	}
	if _, err := os.Lstat(s.dir("fx-merged")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the merged lane's folder survived: %v", err)
	}
	for _, a := range []*Assignment{merged, held} {
		if _, err := os.Stat(a.Worktree); !os.IsNotExist(err) {
			t.Errorf("worktree %s survived the close: %v", a.Worktree, err)
		}
		if _, err := s.Git(repo, "rev-parse", "--verify", "--quiet", "refs/heads/"+a.Branch); err != nil {
			t.Errorf("closing deleted branch %s; a close keeps the branch", a.Branch)
		}
	}
	// A folder something holds is kept, with the reason on the sweep's line.
	if v := got["fx-held"]; v.Verdict != "closed" || v.Folder != "kept" || !strings.Contains(v.Why, "is working inside it") {
		t.Errorf("apply on the held lane: %+v, want closed with its folder kept and why", v)
	}
	done, err := s.Get("fx-held")
	if err != nil {
		t.Fatal(err)
	}
	if done.State != StateClosed {
		t.Errorf("record says %s after the sweep closed it", done.State)
	}
	// The record says who closed it and on what evidence, or a reader cannot
	// tell a swept lane from one a session finished by hand.
	said := false
	for _, f := range done.Findings {
		if f.Kind == "note" && strings.Contains(f.Text, "closed by `mellions assign sweep`") &&
			strings.Contains(f.Text, "pull request #6 merged 2026-08-28 18:00 UTC") {
			said = true
		}
	}
	if !said {
		t.Errorf("the closed record does not say the sweep closed it and why; findings: %+v", done.Findings)
	}
	for _, id := range []string{"fx-open", "fx-none"} {
		if a, _ := s.Get(id); a.State != StateHandedOff {
			t.Errorf("apply closed %s (%s) on evidence that does not close a lane", id, a.State)
		}
	}
	if a, _ := s.Get("fx-active"); a.State != StateActive {
		t.Errorf("apply changed the active lane to %s; the sweep never closes active work", a.State)
	}
}

// TestSweepKeepsWhatItCannotEstablish: a tracker that fails and a store with
// no tracker are both unknown, and unknown is not closable.
func TestSweepKeepsWhatItCannotEstablish(t *testing.T) {
	repo := realRepo(t)
	s := newStore(t)
	handedOff(t, s, "fl-1", "payments-api", repo, "Done and merged.")

	failing := &ghSays{err: errors.New("gh pr list: HTTP 502 from api.github.com")}
	sw, err := s.Sweep(context.Background(), SweepOptions{PullRequests: fakePullRequests(failing), Apply: true})
	if err != nil {
		t.Fatal(err)
	}
	v := verdicts(sw)["fl-1"]
	if v.Verdict != "kept" || !strings.Contains(v.Why, "could not say") || !strings.Contains(v.Why, "HTTP 502") {
		t.Errorf("tracker error: %+v, want kept, saying the tracker could not answer and why", v)
	}
	if a, _ := s.Get("fl-1"); a.State != StateHandedOff {
		t.Errorf("a tracker failure closed the lane (%s)", a.State)
	}

	sw, err = s.Sweep(context.Background(), SweepOptions{Apply: true})
	if err != nil {
		t.Fatal(err)
	}
	v = verdicts(sw)["fl-1"]
	if v.Verdict != "kept" || !strings.Contains(v.Why, "no tracker is configured") {
		t.Errorf("no tracker: %+v, want kept saying so", v)
	}
	if a, _ := s.Get("fl-1"); a.State != StateHandedOff {
		t.Errorf("a store with no tracker closed the lane (%s)", a.State)
	}
}

// TestSweepSaysWhenALiveSessionHoldsActiveWork: the handoff nudge is for a
// lane nobody is in. Telling a running session to hand off the lane it is
// working is noise, and the sweep can tell the two apart.
func TestSweepSaysWhenALiveSessionHoldsActiveWork(t *testing.T) {
	const sess = "0d4c1a2e-live-session"
	t.Setenv("CLAUDE_CODE_SESSION_ID", sess)
	repo := realRepo(t)
	s := newStore(t)
	mustOpen(t, s, OpenOptions{ID: "me-live", Repo: "mellions-coxen", Source: repo,
		Objective: "in progress", Because: "the owner asked for it"})

	live := map[string]string{sess: "a live claude session 0d4c1a2e (pid 4242) in /tmp/tree"}
	sw, err := s.Sweep(context.Background(), SweepOptions{Live: live, Apply: true})
	if err != nil {
		t.Fatal(err)
	}
	v := verdicts(sw)["me-live"]
	if v.Verdict != StateActive || !strings.Contains(v.Why, "held by a live claude session 0d4c1a2e") {
		t.Errorf("live holder: %+v, want the lane's state and who holds it", v)
	}
	if strings.Contains(v.Why, "assign handoff") {
		t.Errorf("a lane a live session holds was told to hand off: %s", v.Why)
	}
	if a, _ := s.Get("me-live"); a.State != StateActive {
		t.Errorf("apply changed a held active lane to %s", a.State)
	}
}

// TestSweepKeepsALaneWhoseWorktreeHoldsWork: a merged pull request does not
// license destroying what only the worktree has. The ordinary close refuses
// this; the sweep says so in the dry run rather than discovering it on apply.
func TestSweepKeepsALaneWhoseWorktreeHoldsWork(t *testing.T) {
	repo := realRepo(t)
	s := newStore(t)
	a := handedOff(t, s, "fs-1", "advisor-service", repo, "Done and merged as PR #3.")
	if err := os.WriteFile(filepath.Join(a.Worktree, "repro.sh"), []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gh := &ghSays{byBranch: map[string]string{a.Branch: `[{"number":3,"state":"MERGED","mergedAt":"2026-08-28T10:00:00Z"}]`}}
	for _, apply := range []bool{false, true} {
		sw, err := s.Sweep(context.Background(), SweepOptions{PullRequests: fakePullRequests(gh), Apply: apply})
		if err != nil {
			t.Fatal(err)
		}
		v := verdicts(sw)["fs-1"]
		if v.Verdict != "kept" || !strings.Contains(v.Why, "1 untracked file") || !strings.Contains(v.Why, "assign abandon fs-1") {
			t.Errorf("apply=%v: %+v, want kept, naming the untracked file and the way out", apply, v)
		}
	}
	if got, _ := s.Get("fs-1"); got.State != StateHandedOff {
		t.Errorf("the lane was closed over unsaved work (%s)", got.State)
	}
	if _, err := os.Stat(filepath.Join(a.Worktree, "repro.sh")); err != nil {
		t.Errorf("the unsaved file is gone: %v", err)
	}
}

// TestSweepClosesOnAClosedPullRequestToo: closed without merging is finished
// as far as the lane is concerned — the work was rejected, and the branch
// stays for whoever wants to read it.
func TestSweepClosesOnAClosedPullRequestToo(t *testing.T) {
	repo := realRepo(t)
	s := newStore(t)
	a := handedOff(t, s, "fa-1", "frontend-app", repo, "PR #12 up.")
	gh := &ghSays{byBranch: map[string]string{
		// An earlier attempt was closed and a later one merged: the merged
		// one decides. A still-open one would win over both.
		a.Branch: `[{"number":12,"state":"CLOSED","mergedAt":null},{"number":15,"state":"MERGED","mergedAt":"2026-08-28T11:00:00Z"}]`,
	}}
	sw, err := s.Sweep(context.Background(), SweepOptions{PullRequests: fakePullRequests(gh)})
	if err != nil {
		t.Fatal(err)
	}
	if v := verdicts(sw)["fa-1"]; v.Verdict != "closable" || !strings.Contains(v.Why, "#15 merged") {
		t.Errorf("closed then merged: %+v, want closable on #15", v)
	}
	gh.byBranch[a.Branch] = `[{"number":12,"state":"CLOSED","mergedAt":null}]`
	sw, _ = s.Sweep(context.Background(), SweepOptions{PullRequests: fakePullRequests(gh)})
	if v := verdicts(sw)["fa-1"]; v.Verdict != "closable" || !strings.Contains(v.Why, "#12 closed without merging") {
		t.Errorf("closed only: %+v, want closable saying it closed without merging", v)
	}
	gh.byBranch[a.Branch] = `[{"number":12,"state":"CLOSED","mergedAt":null},{"number":16,"state":"OPEN","mergedAt":null}]`
	sw, _ = s.Sweep(context.Background(), SweepOptions{PullRequests: fakePullRequests(gh)})
	if v := verdicts(sw)["fa-1"]; v.Verdict != "kept" || !strings.Contains(v.Why, "#16 is open") {
		t.Errorf("closed then reopened as another: %+v, want kept on the open #16", v)
	}
}

// TestSweepNarrowsToARepository: -repo is a filter on what is read, and a
// blocked lane is reported as resting rather than swept.
func TestSweepNarrowsToARepository(t *testing.T) {
	repo := realRepo(t)
	s := newStore(t)
	handedOff(t, s, "a-1", "frontend-app", repo, "done")
	handedOff(t, s, "b-1", "advisor-service", repo, "done")
	if err := s.SetState("b-1", StateBlocked); err != nil {
		t.Fatal(err)
	}
	sw, err := s.Sweep(context.Background(), SweepOptions{Repo: "ADVISOR-SERVICE"})
	if err != nil {
		t.Fatal(err)
	}
	if len(sw) != 1 || sw[0].ID != "b-1" {
		t.Fatalf("-repo advisor-service read %+v, want b-1 alone", sw)
	}
	if sw[0].Verdict != StateBlocked || !strings.Contains(sw[0].Why, "set down on purpose") {
		t.Errorf("blocked lane: %+v", sw[0])
	}
}

// TestSweepReleasesTheClaimItClosedTheLaneOn: the verdict is read off the
// branch and the release is made off the record, and a lane can hold one
// change set while being finished by another — `mellions assign claim`
// overwrites the recorded reference without releasing the one it replaces.
// The lane then closes reporting that everything it names was released, while
// the change set the sweep actually read as merged keeps a claim naming a lane
// that no longer exists.
func TestSweepReleasesTheClaimItClosedTheLaneOn(t *testing.T) {
	repo := realRepo(t)
	s := newStore(t)
	tr := newFakeTracker()
	s.Tracker = tr
	a := handedOff(t, s, "diverged", "rates-service", repo, "Read it; the change set merged.")
	if err := s.ClaimPullRequest(context.Background(), "diverged", "19"); err != nil {
		t.Fatal(err)
	}
	// An earlier claim on another change set, still published: what the record
	// dropped when the reference was overwritten.
	if _, err := tr.Publish(context.Background(), "rates-service", "PR #18", "diverged", StateActive); err != nil {
		t.Fatal(err)
	}
	// Seeded after the handoff on purpose: a handoff adopts the branch's own
	// pull request, and adopting it here would remove the divergence.
	tr.prs[a.Branch] = []claim.PullRequest{{Number: 18, State: "MERGED"}}

	got := verdicts(mustSweep(t, s, SweepOptions{Apply: true, PullRequests: tr.PullRequests}))
	v := got["diverged"]
	if v.Verdict != "closed" {
		t.Fatalf("diverged: %+v, want closed on the merged #18", v)
	}
	if !strings.Contains(v.Why, "the claim it published on PR #18 is released") {
		t.Errorf("diverged: %+v, want the line to say the judged change set was released", v)
	}
	for _, ref := range []string{"PR #18", "PR #19"} {
		held, err := tr.Claims(context.Background(), "rates-service", ref)
		if err != nil {
			t.Fatal(err)
		}
		if len(held) != 0 {
			t.Errorf("%s still carries %+v after the lane closed", ref, held)
		}
		// The label is what a peer on another machine reads, and #66 is about
		// the label rather than the comment behind it.
		if tr.label("rates-service", ref) {
			t.Errorf("%s still carries the claim label after the lane closed", ref)
		}
	}
}

// TestSweepSaysNothingAboutAClaimItDidNotPublish: the sweep withdraws only a
// claim this lane published, read back before it acts. Another lane's residue
// on the same change set is somebody else's to release, and a change set the
// record already names is released by the ordinary close.
func TestSweepSaysNothingAboutAClaimItDidNotPublish(t *testing.T) {
	repo := realRepo(t)
	s := newStore(t)
	tr := newFakeTracker()
	s.Tracker = tr
	a := handedOff(t, s, "tidy", "rates-service", repo, "Merged as #21.")
	if err := s.ClaimPullRequest(context.Background(), "tidy", "21"); err != nil {
		t.Fatal(err)
	}
	other := claim.Claim{ID: "another-lane", Host: "elsewhere", State: StateActive, At: time.Now().UTC()}
	tr.claims[key("rates-service", "PR #22")] = []claim.Claim{other}
	tr.labelled[key("rates-service", "PR #22")] = true
	tr.prs[a.Branch] = []claim.PullRequest{{Number: 22, State: "MERGED"}}

	v := verdicts(mustSweep(t, s, SweepOptions{Apply: true, PullRequests: tr.PullRequests}))["tidy"]
	if v.Verdict != "closed" {
		t.Fatalf("tidy: %+v, want closed", v)
	}
	if strings.Contains(v.Why, "PR #22") {
		t.Errorf("tidy: %+v, want no claim of releasing a claim it never published", v)
	}
	held, err := tr.Claims(context.Background(), "rates-service", "PR #22")
	if err != nil {
		t.Fatal(err)
	}
	if len(held) != 1 || held[0].ID != "another-lane" {
		t.Errorf("PR #22 holds %+v, want another lane's claim untouched", held)
	}
	// The discriminating half: the label stays while a live claim is left, so
	// a test cannot pass by stripping every label it can reach.
	if !tr.label("rates-service", "PR #22") {
		t.Error("PR #22 lost the claim label while another lane still holds it")
	}
}

// TestSweepLeavesAnotherMachinesClaimOfTheSameName: a claim is (host, id) and
// lane ids are chosen by hand, so an identically named lane on another machine
// holds its own claim and the sweep here is not the party that releases it.
func TestSweepLeavesAnotherMachinesClaimOfTheSameName(t *testing.T) {
	repo := realRepo(t)
	s := newStore(t)
	tr := newFakeTracker()
	s.Tracker = tr
	a := handedOff(t, s, "twin", "rates-service", repo, "Merged as #23.")
	if err := s.ClaimPullRequest(context.Background(), "twin", "19"); err != nil {
		t.Fatal(err)
	}
	elsewhere := claim.Claim{ID: "twin", Host: "elsewhere", State: StateActive, At: time.Now().UTC()}
	tr.claims[key("rates-service", "PR #23")] = []claim.Claim{elsewhere}
	tr.labelled[key("rates-service", "PR #23")] = true
	tr.prs[a.Branch] = []claim.PullRequest{{Number: 23, State: "MERGED"}}

	v := verdicts(mustSweep(t, s, SweepOptions{Apply: true, PullRequests: tr.PullRequests}))["twin"]
	if v.Verdict != "closed" {
		t.Fatalf("twin: %+v, want closed", v)
	}
	if strings.Contains(v.Why, "PR #23") {
		t.Errorf("twin: %+v, want no claim of releasing another machine's hold", v)
	}
	held, err := tr.Claims(context.Background(), "rates-service", "PR #23")
	if err != nil {
		t.Fatal(err)
	}
	if len(held) != 1 || held[0].Host != "elsewhere" {
		t.Errorf("PR #23 holds %+v, want the other machine's claim untouched", held)
	}
	if !tr.label("rates-service", "PR #23") {
		t.Error("PR #23 lost the claim label the other machine still holds")
	}
}

func mustSweep(t *testing.T, s *Store, o SweepOptions) []Swept {
	t.Helper()
	sw, err := s.Sweep(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	return sw
}

// TestSweepSaysWhenTheReleaseOfALaneItClosedFailed: a close whose release
// failed leaves the label on the tracker, and the sweep line says so.
func TestSweepSaysWhenTheReleaseOfALaneItClosedFailed(t *testing.T) {
	repo := realRepo(t)
	s := newStore(t)
	tr := newFakeTracker()
	s.Tracker = tr
	a := handedOff(t, s, "failing", "rates-service", repo, "Read it; the change set merged.")
	if err := s.ClaimPullRequest(context.Background(), "failing", "21"); err != nil {
		t.Fatal(err)
	}
	tr.prs[a.Branch] = []claim.PullRequest{{Number: 21, State: "MERGED"}}
	pr := tr.PullRequests
	tr.fail = errors.New("gh: HTTP 502")

	v := verdicts(mustSweep(t, s, SweepOptions{Apply: true, PullRequests: func(ctx context.Context, r, b string) ([]claim.PullRequest, error) {
		tr.mu.Lock()
		f := tr.fail
		tr.fail = nil
		tr.mu.Unlock()
		defer func() { tr.mu.Lock(); tr.fail = f; tr.mu.Unlock() }()
		return pr(ctx, r, b)
	}}))["failing"]
	if v.Verdict != "closed" {
		t.Fatalf("failing: %+v, want closed on the merged #21", v)
	}
	if !strings.Contains(v.Why, "not released") || !strings.Contains(v.Why, "PR #21") {
		t.Errorf("failing: %+v, want the line to say the claim on PR #21 was not released", v)
	}
}
