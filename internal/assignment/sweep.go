// Mellions Engineer
// Built and maintained by LetA Tech Ltd.
// Contact: leta@letatech.ca

package assignment

import (
	"context"
	"fmt"
	"strings"

	"github.com/LetA-Tech/mellions-coxen/internal/claim"
)

// PullRequests asks the tracker for every pull request whose head is branch.
//
// An error is unknown, never absent. A branch with no pull request and a
// tracker that could not be asked are the same silence and opposite answers
// to whether the lane is finished.
type PullRequests func(ctx context.Context, repo, branch string) ([]claim.PullRequest, error)

// SweepOptions says what a sweep reads and whether it acts.
type SweepOptions struct {
	// Repo narrows the sweep to one repository; empty is every one.
	Repo string
	// Apply closes what is closable. Without it the sweep only says what it
	// would close.
	Apply bool
	// PullRequests reads the tracker. Nil is an installation with no tracker,
	// and every handed-off lane is then kept: unknown is not closable.
	PullRequests PullRequests
	// Live describes the running session holding a lane, by the session id
	// the lane records. A lane with a live session is being worked whatever
	// its state says, and the sweep says so instead of asking for a handoff.
	Live map[string]string
}

// Swept is the sweep's reading of one lane.
type Swept struct {
	ID string
	// Verdict is closed, closable or kept for a handed-off lane; stranded or
	// released for a finished lane whose claim a failed release left behind;
	// removed, removable or kept for any other finished lane; and the lane's
	// own state where the sweep never touches it.
	Verdict string
	Why     string
	// Folder is what became of a finished lane's folder: removed, removable
	// on a dry run, or kept. Empty for a lane that is not finished.
	Folder string
}

// Sweep closes the handed-off lanes whose pull request the tracker says is
// merged or closed, deletes the folders of finished lanes that nothing holds
// (see Remove), and says what it did, or would do, with every lane.
//
// The session that merges a pull request is almost never the one that opened
// the lane, so lanes were handed off and nobody closed them: continuity, the
// session-start hook and the survey carried dozens of finished lanes as work
// in flight, and their worktrees stayed on disk. Finished work waiting to be
// noticed is not finished.
//
// What closes a lane is what the tracker establishes, nothing inferred: a
// tracker that could not be asked, a branch with no pull request and a pull
// request still open all keep the lane, each saying why. An active lane is
// never closed here — the handoff is the session's act — and a blocked or
// suspended one is resting on purpose. Closing is the ordinary close: the
// worktree goes, the branch stays, and the folder goes too unless something
// holds it.
func (s *Store) Sweep(ctx context.Context, o SweepOptions) ([]Swept, error) {
	all, err := s.List(true)
	if err != nil {
		return nil, err
	}
	var out []Swept
	for _, a := range all {
		if o.Repo != "" && !strings.EqualFold(strings.TrimSpace(o.Repo), strings.TrimSpace(a.Repo)) {
			continue
		}
		if a.State != StateClosed && a.State != StateAbandoned {
			v := s.sweepOne(ctx, a, o)
			if v.Verdict == "closed" {
				s.sweepFolder(ctx, a.ID, o, &v)
			}
			out = append(out, v)
			continue
		}
		v := Swept{ID: a.ID}
		if a.Claim != nil && a.Claim.Stranded != "" {
			v = s.retryRelease(a, o)
		}
		s.sweepFolder(ctx, a.ID, o, &v)
		out = append(out, v)
	}
	return out, nil
}

// sweepFolder deletes a finished lane's folder, or says why it stays, and adds
// that to the lane's line.
func (s *Store) sweepFolder(ctx context.Context, id string, o SweepOptions, v *Swept) {
	kept, err := s.remove(ctx, id, o.Apply, o.PullRequests)
	if err != nil {
		kept = err.Error()
	}
	folderVerdict(v, kept, o.Apply)
}

// closableFolder says what becomes of the folder of a lane a dry run would
// close: the answer the apply gives once the lane is closed, so the preview
// counts every folder the apply deletes.
func (s *Store) closableFolder(ctx context.Context, a *Assignment, o SweepOptions, v *Swept) {
	closed := *a
	closed.State = StateClosed
	s.noteLane(&closed)
	kept, _ := s.keeps(ctx, a.ID, &closed, o.PullRequests)
	folderVerdict(v, kept, false)
}

func folderVerdict(v *Swept, kept string, apply bool) {
	var why string
	switch {
	case kept != "":
		v.Folder, why = "kept", "folder kept: "+kept
	case apply:
		v.Folder, why = "removed", "folder deleted"
	default:
		v.Folder, why = "removable", "nothing holds its folder"
	}
	if v.Verdict == "" {
		v.Verdict = v.Folder
	}
	if v.Why != "" {
		why = v.Why + "; " + why
	}
	v.Why = why
}

// retryRelease withdraws again the claims a finished lane failed to release.
//
// A failed release leaves the mellions:claimed label on the tracker, where a
// peer reads it as a lane still holding the work; nothing else ever asks the
// tracker again.
func (s *Store) retryRelease(a *Assignment, o SweepOptions) Swept {
	v := Swept{ID: a.ID, Verdict: "stranded"}
	if s.Tracker == nil {
		v.Why = "a " + a.State + " lane whose claim was not released (" + a.Claim.Stranded +
			"); no tracker is configured here, so the sweep cannot retry it"
		return v
	}
	if !o.Apply {
		v.Why = "a " + a.State + " lane whose claim was not released (" + a.Claim.Stranded +
			"); `mellions assign sweep -apply` retries it"
		return v
	}
	got, err := s.update(a.ID, func(a *Assignment) error {
		if a.Claim != nil && a.Claim.Stranded != "" {
			s.releaseClaim(a)
		}
		return nil
	})
	switch {
	case err != nil:
		v.Why = "retrying the release failed: " + err.Error()
	case got.Claim != nil && got.Claim.Stranded != "":
		v.Why = "the claim is still not released: " + got.Claim.Stranded
	default:
		v.Verdict, v.Why = "released", "the claim a failed release left on the tracker is withdrawn"
	}
	return v
}

func (s *Store) sweepOne(ctx context.Context, a *Assignment, o SweepOptions) Swept {
	v := Swept{ID: a.ID, Verdict: a.State}
	switch a.State {
	case StateActive:
		if who, ok := liveOn(a, o.Live); ok {
			v.Why = "held by " + who + "; the sweep never closes active work"
		} else {
			v.Why = "`mellions assign handoff " + a.ID + "` first; the sweep never closes active work"
		}
		return v
	case StateBlocked, StateSuspended:
		v.Why = "set down on purpose; reopen it or hand it off"
		return v
	case StateHandedOff:
	default:
		v.Why = "not a state the sweep reads"
		return v
	}
	v.Verdict = "kept"
	if strings.TrimSpace(a.Handoff) == "" {
		v.Why = "no handoff on record"
		return v
	}
	if o.PullRequests == nil {
		v.Why = "no tracker is configured, so whether " + a.Branch + " has a pull request is unknown"
		return v
	}
	prs, err := o.PullRequests(ctx, a.Repo, a.Branch)
	if err != nil {
		v.Why = "the tracker could not say whether " + a.Branch + " has a pull request: " + err.Error()
		return v
	}
	pr, ok := decisive(prs)
	switch {
	case !ok:
		v.Why = "no pull request for " + a.Branch
		return v
	case pr.State == "OPEN":
		v.Why = fmt.Sprintf("pull request #%d is open", pr.Number)
		return v
	case pr.State != "MERGED" && pr.State != "CLOSED":
		v.Why = fmt.Sprintf("pull request #%d is %s, which the sweep does not read as finished", pr.Number, pr.State)
		return v
	}
	why := finished(pr)
	u, err := s.Unsaved(a)
	if err != nil {
		v.Why = why + ", but the worktree could not be read: " + err.Error()
		return v
	}
	if u.Any() {
		v.Why = fmt.Sprintf("%s, but the worktree %s holds %s — commit it, or `mellions assign abandon %s -discarding \"...\"`",
			why, a.Worktree, u, a.ID)
		return v
	}
	if !o.Apply {
		v.Verdict, v.Why = "closable", why
		s.closableFolder(ctx, a, o, &v)
		return v
	}
	if err := s.close(a.ID, "closed by `mellions assign sweep`: "+why); err != nil {
		v.Why = why + ", but closing failed: " + err.Error()
		return v
	}
	v.Verdict, v.Why = "closed", why
	if got, err := s.Get(a.ID); err == nil && got.Claim != nil && got.Claim.Stranded != "" {
		v.Why += "; the claim was not released (" + got.Claim.Stranded + "); `mellions assign sweep -apply` retries it"
	}
	if note := s.releaseJudged(ctx, a, pr); note != "" {
		v.Why += "; " + note
	}
	return v
}

// releaseJudged withdraws the claim on the pull request the sweep closed the
// lane on, where the lane's own record does not name it.
//
// The verdict is read off the branch and the release is made off the record,
// and nothing reconciles the two. `mellions assign claim` overwrites the
// recorded reference without releasing the one it replaces, so a lane that
// published a claim on one change set and later recorded another closes
// cleanly — its record says every reference it names was released — while the
// change set the sweep actually read as merged keeps the label and a comment
// naming a lane that no longer exists.
//
// Only a claim this lane published is withdrawn, and only after reading it
// back: a label with no claim comment behind it is somebody else's residue,
// and removing it on an unread guess would be the same mistake in the other
// direction. A tracker that cannot be read says so on the sweep line rather
// than failing the close, which has already happened.
//
// A claim is (host, id), which is what Release itself matches on: lane ids are
// chosen by hand and nothing makes them unique across machines, so a lane with
// no published claim of its own has nothing here to withdraw and one that
// matches by id alone would withdraw the other machine's.
func (s *Store) releaseJudged(ctx context.Context, a *Assignment, pr claim.PullRequest) string {
	if s.Tracker == nil || pr.Number <= 0 || a.Claim == nil {
		return ""
	}
	ref := fmt.Sprintf("PR #%d", pr.Number)
	for _, r := range a.claimRefs() {
		// Same number, either spelling: an issue reference and a pull request
		// reference carrying one number address one item on the tracker.
		if got, err := claim.PullRequestRef(r); err == nil && got == ref {
			return ""
		}
	}
	claims, err := s.Tracker.Claims(ctx, a.Repo, ref)
	if err != nil {
		return "whether " + ref + " still carries this lane's claim could not be read: " + err.Error()
	}
	for _, c := range claims {
		if c.ID != a.ID || c.Host != a.Claim.Host {
			continue
		}
		if err := s.Tracker.Release(ctx, a.Repo, ref, a.ID); err != nil {
			return "the claim it published on " + ref + " could not be released: " + err.Error()
		}
		return "the claim it published on " + ref + " is released"
	}
	return ""
}

// decisive is the pull request that settles the lane. An open one wins
// whatever happened to earlier attempts; then a merged one; then the latest
// closed one.
func decisive(prs []claim.PullRequest) (claim.PullRequest, bool) {
	rank := func(state string) int {
		switch state {
		case "OPEN":
			return 3
		case "MERGED":
			return 2
		case "CLOSED":
			return 1
		}
		return 0
	}
	var pick claim.PullRequest
	found := false
	for _, p := range prs {
		if !found || rank(p.State) > rank(pick.State) ||
			(rank(p.State) == rank(pick.State) && p.Number > pick.Number) {
			pick, found = p, true
		}
	}
	return pick, found
}

// finished says what the tracker established, in the words the record keeps.
func finished(pr claim.PullRequest) string {
	if pr.State == "MERGED" {
		if pr.MergedAt.IsZero() {
			return fmt.Sprintf("pull request #%d merged", pr.Number)
		}
		return fmt.Sprintf("pull request #%d merged %s", pr.Number, pr.MergedAt.UTC().Format("2006-01-02 15:04 UTC"))
	}
	return fmt.Sprintf("pull request #%d closed without merging", pr.Number)
}

// liveOn is the running session holding this lane, if one is. Every session
// the lane records is checked, not only the newest: a dead session that
// touched it last does not end a live one that touched it earlier.
func liveOn(a *Assignment, live map[string]string) (string, bool) {
	for _, s := range a.Sessions {
		if d, ok := live[s.ID]; ok {
			return d, true
		}
	}
	return "", false
}
