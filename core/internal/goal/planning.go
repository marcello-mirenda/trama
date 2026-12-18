package goal

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"trama/core/internal/repository"
)

var (
	ErrInvalidPlanItem = errors.New("choose a valid item from the approved report")
	ErrTaskBlocked     = errors.New("task is waiting for prerequisites")
	ErrNotPlanned      = errors.New("the task is no longer planned")
)

// A report's approved items have stable task IDs. Repeating a conversion,
// including after a partial failure or restart, finds the existing drafts.
func plannedID(projectID, sourceID string, number int) string {
	digest := sha256.Sum256([]byte(fmt.Sprintf("%s:%s:%d", projectID, sourceID, number)))
	return hex.EncodeToString(digest[:16])
}

func (s *Service) CreateFollowUps(projectID, sourceID string, numbers []int) ([]Info, error) {
	s.planMu.Lock()
	defer s.planMu.Unlock()
	source, err := s.Task(projectID, sourceID)
	if err != nil || source.State != accepted || source.Kind.IsDevelopment() || source.Result == nil {
		return nil, ErrInvalidSource
	}
	items := source.Result.Items
	if source.Kind == Analysis {
		if len(numbers) != 0 && !slices.Equal(numbers, []int{0}) {
			return nil, ErrInvalidPlanItem
		}
		items = []ResultItem{{Title: "Plan the analysis", Objective: "Create an implementation plan based on the approved analysis.", Kind: Planning}}
		task, err := s.createPlanned(source, 0, items[0])
		if err != nil {
			return nil, err
		}
		return []Info{task}, nil
	}

	selected := make(map[int]bool)
	var include func(int) error
	include = func(number int) error {
		if number < 1 || number > len(items) {
			return ErrInvalidPlanItem
		}
		if selected[number] {
			return nil
		}
		selected[number] = true
		for _, dependency := range items[number-1].DependsOn {
			if dependency >= number {
				return ErrInvalidPlanItem
			}
			if err := include(dependency); err != nil {
				return err
			}
		}
		return nil
	}
	if len(numbers) == 0 {
		for i := range items {
			selected[i+1] = true
		}
	} else {
		for _, number := range numbers {
			if err := include(number); err != nil {
				return nil, err
			}
		}
	}
	created := make([]Info, 0, len(selected))
	for i, item := range items {
		if !selected[i+1] {
			continue
		}
		task, err := s.createPlanned(source, i+1, item)
		if err != nil {
			return nil, err
		}
		created = append(created, task)
	}
	return created, nil
}

func (s *Service) createPlanned(source Info, number int, item ResultItem) (Info, error) {
	id := plannedID(source.ProjectID, source.ID, number)
	if existing, err := s.Task(source.ProjectID, id); err == nil {
		if existing.SourceTaskID != source.ID || existing.SourceItem == nil || *existing.SourceItem != number {
			return Info{}, ErrInvalidPlanItem
		}
		return existing, nil
	} else if !errors.Is(err, ErrUnknownGoal) {
		return Info{}, err
	}
	prompt := item.Objective
	if item.File != "" {
		reference := item.File
		if item.Line > 0 {
			reference += fmt.Sprintf(":%d", item.Line)
		}
		withReference := prompt + "\n\nReference: " + reference
		if len(withReference) <= MaxPromptBytes {
			prompt = withReference
		}
	}
	dependencies := make([]string, 0, len(item.DependsOn))
	for _, dependency := range item.DependsOn {
		if dependency < 1 || dependency >= number {
			return Info{}, ErrInvalidPlanItem
		}
		dependencies = append(dependencies, plannedID(source.ProjectID, source.ID, dependency))
	}
	now := time.Now().UnixMilli()
	info := Info{ID: id, ProjectID: source.ProjectID, Title: item.Title, Kind: item.Kind, Prompt: prompt,
		AgentID:      source.AgentID,
		SourceTaskID: source.ID, SourceItem: &number, DependsOn: dependencies, State: planned, Outcome: planned,
		Summary: "Ready to configure and start.", CreatedAt: now, UpdatedAt: now}
	if err := s.record(&info); err != nil {
		return Info{}, err
	}
	return info, nil
}

func (s *Service) SavePlanned(projectID, id, prompt, agentID, skillID string, requested *ExecutionSettings) (Info, error) {
	s.planMu.Lock()
	defer s.planMu.Unlock()
	info, err := s.Task(projectID, id)
	if err != nil {
		return Info{}, err
	}
	if info.State != planned {
		return Info{}, ErrNotPlanned
	}
	prompt, err = validatePrompt(prompt)
	if err != nil {
		return Info{}, err
	}
	if !slices.Contains([]string{"", "demo", "codex", "claude"}, agentID) {
		return Info{}, ErrUnknownAgent
	}
	config, err := s.TaskExecution(projectID, agentID, skillID, requested)
	if err != nil {
		return Info{}, err
	}
	info.Prompt, info.AgentID, info.SkillID = prompt, agentID, skillID
	info.Execution = nil
	if agentID == "codex" || agentID == "claude" {
		info.Execution = &config
	}
	info.UpdatedAt = max(info.UpdatedAt+1, time.Now().UnixMilli())
	if err := s.record(&info); err != nil {
		return Info{}, err
	}
	return info, nil
}

func (s *Service) DiscardPlanned(projectID, id string) (Info, error) {
	s.planMu.Lock()
	defer s.planMu.Unlock()
	info, err := s.Task(projectID, id)
	if err != nil {
		return Info{}, err
	}
	if info.State == discarded {
		return info, nil
	}
	if info.State != planned {
		return Info{}, ErrNotPlanned
	}
	info.State, info.Outcome, info.Summary = discarded, discarded, "The planned task was discarded."
	info.UpdatedAt = max(info.UpdatedAt+1, time.Now().UnixMilli())
	if err := s.record(&info); err != nil {
		return Info{}, err
	}
	return info, nil
}

func (s *Service) RestorePlanned(projectID, id string) (Info, error) {
	s.planMu.Lock()
	defer s.planMu.Unlock()
	info, err := s.Task(projectID, id)
	if err != nil {
		return Info{}, err
	}
	if info.State == planned {
		return info, nil
	}
	if info.State != discarded || info.SourceItem == nil || info.BaseCommit != "" {
		return Info{}, ErrNotPlanned
	}
	info.State, info.Outcome, info.Summary = planned, planned, "Ready to configure and start."
	info.UpdatedAt = max(info.UpdatedAt+1, time.Now().UnixMilli())
	if err := s.record(&info); err != nil {
		return Info{}, err
	}
	return info, nil
}

func (s *Service) StartPlanned(ctx context.Context, project *repository.Project, id, prompt, agentID, skillID string, clarifications []Clarification, requested *ExecutionSettings) (Info, error) {
	s.planMu.Lock()
	defer s.planMu.Unlock()
	draft, err := s.Task(project.ID(), id)
	if err != nil {
		return Info{}, err
	}
	if draft.State != planned {
		if draft.SourceItem != nil && draft.State != discarded {
			return draft, nil
		}
		return Info{}, ErrNotPlanned
	}
	if strings.TrimSpace(prompt) == "" {
		prompt = draft.Prompt
	}
	if agentID == "" {
		agentID, skillID = draft.AgentID, draft.SkillID
		if requested == nil {
			requested = draft.Execution
		}
	}
	return s.start(ctx, project, prompt, agentID, skillID, clarifications, requested, draft.Kind, draft.SourceTaskID, &draft)
}

func (s *Service) dependencyCommits(ctx context.Context, project *repository.Project, draft Info) ([]string, error) {
	var commits []string
	for _, id := range draft.DependsOn {
		dependency, err := s.Task(project.ID(), id)
		if err != nil {
			return nil, fmt.Errorf("%w: a prerequisite is unavailable", ErrTaskBlocked)
		}
		name := strings.TrimSpace(dependency.Title)
		if name == "" {
			name = dependency.Prompt
		}
		if dependency.Kind.IsDevelopment() {
			proposal, err := project.ProposalStatus(ctx, dependency.ID)
			if err != nil || proposal.Status != repository.ProposalMerged {
				return nil, fmt.Errorf("%w: merge %q first", ErrTaskBlocked, name)
			}
			commits = append(commits, proposal.Commit)
		} else if dependency.State != accepted || dependency.Result == nil {
			return nil, fmt.Errorf("%w: approve %q first", ErrTaskBlocked, name)
		}
	}
	return commits, nil
}
