package repository

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

var (
	ErrUnknownProposal = errors.New("unknown task branch")
	ErrUnknownCommit   = errors.New("unknown commit")
	ErrProposalRef     = errors.New("the task branch is unavailable or has moved")
	ErrTargetBranch    = errors.New("the original target branch must be checked out")
	ErrMergeConflict   = errors.New("the proposal conflicts with the target branch")
)

const (
	headsPrefix    = "refs/heads/"
	proposalPrefix = "refs/trama/proposals/"
	proposalFormat = "%(refname)%00%(objectname)%00%(parent)%00%(trailers:key=Trama-Target,valueonly,separator=%x2C)"
	ProposalMerged = "merged"
)

type ProposalBranch struct {
	ID         string `json:"id"`
	Branch     string `json:"branch"`
	Target     string `json:"target"`
	Commit     string `json:"commit"`
	BaseCommit string `json:"baseCommit"`
	Status     string `json:"status"`
}

type MergeResult struct {
	Proposal      ProposalBranch `json:"proposal"`
	Commit        string         `json:"commit,omitempty"`
	AlreadyMerged bool           `json:"alreadyMerged"`
}

func (p *Project) saveProposal(ctx context.Context, id, tree string, base target) (ProposalBranch, error) {
	if !validProposalID(id) {
		return ProposalBranch{}, ErrUnknownProposal
	}
	commonDir, err := commonGitDir(ctx, p.root)
	if err != nil {
		return ProposalBranch{}, err
	}
	if commonDir != p.commonDir {
		return ProposalBranch{}, ErrBaseChanged
	}
	if existing, err := p.storedProposal(ctx, id); err == nil {
		storedTree, err := git(ctx, p.root, "rev-parse", "--verify", existing.Commit+"^{tree}")
		if err != nil || strings.TrimSpace(storedTree) != tree || existing.BaseCommit != base.commit || headsPrefix+existing.Target != base.branch {
			return ProposalBranch{}, ErrProposalRef
		}
		return existing, nil
	} else if !errors.Is(err, ErrUnknownProposal) {
		return ProposalBranch{}, err
	}
	commit, err := p.commitTree(ctx, tree, "-p", base.commit, "-m", "Trama proposal", "-m", "Trama-Target: "+base.branch)
	if err != nil {
		return ProposalBranch{}, err
	}
	branch := "trama/" + id
	refs := fmt.Sprintf("create %s %s\ncreate %s %s\n", headsPrefix+branch, commit, proposalPrefix+id, commit)
	if _, err := gitRun(ctx, p.root, 0, refs, "update-ref", "-m", "Trama: save reviewed proposal", "--stdin"); err != nil {
		return ProposalBranch{}, fmt.Errorf("%w: %w", ErrProposalRef, err)
	}
	return ProposalBranch{ID: id, Branch: branch, Target: strings.TrimPrefix(base.branch, headsPrefix), Commit: commit, BaseCommit: base.commit}, nil
}

func (p *Project) ProposalDiff(ctx context.Context, id string) (Proposal, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	ctx, cancel := context.WithTimeout(ctx, reviewTimeout)
	defer cancel()
	proposal, err := p.storedProposal(ctx, id)
	if err != nil {
		return Proposal{}, err
	}
	tree, err := git(ctx, p.root, "rev-parse", "--verify", proposal.Commit+"^{tree}")
	if err != nil {
		return Proposal{}, err
	}
	return reviewTree(ctx, p.root, proposal.BaseCommit, strings.TrimSpace(tree))
}

func (p *Project) CommitDiff(ctx context.Context, commit string) (Proposal, error) {
	if !validOID(commit) {
		return Proposal{}, ErrUnknownCommit
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	ctx, cancel := context.WithTimeout(ctx, reviewTimeout)
	defer cancel()
	resolved, err := p.refCommit(ctx, commit)
	if err != nil {
		return Proposal{}, err
	}
	if resolved != commit {
		return Proposal{}, ErrUnknownCommit
	}
	parents, err := git(ctx, p.root, "show", "-s", "--no-show-signature", "--format=%P", commit)
	if err != nil {
		return Proposal{}, err
	}
	base, _, _ := strings.Cut(strings.TrimSpace(parents), " ")
	if base == "" {
		base, err = git(ctx, p.root, "hash-object", "-w", "-t", "tree", "--stdin")
		if err != nil {
			return Proposal{}, err
		}
	}
	return reviewTree(ctx, p.root, strings.TrimSpace(base), commit)
}

func (p *Project) RestoreProposalBranch(ctx context.Context, id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	proposal, err := p.storedProposal(ctx, id)
	if err != nil {
		return err
	}
	ref := headsPrefix + proposal.Branch
	tip, err := p.refCommit(ctx, ref)
	if err != nil || tip == proposal.Commit {
		return err
	}
	if tip != "" {
		return ErrProposalRef
	}
	input := fmt.Sprintf("verify %s %s\ncreate %s %s\n", proposalPrefix+id, proposal.Commit, ref, proposal.Commit)
	if _, err := gitRun(ctx, p.root, 0, input, "update-ref", "-m", "Trama: restore proposal branch", "--stdin"); err != nil {
		return fmt.Errorf("%w: %w", ErrProposalRef, err)
	}
	return nil
}

func (p *Project) MergeProposal(ctx context.Context, id string) (MergeResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	proposal, err := p.storedProposal(ctx, id)
	if err != nil {
		return MergeResult{}, err
	}
	targetRef := headsPrefix + proposal.Target
	targetTip, err := p.refCommit(ctx, targetRef)
	if err != nil {
		return MergeResult{}, err
	}
	if targetTip == "" {
		return MergeResult{}, ErrTargetBranch
	}
	already, err := p.isAncestor(ctx, proposal.Commit, targetTip)
	if err != nil || already {
		return MergeResult{Proposal: proposal, AlreadyMerged: already}, err
	}
	destination, err := p.cleanTarget(ctx)
	if errors.Is(err, ErrBranchRequired) || (err == nil && destination.branch != targetRef) {
		return MergeResult{}, ErrTargetBranch
	}
	if err != nil {
		return MergeResult{}, err
	}
	if destination.commit != targetTip {
		return MergeResult{}, ErrBaseChanged
	}
	if err := p.checkProposalTip(ctx, proposal); err != nil {
		return MergeResult{}, err
	}
	fromBase, err := p.isAncestor(ctx, proposal.BaseCommit, destination.commit)
	if err != nil {
		return MergeResult{}, err
	}
	if !fromBase {
		return MergeResult{}, ErrBaseChanged
	}

	commit := proposal.Commit
	if destination.commit != proposal.BaseCommit {
		tree, err := gitOutput(ctx, p.root, 1<<20, "merge-tree", "--write-tree", "--name-only", "--no-messages", destination.commit, proposal.Commit)
		if exitCode(err, 1) {
			return MergeResult{}, ErrMergeConflict
		}
		if err != nil {
			return MergeResult{}, fmt.Errorf("%w: %w", ErrIntegration, err)
		}
		commit, err = p.commitTree(ctx, strings.TrimSpace(tree), "-p", destination.commit, "-p", proposal.Commit, "-m", "Merge "+proposal.Branch)
		if err != nil {
			return MergeResult{}, err
		}
		current, err := p.cleanTarget(ctx)
		if err != nil {
			return MergeResult{}, err
		}
		if current != destination {
			return MergeResult{}, ErrBaseChanged
		}
		if err := p.checkProposalTip(ctx, proposal); err != nil {
			return MergeResult{}, err
		}
	}
	_, err = git(ctx, p.root, "-c", "core.hooksPath=/dev/null", "merge", "--ff-only", "--no-edit", "--no-autostash", "--no-overwrite-ignore", commit)
	if err != nil {
		head, checkErr := p.refCommit(context.WithoutCancel(ctx), targetRef)
		if checkErr != nil || head != commit {
			return MergeResult{}, fmt.Errorf("%w: %w", ErrIntegration, err)
		}
	}
	return MergeResult{Proposal: proposal, Commit: commit}, nil
}

func (p *Project) ProposalStatus(ctx context.Context, id string) (ProposalBranch, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	proposal, err := p.storedProposal(ctx, id)
	if err != nil {
		return ProposalBranch{}, err
	}
	proposal.Status, err = p.proposalStatus(ctx, proposal, "")
	return proposal, err
}

func (p *Project) ContainsCommit(ctx context.Context, ancestor, descendant string) (bool, error) {
	if !validOID(ancestor) || !validOID(descendant) {
		return false, ErrUnknownCommit
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.isAncestor(ctx, ancestor, descendant)
}

func (p *Project) commitTree(ctx context.Context, tree string, args ...string) (string, error) {
	for _, identity := range []string{"GIT_AUTHOR_IDENT", "GIT_COMMITTER_IDENT"} {
		if _, err := git(ctx, p.root, "var", identity); err != nil {
			return "", fmt.Errorf("%w: %w", ErrGitIdentity, err)
		}
	}
	commit, err := git(ctx, p.root, append([]string{"commit-tree", tree, "--no-gpg-sign"}, args...)...)
	return strings.TrimSpace(commit), err
}

func (p *Project) checkProposalTip(ctx context.Context, proposal ProposalBranch) error {
	tip, err := p.refCommit(ctx, headsPrefix+proposal.Branch)
	if err != nil {
		return err
	}
	if tip != proposal.Commit {
		return ErrProposalRef
	}
	return nil
}

func (p *Project) proposalBranches(ctx context.Context, selected string) ([]ProposalBranch, error) {
	records, err := p.proposalRefs(ctx, proposalPrefix)
	if err != nil || len(records) == 0 {
		return records, err
	}
	for i, proposal := range records {
		status, err := p.proposalStatus(ctx, proposal, selected)
		if err != nil {
			return nil, err
		}
		records[i].Status = status
	}
	return records, nil
}

func (p *Project) proposalStatus(ctx context.Context, proposal ProposalBranch, selected string) (string, error) {
	target, err := p.refCommit(ctx, headsPrefix+proposal.Target)
	if err != nil || target == "" {
		return "targetMissing", err
	}
	already, err := p.isAncestor(ctx, proposal.Commit, target)
	if err != nil || already {
		return ProposalMerged, err
	}
	tip, err := p.refCommit(ctx, headsPrefix+proposal.Branch)
	switch {
	case err != nil:
		return "", err
	case tip == "":
		return "missing", nil
	case tip != proposal.Commit:
		return "changed", nil
	case selected != proposal.Target:
		return "otherBranch", nil
	default:
		return "ready", nil
	}
}

func (p *Project) storedProposal(ctx context.Context, id string) (ProposalBranch, error) {
	if !validProposalID(id) {
		return ProposalBranch{}, ErrUnknownProposal
	}
	records, err := p.proposalRefs(ctx, proposalPrefix+id)
	if err != nil {
		return ProposalBranch{}, err
	}
	for _, record := range records {
		if record.ID == id {
			return record, nil
		}
	}
	return ProposalBranch{}, ErrUnknownProposal
}

func (p *Project) proposalRefs(ctx context.Context, pattern string) ([]ProposalBranch, error) {
	refs, err := gitOutput(ctx, p.root, 1<<20, "for-each-ref", "--sort=-creatordate", "--format="+proposalFormat, pattern)
	if err != nil {
		return nil, err
	}
	records := []ProposalBranch{}
	for line := range strings.SplitSeq(refs, "\n") {
		fields := strings.Split(line, "\x00")
		if len(fields) != 4 {
			continue
		}
		id, _ := strings.CutPrefix(fields[0], proposalPrefix)
		target, branch := strings.CutPrefix(strings.TrimSpace(fields[3]), headsPrefix)
		if !validProposalID(id) || !validOID(fields[1]) || !validOID(fields[2]) || !branch || target == "" {
			continue
		}
		records = append(records, ProposalBranch{ID: id, Branch: "trama/" + id, Target: target, Commit: fields[1], BaseCommit: fields[2]})
	}
	return records, nil
}

func (p *Project) refCommit(ctx context.Context, ref string) (string, error) {
	commit, err := git(ctx, p.root, "rev-parse", "--verify", "--quiet", "--end-of-options", ref+"^{commit}")
	if exitCode(err, 1) {
		return "", nil
	}
	return strings.TrimSpace(commit), err
}

func (p *Project) isAncestor(ctx context.Context, ancestor, descendant string) (bool, error) {
	_, err := git(ctx, p.root, "merge-base", "--is-ancestor", ancestor, descendant)
	if exitCode(err, 1) {
		return false, nil
	}
	return err == nil, err
}

func exitCode(err error, status int) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == status
}

func validProposalID(id string) bool { return len(id) == 32 && validHex(id) }

func validOID(id string) bool { return (len(id) == 40 || len(id) == 64) && validHex(id) }

func validHex(id string) bool {
	_, err := hex.DecodeString(id)
	return err == nil && strings.ToLower(id) == id
}
