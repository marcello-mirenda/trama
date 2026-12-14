package repository

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path"
	"strings"
	"syscall"
	"unicode/utf8"
)

const MaxFileBytes = 2 * 1024 * 1024

var (
	ErrUnsupportedFile = errors.New("not a regular UTF-8 text file")
	ErrFileTooLarge    = errors.New("file is too large")
	ErrFileChanged     = errors.New("file content has changed")
)

type Document struct {
	Content string `json:"content"`
	Version string `json:"version"`
}

func (p *Project) HasCommittedFile(ctx context.Context, revision, name string) bool {
	if validatePath(name) != nil {
		return false
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	mode, err := gitOutput(ctx, p.root, 64, "--literal-pathspecs", "ls-tree", "-z", "--format=%(objectmode)", revision, "--", name)
	return err == nil && (mode == "100644\x00" || mode == "100755\x00")
}

func (p *Project) CommittedFiles(ctx context.Context, directory string) []string {
	if validatePath(directory) != nil {
		return nil
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	files, _ := regularTreeFiles(ctx, p.root, "HEAD", directory)
	return files
}

func (w *Worktree) TreeFiles(ctx context.Context, revision string, paths ...string) ([]string, error) {
	return regularTreeFiles(ctx, w.path, revision, paths...)
}

func (w *Worktree) ReadTreeFile(ctx context.Context, revision, name string) (string, error) {
	if err := validatePath(name); err != nil {
		return "", err
	}
	return gitOutput(ctx, w.path, MaxFileBytes, "cat-file", "blob", revision+":"+name)
}

func regularTreeFiles(ctx context.Context, directory, revision string, paths ...string) ([]string, error) {
	args := []string{"--literal-pathspecs", "ls-tree", "-r", "-z", "--format=%(objectmode) %(path)", revision, "--"}
	entries, err := gitOutput(ctx, directory, 1<<20, append(args, paths...)...)
	if err != nil {
		return nil, err
	}
	var files []string
	for entry := range strings.SplitSeq(entries, "\x00") {
		mode, name, _ := strings.Cut(entry, " ")
		if (mode == "100644" || mode == "100755") && validatePath(name) == nil {
			files = append(files, name)
		}
	}
	return files, nil
}

func (p *Project) ReadFile(name string) (Document, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	root, err := os.OpenRoot(p.root)
	if err != nil {
		return Document{}, err
	}
	defer root.Close()
	document, _, err := readDocument(root, name)
	return document, err
}

func (p *Project) SaveFile(name, version, content string) (Document, error) {
	if err := validateContent([]byte(content)); err != nil {
		return Document{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	root, err := os.OpenRoot(p.root)
	if err != nil {
		return Document{}, err
	}
	defer root.Close()
	current, mode, err := readDocument(root, name)
	if err != nil {
		return Document{}, err
	}
	if current.Version != version {
		return Document{}, ErrFileChanged
	}
	if current.Content == content {
		return current, nil
	}

	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return Document{}, err
	}
	temporary := path.Join(path.Dir(name), ".trama-"+hex.EncodeToString(random[:]))
	file, err := root.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return Document{}, err
	}
	defer root.Remove(temporary)
	_, writeErr := file.WriteString(content)
	modeErr := file.Chmod(mode.Perm())
	if err := errors.Join(writeErr, modeErr, file.Close()); err != nil {
		return Document{}, err
	}
	latest, latestMode, err := readDocument(root, name)
	if err != nil {
		return Document{}, err
	}
	if latest.Version != version || latestMode != mode {
		return Document{}, ErrFileChanged
	}
	if err := root.Rename(temporary, name); err != nil {
		return Document{}, err
	}
	return Document{Content: content, Version: digest([]byte(content))}, nil
}

func readDocument(root *os.Root, name string) (Document, os.FileMode, error) {
	if err := validatePath(name); err != nil {
		return Document{}, 0, err
	}
	var current string
	for part := range strings.SplitSeq(name, "/") {
		current = path.Join(current, part)
		info, err := root.Lstat(current)
		if err != nil {
			return Document{}, 0, err
		}
		if (current == name && !info.Mode().IsRegular()) || (current != name && !info.IsDir()) {
			return Document{}, 0, ErrUnsupportedFile
		}
	}
	file, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return Document{}, 0, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return Document{}, 0, err
	}
	if !info.Mode().IsRegular() {
		return Document{}, 0, ErrUnsupportedFile
	}
	content, err := io.ReadAll(io.LimitReader(file, MaxFileBytes+1))
	if err != nil {
		return Document{}, 0, err
	}
	if err := validateContent(content); err != nil {
		return Document{}, 0, err
	}
	return Document{Content: string(content), Version: digest(content)}, info.Mode(), nil
}

func validateContent(content []byte) error {
	if len(content) > MaxFileBytes {
		return ErrFileTooLarge
	}
	if !utf8.Valid(content) || bytes.IndexByte(content, 0) != -1 {
		return ErrUnsupportedFile
	}
	return nil
}
