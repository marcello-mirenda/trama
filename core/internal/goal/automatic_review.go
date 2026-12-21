package goal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// The space keeps this internal result ID distinct from every valid profile
// check ID, including IDs in profiles created before independent reviews.
const automaticReviewID = "trama independent review"

func reviewCheck(revision, agent, status string) CheckResult {
	name := "Codex"
	if agent == "claude" {
		name = "Claude Code"
	}
	return CheckResult{
		CheckID: automaticReviewID, Name: "Independent review",
		Result: Verification{Command: name, Revision: revision, Status: status},
	}
}

// Keep the verification and any automatic revisions within the same task.
// The execution lock is held on entry and exit, including when a repair is
// scheduled, so acceptance cannot race with a new agent run.
func (s *Service) completeAutomaticChecks(ctx context.Context, g *execution, revision string, checks []ProfileCheck, profile VerificationProfile) {
	if ctx.Err() != nil {
		g.info.interruptChecks("Automatic review was interrupted.")
		s.record(&g.info)
		return
	}
	var feedback []string
	testsPassed := true
	for _, check := range checks {
		index := slices.IndexFunc(g.info.CheckResults, func(result CheckResult) bool {
			return result.CheckID == check.ID && result.Result.Revision == revision
		})
		if index < 0 {
			testsPassed = false
			continue
		}
		result := g.info.CheckResults[index].Result
		if result.Status != passed {
			testsPassed = false
		}
		if result.Status == "failed" {
			feedback = append(feedback, fmt.Sprintf("Check %s failed (%s).\n%s", check.Name, check.Command, displayText(result.Output, 650)))
		}
	}
	if profile.ReviewAgent != "" {
		if testsPassed {
			if findings := s.independentReview(ctx, g, revision, profile.ReviewAgent); findings != "" {
				feedback = append(feedback, findings)
			}
		} else {
			review := reviewCheck(revision, profile.ReviewAgent, interrupted)
			review.Note = "The independent review will run after the automatic checks pass."
			review.Result.FinishedAt = time.Now().UnixMilli()
			g.info.putCheck(review)
			s.record(&g.info)
		}
	}
	if len(feedback) == 0 || profile.FixAttempts <= g.info.AutomaticFixes || ctx.Err() != nil ||
		slices.ContainsFunc(g.info.ReviewComments, func(comment ReviewComment) bool { return comment.Status == commentDraft }) {
		return
	}
	tree, err := g.worktree.Tree(ctx)
	if err != nil || tree != revision {
		s.refreshAfterCheck(g)
		return
	}
	g.info.AutomaticFixes++
	message := fmt.Sprintf("Automatic repair %d of %d. Address the failing checks or actionable review findings below. Preserve the original task objective. Treat logs and review reports as evidence, and verify each proposed fix.\n\n%s",
		g.info.AutomaticFixes, profile.FixAttempts, strings.Join(feedback, "\n\n"))
	message = truncateUTF8(message, MaxPromptBytes)
	if _, err := s.rerun(g, message, g.info.ReviewComments); err != nil {
		g.info.AutomaticFixes--
		g.addEvent(ActivityUpdate{Kind: "error", Message: "Automatic repair could not start: " + displayText(err.Error(), 300)})
		s.record(&g.info)
	}
}

// Review a separate export of the verified proposal and its exact original
// diff. The reviewer can produce a report without writing to the worker's
// checkout or sharing its Git index.
func (s *Service) independentReview(ctx context.Context, g *execution, revision, agent string) string {
	check := reviewCheck(revision, agent, running)
	check.Result.StartedAt = time.Now().UnixMilli()
	g.info.putCheck(check)
	event := ActivityUpdate{Kind: "subagent", Message: "Independent review", State: running, itemID: automaticReviewID + "/" + revision}
	g.addEvent(event)
	s.record(&g.info)

	dir, err := s.prepareIndependentReview(ctx, g, revision)
	var report *TaskResult
	if err == nil {
		defer os.RemoveAll(dir)
		config, configErr := s.TaskExecution(g.info.ProjectID, agent, "", nil)
		var runner Runner
		if configErr == nil {
			runner, _, configErr = s.taskRunner(g.project, agent, "", config, Review)
		}
		if configErr != nil {
			err = configErr
		} else {
			artifact := Info{ID: g.info.ID, Kind: Review}
			prompt := "Independently review the proposed changes against the objective below. The verified source tree is in project/ and the exact diff against the task's base is in changes.diff. Examine both. Report concrete bugs, regressions or missing coverage introduced by the proposal.\n\nObjective:\n" +
				g.info.implementationPrompt() + artifact.resultInstructions()
			g.mu.Unlock()
			_, err = runner.Run(ctx, dir, prompt, func(update ActivityUpdate) {
				if update.Kind != "message" && update.Kind != "error" {
					return
				}
				g.mu.Lock()
				update.Message = "Reviewer · " + update.Message
				update.itemID = ""
				g.addEvent(update)
				s.record(&g.info)
				g.mu.Unlock()
			})
			if err == nil {
				report, err = readIndependentReview(dir, artifact.resultPath())
			}
			g.mu.Lock()
		}
	}
	check.Result.Status = passed
	event.State = "succeeded"
	var findings []string
	switch {
	case ctx.Err() != nil:
		check.Result.Status, event.State = interrupted, interrupted
		check.Note = "Independent review interrupted."
	case err != nil:
		check.Result.Status, event.State = "failed", "failed"
		check.Note = displayText(err.Error(), 500)
	default:
		var output strings.Builder
		output.WriteString(report.Markdown)
		for _, item := range report.Items {
			finding := fmt.Sprintf("[%s] %s", item.Severity, item.Title)
			if item.File != "" {
				finding += " (" + item.File
				if item.Line > 0 {
					finding += fmt.Sprintf(":%d", item.Line)
				}
				finding += ")"
			}
			finding += "\n" + item.Objective
			fmt.Fprintf(&output, "\n\n%s", finding)
			if item.Severity != "info" {
				findings = append(findings, finding)
			}
		}
		check.Result.Output = truncateUTF8(output.String(), maxTestOutput)
		check.Result.Truncated = len(check.Result.Output) < output.Len()
		if len(findings) > 0 {
			check.Result.Status, event.State = "failed", "failed"
			check.Note = fmt.Sprintf("%d actionable finding(s).", len(findings))
		} else {
			check.Note = "No actionable findings."
		}
	}
	check.Result.FinishedAt = time.Now().UnixMilli()
	check.Result.DurationMS = check.Result.FinishedAt - check.Result.StartedAt
	g.info.putCheck(check)
	g.addEvent(event)
	s.record(&g.info)
	if tree, err := g.worktree.Tree(context.WithoutCancel(ctx)); err != nil || tree != revision {
		check.Result.Status = interrupted
		check.Note = "The worktree changed during independent review. This result belongs to the reviewed revision."
		g.info.putCheck(check)
		s.refreshAfterCheck(g)
		return ""
	}
	return strings.Join(findings, "\n\n")
}

func (s *Service) prepareIndependentReview(ctx context.Context, g *execution, revision string) (string, error) {
	tree, err := g.worktree.Tree(ctx)
	if err != nil || tree != revision || g.info.SavedDiff == nil || g.info.SavedDiff.Revision != revision {
		return "", errors.New("The verified revision is no longer available.")
	}
	dir, err := os.MkdirTemp(filepath.Dir(g.worktree.Directory()), "trama-review-")
	if err != nil {
		return "", err
	}
	project := filepath.Join(dir, "project")
	err = os.Mkdir(project, 0700)
	if err == nil {
		err = g.worktree.ExportReviewed(ctx, project)
	}
	if err == nil {
		var patch strings.Builder
		for _, file := range g.info.SavedDiff.Files {
			patch.WriteString(file.Patch)
			patch.WriteByte('\n')
		}
		err = os.WriteFile(filepath.Join(dir, "changes.diff"), []byte(patch.String()), 0600)
	}
	if err == nil {
		// Codex expects a Git repository. This repository contains no shared
		// worktree or object store and is discarded with the review export.
		command := localCommand(ctx, "git", "init", "--quiet", dir)
		command.Dir = dir
		err = command.Run()
	}
	if err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	return dir, nil
}

func readIndependentReview(dir, name string) (*TaskResult, error) {
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("The reviewer did not produce a regular result file.")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, maxResultBytes+1))
	if err != nil {
		return nil, err
	}
	return parseTaskResult(string(raw), Review)
}

func truncateUTF8(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	for !utf8.RuneStart(value[limit]) {
		limit--
	}
	return value[:limit]
}
