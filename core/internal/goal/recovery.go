package goal

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"time"

	"trama/core/internal/repository"
)

// RestoreProject rehydrates archived tasks without starting an agent or
// creating another Git worktree. Unavailable checkouts can be retried on refresh.
func (s *Service) RestoreProject(ctx context.Context, project *repository.Project) error {
	s.restoreMu.Lock()
	defer s.restoreMu.Unlock()
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return ErrServiceClosed
	}
	s.starts.Add(1)
	s.mu.Unlock()
	defer s.starts.Done()

	archived, err := s.archivedTasks(project.ID())
	for _, info := range archived {
		if info.WorktreePath == "" && info.State != running && info.State != inReview &&
			!(info.State == discarded && len(info.ReviewRevisions) > 0) {
			continue
		}
		if existing, lookupErr := s.lookup(info.ID); lookupErr == nil {
			existing.mu.Lock()
			active := existing.worktree != nil
			existing.mu.Unlock()
			if active {
				continue
			}
		}
		g := s.restoreTask(ctx, project, info)
		g.mu.Lock()
		s.mu.Lock()
		s.goals[info.ID] = g
		s.mu.Unlock()
		if g.info.State == inReview && (info.State == running || info.Revision != g.info.Revision) {
			s.automaticChecks(g)
		}
		g.mu.Unlock()
	}
	return err
}

func (s *Service) restoreTask(ctx context.Context, project *repository.Project, info Info) *execution {
	g := &execution{project: project, info: info, key: project.RepositoryKey()}
	g.info.interruptChecks("The previous verification was interrupted. Run the check again to obtain a result.")
	for _, event := range info.Activity {
		g.nextEvent = max(g.nextEvent, event.ID)
	}
	// A crash can happen after the proposal ref was saved but before the task
	// archive or worktree cleanup was updated.
	if proposal, err := project.ProposalStatus(ctx, info.ID); info.Kind.IsDevelopment() && err == nil &&
		proposal.BaseCommit == info.BaseCommit && proposal.Target == info.Branch && info.State != discarded {
		g.info.ApplyProposal(proposal)
	}
	closed := g.info.State == queued || g.info.State == accepted || g.info.State == discarded
	if closed {
		g.info.SavedDiff = nil
		g.info.ReviewComments = withoutDrafts(g.info.ReviewComments)
	}
	worktree, err := project.RestoreWorktree(ctx, info.WorktreePath, info.WorktreeGitDir, info.Branch, info.BaseCommit)
	if err != nil {
		_, pathErr := os.Lstat(info.WorktreePath)
		missing := errors.Is(pathErr, os.ErrNotExist) || info.WorktreePath == ""
		if closed && missing {
			g.info.WorktreePath, g.info.WorktreeGitDir = "", ""
			g.info.SavedDiff = nil
			if g.info.State == discarded {
				g.forgetReviewTrees(ctx)
			}
			s.record(&g.info)
			return g
		}
		// Keep the original archive for another attempt, including if another
		// daemon or a surviving agent still owns the checkout.
		if !closed {
			g.info.State, g.info.Outcome = interrupted, interrupted
			g.info.Revision = ""
			g.info.StopRequested = false
			g.finishActivity(interrupted)
		}
		g.info.PreviewURL = ""
		switch {
		case errors.Is(err, repository.ErrWorktreeBusy):
			g.info.Warning = "The worktree is still in use. Reopen the project after the previous process exits."
		case missing:
			g.info.Warning = "The task worktree is missing. The saved history and last recorded diff are available when present."
		default:
			g.info.Warning = "The task worktree registration changed or is inaccessible. The saved history and last recorded diff are available when present."
		}
		return g
	}
	g.worktree = worktree
	g.info.WorktreeGitDir = worktree.GitDirectory()
	g.info.PreviewURL = ""
	if closed {
		// For accepted proposals only remove the checkout if it still contains
		// the saved revision. Any external edits remain available on disk.
		if g.info.State == accepted && !g.info.Kind.IsDevelopment() {
			tree, err := worktree.Tree(ctx, g.info.resultArtifacts()...)
			if err != nil || tree != g.info.Revision {
				g.info.Warning = "The result is archived. The worktree contains additional or inaccessible changes and was kept."
				worktree.Release()
				g.worktree = nil
				return g
			}
		} else if g.info.State != discarded {
			proposal, diffErr := project.ProposalDiff(ctx, info.ID)
			tree, treeErr := worktree.Tree(ctx)
			if diffErr != nil || treeErr != nil || tree != proposal.Revision {
				g.info.Warning = "The proposal branch exists. The worktree contains additional or inaccessible changes and was kept."
				worktree.Release()
				g.worktree = nil
				return g
			}
			g.info.Revision = proposal.Revision
		}
		if err := worktree.Remove(ctx); err != nil {
			worktree.Release()
			g.info.Warning = "The task is closed, but Trama could not remove its worktree."
		} else {
			g.info.WorktreePath, g.info.WorktreeGitDir = "", ""
			g.info.SavedDiff = nil
			if g.info.State == discarded {
				g.forgetReviewTrees(ctx)
			}
		}
		g.worktree = nil
		s.record(&g.info)
		return g
	}

	g.info.State = inReview
	g.info.StopRequested = false
	g.info.LiveActivity = ""
	if info.State == running {
		g.info.Outcome = interrupted
		g.info.Summary = "The previous agent run was interrupted. Review the saved changes or restart the agent."
		g.finishActivity(interrupted)
		g.addEvent(ActivityUpdate{Kind: "status", Message: "Recovered the interrupted task in its existing worktree."})
	}
	previousRevision := info.Revision
	if err := g.captureReview(ctx); err != nil {
		g.info.Warning = "The worktree was recovered, but its current diff is unavailable. Refresh the diff or restart the task."
	} else if info.State == inReview && previousRevision != "" && previousRevision != g.info.Revision {
		g.info.Warning = "The worktree changed while Trama was closed. Review the recovered changes. Previous test results and comments refer to their original revisions."
	}
	g.info.UpdatedAt = max(g.info.UpdatedAt+1, time.Now().UnixMilli())
	s.record(&g.info)
	return g
}

// Capture the latest diff independently of opening the review window. If a
// large or otherwise unreadable diff cannot be saved, keep the affected paths.
func (g *execution) captureReview(ctx context.Context) error {
	proposal, err := g.worktree.Review(ctx, g.info.resultArtifacts()...)
	if err == nil {
		err = g.rememberReview(ctx, proposal, g.info.Revision == "")
	}
	if err == nil {
		g.info.SavedDiff = &proposal
		g.info.setFiles(proposal)
		g.detectLocalCommands(ctx, proposal.Revision)
		g.captureResult(ctx, proposal)
		return nil
	}
	if !g.info.Kind.IsDevelopment() {
		g.info.Result = nil
		g.info.ResultError = "The current result could not be reviewed. Refresh the diff or restart the task."
	}
	changes, changesErr := g.worktree.Changes(ctx, g.info.resultArtifacts()...)
	if changesErr == nil {
		g.info.setFiles(changes)
		g.detectLocalCommands(ctx, changes.Revision)
	} else {
		g.info.Revision = ""
		log.Printf("list recovered task changes: %v", changesErr)
	}
	return fmt.Errorf("save task diff: %w", err)
}
