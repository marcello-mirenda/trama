package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

var ErrReviewSnapshot = errors.New("the review snapshot is unavailable")

const reviewPrefix = "refs/trama/reviews/"

// Keep reviewed trees reachable even after the private index is replaced or
// Git prunes unreachable objects. No review commits or branches are created.
func (p *Project) PinReviewTree(ctx context.Context, id, revision string) error {
	if !validProposalID(id) || !validOID(revision) {
		return ErrReviewSnapshot
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if common, err := commonGitDir(ctx, p.root); err != nil || common != p.commonDir {
		return ErrWorktreeChanged
	}
	tree, err := git(ctx, p.root, "rev-parse", "--verify", revision+"^{tree}")
	if err != nil || strings.TrimSpace(tree) != revision {
		return ErrReviewSnapshot
	}
	_, err = git(ctx, p.root, "update-ref", "--no-deref", reviewPrefix+id+"/"+revision, revision)
	return err
}

func (p *Project) CompareReviewTrees(ctx context.Context, id, from, revision string) (Proposal, error) {
	if !validProposalID(id) || !validOID(from) || !validOID(revision) {
		return Proposal{}, ErrReviewSnapshot
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	ctx, cancel := context.WithTimeout(ctx, reviewTimeout)
	defer cancel()
	for _, tree := range []string{from, revision} {
		actual, err := git(ctx, p.root, "rev-parse", "--verify", reviewPrefix+id+"/"+tree)
		if err != nil || strings.TrimSpace(actual) != tree {
			return Proposal{}, ErrReviewSnapshot
		}
	}
	return reviewTree(ctx, p.root, from, revision)
}

func (p *Project) ForgetReviewTrees(ctx context.Context, id string) error {
	if !validProposalID(id) {
		return ErrReviewSnapshot
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if common, err := commonGitDir(ctx, p.root); err != nil || common != p.commonDir {
		return ErrWorktreeChanged
	}
	prefix := reviewPrefix + id + "/"
	refs, err := git(ctx, p.root, "for-each-ref", "--format=%(refname) %(objectname)", prefix)
	if err != nil || refs == "" {
		return err
	}
	var commands strings.Builder
	for _, line := range strings.Split(strings.TrimSpace(refs), "\n") {
		ref, tree, ok := strings.Cut(line, " ")
		if !ok || !strings.HasPrefix(ref, prefix) || !validOID(tree) {
			return ErrReviewSnapshot
		}
		fmt.Fprintf(&commands, "option no-deref\ndelete %s %s\n", ref, tree)
	}
	_, err = gitRun(ctx, p.root, 0, commands.String(), "update-ref", "--stdin")
	return err
}
