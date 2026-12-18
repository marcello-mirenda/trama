package goal

import "strings"

type codexCollaboration struct {
	Tool      string   `json:"tool"`
	Sender    string   `json:"sender_thread_id"`
	Receivers []string `json:"receiver_thread_ids"`
	Prompt    string   `json:"prompt"`
	Model     string   `json:"model"`
	AgentType string   `json:"agent_type"`
	States    map[string]struct {
		Status string `json:"status"`
		Model  string `json:"model"`
	} `json:"agents_states"`
}

func (stream *codexStream) consumeCollaboration(event codexEvent, emit func(ActivityUpdate)) {
	item := event.Item
	switch event.Type {
	case "item.started", "item.updated", "item.completed":
	default:
		return
	}
	if item.Tool == "spawn_agent" && item.ID != "" {
		stream.recordSpawn(event, emit)
	}
	for thread, state := range item.States {
		agent := stream.subagents[thread]
		if agent == nil {
			continue
		}
		modelChanged := modelID.MatchString(state.Model) && agent.Model != state.Model
		if modelChanged {
			agent.Model = state.Model
		}
		if agent.State != running {
			if modelChanged {
				emit(*agent)
			}
			continue
		}
		switch state.Status {
		case "completed":
			agent.State = "succeeded"
		case "errored", "not_found":
			agent.State = "failed"
		case "interrupted", "shutdown":
			agent.State = interrupted
		default:
			if modelChanged {
				emit(*agent)
			}
			continue
		}
		emit(*agent)
	}
}

func (stream *codexStream) recordSpawn(event codexEvent, emit func(ActivityUpdate)) {
	item := event.Item
	if stream.spawns == nil {
		stream.spawns = make(map[string]*ActivityUpdate)
		stream.subagents = make(map[string]*ActivityUpdate)
	}
	agent := stream.spawns[item.ID]
	newAgent := agent == nil
	if newAgent {
		parent := "Codex"
		if sender := stream.subagents[item.Sender]; sender != nil {
			parent = sender.Message
		}
		label := "Subagent"
		switch prompt := strings.TrimSpace(item.Prompt); {
		case item.AgentType == "trama_correctness" || strings.HasPrefix(prompt, "Go diff review:"):
			label = "Correctness reviewer"
		case item.AgentType == "trama_test_coverage" || strings.HasPrefix(prompt, "Go test coverage:"):
			label = "Test coverage reviewer"
		}
		agent = &ActivityUpdate{Kind: "subagent", Message: label, Detail: "Delegated by " + parent, State: running, itemID: "subagent:" + item.ID}
		stream.spawns[item.ID] = agent
	}
	modelChanged := modelID.MatchString(item.Model) && agent.RequestedModel != item.Model
	if modelChanged {
		agent.RequestedModel = item.Model
	}
	if len(item.Receivers) == 1 && item.Receivers[0] != "" {
		stream.subagents[item.Receivers[0]] = agent
	}
	if agent.State == running && item.Status == "failed" {
		agent.State = "failed"
		emit(*agent)
	} else if newAgent || modelChanged {
		// A completed spawn confirms the worker was created. Its review is still running.
		emit(*agent)
	}
}
