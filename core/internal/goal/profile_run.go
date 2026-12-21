package goal

import (
	"context"
	"errors"
	"log"
	"slices"
	"time"
)

type CheckResult struct {
	CheckID string       `json:"checkId"`
	Name    string       `json:"name"`
	Result  Verification `json:"result"`
	Note    string       `json:"note,omitempty"`
}

func (info Info) ChecksRunning() bool {
	return slices.ContainsFunc(info.CheckResults, func(check CheckResult) bool {
		return check.Result.Status == queued || check.Result.Status == running
	})
}

func (info Info) FailedChecks(revision string) bool {
	return slices.ContainsFunc(info.CheckResults, func(check CheckResult) bool {
		return check.Result.Revision == revision && check.Result.Status != passed
	})
}

func (info *Info) putCheck(check CheckResult) {
	info.CheckResults = slices.Clone(info.CheckResults)
	index := slices.IndexFunc(info.CheckResults, func(old CheckResult) bool {
		return old.CheckID == check.CheckID && old.Result.Revision == check.Result.Revision
	})
	if index >= 0 {
		info.CheckResults[index] = check
	} else {
		info.CheckResults = append(info.CheckResults, check)
	}
	info.UpdatedAt = max(info.UpdatedAt+1, time.Now().UnixMilli())
}

func (info *Info) interruptChecks(note string) {
	if !info.ChecksRunning() {
		return
	}
	info.CheckResults = slices.Clone(info.CheckResults)
	now := time.Now().UnixMilli()
	for i := range info.CheckResults {
		check := &info.CheckResults[i]
		if check.Result.Status == queued || check.Result.Status == running {
			check.Result.Status = interrupted
			check.Result.FinishedAt = now
			check.Note = note
		}
	}
	info.UpdatedAt = max(info.UpdatedAt+1, now)
}

func (s *Service) RunChecks(ctx context.Context, id, revision, checkID string) (Info, error) {
	g, err := s.lookup(id)
	if err != nil {
		return Info{}, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.info.Kind.IsDevelopment() {
		return Info{}, ErrDevelopmentOnly
	}
	if err := g.checkRevision(ctx, revision); err != nil {
		return Info{}, err
	}
	profile, err := s.Profile(g.info.ProjectID)
	if err != nil {
		return Info{}, err
	}
	checks := profile.selectedChecks(checkID, false)
	if len(checks) == 0 {
		return Info{}, ErrNoChecks
	}
	if err := s.startChecks(g, revision, checks, nil); err != nil {
		return Info{}, err
	}
	return g.info, nil
}

// Called with the execution locked when a new review revision is available.
func (s *Service) automaticChecks(g *execution) {
	if !g.info.Kind.IsDevelopment() {
		return
	}
	revision := g.info.Revision
	if revision == "" || g.info.SavedDiff == nil || g.info.SavedDiff.Revision != revision ||
		g.info.ChecksRunning() || slices.Contains(g.info.AutomaticRevisions, revision) {
		return
	}
	profile, err := s.Profile(g.info.ProjectID)
	if err != nil {
		log.Printf("load verification profile: %v", err)
		return
	}
	if profile == nil || !profile.Automatic {
		return
	}
	checks := profile.selectedChecks("", true)
	if g.info.Outcome != "completed" {
		profile.ReviewAgent, profile.FixAttempts = "", 0
	}
	if len(checks) == 0 && profile.ReviewAgent == "" {
		return
	}
	if err := s.startChecks(g, revision, checks, profile); err != nil && !errors.Is(err, ErrServiceClosed) {
		log.Printf("start automatic verification: %v", err)
	}
}

// Persist the scheduled steps and automatic revision marker before launching
// any commands, so a restart never implicitly repeats an interrupted run.
func (s *Service) startChecks(g *execution, revision string, checks []ProfileCheck, profile *VerificationProfile) error {
	if g.info.ChecksRunning() {
		return ErrChecksRunning
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return ErrServiceClosed
	}
	s.runs.Add(1)
	s.mu.Unlock()
	updated := g.info
	for _, check := range checks {
		updated.putCheck(CheckResult{CheckID: check.ID, Name: check.Name,
			Result: Verification{Command: check.Command, Revision: revision, Status: queued}})
	}
	if profile != nil {
		updated.AutomaticRevisions = append(slices.Clone(updated.AutomaticRevisions), revision)
		if profile.ReviewAgent != "" {
			updated.putCheck(reviewCheck(revision, profile.ReviewAgent, queued))
		}
	}
	if err := s.record(&updated); err != nil {
		s.runs.Done()
		return err
	}
	g.info = updated
	go func() {
		defer s.runs.Done()
		s.runChecks(g, revision, checks, profile)
	}()
	return nil
}

func (s *Service) runChecks(g *execution, revision string, checks []ProfileCheck, profile *VerificationProfile) {
	ctx := context.WithValue(s.runContext, worktreeLeaseKey{}, g.worktree.Lease())
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, check := range checks {
		if ctx.Err() != nil {
			g.info.interruptChecks("Verification stopped before the check could run.")
			s.record(&g.info)
			return
		}
		tree, err := g.worktree.Tree(ctx)
		if err != nil || tree != revision {
			g.info.interruptChecks("The worktree changed before the check could run.")
			s.refreshAfterCheck(g)
			return
		}
		result := CheckResult{CheckID: check.ID, Name: check.Name,
			Result: Verification{Command: check.Command, Revision: revision, Status: running, StartedAt: time.Now().UnixMilli()}}
		g.info.putCheck(result)
		s.record(&g.info)
		g.mu.Unlock()

		result.Result = verify(ctx, g.worktree.Directory(), check.Command, revision)

		g.mu.Lock()
		tree, err = g.worktree.Tree(context.WithoutCancel(ctx))
		if err != nil || tree != revision {
			result.Result.Status = interrupted
			result.Note = "The worktree changed during the check. The result belongs to the revision at the start of verification."
			g.info.putCheck(result)
			g.info.interruptChecks("The worktree changed before the check could run.")
			s.refreshAfterCheck(g)
			return
		}
		g.info.putCheck(result)
		if ctx.Err() != nil {
			g.info.interruptChecks("Verification stopped before the check could run.")
			s.record(&g.info)
			return
		}
		s.record(&g.info)
	}
	if profile != nil {
		s.completeAutomaticChecks(ctx, g, revision, checks, *profile)
	}
}

// A check may itself write project files. Record the new review and invalidate
// its previously displayed revision without relabeling any check results.
func (s *Service) refreshAfterCheck(g *execution) {
	g.reviewed = ""
	if err := g.clearPreview(); err != nil {
		log.Printf("clear preview after verification: %v", err)
	}
	g.info.Build = nil
	if err := g.captureReview(context.Background()); err != nil {
		log.Printf("refresh diff after verification: %v", err)
	}
	g.info.Warning = "The worktree changed during verification. Review the current diff and run checks again."
	s.record(&g.info)
}
