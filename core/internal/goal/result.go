package goal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"trama/core/internal/repository"
)

type TaskKind string

const (
	Development TaskKind = "development"
	Analysis    TaskKind = "analysis"
	Review      TaskKind = "review"
	Planning    TaskKind = "planning"
)

var (
	ErrInvalidTaskKind = errors.New("invalid task type")
	ErrInvalidSource   = errors.New("the source task is not an approved report in this project")
	ErrDevelopmentOnly = errors.New("this action is available for development tasks")
	ErrInvalidResult   = errors.New("review a valid task result before approving it")
)

func normalizeKind(kind TaskKind) (TaskKind, error) {
	switch kind {
	case "", Development:
		return Development, nil
	case Analysis, Review, Planning:
		return kind, nil
	default:
		return "", ErrInvalidTaskKind
	}
}

func (kind TaskKind) IsDevelopment() bool { return kind == "" || kind == Development }

type ResultItem struct {
	Title     string   `json:"title"`
	Objective string   `json:"objective"`
	Kind      TaskKind `json:"kind"`
	Severity  string   `json:"severity,omitempty"`
	File      string   `json:"file,omitempty"`
	Line      int      `json:"line,omitempty"`
	DependsOn []int    `json:"dependsOn,omitempty"`
}

type TaskResult struct {
	Markdown string       `json:"markdown"`
	Items    []ResultItem `json:"items"`
}

func (info Info) resultPath() string { return "trama-result-" + info.ID + ".json" }

func (info Info) resultArtifacts() []string {
	if info.Kind.IsDevelopment() {
		return nil
	}
	return []string{info.resultPath()}
}

func (info Info) resultInstructions() string {
	if info.Kind.IsDevelopment() {
		return ""
	}
	var instructions string
	switch info.Kind {
	case Analysis:
		instructions = "Investigate the objective and write a Markdown report explaining the evidence, conclusions, and uncertainties. Use an empty items array."
	case Review:
		instructions = `Review the requested scope and report actionable findings in order of severity, with file and line references where available. Explain the evidence and impact in the report. Each item must have title, objective (a self-contained instruction to fix the finding), kind "development", severity (critical, high, medium, low, or info), file (optional project-relative path) and line (optional positive integer). Return an empty items array if there are no actionable findings.`
	case Planning:
		instructions = `Describe an implementable plan, tradeoffs, dependencies, and acceptance criteria in Markdown. Include ordered follow-up tasks in items, each with a title, objective (self-contained instructions and acceptance criteria), and kind (development, analysis, review, or planning). Use dependsOn (an optional array of distinct one-based item numbers earlier in the plan) for prerequisites that must be approved or merged before a task starts. Independent tasks may omit it. Use an empty items array if no follow-up work is needed.`
	}
	return fmt.Sprintf(`

Trama task type: %s. %s
Inspect the repository as needed. Keep project files unchanged. Write only the result artifact %s at the root of this worktree, replacing it on revisions. It must be a UTF-8 JSON object with fields "markdown" (a non-empty Markdown document in the user's language) and "items" (an array). Do not commit the artifact. Include up to 50 items, with titles within 240 UTF-8 bytes and objectives within 4096 UTF-8 bytes. Keep the total artifact below 256 KiB.`, info.Kind, instructions, info.resultPath())
}

const maxResultBytes = 256 * 1024

func validResultText(value string, limit int) bool {
	return strings.TrimSpace(value) != "" && len(value) <= limit && utf8.ValidString(value) && !strings.ContainsRune(value, 0)
}

func parseTaskResult(raw string, kind TaskKind) (*TaskResult, error) {
	if len(raw) > maxResultBytes || !utf8.ValidString(raw) {
		return nil, errors.New("The result must be UTF-8 JSON within 256 KiB.")
	}
	var result TaskResult
	if err := json.Unmarshal([]byte(raw), &result); err != nil || !validResultText(result.Markdown, maxResultBytes) {
		return nil, errors.New("The result must contain a non-empty Markdown document in the markdown field.")
	}
	if result.Items == nil || len(result.Items) > 50 || (kind == Analysis && len(result.Items) != 0) {
		return nil, errors.New("The result must contain an items array with up to 50 entries (empty for analysis).")
	}
	for i, item := range result.Items {
		itemKind, err := normalizeKind(item.Kind)
		if err != nil || item.Kind == "" || !validResultText(item.Title, 240) || !validResultText(item.Objective, MaxPromptBytes) {
			return nil, fmt.Errorf("Item %d needs a title, a valid task type and an objective within 4,096 bytes.", i+1)
		}
		if kind == Review && (itemKind != Development || !slices.Contains([]string{"critical", "high", "medium", "low", "info"}, item.Severity) || item.Line < 0 || (item.Line > 0 && item.File == "")) {
			return nil, fmt.Errorf("Finding %d needs a development objective, a valid severity and a valid reference.", i+1)
		}
		seen := make(map[int]bool)
		for _, dependency := range item.DependsOn {
			if kind != Planning || dependency < 1 || dependency > i || seen[dependency] {
				return nil, fmt.Errorf("Item %d has an invalid prerequisite. Use distinct earlier item numbers.", i+1)
			}
			seen[dependency] = true
		}
	}
	return &result, nil
}

// Capture the document from the same immutable Git tree as the reviewed diff.
func (g *execution) captureResult(ctx context.Context, proposal repository.Proposal) {
	if g.info.Kind.IsDevelopment() {
		return
	}
	g.info.Result, g.info.ResultError = nil, ""
	path := g.info.resultPath()
	if !slices.ContainsFunc(proposal.Files, func(file repository.ChangedFile) bool { return file.Path == path && file.Status == "A" }) {
		g.info.ResultError = "The agent has not produced the required result artifact. Restart or request changes."
		return
	}
	files, err := g.worktree.TreeFiles(ctx, proposal.Revision, path)
	if err != nil || !slices.Contains(files, path) {
		g.info.ResultError = "The result artifact must be a regular file."
		return
	}
	raw, err := g.worktree.ReadTreeFile(ctx, proposal.Revision, path)
	if err != nil {
		g.info.ResultError = "The result artifact could not be read."
		return
	}
	result, err := parseTaskResult(raw, g.info.Kind)
	if err != nil {
		g.info.ResultError = err.Error()
		return
	}
	g.info.Result = result
	if len(proposal.Files) != 1 {
		g.info.ResultError = "The worktree contains additional changes. Review the diff and ask the agent to keep only the result artifact."
	}
}

// Persist the approved result before removing the private worktree, so it is
// recoverable even if cleanup or the daemon is interrupted.
func (s *Service) acceptResult(ctx context.Context, g *execution, revision string) (Info, error) {
	if err := g.checkRevision(ctx, revision); err != nil {
		return Info{}, err
	}
	if g.info.Result == nil || g.info.ResultError != "" {
		return Info{}, ErrInvalidResult
	}
	ctx = context.WithoutCancel(ctx)
	before := g.info
	g.info.State = accepted
	g.info.SavedDiff = nil
	g.info.ReviewComments = withoutDrafts(g.info.ReviewComments)
	g.info.UpdatedAt = max(g.info.UpdatedAt+1, time.Now().UnixMilli())
	if err := s.record(&g.info); err != nil {
		g.info = before
		return Info{}, err
	}
	s.attachDocument(&g.info)
	if err := g.worktree.Remove(ctx); err != nil {
		g.info.Warning = "The result was archived. Trama could not remove the temporary worktree."
		g.worktree.Release()
	} else {
		g.info.WorktreePath, g.info.WorktreeGitDir = "", ""
	}
	g.worktree = nil
	s.record(&g.info)
	return g.info, nil
}
