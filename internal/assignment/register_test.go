// Mellions Engineer
// Built and maintained by LetA Tech Ltd.
// Contact: leta@letatech.ca

package assignment

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LetA-Tech/mellions-coxen/internal/claim"
)

// Not every repository's work register is the tracker. Where the rows live in
// a document, a work unit is a real reference to real work and gh cannot
// address it — which used to leave -unpublished as the only way through, and
// -unpublished says no other session can see this lane.
func TestALaneOnAWorkUnitInTheRepositorysOwnRegisterOpens(t *testing.T) {
	src := gitFixture(t)
	s, err := newStoreT(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.Registers = map[string]string{"svc": "docs/tracker.md"}

	a, err := s.Open(OpenOptions{
		ID: "svc-imp16", Repo: "svc", Issue: "IMP-016", Source: src,
		Objective: "implement the work unit", Because: "the register says it is ready",
	})
	if err != nil {
		t.Fatalf("Open on a work unit in the repository's own register: %v", err)
	}
	if a.Register != "docs/tracker.md" {
		t.Errorf("Register = %q, want the path the repository records its work at", a.Register)
	}
	// The hold is real but reaches this machine only, and every surface that
	// prints the lane has to say so rather than letting it read as a claim
	// other machines can see.
	if a.Claim.Published() {
		t.Error("a lane on a document row claims to be published to the tracker")
	}
	if !strings.Contains(a.Claim.Unpublished, "docs/tracker.md") {
		t.Errorf("the lane does not say where its work is recorded: %q", a.Claim.Unpublished)
	}
	// The reason the register is printed at all: two lanes re-derived one open
	// remediation row on one afternoon because nothing pointed at the rows.
	txt := a.Text(time.Now())
	if !strings.Contains(txt, "docs/tracker.md") || !strings.Contains(txt, "before reporting anything found here as new") {
		t.Errorf("the lane's record does not send the session to the register:\n%s", txt)
	}
}

// The local collision check is what -unpublished used to give up. It is string
// equality on the reference, so it holds for a work unit exactly as it does for
// an issue number.
func TestASecondLaneOnTheSameWorkUnitIsRefused(t *testing.T) {
	src := gitFixture(t)
	s, err := newStoreT(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.Registers = map[string]string{"svc": "docs/tracker.md"}
	if _, err := s.Open(OpenOptions{
		ID: "svc-imp16", Repo: "svc", Issue: "IMP-016", Source: src,
		Objective: "implement the work unit", Because: "the register says it is ready",
	}); err != nil {
		t.Fatal(err)
	}
	_, err = s.Open(OpenOptions{
		ID: "svc-imp16-again", Repo: "svc", Issue: "IMP-016", Source: src,
		Objective: "implement the same work unit", Because: "the register says it is ready",
	})
	if err == nil {
		t.Fatal("a second lane opened on a work unit this store already holds")
	}
	if !strings.Contains(err.Error(), "svc-imp16") {
		t.Errorf("the refusal does not name the lane that holds it: %v", err)
	}
}

// The strictness stays where nothing declares a register: there a reference gh
// cannot address is a typo, and opening it quietly as a lane nothing else can
// see is the failure the claim exists to prevent.
func TestARepositoryWithNoRegisterStillRefusesAnUnaddressableReference(t *testing.T) {
	src := gitFixture(t)
	s, err := newStoreT(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Open(OpenOptions{
		ID: "svc-typo", Repo: "svc", Issue: "IMP-016", Source: src,
		Objective: "work on a reference nothing can address", Because: "the survey said so",
	})
	if err == nil {
		t.Fatal("a reference no tracker can address opened as an ordinary claim")
	}
	if _, err := s.Get("svc-typo"); err == nil {
		t.Error("the refused lane left a record behind")
	}
}

// A lane on a register row holds no claim on the tracker for its work unit, but
// the pull request it claims is on the tracker like any other, and closing the
// lane has to take that claim back off. The release is per reference: the row
// was never published and must not be released, the pull request was.
func TestARegisterLaneReleasesThePullRequestItClaimed(t *testing.T) {
	src := gitFixture(t)
	s, err := newStoreT(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.Registers = map[string]string{"svc": "docs/tracker.md"}
	f := trackerOf(t, s)
	f.host = "leta-server"

	if _, err := s.Open(OpenOptions{
		ID: "svc-imp16", Repo: "svc", Issue: "IMP-016", Source: src,
		Objective: "implement the work unit", Because: "the register says it is ready",
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.ClaimPullRequest(context.Background(), "svc-imp16", "178"); err != nil {
		t.Fatalf("ClaimPullRequest: %v", err)
	}
	if !f.label("svc", "PR #178") {
		t.Fatal("claiming the pull request did not label it")
	}
	a, err := s.Get("svc-imp16")
	if err != nil {
		t.Fatal(err)
	}
	if a.Claim.Host != "leta-server" {
		t.Errorf("the record does not name the host its pull request claim was published from: %q", a.Claim.Host)
	}

	if err := s.Handoff("svc-imp16", "done and pushed"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close("svc-imp16"); err != nil {
		t.Fatal(err)
	}
	if f.label("svc", "PR #178") {
		t.Fatalf("closing a register lane left its pull request labelled mellions:claimed: %+v",
			f.claims[key("svc", "PR #178")])
	}
	a, err = s.Get("svc-imp16")
	if err != nil {
		t.Fatal(err)
	}
	if a.Claim != nil && a.Claim.Stranded != "" {
		t.Errorf("the release reports a stranded claim: %q", a.Claim.Stranded)
	}
	if a.Claim == nil || a.Claim.Published() {
		t.Error("closing forgot that the work unit's hold never reached the tracker")
	}
	// The row never reached the tracker, and a real tracker asked to release
	// a register reference fails and strands the release.
	if slices.Contains(f.released, key("svc", "IMP-016")) {
		t.Errorf("the register row was sent to the tracker to release: %v", f.released)
	}
}

// A claim not restated goes stale and stops being obeyed, so a live register
// lane has to keep its pull request claim fresh like any other lane does.
func TestARegisterLaneKeepsItsPullRequestClaimFresh(t *testing.T) {
	src := gitFixture(t)
	s, err := newStoreT(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.Registers = map[string]string{"svc": "docs/tracker.md"}
	f := trackerOf(t, s)
	start := time.Now()
	f.now = func() time.Time { return start }

	if _, err := s.Open(OpenOptions{
		ID: "svc-imp16", Repo: "svc", Issue: "IMP-016", Source: src,
		Objective: "implement the work unit", Because: "the register says it is ready",
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.ClaimPullRequest(context.Background(), "svc-imp16", "178"); err != nil {
		t.Fatal(err)
	}
	later := start.Add(20 * time.Hour)
	f.now = func() time.Time { return later }
	if err := s.Record("svc-imp16", "found", "still working"); err != nil {
		t.Fatal(err)
	}
	held := f.claims[key("svc", "PR #178")]
	if len(held) != 1 || !held[0].At.Equal(later.UTC()) {
		t.Fatalf("working the lane did not restate its pull request claim: %+v", held)
	}
	if got := f.claims[key("svc", "IMP-016")]; len(got) != 0 {
		t.Fatalf("restating published the register row to the tracker: %+v", got)
	}
}

// Handoff records the lane's open pull request and says the claim goes on it
// in the same act. On a register lane the pull request is on the tracker like
// any other, so it is held while the lane lives and released when it closes.
func TestARegisterLaneHoldsThePullRequestItsHandoffFound(t *testing.T) {
	src := gitFixture(t)
	s, err := newStoreT(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.Registers = map[string]string{"svc": "docs/tracker.md"}
	f := trackerOf(t, s)

	a, err := s.Open(OpenOptions{
		ID: "svc-imp16", Repo: "svc", Issue: "IMP-016", Source: src,
		Objective: "implement the work unit", Because: "the register says it is ready",
	})
	if err != nil {
		t.Fatal(err)
	}
	f.prs[a.Branch] = []claim.PullRequest{{Number: 178, State: "OPEN"}}
	if err := s.Handoff("svc-imp16", "done and pushed"); err != nil {
		t.Fatal(err)
	}
	if !f.label("svc", "PR #178") {
		t.Fatal("the pull request the handoff found is not held on the tracker")
	}
	if err := s.Close("svc-imp16"); err != nil {
		t.Fatal(err)
	}
	if f.label("svc", "PR #178") {
		t.Fatal("closing left the pull request the handoff found labelled mellions:claimed")
	}
	if slices.Contains(f.released, key("svc", "IMP-016")) {
		t.Errorf("the register row was sent to the tracker to release: %v", f.released)
	}
}

// A record written before per-reference state existed names its pull request
// and carries no Refs; the claim on that pull request is still released.
func TestARegisterLaneRecordedBeforeRefsReleasesItsPullRequest(t *testing.T) {
	src := gitFixture(t)
	s, err := newStoreT(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.Registers = map[string]string{"svc": "docs/tracker.md"}
	f := trackerOf(t, s)

	a, err := s.Open(OpenOptions{
		ID: "svc-imp16", Repo: "svc", Issue: "IMP-016", Source: src,
		Objective: "implement the work unit", Because: "the register says it is ready",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Publish(context.Background(), "svc", "PR #178", a.ID, StateActive); err != nil {
		t.Fatal(err)
	}
	a.PullRequest = "PR #178"
	a.Claim.At = time.Now()
	a.Handoff = "done and pushed"
	if err := s.save(a); err != nil {
		t.Fatal(err)
	}
	if err := s.Close("svc-imp16"); err != nil {
		t.Fatal(err)
	}
	if f.label("svc", "PR #178") {
		t.Fatal("closing a record from before Refs left its pull request labelled mellions:claimed")
	}
}

// A lane that moves from one pull request to another has published a claim on
// both, so closing it releases both — whether its work unit is a published
// issue or a register row.
func TestALaneReleasesEveryPullRequestItClaimed(t *testing.T) {
	for _, c := range []struct {
		name, issue string
		registers   map[string]string
		issueHeld   bool
	}{
		{name: "published issue", issue: "#5", issueHeld: true},
		{name: "register row", issue: "IMP-016", registers: map[string]string{"svc": "docs/tracker.md"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := gitFixture(t)
			s, err := newStoreT(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			s.Registers = c.registers
			f := trackerOf(t, s)
			if _, err := s.Open(OpenOptions{
				ID: "svc-lane", Repo: "svc", Issue: c.issue, Source: src,
				Objective: "implement the work unit", Because: "it is ready",
			}); err != nil {
				t.Fatal(err)
			}
			for _, pr := range []string{"178", "179"} {
				if err := s.ClaimPullRequest(context.Background(), "svc-lane", pr); err != nil {
					t.Fatalf("ClaimPullRequest %s: %v", pr, err)
				}
			}
			if err := s.Handoff("svc-lane", "replaced the first pull request"); err != nil {
				t.Fatal(err)
			}
			if err := s.Close("svc-lane"); err != nil {
				t.Fatal(err)
			}
			for _, ref := range []string{"PR #178", "PR #179"} {
				if f.label("svc", ref) {
					t.Errorf("closing the lane left %s labelled mellions:claimed", ref)
				}
			}
			if c.issueHeld && f.label("svc", c.issue) {
				t.Errorf("closing the lane left %s labelled mellions:claimed", c.issue)
			}
			if slices.Contains(f.released, key("svc", "IMP-016")) {
				t.Errorf("the register row was sent to the tracker to release: %v", f.released)
			}
		})
	}
}

// A release that fails names every reference still on the tracker, not only
// the last one tried.
func TestAStrandedReleaseNamesEveryRefStillHeld(t *testing.T) {
	src := gitFixture(t)
	s, err := newStoreT(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.Registers = map[string]string{"svc": "docs/tracker.md"}
	f := trackerOf(t, s)
	if _, err := s.Open(OpenOptions{
		ID: "svc-imp16", Repo: "svc", Issue: "IMP-016", Source: src,
		Objective: "implement the work unit", Because: "it is ready",
	}); err != nil {
		t.Fatal(err)
	}
	for _, pr := range []string{"178", "179"} {
		if err := s.ClaimPullRequest(context.Background(), "svc-imp16", pr); err != nil {
			t.Fatalf("ClaimPullRequest %s: %v", pr, err)
		}
	}
	if err := s.Handoff("svc-imp16", "done and pushed"); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.fail = errors.New("gh: HTTP 403")
	f.mu.Unlock()
	if err := s.Close("svc-imp16"); err != nil {
		t.Fatal(err)
	}
	a, err := s.Get("svc-imp16")
	if err != nil {
		t.Fatal(err)
	}
	if a.Claim == nil {
		t.Fatal("a failed release forgot the claims still on the tracker")
	}
	for _, ref := range []string{"PR #178", "PR #179"} {
		if !strings.Contains(a.Claim.Stranded, ref) {
			t.Errorf("stranded %q does not name %s", a.Claim.Stranded, ref)
		}
		if !slices.Contains(a.Claim.Refs, ref) {
			t.Errorf("a failed release dropped %s from the refs a later release needs: %v", ref, a.Claim.Refs)
		}
	}
}

// A claim a failed release left on the tracker is said wherever the lane is
// read, and the sweep asks the tracker again until it is gone.
func TestAStrandedClaimIsShownAndTheSweepRetriesIt(t *testing.T) {
	src := gitFixture(t)
	s, err := newStoreT(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.Registers = map[string]string{"svc": "docs/tracker.md"}
	f := trackerOf(t, s)
	if _, err := s.Open(OpenOptions{
		ID: "svc-imp17", Repo: "svc", Issue: "IMP-017", Source: src,
		Objective: "implement the work unit", Because: "it is ready",
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.ClaimPullRequest(context.Background(), "svc-imp17", "180"); err != nil {
		t.Fatal(err)
	}
	if err := s.Handoff("svc-imp17", "done and pushed"); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.fail = errors.New("gh: HTTP 403")
	f.mu.Unlock()
	if err := s.Close("svc-imp17"); err != nil {
		t.Fatal(err)
	}
	if !f.label("svc", "PR #180") {
		t.Fatal("precondition: the failed release should leave PR #180 labelled")
	}
	a, err := s.Get("svc-imp17")
	if err != nil {
		t.Fatal(err)
	}
	if txt := a.Text(time.Now()); !strings.Contains(txt, "NOT RELEASED") || !strings.Contains(txt, "PR #180") {
		t.Errorf("the lane's text does not say its claim on PR #180 is still on the tracker:\n%s", txt)
	}

	// The tracker answers again before the dry run, so a dry run that released
	// would succeed and take the label off.
	f.mu.Lock()
	f.fail = nil
	f.mu.Unlock()
	dry, err := s.Sweep(context.Background(), SweepOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if v := sweptFor(dry, "svc-imp17"); v == nil || v.Verdict != "stranded" || !strings.Contains(v.Why, "PR #180") {
		t.Fatalf("a dry-run sweep does not report the stranded claim: %+v", dry)
	}
	if !f.label("svc", "PR #180") {
		t.Fatal("a dry-run sweep released a claim")
	}

	s.Tracker = nil
	blind, err := s.Sweep(context.Background(), SweepOptions{Apply: true})
	if err != nil {
		t.Fatal(err)
	}
	if v := sweptFor(blind, "svc-imp17"); v == nil || v.Verdict != "stranded" || !strings.Contains(v.Why, "cannot retry") {
		t.Fatalf("with no tracker the sweep does not say it cannot retry: %+v", blind)
	}
	if a, err = s.Get("svc-imp17"); err != nil || a.Claim == nil || !strings.Contains(a.Claim.Stranded, "PR #180") {
		t.Fatalf("with no tracker the sweep rewrote the stranded record: %+v %v", a.Claim, err)
	}
	s.Tracker = f

	applied, err := s.Sweep(context.Background(), SweepOptions{Apply: true})
	if err != nil {
		t.Fatal(err)
	}
	// With no way to read its pull requests the lane is released and its folder
	// is kept, and the line says why.
	if v := sweptFor(applied, "svc-imp17"); v == nil || v.Verdict != "released" || v.Folder != "kept" ||
		!strings.Contains(v.Why, "pull requests cannot be read") {
		t.Fatalf("the sweep did not retry the stranded release: %+v", applied)
	}
	if f.label("svc", "PR #180") {
		t.Error("PR #180 still carries mellions:claimed after the retried release")
	}
	a, err = s.Get("svc-imp17")
	if err != nil {
		t.Fatal(err)
	}
	if a.Claim != nil && a.Claim.Stranded != "" {
		t.Errorf("the record still says stranded after a release that succeeded: %q", a.Claim.Stranded)
	}
	// Nothing is left to retry, so the lane is read as any finished lane: its
	// claimed pull request is merged, and its folder goes.
	f.mu.Lock()
	f.prs["claimed-elsewhere"] = []claim.PullRequest{{Number: 180, State: "MERGED"}}
	f.mu.Unlock()
	again, err := s.Sweep(context.Background(), SweepOptions{Apply: true, PullRequests: f.PullRequests})
	if err != nil {
		t.Fatal(err)
	}
	if v := sweptFor(again, "svc-imp17"); v == nil || v.Verdict != "removed" || v.Folder != "removed" {
		t.Errorf("a released lane whose pull request merged: %+v, want its folder removed and no second release", v)
	}
	if _, err := os.Lstat(s.dir("svc-imp17")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the released lane's folder survived: %v", err)
	}
}

func sweptFor(vs []Swept, id string) *Swept {
	for i := range vs {
		if vs[i].ID == id {
			return &vs[i]
		}
	}
	return nil
}
