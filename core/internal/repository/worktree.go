package repository

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

var (
	ErrDirtyProject     = errors.New("the project has local changes")
	ErrBranchRequired   = errors.New("a checked-out branch with a commit is required")
	ErrGitOperation     = errors.New("a Git operation is in progress")
	ErrBaseChanged      = errors.New("the destination branch or base commit changed")
	ErrProposalChanged  = errors.New("the proposal changed since review")
	ErrWorktreeChanged  = errors.New("the private worktree registration changed")
	ErrWorktreeBusy     = errors.New("the task worktree is still in use")
	ErrProposalTooLarge = errors.New("the proposal exceeds the review size limit")
	ErrUnreadableDiff   = errors.New("the proposal contains a diff that cannot be displayed")
	ErrGitIdentity      = errors.New("Git author or committer identity is unavailable")
	ErrIntegration      = errors.New("Git refused to fast-forward")
)

const (
	maxReviewBytes = 2 * 1024 * 1024
	reviewTimeout  = 20 * time.Second
)

type target struct {
	branch string
	commit string
}

type Worktree struct {
	project *Project
	parent  string
	path    string
	gitDir  string
	base    target
	removed bool
	lease   *os.File
}

type ChangedFile struct {
	Path   string `json:"path"`
	Status string `json:"status"`
	Patch  string `json:"patch"`
}

type Proposal struct {
	Revision string        `json:"revision"`
	Files    []ChangedFile `json:"files"`
}

func (p *Project) CreateWorktree(ctx context.Context, directory string) (*Worktree, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	base, err := p.cleanTarget(ctx)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		return nil, err
	}
	parent, err := os.MkdirTemp(directory, "trama-goal-")
	if err != nil {
		return nil, err
	}
	canonical, err := filepath.EvalSymlinks(parent)
	if err != nil {
		_ = os.Remove(parent)
		return nil, err
	}
	parent = canonical
	w := &Worktree{project: p, base: base, parent: parent, path: filepath.Join(parent, "checkout")}
	w.lease, err = worktreeLease(parent)
	if err != nil {
		_ = os.RemoveAll(parent)
		return nil, err
	}
	_, err = git(ctx, p.root, "-c", "core.hooksPath=/dev/null", "worktree", "add", "--detach", "--checkout", w.path, base.commit)
	if err == nil {
		var dir string
		dir, err = git(ctx, w.path, "rev-parse", "--absolute-git-dir")
		w.gitDir = strings.TrimSuffix(dir, "\n")
	}
	if err != nil {
		_, _ = git(context.WithoutCancel(ctx), p.root, "worktree", "remove", "--force", w.path)
		w.Release()
		_ = os.RemoveAll(parent)
		return nil, err
	}
	return w, nil
}

func (w *Worktree) Directory() string { return w.path }

func (w *Worktree) GitDirectory() string { return w.gitDir }

func (w *Worktree) Lease() *os.File { return w.lease }

func worktreeLease(parent string) (*os.File, error) {
	file, err := os.OpenFile(filepath.Join(parent, ".trama-lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return nil, ErrWorktreeBusy
		}
		return nil, err
	}
	return file, nil
}

func (w *Worktree) Release() {
	if w.lease != nil {
		_ = w.lease.Close()
		w.lease = nil
	}
}

// RestoreWorktree only reattaches to the registered private checkout. The
// destination branch and its working files may have changed since creation.
func (p *Project) RestoreWorktree(ctx context.Context, path, gitDir, branch, baseCommit string) (*Worktree, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	parent := filepath.Dir(path)
	if !filepath.IsAbs(path) || filepath.Base(path) != "checkout" ||
		!strings.HasPrefix(filepath.Base(parent), "trama-goal-") || !validOID(baseCommit) || branch == "" {
		return nil, ErrWorktreeChanged
	}
	entry, err := os.Lstat(filepath.Join(path, ".git"))
	if err != nil {
		return nil, err
	}
	if !entry.Mode().IsRegular() {
		return nil, ErrWorktreeChanged
	}
	actual, err := git(ctx, path, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return nil, err
	}
	actual = strings.TrimSpace(actual)
	common, err := commonGitDir(ctx, path)
	if err != nil || common != p.commonDir || filepath.Dir(actual) != filepath.Join(p.commonDir, "worktrees") ||
		(gitDir != "" && actual != gitDir) {
		return nil, ErrWorktreeChanged
	}
	backlink, err := os.ReadFile(filepath.Join(actual, "gitdir"))
	if err != nil {
		return nil, err
	}
	registered, err := filepath.EvalSymlinks(strings.TrimSpace(string(backlink)))
	local, localErr := filepath.EvalSymlinks(filepath.Join(path, ".git"))
	if err != nil || localErr != nil || registered != local {
		return nil, ErrWorktreeChanged
	}
	if _, err := git(ctx, path, "cat-file", "-e", baseCommit+"^{commit}"); err != nil {
		return nil, ErrWorktreeChanged
	}
	if _, err := git(ctx, path, "symbolic-ref", "--quiet", "HEAD"); !exitCode(err, 1) {
		return nil, ErrWorktreeChanged
	}
	if gitDir == "" {
		// Older archives did not record the Git directory. Only recover their
		// checkout when it is still detached at the original base.
		head, err := git(ctx, path, "rev-parse", "--verify", "HEAD")
		if err != nil || strings.TrimSpace(head) != baseCommit {
			return nil, ErrWorktreeChanged
		}
	}
	lease, err := worktreeLease(parent)
	if err != nil {
		return nil, err
	}
	w := &Worktree{project: p, parent: parent, path: path, gitDir: actual, base: target{branch: headsPrefix + branch, commit: baseCommit}, lease: lease}
	return w, nil
}

func (w *Worktree) Branch() string { return strings.TrimPrefix(w.base.branch, "refs/heads/") }

func (w *Worktree) BaseCommit() string { return w.base.commit }

func (w *Worktree) Tree(ctx context.Context, artifacts ...string) (string, error) {
	return w.stage(ctx, artifacts...)
}

func (w *Worktree) Review(ctx context.Context, artifacts ...string) (Proposal, error) {
	ctx, cancel := context.WithTimeout(ctx, reviewTimeout)
	defer cancel()
	revision, err := w.stage(ctx, artifacts...)
	if err != nil {
		return Proposal{}, err
	}
	return reviewTree(ctx, w.path, w.base.commit, revision)
}

// Changes records the affected files without generating each file's patch.
func (w *Worktree) Changes(ctx context.Context, artifacts ...string) (Proposal, error) {
	ctx, cancel := context.WithTimeout(ctx, reviewTimeout)
	defer cancel()
	revision, err := w.stage(ctx, artifacts...)
	if err != nil {
		return Proposal{}, err
	}
	proposal, _, err := changedFiles(ctx, w.path, w.base.commit, revision)
	return proposal, err
}

func changedFiles(ctx context.Context, directory, base, revision string) (Proposal, int, error) {
	proposal := Proposal{Revision: revision, Files: []ChangedFile{}}
	names, err := treeDiff(ctx, directory, maxReviewBytes, base, revision, "", "--name-status", "-z")
	if err != nil {
		return Proposal{}, 0, err
	}
	remaining := maxReviewBytes - len(names)
	if names == "" {
		return proposal, remaining, nil
	}
	records := strings.Split(strings.TrimSuffix(names, "\x00"), "\x00")
	if len(records)%2 != 0 {
		return Proposal{}, 0, ErrUnreadableDiff
	}
	for i := 0; i < len(records); i += 2 {
		status, path := records[i], records[i+1]
		if validatePath(path) != nil || len(status) != 1 {
			return Proposal{}, 0, ErrUnreadableDiff
		}
		proposal.Files = append(proposal.Files, ChangedFile{Path: path, Status: status})
	}
	return proposal, remaining, nil
}

func reviewTree(ctx context.Context, directory, base, revision string) (Proposal, error) {
	proposal, remaining, err := changedFiles(ctx, directory, base, revision)
	if err != nil {
		return Proposal{}, err
	}
	for i := range proposal.Files {
		if remaining <= 0 {
			return Proposal{}, ErrProposalTooLarge
		}
		patch, err := treeDiff(ctx, directory, remaining, base, revision, proposal.Files[i].Path,
			"--submodule=short", "--binary", "--full-index", "--src-prefix=a/", "--dst-prefix=b/")
		if err != nil {
			return Proposal{}, err
		}
		if patch == "" || !utf8.ValidString(patch) {
			return Proposal{}, ErrUnreadableDiff
		}
		proposal.Files[i].Patch = patch
		remaining -= len(patch)
	}
	return proposal, nil
}

func (w *Worktree) stage(ctx context.Context, artifacts ...string) (string, error) {
	dir, err := git(ctx, w.path, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", err
	}
	if strings.TrimSuffix(dir, "\n") != w.gitDir {
		return "", ErrWorktreeChanged
	}
	if _, err := git(ctx, w.path, "add", "--all", "--", "."); err != nil {
		return "", err
	}
	// Task artifacts are explicitly requested by Trama and may match the
	// project's ignore patterns. Never force-add a directory or other files.
	for _, artifact := range artifacts {
		if err := validatePath(artifact); err != nil || filepath.Base(artifact) != artifact {
			return "", ErrUnsupportedFile
		}
		info, err := os.Lstat(filepath.Join(w.path, artifact))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() && info.Mode()&os.ModeSymlink == 0 {
			continue
		}
		if _, err := git(ctx, w.path, "--literal-pathspecs", "add", "--force", "--", artifact); err != nil {
			return "", err
		}
	}
	tree, err := git(ctx, w.path, "write-tree")
	return strings.TrimSpace(tree), err
}

func treeDiff(ctx context.Context, directory string, limit int, base, revision, path string, options ...string) (string, error) {
	args := []string{"--literal-pathspecs", "diff", "--no-ext-diff", "--no-textconv", "--no-renames", "--no-color", "--no-relative", "--ignore-submodules=none"}
	args = append(args, options...)
	args = append(args, base, revision, "--")
	if path != "" {
		args = append(args, path)
	}
	return gitOutput(ctx, directory, limit, args...)
}

func (w *Worktree) SaveProposal(ctx context.Context, id, reviewed string) (ProposalBranch, error) {
	p := w.project
	p.mu.Lock()
	defer p.mu.Unlock()
	current, err := w.stage(ctx)
	if err != nil {
		return ProposalBranch{}, err
	}
	if current != reviewed {
		return ProposalBranch{}, ErrProposalChanged
	}
	return p.saveProposal(ctx, id, current, w.base)
}

func (w *Worktree) Remove(ctx context.Context) error {
	w.project.mu.Lock()
	defer w.project.mu.Unlock()
	if w.removed {
		return nil
	}
	dir, err := git(ctx, w.path, "rev-parse", "--absolute-git-dir")
	if err != nil || strings.TrimSpace(dir) != w.gitDir {
		return ErrWorktreeChanged
	}
	if _, err := git(ctx, w.project.root, "worktree", "remove", "--force", w.path); err != nil {
		return err
	}
	w.removed = true
	_ = os.RemoveAll(w.parent)
	w.Release()
	return nil
}

func (p *Project) cleanTarget(ctx context.Context) (target, error) {
	commonDir, err := commonGitDir(ctx, p.root)
	if err != nil {
		return target{}, err
	}
	if commonDir != p.commonDir {
		return target{}, ErrBaseChanged
	}
	branch, err := git(ctx, p.root, "symbolic-ref", "--quiet", "HEAD")
	if err != nil {
		return target{}, branchError(err)
	}
	if !strings.HasPrefix(branch, "refs/heads/") {
		return target{}, ErrBranchRequired
	}
	commit, err := git(ctx, p.root, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return target{}, branchError(err)
	}
	if err := p.checkGitOperation(ctx); err != nil {
		return target{}, err
	}
	state, err := git(ctx, p.root, "status", "--porcelain=v1", "-z", "--untracked-files=normal", "--ignore-submodules=none")
	if err != nil {
		return target{}, err
	}
	if state != "" {
		return target{}, ErrDirtyProject
	}
	return target{branch: strings.TrimSpace(branch), commit: strings.TrimSpace(commit)}, nil
}

func (p *Project) checkGitOperation(ctx context.Context) error {
	gitDir, err := git(ctx, p.root, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return err
	}
	for _, marker := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-merge", "rebase-apply", "sequencer", "BISECT_START"} {
		_, err := os.Lstat(filepath.Join(strings.TrimSuffix(gitDir, "\n"), marker))
		if err == nil {
			return ErrGitOperation
		}
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func branchError(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return ErrBranchRequired
	}
	return err
}

func (w *Worktree) ExportReviewed(ctx context.Context, dir string) error {
	_, err := git(ctx, w.path, "checkout-index", "--all", "--prefix="+dir+"/")
	return err
}
