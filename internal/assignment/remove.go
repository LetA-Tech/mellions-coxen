// Mellions Engineer
// Built and maintained by LetA Tech Ltd.
// Contact: leta@letatech.ca

package assignment

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LetA-Tech/mellions-coxen/internal/claim"
	"github.com/LetA-Tech/mellions-coxen/internal/durable"
)

// Remove deletes the folder of a closed or abandoned lane, record included.
// kept says why it must stay; empty means it is gone, or on a dry run (apply
// false) that nothing holds it. A folder stays while the tracker does not show
// every pull request of the lane merged, or while deleting it would destroy
// work or pull something out from under somebody. No branch is deleted.
func (s *Store) Remove(ctx context.Context, id string, apply bool) (kept string, err error) {
	var prs PullRequests
	if s.Tracker != nil {
		prs = s.Tracker.PullRequests
	}
	return s.remove(ctx, id, apply, prs)
}

func (s *Store) remove(ctx context.Context, id string, apply bool, prs PullRequests) (kept string, err error) {
	if err := idProblem(id); err != nil {
		return "", err
	}
	if _, err := os.Lstat(s.dir(id)); errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	err = durable.Guard(s.file(id), func() error {
		a, err := s.Get(id)
		if err != nil {
			return err
		}
		var linked []linkedTree
		if kept, linked = s.keeps(ctx, id, a, prs); kept != "" || !apply {
			return nil
		}
		// git removes a worktree with its registration; deleting the directory
		// would leave the registration behind in the repository it belongs to.
		// --force is for checked-out submodules; keeps has ruled out changes.
		for _, t := range linked {
			if _, err := probe(t.common, "worktree", "remove", "--force", t.path); err != nil {
				kept = "git would not remove the worktree " + t.path + ": " + err.Error()
				return nil
			}
		}
		return deleteFolder(s.dir(id))
	})
	return kept, err
}

// keeps is why the lane's folder must not be deleted, or "". linked are the
// worktrees in it that a repository outside it registers.
func (s *Store) keeps(ctx context.Context, id string, a *Assignment, prs PullRequests) (string, []linkedTree) {
	if a.ID != id {
		return fmt.Sprintf("its record names another lane, %q", a.ID), nil
	}
	if a.State != StateClosed && a.State != StateAbandoned {
		return "the lane is " + a.State + ", not finished", nil
	}
	if info, err := os.Lstat(s.dir(id)); err != nil || !info.IsDir() {
		return s.dir(id) + " is not a directory of its own", nil
	}
	dir := resolvePath(s.dir(id))
	// The record is what the sweep retries the release from. Once the claim is
	// stale nothing obeys it, and the record is not needed for it.
	if c := a.Claim; c != nil && c.Stranded != "" && s.clock().Sub(c.At) <= claim.StaleAfter {
		return "its claim is still on the tracker (" + c.Stranded + "); `mellions assign sweep -apply` retries the release", nil
	}
	if a.Adopted && a.Worktree != "" && within(resolvePath(a.Worktree), dir) {
		return "the worktree it adopted, " + a.Worktree + ", is inside it, and an adopted tree is never removed", nil
	}
	open, err := s.List(false)
	if err != nil {
		return "the other lanes could not be read: " + err.Error(), nil
	}
	for _, o := range open {
		for _, p := range []string{o.Source, o.Worktree} {
			if o.ID != id && p != "" && within(resolvePath(p), dir) {
				return "lane " + o.ID + " works from " + p + ", inside it", nil
			}
		}
	}
	if why := s.unmerged(ctx, a, prs); why != "" {
		return why, nil
	}
	linked, why := s.scan(dir, dir)
	if why != "" {
		return why, nil
	}
	// Last, so as little time as possible passes between this and the delete.
	return s.occupied(dir, filepath.Join(dir, filepath.Base(s.file(id))+".lock")), linked
}

// unmerged is why the tracker does not show every pull request of the lane
// merged, or "". A lane with none has nothing unmerged. The lane's pull
// requests are those of its branches and those its record names.
func (s *Store) unmerged(ctx context.Context, a *Assignment, prs PullRequests) string {
	if prs == nil {
		return "no tracker is configured, so the state of its pull requests cannot be read"
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	unread := func(err error) string {
		return "the state of its pull requests cannot be read: " + err.Error()
	}
	found, err := prs(ctx, a.Repo, a.Branch)
	if err != nil {
		return unread(err)
	}
	if a.TreeBranch != "" {
		more, err := prs(ctx, a.Repo, a.TreeBranch)
		if err != nil {
			return unread(err)
		}
		found = append(found, more...)
	}
	// A branch can be pushed under another name, and its pull request opened
	// from that name, so the lane's commits are asked about as well.
	commits, why := s.laneCommits(a)
	if why != "" {
		return why
	}
	for _, sha := range commits {
		if s.Tracker == nil {
			return unread(errors.New("no tracker is configured to read the pull requests of " + short(sha)))
		}
		more, err := s.Tracker.PullRequestsOfCommit(ctx, a.Repo, sha)
		if err != nil {
			return unread(err)
		}
		found = append(found, more...)
	}
	for _, ref := range append(a.localRefs(), a.Claimed...) {
		ref = strings.TrimSpace(ref)
		// "#12" is an issue; only a reference that says PR is a pull request.
		if !strings.HasPrefix(strings.ToLower(ref), "pr") || !claim.Addressable(ref) {
			continue
		}
		n, _ := claim.Item(ref)
		if slices.ContainsFunc(found, func(p claim.PullRequest) bool { return p.Number == n }) {
			continue
		}
		if s.Tracker == nil {
			return unread(errors.New("no tracker is configured to read " + ref))
		}
		p, err := s.Tracker.PullRequest(ctx, a.Repo, ref)
		if err != nil {
			return unread(err)
		}
		found = append(found, p)
	}
	for _, p := range found {
		switch p.State {
		case "MERGED":
		case "OPEN":
			return fmt.Sprintf("pull request #%d is open", p.Number)
		case "CLOSED":
			return fmt.Sprintf("pull request #%d closed without merging", p.Number)
		default:
			return fmt.Sprintf("pull request #%d is %q, which does not read as merged", p.Number, p.State)
		}
	}
	return ""
}

// laneCommits are the commits to ask the tracker about: those the lane ended
// at that carry commits of its own, and the newest of its commits that a
// remote already has where the tip never was pushed, since a pull request
// opened on those holds the work though not the tip. why says where they
// cannot be found: a lane whose commits are unknown has pull requests that are
// unknown, and that is not "none".
func (s *Store) laneCommits(a *Assignment) (shas []string, why string) {
	tips := slices.Clone(a.Tips)
	if a.Source != "" {
		for _, b := range []string{a.Branch, a.TreeBranch} {
			if b == "" {
				continue
			}
			if sha, err := probe(a.Source, "rev-parse", "--verify", "--quiet", "refs/heads/"+b+"^{commit}"); err == nil && sha != "" && !slices.Contains(tips, sha) {
				tips = append(tips, sha)
			}
		}
	}
	if d := a.Discarded; d != nil && d.Tip != "" && !slices.Contains(tips, d.Tip) {
		tips = append(tips, d.Tip)
	}
	if len(tips) == 0 || a.Source == "" {
		return nil, "its commits cannot be found, since branch " + a.Branch + " is not in " + a.Source +
			" and none was recorded, so the pull requests that contain them cannot be looked up"
	}
	unread := func(err error) ([]string, string) {
		return nil, "its commits cannot be read, so the pull requests that contain them cannot be looked up: " + err.Error()
	}
	// Commits the base already holds are not the lane's own.
	own := func(sha string) (bool, error) {
		if a.Base == "" {
			return true, nil
		}
		old, err := isAncestor(a.Source, sha, a.Base)
		return !old, err
	}
	for _, tip := range tips {
		mine, err := own(tip)
		if err != nil {
			return unread(err)
		}
		if !mine {
			continue
		}
		shas = appendOnce(shas, tip)
		edge, err := probe(a.Source, "rev-list", "--boundary", tip, "--not", "--remotes")
		if err != nil {
			return unread(err)
		}
		for _, line := range strings.Fields(edge) {
			sha, ok := strings.CutPrefix(line, "-")
			if !ok {
				continue
			}
			if mine, err := own(sha); err != nil {
				return unread(err)
			} else if mine {
				shas = appendOnce(shas, sha)
			}
		}
	}
	const most = 12
	if len(shas) > most {
		return nil, fmt.Sprintf("it has %d commits to look up, more than the %d read", len(shas), most)
	}
	return shas, ""
}

func appendOnce(list []string, s string) []string {
	if slices.Contains(list, s) {
		return list
	}
	return append(list, s)
}

// treeHolds is why removing the worktree the lane cut would destroy something
// the folder is kept for, or "".
func (s *Store) treeHolds(a *Assignment) string {
	if a.Adopted || a.Worktree == "" {
		return ""
	}
	if _, err := os.Stat(a.Worktree); err != nil {
		return ""
	}
	tree := resolvePath(a.Worktree)
	if _, why := s.scan(resolvePath(s.dir(a.ID)), tree); why != "" {
		return why
	}
	return s.occupied(tree, "")
}

// linkedTree is a worktree inside a lane's folder whose repository is outside
// it.
type linkedTree struct{ path, common string }

// scan reads every repository under root, which is in the lane's folder dir,
// and says why the folder must stay, or "". Symlinks are not followed: what
// they point at is not deleted with the folder.
func (s *Store) scan(dir, root string) (linked []linkedTree, why string) {
	home, known := s.device(dir)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// Deleting walks into whatever is mounted below the folder, and removes
		// that too.
		if known && d.IsDir() {
			if info, err := d.Info(); err == nil {
				if dev, ok := s.deviceOfInfo(info); ok && dev != home {
					why = "another filesystem is mounted at " + p + ", and deleting would reach into it"
					return fs.SkipAll
				}
			}
		}
		var repo string
		switch {
		case d.Name() == ".git":
			repo = filepath.Dir(p)
		case d.IsDir() && bareShaped(p):
			repo = p
		case d.Type().IsRegular() && isBundle(p):
			why = "it holds a git bundle, " + p + ", which may be the only copy of its commits"
			return fs.SkipAll
		default:
			return nil
		}
		t, held := repoHolds(dir, repo)
		if held != "" {
			why = held
			return fs.SkipAll
		}
		if t != nil {
			linked = append(linked, *t)
		}
		// Nothing inside a git directory is read as files.
		if d.IsDir() {
			return fs.SkipDir
		}
		return nil
	})
	if err != nil {
		why = "it cannot all be read: " + err.Error()
	}
	return linked, why
}

func (s *Store) deviceOfInfo(info os.FileInfo) (uint64, bool) {
	if s.devOf != nil {
		return s.devOf(info)
	}
	return deviceOf(info)
}

// device is the filesystem a path is on.
func (s *Store) device(path string) (uint64, bool) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, false
	}
	return s.deviceOfInfo(info)
}

// bareShaped reports whether a directory has the layout of a git directory.
func bareShaped(dir string) bool {
	if info, err := os.Lstat(filepath.Join(dir, "HEAD")); err != nil || !info.Mode().IsRegular() {
		return false
	}
	for _, sub := range []string{"objects", "refs"} {
		if info, err := os.Stat(filepath.Join(dir, sub)); err != nil || !info.IsDir() {
			return false
		}
	}
	return true
}

func isBundle(path string) bool {
	if !strings.HasSuffix(path, ".bundle") {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return true // unreadable is not evidence it holds nothing
	}
	defer f.Close()
	head := make([]byte, 16)
	n, _ := f.Read(head)
	return strings.HasPrefix(string(head[:n]), "# v2 git bundle") || strings.HasPrefix(string(head[:n]), "# v3 git bundle")
}

// repoHolds is why the repository at repo keeps the lane's folder dir, or "".
// linked is set for a worktree of a repository outside dir.
func repoHolds(dir, repo string) (linked *linkedTree, why string) {
	unreadable := func(err error) (*linkedTree, string) {
		return nil, "the repository at " + repo + " cannot be read: " + err.Error()
	}
	out, err := probe(repo, "rev-parse", "--git-dir", "--git-common-dir", "--is-bare-repository")
	if err != nil {
		return unreadable(err)
	}
	f := strings.Split(out, "\n")
	if len(f) != 3 {
		return unreadable(fmt.Errorf("git rev-parse said %q", out))
	}
	abs := func(p string) string {
		if !filepath.IsAbs(p) {
			p = filepath.Join(repo, p)
		}
		return resolvePath(p)
	}
	gitDir, common, bare := abs(f[0]), abs(f[1]), f[2] == "true"

	// A git directory that is not bare and has no .git above it belongs to a
	// working tree somewhere else, and status refuses it.
	if !bare {
		st, err := probe(repo, "status", "--porcelain", "--untracked-files=all", "--ignore-submodules=none")
		if err != nil {
			return unreadable(err)
		}
		if st != "" {
			return nil, "uncommitted changes in " + repo
		}
	}

	// A submodule's commits are stored with the checkout around it, wherever
	// git keeps them, so only its remotes hold them once that checkout goes.
	super, err := probe(repo, "rev-parse", "--show-superproject-working-tree")
	if err != nil {
		return unreadable(err)
	}
	if super != "" && !within(common, dir) {
		commit, err := probe(repo, "rev-list", "-n", "1", "--all", "--reflog", "--not", "--remotes")
		if err != nil {
			return unreadable(err)
		}
		if commit != "" {
			return nil, "the submodule at " + repo + " holds commit or stash " + short(commit) + ", which exists on no remote of it"
		}
		return nil, ""
	}

	if !within(common, dir) {
		// Its branches and stashes are stored outside the folder. A detached
		// HEAD is stored with the worktree and goes with it.
		if _, err := probe(repo, "symbolic-ref", "-q", "HEAD"); err != nil {
			orphan, err := probe(repo, "rev-list", "-n", "1", "HEAD", "--not", "--branches", "--tags", "--remotes")
			if err != nil {
				return unreadable(err)
			}
			if orphan != "" {
				return nil, "the detached HEAD of " + repo + " holds commit " + short(orphan) + ", which no branch holds"
			}
		}
		// The registration is this directory's own when it points back here; a
		// copied tree carries another's.
		back, err := os.ReadFile(filepath.Join(gitDir, "gitdir"))
		points := strings.TrimSpace(string(back))
		if !filepath.IsAbs(points) {
			points = filepath.Join(gitDir, points)
		}
		if err == nil && gitDir != common && samePath(points, filepath.Join(repo, ".git")) {
			if _, err := os.Stat(filepath.Join(gitDir, "locked")); err == nil {
				return nil, "the worktree " + repo + " is locked"
			}
			return &linkedTree{path: repo, common: common}, ""
		}
		return nil, ""
	}

	// Stored inside the folder, so everything in it goes with the folder.
	list, err := probe(repo, "worktree", "list", "--porcelain")
	if err != nil {
		return unreadable(err)
	}
	var tree string
	for _, line := range strings.Split(list, "\n") {
		if p, ok := strings.CutPrefix(line, "worktree "); ok {
			tree = p
			if _, err := os.Stat(p); err == nil && !within(resolvePath(p), dir) {
				return nil, "the checkout " + p + " depends on the repository at " + repo
			}
		}
		// A locked worktree may be on a disk that is not mounted now.
		if strings.HasPrefix(line, "locked") && !within(resolvePath(tree), dir) {
			return nil, "the locked checkout " + tree + " depends on the repository at " + repo
		}
	}
	only := []string{"rev-list", "-n", "1", "--all", "--reflog", "--not"}
	remotes, err := probe(repo, "remote")
	if err != nil {
		return unreadable(err)
	}
	for _, r := range strings.Fields(remotes) {
		url, err := probe(repo, "remote", "get-url", r)
		if err != nil {
			return unreadable(err)
		}
		// A remote that is a path which is gone holds nothing any more.
		if p := strings.TrimPrefix(url, "file://"); !strings.Contains(p, ":") {
			if !filepath.IsAbs(p) {
				p = filepath.Join(repo, p)
			}
			if _, err := os.Stat(p); err != nil {
				continue
			}
		}
		only = append(only, "--remotes="+r)
	}
	commit, err := probe(repo, only...)
	if err != nil {
		return unreadable(err)
	}
	if commit != "" {
		return nil, "the repository at " + repo + " holds commit or stash " + short(commit) + ", which exists on no remote of it"
	}
	return nil, ""
}

// gitCmd is git run on a repository a lane holds. The caller's GIT_ variables
// and the repository's fsmonitor are left out, nothing is written, and git is
// not let climb to a repository above the one asked about.
func gitCmd(ctx context.Context, repo string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "core.fsmonitor=false"}, args...)...)
	cmd.Dir = repo
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "GIT_") {
			cmd.Env = append(cmd.Env, e)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_OPTIONAL_LOCKS=0", "GIT_CEILING_DIRECTORIES="+filepath.Dir(repo))
	return cmd
}

// probe is gitCmd's trimmed output, with git's own words for a failure.
func probe(repo string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	out, err := gitCmd(ctx, repo, args...).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		err = errors.New(reason(string(exit.Stderr)))
	}
	return strings.TrimSpace(string(out)), err
}

// isAncestor reports whether commit a is b or reachable from it.
func isAncestor(repo, a, b string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	err := gitCmd(ctx, repo, "merge-base", "--is-ancestor", a, b).Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return true, nil
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		return false, nil
	}
	return false, err
}

// OpenFile is a path a running process holds: its working directory, its
// executable or a file it has open.
type OpenFile struct {
	PID           int
	Command, Path string
}

// occupied names a process working inside dir, or says that could not be read,
// or is "". own is a file this process itself holds there. What it reads is
// the files processes hold: another user's are visible only to root, and a
// process of this user whose files cannot be read is an error, not an absence.
func (s *Store) occupied(dir, own string) string {
	unread := func(err error) string {
		return "whether a process is working inside it cannot be read: " + err.Error()
	}
	list := openPaths
	if s.ListOpen != nil {
		list = s.ListOpen
	}
	// A listing that failed still names what it did read, and a process
	// working inside is a stronger reason than a listing that is incomplete.
	paths, listErr := list()
	self, seen, found := os.Getpid(), false, ""
	wd, _ := os.Getwd()
	for _, p := range paths {
		if p.PID == self && !seen {
			seen = samePath(p.Path, wd)
		}
		if found == "" && (p.Path == dir || strings.HasPrefix(p.Path, dir+string(filepath.Separator))) &&
			!(p.PID == self && p.Path == own) {
			found = fmt.Sprintf("process %d (%s) is working inside it, at %s", p.PID, p.Command, p.Path)
		}
	}
	if found != "" {
		return found
	}
	if listErr != nil {
		return unread(listErr)
	}
	// A listing that misses this process's own directory would miss another's.
	if !seen {
		return unread(errors.New("the listing does not show this process's own working directory"))
	}
	return ""
}

func openPaths() ([]OpenFile, error) {
	if _, err := os.Readlink("/proc/self/cwd"); err == nil {
		return procPaths("/proc")
	}
	return lsofPaths()
}

// selfHardened are daemons of a user's own that refuse to be inspected and are
// never working in a lane's folder: the ssh session and its agent, and the
// user's service manager. Any other process of this user that refuses is an
// agent or a build that may be.
var selfHardened = map[string]bool{
	"sshd": true, "sshd-session": true, "ssh-agent": true, "gpg-agent": true, "systemd": true, "(sd-pam)": true,
}

// procPaths reads what each process holds from a /proc. It returns what it
// read together with an error when a process of this user would not be read.
func procPaths(root string) ([]OpenFile, error) {
	procs, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var out []OpenFile
	var refused error
	for _, p := range procs {
		pid, err := strconv.Atoi(p.Name())
		if err != nil {
			continue
		}
		dir := filepath.Join(root, p.Name())
		name, _ := os.ReadFile(filepath.Join(dir, "comm"))
		comm := strings.TrimSpace(string(name))
		// A process that went while it was read is gone, not unreadable; one of
		// this user's that will not show its files may be anywhere.
		mine := false
		if info, err := p.Info(); err == nil {
			uid, ok := ownerOf(info)
			mine = ok && uid == os.Getuid()
		}
		refuse := func(err error) {
			if mine && !selfHardened[comm] && !errors.Is(err, fs.ErrNotExist) {
				refused = errors.Join(refused, fmt.Errorf("process %d (%s) is yours and its files cannot be read: %w", pid, comm, err))
			}
		}
		links := []string{filepath.Join(dir, "cwd"), filepath.Join(dir, "exe")}
		fds, err := os.ReadDir(filepath.Join(dir, "fd"))
		if err != nil {
			refuse(err)
		}
		for _, fd := range fds {
			links = append(links, filepath.Join(dir, "fd", fd.Name()))
		}
		for _, l := range links {
			target, err := os.Readlink(l)
			if err != nil {
				refuse(err)
				continue
			}
			out = append(out, OpenFile{pid, comm, target})
		}
	}
	return out, refused
}

func lsofPaths() ([]OpenFile, error) {
	bin, err := exec.LookPath("lsof")
	if err != nil {
		bin = "/usr/sbin/lsof"
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	// lsof exits non-zero when any one file cannot be examined, so the listing
	// is judged by what it holds.
	raw, err := exec.CommandContext(ctx, bin, "-n", "-P", "-l", "-w", "-F", "pcn").Output()
	if len(raw) == 0 || ctx.Err() != nil {
		return nil, fmt.Errorf("lsof: %v", errors.Join(err, ctx.Err()))
	}
	return parseLsof(raw), nil
}

// parseLsof reads `lsof -F pcn`: a p line starts a process, a c line names it,
// and each n line is a path it holds.
func parseLsof(raw []byte) []OpenFile {
	var out []OpenFile
	var cur OpenFile
	for _, line := range strings.Split(string(raw), "\n") {
		if line == "" {
			continue
		}
		switch v := line[1:]; line[0] {
		case 'p':
			cur.PID, _ = strconv.Atoi(v)
		case 'c':
			cur.Command = v
		case 'n':
			cur.Path = v
			out = append(out, cur)
		}
	}
	return out
}

// deleteFolder removes a lane's folder, record last, so an interrupted removal
// leaves a lane a later sweep still finds.
func deleteFolder(dir string) error {
	// Go's module cache and the like are read-only directories.
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			if info, err := d.Info(); err == nil && info.Mode().Perm()&0o700 != 0o700 {
				os.Chmod(p, info.Mode().Perm()|0o700)
			}
		}
		return nil
	})
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if n := e.Name(); n != "assignment.json" && n != "assignment.json.lock" {
			if err := os.RemoveAll(filepath.Join(dir, n)); err != nil {
				return err
			}
		}
	}
	return os.RemoveAll(dir)
}

// within reports whether path is dir or inside it. Both are resolved already.
func within(path, dir string) bool {
	return path == dir || strings.HasPrefix(path, dir+string(filepath.Separator))
}

// resolvePath follows symlinks where the path exists.
func resolvePath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}
