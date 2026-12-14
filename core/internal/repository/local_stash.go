package repository

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"
)

var (
	ErrIgnoredStashPath = errors.New("the stash operation would overwrite an ignored path")
	ErrIncompleteStash  = errors.New("local changes remain after stashing")
)

type Stash struct {
	Commit  string `json:"commit"`
	Ref     string `json:"ref"`
	Subject string `json:"subject"`
}

func (p *Project) stashes(ctx context.Context) ([]Stash, error) {
	output, err := git(ctx, p.root, "stash", "list", "--no-show-signature", "--no-notes", "--no-color", "-z", "--format=%H%x00%gd%x00%gs")
	if err != nil {
		return nil, err
	}
	stashes := []Stash{}
	if output == "" {
		return stashes, nil
	}
	fields := strings.Split(strings.TrimSuffix(output, "\x00"), "\x00")
	if len(fields)%3 != 0 {
		return nil, ErrUnreadableDiff
	}
	for i := 0; i < len(fields); i += 3 {
		stashes = append(stashes, Stash{fields[i], fields[i+1], fields[i+2]})
	}
	return stashes, nil
}

func (p *Project) stashPaths(ctx context.Context, stash string) ([]string, error) {
	var paths []string
	// The stash stores the worktree and index in separate trees, with an optional untracked parent.
	for _, tree := range []string{stash, stash + "^2"} {
		output, err := git(ctx, p.root, "diff", "--name-only", "--no-renames", "--ignore-submodules=none", "-z", stash+"^1", tree, "--")
		if err != nil {
			return nil, err
		}
		paths = append(paths, strings.Split(strings.TrimSuffix(output, "\x00"), "\x00")...)
	}
	untracked, err := p.refCommit(ctx, stash+"^3")
	if err != nil || untracked == "" {
		return paths, err
	}
	output, err := git(ctx, p.root, "ls-tree", "--full-tree", "-r", "--name-only", "-z", untracked)
	return append(paths, strings.Split(strings.TrimSuffix(output, "\x00"), "\x00")...), err
}

func (p *Project) checkIgnoredPaths(ctx context.Context, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	output, err := git(ctx, p.root, "ls-files", "--others", "--ignored", "--exclude-standard", "--directory", "--no-empty-directory", "-z")
	if err != nil || output == "" {
		return err
	}
	affected := make(map[string]bool, len(paths))
	for _, name := range paths {
		if name != "" {
			affected[name] = true
		}
	}
	ignoredDirectories := map[string]bool{}
	// Git stash can overwrite ignored files when writing a tracked path back to disk.
	for record := range strings.SplitSeq(strings.TrimSuffix(output, "\x00"), "\x00") {
		name, directory := strings.CutSuffix(record, "/")
		if directory {
			ignoredDirectories[name] = true
		}
		for prefix := name; prefix != "."; prefix = path.Dir(prefix) {
			if affected[prefix] {
				return fmt.Errorf("%w: %q", ErrIgnoredStashPath, name)
			}
		}
	}
	if len(ignoredDirectories) == 0 {
		return nil
	}
	root, err := os.OpenRoot(p.root)
	if err != nil {
		return err
	}
	defer root.Close()
	for name := range affected {
		var prefix string
		insideIgnored := false
		for component := range strings.SplitSeq(name, "/") {
			prefix = path.Join(prefix, component)
			if insideIgnored {
				info, err := root.Lstat(prefix)
				if errors.Is(err, fs.ErrNotExist) {
					break
				}
				if err != nil {
					return err
				}
				if prefix == name || !info.IsDir() {
					return fmt.Errorf("%w: %q", ErrIgnoredStashPath, prefix)
				}
			}
			insideIgnored = insideIgnored || ignoredDirectories[prefix]
		}
	}
	return nil
}
