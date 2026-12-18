package repository

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

var (
	ErrNotRepository   = errors.New("not a Git working tree")
	ErrUnknownProject  = errors.New("unknown project")
	ErrInvalidPath     = errors.New("invalid project path")
	ErrProjectNotEmpty = errors.New("project folder is not empty")
)

type Commit struct {
	Hash    string `json:"hash"`
	Author  string `json:"author"`
	Date    string `json:"date"`
	Subject string `json:"subject"`
}

type Snapshot struct {
	Commits   []Commit         `json:"commits"`
	Proposals []ProposalBranch `json:"proposals"`
	ID        string           `json:"id"`
	Root      string           `json:"root"`
	Branch    string           `json:"branch"`
	Dirty     bool             `json:"dirty"`
	Files     []string         `json:"files"`
}

type Service struct {
	mu       sync.RWMutex
	projects map[string]*Project
}

func NewService() *Service {
	return &Service{projects: make(map[string]*Project)}
}

type Project struct {
	id        string
	root      string
	commonDir string
	mu        sync.RWMutex
}

func (p *Project) ID() string { return p.id }

func (p *Project) RepositoryKey() string { return p.commonDir }

func (s *Service) Create(ctx context.Context, directory string) (Snapshot, error) {
	if !filepath.IsAbs(directory) {
		return Snapshot{}, ErrInvalidPath
	}
	if err := os.Mkdir(directory, 0755); err != nil && !errors.Is(err, os.ErrExist) {
		return Snapshot{}, err
	}
	directory, err := filepath.EvalSymlinks(directory)
	if err != nil {
		return Snapshot{}, err
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return Snapshot{}, err
	}
	if len(entries) != 0 {
		return Snapshot{}, ErrProjectNotEmpty
	}
	// Reserve the Git directory so concurrent creation requests cannot reinitialize it.
	gitDir := filepath.Join(directory, ".git")
	if err := os.Mkdir(gitDir, 0755); err != nil {
		if errors.Is(err, os.ErrExist) {
			return Snapshot{}, ErrProjectNotEmpty
		}
		return Snapshot{}, err
	}
	if _, err := git(ctx, directory, "init", "--template="); err != nil {
		return Snapshot{}, errors.Join(err, os.RemoveAll(gitDir))
	}
	// Tasks need a base commit even when the new working tree has no files.
	if _, err := git(ctx, directory, "-c", "core.hooksPath=/dev/null", "commit", "--allow-empty", "--only", "--no-gpg-sign", "-m", "Initial commit"); err != nil {
		log.Printf("initial project commit: %v", err)
	}
	return s.Open(ctx, directory)
}

func (s *Service) Open(ctx context.Context, directory string) (Snapshot, error) {
	if !filepath.IsAbs(directory) {
		return Snapshot{}, ErrInvalidPath
	}
	root, err := git(ctx, directory, "rev-parse", "--show-toplevel")
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return Snapshot{}, ErrNotRepository
		}
		return Snapshot{}, err
	}
	canonical, err := filepath.EvalSymlinks(strings.TrimSuffix(root, "\n"))
	if err != nil {
		return Snapshot{}, err
	}
	id := digest([]byte(canonical))
	commonDir, err := commonGitDir(ctx, canonical)
	if err != nil {
		return Snapshot{}, err
	}
	s.mu.Lock()
	project := s.projects[id]
	if project == nil {
		project = &Project{id: id, root: canonical, commonDir: commonDir}
		s.projects[id] = project
	}
	s.mu.Unlock()
	return project.Snapshot(ctx)
}

func (s *Service) Project(id string) (*Project, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if project := s.projects[id]; project != nil {
		return project, nil
	}
	return nil, ErrUnknownProject
}

func (p *Project) Snapshot(ctx context.Context) (Snapshot, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	snapshot := Snapshot{ID: p.id, Root: p.root, Files: []string{}}
	status, err := git(ctx, p.root, "status", "--porcelain=v2", "--branch", "-z", "--untracked-files=normal", "--ignore-submodules=none")
	if err != nil {
		return Snapshot{}, err
	}
	for record := range strings.SplitSeq(status, "\x00") {
		if oid, found := strings.CutPrefix(record, "# branch.oid "); found {
			snapshot.Commits = recentCommits(ctx, p.root, oid)
		}
		if branch, found := strings.CutPrefix(record, "# branch.head "); found {
			snapshot.Branch = branch
		}
		if record != "" && !strings.HasPrefix(record, "# ") {
			snapshot.Dirty = true
			break
		}
	}
	snapshot.Proposals, err = p.proposalBranches(ctx, snapshot.Branch)
	if err != nil {
		snapshot.Proposals = nil
	}

	paths, err := git(ctx, p.root, "ls-files", "--cached", "--others", "--exclude-standard", "--deduplicate", "-z")
	if err != nil {
		return Snapshot{}, err
	}
	root, err := os.OpenRoot(p.root)
	if err != nil {
		return Snapshot{}, err
	}
	defer root.Close()
	for path := range strings.SplitSeq(paths, "\x00") {
		if validatePath(path) != nil {
			continue
		}
		info, err := root.Lstat(path)
		if err == nil && info.Mode().IsRegular() {
			snapshot.Files = append(snapshot.Files, path)
		}
	}
	sort.Strings(snapshot.Files)
	return snapshot, nil
}

// A nil slice signals unavailable history without blocking the editor.
func recentCommits(ctx context.Context, root, oid string) []Commit {
	commits := []Commit{}
	if oid == "(initial)" {
		return commits
	}
	log, err := gitOutput(ctx, root, 1<<20, "log", "-50", "--no-show-signature", "--no-notes", "-z", "--format=%H%x00%an%x00%aI%x00%s", oid, "--")
	if err != nil {
		return nil
	}
	fields := strings.Split(strings.TrimSuffix(log, "\x00"), "\x00")
	if len(fields)%4 != 0 {
		return nil
	}
	for i := 0; i < len(fields); i += 4 {
		commits = append(commits, Commit{Hash: fields[i], Author: fields[i+1], Date: fields[i+2], Subject: fields[i+3]})
	}
	return commits
}

func git(ctx context.Context, directory string, args ...string) (string, error) {
	return gitOutput(ctx, directory, 0, args...)
}

func gitOutput(ctx context.Context, directory string, limit int, args ...string) (string, error) {
	return gitRun(ctx, directory, limit, "", args...)
}

func gitRun(ctx context.Context, directory string, limit int, input string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"--no-optional-locks", "-c", "core.fsmonitor=false"}, args...)...)
	cmd.Dir = directory
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	for _, entry := range cmd.Environ() {
		if !strings.HasPrefix(entry, "GIT_") {
			cmd.Env = append(cmd.Env, entry)
		}
	}
	if limit > 0 {
		output := limitedOutput{remaining: limit}
		cmd.Stdout = &output
		err := cmd.Run()
		if output.exceeded {
			return "", ErrProposalTooLarge
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return output.buffer.String(), err
	}
	output, err := cmd.Output()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return string(output), err
}

type limitedOutput struct {
	buffer    bytes.Buffer
	remaining int
	exceeded  bool
}

func (w *limitedOutput) Write(p []byte) (int, error) {
	if len(p) > w.remaining {
		w.exceeded = true
		return 0, ErrProposalTooLarge
	}
	w.remaining -= len(p)
	return w.buffer.Write(p)
}

func commonGitDir(ctx context.Context, directory string) (string, error) {
	result, err := git(ctx, directory, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(strings.TrimSuffix(result, "\n"))
}

func validatePath(path string) error {
	if path == "." || !fs.ValidPath(path) || !utf8.ValidString(path) || strings.ContainsRune(path, 0) {
		return ErrInvalidPath
	}
	for part := range strings.SplitSeq(path, "/") {
		if strings.EqualFold(part, ".git") {
			return ErrInvalidPath
		}
	}
	return nil
}

func digest(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}
