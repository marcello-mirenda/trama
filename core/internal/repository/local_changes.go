package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"unicode/utf8"
)

var (
	ErrInvalidLocalAction   = errors.New("invalid local change action")
	ErrInvalidCommitMessage = errors.New("invalid commit message")
	ErrMissingLocalChange   = errors.New("the file no longer has that change")
	ErrUnknownStash         = errors.New("the Git stash no longer exists")
	ErrLocalGitCommand      = errors.New("Git could not complete the operation")
)

const MaxCommitMessage = 4096

type ChangeArea string

const (
	Staged    ChangeArea = "staged"
	Unstaged  ChangeArea = "unstaged"
	Untracked ChangeArea = "untracked"
)

type LocalChange struct {
	Path   string     `json:"path"`
	Area   ChangeArea `json:"area"`
	Status string     `json:"status"`
}

type LocalChanges struct {
	Files        []LocalChange `json:"files"`
	Stashes      []Stash       `json:"stashes"`
	Dirty        bool          `json:"dirty"`
	HasHead      bool          `json:"hasHead"`
	HasStaged    bool          `json:"hasStaged"`
	InProgress   bool          `json:"inProgress"`
	HiddenPaths  bool          `json:"hiddenPaths"`
	trackedPaths []string
}

type LocalAction struct {
	Action  string `json:"action"`
	Path    string `json:"path"`
	Message string `json:"message"`
	Stash   string `json:"stash"`
}

func (p *Project) LocalChanges(ctx context.Context) (LocalChanges, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	changes, err := p.localStatus(ctx, "")
	if err != nil {
		return LocalChanges{}, err
	}
	if err := p.checkGitOperation(ctx); err != nil {
		if !errors.Is(err, ErrGitOperation) {
			return LocalChanges{}, err
		}
		changes.InProgress = true
	}
	head, err := p.refCommit(ctx, "HEAD")
	if err != nil {
		return LocalChanges{}, err
	}
	changes.HasHead = head != ""
	changes.Stashes, err = p.stashes(ctx)
	return changes, err
}

func (p *Project) localStatus(ctx context.Context, path string) (LocalChanges, error) {
	args := []string{"--literal-pathspecs", "status", "--porcelain=v1", "-z", "--no-renames", "--untracked-files=all", "--ignore-submodules=none"}
	if path != "" {
		args = append(args, "--", path)
	}
	status, err := git(ctx, p.root, args...)
	if err != nil {
		return LocalChanges{}, err
	}
	changes := LocalChanges{Files: []LocalChange{}, Dirty: status != ""}
	for record := range strings.SplitSeq(strings.TrimSuffix(status, "\x00"), "\x00") {
		if record == "" {
			continue
		}
		if len(record) < 4 || record[2] != ' ' {
			return LocalChanges{}, ErrUnreadableDiff
		}
		path := record[3:]
		code := record[:2]
		conflict := unmerged(code)
		changes.InProgress = changes.InProgress || conflict
		if code != "??" {
			changes.trackedPaths = append(changes.trackedPaths, path)
			changes.HasStaged = changes.HasStaged || (code[0] != ' ' && !conflict)
		}
		if validatePath(path) != nil {
			changes.HiddenPaths = true
			continue
		}
		switch {
		case code == "??":
			changes.Files = append(changes.Files, LocalChange{path, Untracked, "A"})
		case conflict:
			changes.Files = append(changes.Files, LocalChange{path, Unstaged, "U"})
		default:
			if code[0] != ' ' {
				changes.Files = append(changes.Files, LocalChange{path, Staged, code[:1]})
			}
			if code[1] != ' ' {
				changes.Files = append(changes.Files, LocalChange{path, Unstaged, code[1:]})
			}
		}
	}
	return changes, nil
}

func unmerged(code string) bool {
	switch code {
	case "DD", "AU", "UD", "UA", "DU", "AA", "UU":
		return true
	}
	return false
}

func (p *Project) LocalDiff(ctx context.Context, path string, area ChangeArea) (ChangedFile, error) {
	if err := validatePath(path); err != nil {
		return ChangedFile{}, err
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	changes, err := p.localStatus(ctx, path)
	if err != nil {
		return ChangedFile{}, err
	}
	index := slices.IndexFunc(changes.Files, func(file LocalChange) bool { return file.Path == path && file.Area == area })
	if index < 0 {
		return ChangedFile{}, ErrMissingLocalChange
	}
	file := ChangedFile{Path: path, Status: changes.Files[index].Status}
	if area == Untracked {
		file.Patch, err = p.untrackedPatch(path)
	} else {
		args := []string{"--literal-pathspecs", "diff", "--no-ext-diff", "--no-textconv", "--no-renames", "--no-color", "--no-relative", "--ignore-submodules=none", "--submodule=short"}
		if area == Staged {
			args = append(args, "--cached")
		}
		file.Patch, err = gitOutput(ctx, p.root, maxReviewBytes, append(args, "--", path)...)
	}
	if err == nil && !utf8.ValidString(file.Patch) {
		err = ErrUnreadableDiff
	}
	return file, err
}

func (p *Project) untrackedPatch(path string) (string, error) {
	root, err := os.OpenRoot(p.root)
	if err != nil {
		return "", err
	}
	defer root.Close()
	document, _, err := readDocument(root, path)
	if errors.Is(err, ErrUnsupportedFile) {
		return "", nil
	}
	if err != nil || document.Content == "" {
		return "", err
	}
	lines := strings.Count(document.Content, "\n")
	if !strings.HasSuffix(document.Content, "\n") {
		lines++
	}
	if len(document.Content)+lines > maxReviewBytes-64 {
		return "", ErrProposalTooLarge
	}
	var patch strings.Builder
	fmt.Fprintf(&patch, "@@ -0,0 +1,%d @@\n", lines)
	for line := range strings.SplitSeq(strings.TrimSuffix(document.Content, "\n"), "\n") {
		patch.WriteByte('+')
		patch.WriteString(line)
		patch.WriteByte('\n')
	}
	if !strings.HasSuffix(document.Content, "\n") {
		patch.WriteString("\\ No newline at end of file\n")
	}
	return patch.String(), nil
}

func (p *Project) UpdateLocalChanges(ctx context.Context, action LocalAction) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	commonDir, err := commonGitDir(ctx, p.root)
	if err != nil {
		return err
	}
	if commonDir != p.commonDir {
		return ErrBaseChanged
	}
	if err := p.checkGitOperation(ctx); err != nil {
		return err
	}
	changes, err := p.localStatus(ctx, "")
	if err != nil {
		return err
	}
	if changes.InProgress {
		return ErrGitOperation
	}

	var args []string
	switch action.Action {
	case "stage", "unstage":
		if err := validatePath(action.Path); err != nil {
			return err
		}
		unstage := action.Action == "unstage"
		if !slices.ContainsFunc(changes.Files, func(file LocalChange) bool {
			return file.Path == action.Path && (file.Area == Staged) == unstage
		}) {
			return ErrMissingLocalChange
		}
		args = []string{"--literal-pathspecs", "add", "--all", "--", action.Path}
		if unstage {
			head, err := p.refCommit(ctx, "HEAD")
			if err != nil {
				return err
			}
			if head == "" {
				args = []string{"--literal-pathspecs", "rm", "--cached", "--force", "--", action.Path}
			} else {
				args = []string{"--literal-pathspecs", "restore", "--staged", "--", action.Path}
			}
		}
	case "stageAll":
		args = []string{"add", "--all", "--", "."}
	case "commit":
		message := strings.TrimSpace(action.Message)
		if message == "" || len(message) > MaxCommitMessage || strings.ContainsRune(message, 0) {
			return ErrInvalidCommitMessage
		}
		args = []string{"commit", "--message", message}
		if !changes.HasStaged {
			head, err := p.refCommit(ctx, "HEAD")
			if err != nil {
				return err
			}
			if head != "" || changes.Dirty {
				return ErrMissingLocalChange
			}
			args = append(args, "--allow-empty")
		}
	case "stash":
		if !changes.Dirty {
			return nil
		}
		head, err := p.refCommit(ctx, "HEAD")
		if err != nil {
			return err
		}
		if head == "" {
			return ErrBranchRequired
		}
		if err := p.checkIgnoredPaths(ctx, changes.trackedPaths); err != nil {
			return err
		}
		args = []string{"stash", "push", "--include-untracked", "--message", "Trama local changes"}
	case "applyStash":
		if changes.Dirty {
			return ErrDirtyProject
		}
		if !validOID(action.Stash) {
			return ErrUnknownStash
		}
		stashes, err := p.stashes(ctx)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(stashes, func(stash Stash) bool { return stash.Commit == action.Stash }) {
			return ErrUnknownStash
		}
		paths, err := p.stashPaths(ctx, action.Stash)
		if err != nil {
			return err
		}
		if err := p.checkIgnoredPaths(ctx, paths); err != nil {
			return err
		}
		args = []string{"stash", "apply", "--index", action.Stash}
	default:
		return ErrInvalidLocalAction
	}
	output, err := git(ctx, p.root, args...)
	if err == nil {
		if action.Action == "stash" {
			remaining, err := p.localStatus(ctx, "")
			if err != nil {
				return err
			}
			if remaining.Dirty {
				return ErrIncompleteStash
			}
		}
		return nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		message := strings.TrimSpace(string(exit.Stderr))
		if message == "" {
			message = strings.TrimSpace(output)
		}
		if message != "" {
			return fmt.Errorf("%w: %s", ErrLocalGitCommand, strings.ToValidUTF8(message[:min(600, len(message))], "�"))
		}
	}
	return fmt.Errorf("%w: %v", ErrLocalGitCommand, err)
}
