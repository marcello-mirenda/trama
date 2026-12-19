package goal

import (
	"fmt"
	"slices"
	"strings"
)

// SupervisorUpdate is a factual milestone from a worker, not a generated report.
// IDs are stable across polling and daemon restarts, including subagent completion.
type SupervisorUpdate struct {
	ID        string `json:"id"`
	Time      int64  `json:"time"`
	TaskID    string `json:"taskId"`
	TaskTitle string `json:"taskTitle"`
	Kind      string `json:"kind"`
	Text      string `json:"text"`
	Model     string `json:"model,omitempty"`
	State     string `json:"state,omitempty"`
}

func (s *Service) supervisorUpdates(projectID string, since int64, history []Info) []SupervisorUpdate {
	updates := []SupervisorUpdate{}
	for _, brief := range history {
		if brief.UpdatedAt < since && brief.State != running {
			continue
		}
		task, err := s.Task(projectID, brief.ID)
		if err != nil {
			continue
		}
		updates = append(updates, supervisorTaskUpdates(task, since)...)
	}
	slices.SortFunc(updates, func(a, b SupervisorUpdate) int {
		if a.Time < b.Time {
			return -1
		}
		if a.Time > b.Time {
			return 1
		}
		return strings.Compare(a.ID, b.ID)
	})
	const maxUpdates = 160
	if len(updates) > maxUpdates {
		updates = updates[len(updates)-maxUpdates:]
	}
	return updates
}

func supervisorTaskUpdates(task Info, since int64) []SupervisorUpdate {
	updates := []SupervisorUpdate{}
	title := supervisorTaskTitle(task)
	add := func(id string, at int64, kind, message, model, state string) {
		if at < since || strings.TrimSpace(message) == "" {
			return
		}
		updates = append(updates, SupervisorUpdate{ID: task.ID + "/" + id, Time: at, TaskID: task.ID, TaskTitle: title,
			Kind: kind, Text: displayText(message, 1000), Model: model, State: state})
	}
	if task.State != planned && task.SourceItem == nil {
		add("00-start", task.CreatedAt, "task", "Worker assigned · "+task.AgentID, "", running)
	}
	if task.State == planned {
		add("planned", task.CreatedAt, "task", "Task planned and awaiting execution.", "", planned)
	}
	lastReview := -1
	for i := len(task.Activity) - 1; i >= 0; i-- {
		if task.Activity[i].Kind == "status" && task.Activity[i].Message == "The worktree is ready for review." {
			lastReview = i
			break
		}
	}
	for i, activity := range task.Activity {
		id := fmt.Sprintf("activity-%08d", activity.ID)
		model := activity.Model
		if model == "" {
			model = activity.RequestedModel
		}
		switch activity.Kind {
		case "subagent":
			finished := activity.State != "" && activity.State != running
			finishedAt := activity.FinishedAt
			if finished && finishedAt == 0 {
				finishedAt = task.UpdatedAt
				if lastReview >= 0 {
					finishedAt = max(activity.Time, task.Activity[lastReview].Time)
				}
			}
			if activity.Time < since && (!finished || finishedAt >= since) {
				add(id+"/0-start", since, "subagent", activity.Message+" already running", model, running)
			} else {
				add(id+"/0-start", activity.Time, "subagent", activity.Message+" started", model, running)
			}
			if finished {
				label := activity.State
				if label == "unknown" {
					label = "result unavailable"
				}
				add(id+"/1-finish", finishedAt, "subagent", activity.Message+" · "+label, model, activity.State)
			}
		case "status":
			message := activity.Message
			state := activity.State
			if i == lastReview && task.State != running {
				message = "Worker finished · ready for review."
				if task.Outcome == "failed" {
					message = "Worker failed · partial work available for review."
				}
				if task.Outcome == interrupted {
					message = "Worker stopped · partial work available for review."
				}
				message += "\n" + task.Summary
				state = task.Outcome
			}
			add(id, activity.Time, "task", message, model, state)
		case "message", "error":
			if activity.Kind == "message" && lastReview >= 0 && task.State != running && activity.Message == task.Summary {
				continue
			}
			add(id, activity.Time, activity.Kind, activity.Message, model, activity.State)
		case "check":
			add(id+"/0-start", activity.Time, "check", activity.Message+" started", "", running)
			if activity.State != "" && activity.State != running {
				add(id+"/1-finish", max(activity.Time, activity.FinishedAt), "check", activity.Message+" · "+activity.State, "", activity.State)
			}
		case "routing":
			add(id, activity.Time, "routing", strings.TrimSpace(activity.Message+" "+activity.Detail), model, "")
		}
	}
	addVerification := func(id, name string, result Verification) {
		id = "verification-" + id + "-" + result.Revision + "/" + fmt.Sprint(result.StartedAt)
		if result.StartedAt != 0 {
			add(id+"/0-start", result.StartedAt, "check", name+" started", "", running)
		}
		if result.FinishedAt != 0 {
			add(id+"/1-finish", result.FinishedAt, "check", name+" · "+result.Status, "", result.Status)
		}
	}
	for _, check := range task.CheckResults {
		addVerification(check.CheckID, check.Name, check.Result)
	}
	if task.Verification != nil {
		addVerification("manual", "Manual verification", *task.Verification)
	}
	if task.Build != nil {
		addVerification("build", "Preview build", *task.Build)
	}

	switch task.State {
	case inReview:
		if lastReview < 0 {
			add("review", task.UpdatedAt, "task", "Ready for review.\n"+task.Summary, "", task.Outcome)
		}
	case queued, accepted, discarded, interrupted:
		label := map[string]string{queued: "Proposal accepted · ready to merge.", accepted: "Task accepted.", discarded: "Task discarded.", interrupted: "Task interrupted."}[task.State]
		add("state-"+task.State, task.UpdatedAt, "task", label, "", task.State)
	}
	return updates
}
