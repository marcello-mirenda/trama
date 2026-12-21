package goal

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"time"

	"trama/core/internal/repository"
)

var (
	ErrInvalidCommand = errors.New("invalid verification command")
	ErrConfirmTests   = errors.New("test failure must be acknowledged")
)

const (
	passed        = "passed"
	maxTestOutput = 64 * 1024
)

type Verification struct {
	Command    string `json:"command"`
	Revision   string `json:"revision"`
	Status     string `json:"status"`
	ExitCode   *int   `json:"exitCode,omitempty"`
	Output     string `json:"output,omitempty"`
	Truncated  bool   `json:"truncated,omitempty"`
	FinishedAt int64  `json:"finishedAt"`
	StartedAt  int64  `json:"startedAt,omitempty"`
	DurationMS int64  `json:"durationMs"`
}

func validCommand(command string) bool {
	return command != "" && len(command) <= MaxPromptBytes && !strings.ContainsRune(command, 0)
}

func (s *Service) Verify(ctx context.Context, id, command string) (Info, error) {
	command = strings.TrimSpace(command)
	if !validCommand(command) {
		return Info{}, ErrInvalidCommand
	}
	g, err := s.lookup(id)
	if err != nil {
		return Info{}, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.info.Kind.IsDevelopment() {
		return Info{}, ErrDevelopmentOnly
	}
	if g.info.State != inReview {
		return Info{}, ErrClosedGoal
	}
	if g.info.ChecksRunning() {
		return Info{}, ErrChecksRunning
	}
	if g.reviewed == "" {
		return Info{}, ErrReviewNeeded
	}
	revision, err := g.worktree.Tree(ctx)
	if err != nil {
		return Info{}, err
	}
	if revision != g.reviewed {
		return Info{}, repository.ErrProposalChanged
	}
	result := verify(context.WithValue(ctx, worktreeLeaseKey{}, g.worktree.Lease()), g.worktree.Directory(), command, revision)
	g.info.Verification = &result
	g.info.UpdatedAt = max(g.info.UpdatedAt+1, result.FinishedAt)
	s.record(&g.info)
	return g.info, nil
}

func verify(ctx context.Context, directory, command, revision string) Verification {
	started := time.Now()
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := localCommand(ctx, "/bin/sh", "-c", command)
	cmd.Dir = directory
	output := &testOutput{}
	cmd.Stdout, cmd.Stderr = output, output
	err := cmd.Run()
	result := Verification{Command: command, Revision: revision, Status: passed, StartedAt: started.UnixMilli(),
		FinishedAt: time.Now().UnixMilli(), DurationMS: time.Since(started).Milliseconds()}
	if cmd.ProcessState != nil {
		if code := cmd.ProcessState.ExitCode(); code >= 0 {
			result.ExitCode = &code
		}
	}
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		result.Status = "timedOut"
	case errors.Is(ctx.Err(), context.Canceled):
		result.Status = "interrupted"
	case err != nil:
		result.Status = "failed"
		if output.buffer.Len() == 0 {
			_, _ = output.Write([]byte(err.Error()))
		}
	}
	result.Output = strings.ToValidUTF8(output.buffer.String(), "�")
	result.Truncated = output.truncated
	return result
}

type testOutput struct {
	buffer    bytes.Buffer
	truncated bool
}

func (o *testOutput) Write(p []byte) (int, error) {
	size := min(len(p), maxTestOutput-o.buffer.Len())
	o.truncated = o.truncated || size < len(p)
	_, _ = o.buffer.Write(p[:size])
	return len(p), nil
}
