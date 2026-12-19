package goal

import (
	"context"
	"log"
	"slices"
	"time"

	"trama/core/internal/repository"
)

type ReviewRevision struct {
	Number    int    `json:"number"`
	Revision  string `json:"revision"`
	CreatedAt int64  `json:"createdAt"`
}

// The execution lock protects both the review sequence and the saved diff.
func (g *execution) rememberReview(ctx context.Context, proposal repository.Proposal, newRound bool) error {
	if !g.info.Kind.IsDevelopment() {
		return nil
	}
	// Older archives contain only the last diff. Keep it when its tree is
	// still present, including when recovery discovers a changed checkout.
	if len(g.info.ReviewRevisions) == 0 && g.info.SavedDiff != nil {
		if err := g.appendReview(ctx, g.info.SavedDiff.Revision, g.info.UpdatedAt); err != nil {
			log.Printf("recover review snapshot: %v", err)
		}
	}
	revisions := g.info.ReviewRevisions
	if !newRound && len(revisions) > 0 && revisions[len(revisions)-1].Revision == proposal.Revision {
		return g.project.PinReviewTree(ctx, g.info.ID, proposal.Revision)
	}
	return g.appendReview(ctx, proposal.Revision, time.Now().UnixMilli())
}

func (g *execution) appendReview(ctx context.Context, revision string, timestamp int64) error {
	if err := g.project.PinReviewTree(ctx, g.info.ID, revision); err != nil {
		return err
	}
	g.info.ReviewRevisions = append(slices.Clone(g.info.ReviewRevisions), ReviewRevision{
		Number: len(g.info.ReviewRevisions) + 1, Revision: revision, CreatedAt: timestamp,
	})
	return nil
}

func (s *Service) CompareReviews(ctx context.Context, id, from, revision string) (repository.Proposal, error) {
	g, err := s.lookup(id)
	if err != nil {
		return repository.Proposal{}, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.info.State == running {
		return repository.Proposal{}, ErrGoalRunning
	}
	if g.info.State != inReview || !g.info.Kind.IsDevelopment() {
		return repository.Proposal{}, ErrClosedGoal
	}
	if revision == "" || revision != g.reviewed || revision != g.info.Revision {
		return repository.Proposal{}, ErrReviewNeeded
	}
	revisions := g.info.ReviewRevisions
	if len(revisions) < 2 || revisions[len(revisions)-1].Revision != revision ||
		!slices.ContainsFunc(revisions[:len(revisions)-1], func(snapshot ReviewRevision) bool {
			return snapshot.Revision == from
		}) {
		return repository.Proposal{}, repository.ErrReviewSnapshot
	}
	// This diff is descriptive only. The reviewed tree and comment anchors
	// still refer to the current proposal compared with its original base.
	return g.project.CompareReviewTrees(ctx, id, from, revision)
}

func (g *execution) forgetReviewTrees(ctx context.Context) {
	if !g.info.Kind.IsDevelopment() {
		return
	}
	const warning = "Trama could not remove the discarded review snapshots."
	if err := g.project.ForgetReviewTrees(ctx, g.info.ID); err != nil {
		log.Printf("remove discarded review snapshots: %v", err)
		g.info.Warning = warning
		return
	}
	g.info.ReviewRevisions = nil
	if g.info.Warning == warning {
		g.info.Warning = ""
	}
}
