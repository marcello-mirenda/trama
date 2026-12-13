package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

func (p *Project) CreateWorktree(ctx context.Context) (*Worktree, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	base, err := p.cleanTarget(ctx)
	if err != nil {
		return nil, err
	}
	parent, err := os.MkdirTemp("", "trama-goal-")
	if err != nil {
		return nil, err
	}
	w := &Worktree{project: p, base: base, parent: parent, path: filepath.Join(parent, "checkout")}
	_, err = git(ctx, p.root, "-c", "core.hooksPath=/dev/null", "worktree", "add", "--detach", "--checkout", w.path, base.commit)
	if err == nil {
		var dir string
		dir, err = git(ctx, w.path, "rev-parse", "--absolute-git-dir")
		w.gitDir = strings.TrimSuffix(dir, "\n")
	}
	if err != nil {
		_, _ = git(context.WithoutCancel(ctx), p.root, "worktree", "remove", "--force", w.path)
		_ = os.Remove(parent)
		return nil, err
	}
	return w, nil
}

func (w *Worktree) Directory() string { return w.path }

func (w *Worktree) Branch() string { return strings.TrimPrefix(w.base.branch, "refs/heads/") }

func (w *Worktree) BaseCommit() string { return w.base.commit }

func (w *Worktree) Tree(ctx context.Context) (string, error) { return w.stage(ctx) }

func (w *Worktree) Review(ctx context.Context) (Proposal, error) {
	ctx, cancel := context.WithTimeout(ctx, reviewTimeout)
	defer cancel()
	revision, err := w.stage(ctx)
	if err != nil {
		return Proposal{}, err
	}
	proposal := Proposal{Revision: revision, Files: []ChangedFile{}}
	names, err := w.diff(ctx, maxReviewBytes, revision, "", "--name-status", "-z")
	if err != nil {
		return Proposal{}, err
	}
	if names == "" {
		return proposal, nil
	}
	records := strings.Split(strings.TrimSuffix(names, "\x00"), "\x00")
	if len(records)%2 != 0 {
		return Proposal{}, ErrUnreadableDiff
	}
	remaining := maxReviewBytes - len(names)
	for i := 0; i < len(records); i += 2 {
		status, path := records[i], records[i+1]
		if validatePath(path) != nil || len(status) != 1 {
			return Proposal{}, ErrUnreadableDiff
		}
		if remaining <= 0 {
			return Proposal{}, ErrProposalTooLarge
		}
		patch, err := w.diff(ctx, remaining, revision, path,
			"--submodule=short", "--binary", "--full-index", "--src-prefix=a/", "--dst-prefix=b/")
		if err != nil {
			return Proposal{}, err
		}
		if patch == "" || !utf8.ValidString(patch) {
			return Proposal{}, ErrUnreadableDiff
		}
		proposal.Files = append(proposal.Files, ChangedFile{Path: path, Status: status, Patch: patch})
		remaining -= len(patch)
	}
	return proposal, nil
}

func (w *Worktree) stage(ctx context.Context) (string, error) {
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
	tree, err := git(ctx, w.path, "write-tree")
	return strings.TrimSpace(tree), err
}

func (w *Worktree) diff(ctx context.Context, limit int, revision, path string, options ...string) (string, error) {
	args := []string{"--literal-pathspecs", "diff", "--no-ext-diff", "--no-textconv", "--no-renames", "--no-color", "--no-relative", "--ignore-submodules=none"}
	args = append(args, options...)
	args = append(args, w.base.commit, revision, "--")
	if path != "" {
		args = append(args, path)
	}
	return gitOutput(ctx, w.path, limit, args...)
}

func (w *Worktree) Accept(ctx context.Context, reviewed string) (string, error) {
	p := w.project
	p.mu.Lock()
	defer p.mu.Unlock()
	current, err := w.stage(ctx)
	if err != nil {
		return "", err
	}
	if current != reviewed {
		return "", ErrProposalChanged
	}
	for _, identity := range []string{"GIT_AUTHOR_IDENT", "GIT_COMMITTER_IDENT"} {
		if _, err := git(ctx, p.root, "var", identity); err != nil {
			return "", fmt.Errorf("%w: %w", ErrGitIdentity, err)
		}
	}
	commit, err := git(ctx, p.root, "commit-tree", current, "-p", w.base.commit, "--no-gpg-sign", "-m", "Applica proposta Trama")
	if err != nil {
		return "", err
	}
	commit = strings.TrimSpace(commit)
	destination, err := p.cleanTarget(ctx)
	if errors.Is(err, ErrBranchRequired) || (err == nil && destination != w.base) {
		return "", ErrBaseChanged
	}
	if err != nil {
		return "", err
	}
	_, err = git(ctx, p.root, "-c", "core.hooksPath=/dev/null", "merge", "--ff-only", "--no-edit", "--no-autostash", "--no-overwrite-ignore", commit)
	if err != nil {
		// A failed response can arrive after Git has already advanced the ref.
		head, checkErr := git(context.WithoutCancel(ctx), p.root, "rev-parse", "--verify", w.base.branch)
		if checkErr != nil || strings.TrimSpace(head) != commit {
			return "", fmt.Errorf("%w: %w", ErrIntegration, err)
		}
	}
	return commit, nil
}

func (w *Worktree) Remove(ctx context.Context) error {
	if w.removed {
		return nil
	}
	if _, err := git(ctx, w.project.root, "worktree", "remove", "--force", w.path); err != nil {
		return err
	}
	w.removed = true
	_ = os.Remove(w.parent)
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
	gitDir, err := git(ctx, p.root, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return target{}, err
	}
	for _, marker := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-merge", "rebase-apply", "sequencer", "BISECT_START"} {
		_, err := os.Lstat(filepath.Join(strings.TrimSuffix(gitDir, "\n"), marker))
		if err == nil {
			return target{}, ErrGitOperation
		}
		if !errors.Is(err, os.ErrNotExist) {
			return target{}, err
		}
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

func branchError(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return ErrBranchRequired
	}
	return err
}
