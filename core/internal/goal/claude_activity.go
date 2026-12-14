package goal

import (
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
)

type claudeStream struct {
	completed    bool
	finalMessage string
	diagnostic   string
	tools        map[string]*claudeToolActivity
	tasks        map[string]string
}

type claudeToolActivity struct {
	update     ActivityUpdate
	background bool
}

type claudeEvent struct {
	Type          string          `json:"type"`
	Subtype       string          `json:"subtype"`
	ParentTool    string          `json:"parent_tool_use_id"`
	ToolUseID     string          `json:"tool_use_id"`
	ToolUseResult json.RawMessage `json:"tool_use_result"`
	TaskID        string          `json:"task_id"`
	TaskType      string          `json:"task_type"`
	SubagentType  string          `json:"subagent_type"`
	Status        string          `json:"status"`
	Result        string          `json:"result"`
	IsError       bool            `json:"is_error"`
	Errors        []string        `json:"errors"`
	Error         string          `json:"error"`
	Patch         struct {
		Status string `json:"status"`
	} `json:"patch"`
	Message struct {
		Content []claudeBlock `json:"content"`
	} `json:"message"`
}

type claudeBlock struct {
	Type      string `json:"type"`
	Text      string `json:"text"`
	Name      string `json:"name"`
	ID        string `json:"id"`
	ToolUseID string `json:"tool_use_id"`
	IsError   bool   `json:"is_error"`
	Input     struct {
		Command      string `json:"command"`
		FilePath     string `json:"file_path"`
		AgentType    string `json:"subagent_type"`
		InBackground bool   `json:"run_in_background"`
	} `json:"input"`
}

func readClaude(input io.Reader, directory string, emit func(ActivityUpdate)) (claudeStream, error) {
	canonical, _ := filepath.EvalSymlinks(directory)
	roots := []string{directory, canonical}
	stream := claudeStream{tools: make(map[string]*claudeToolActivity), tasks: make(map[string]string)}
	err := readJSONLines(input, 2<<20, func(line []byte) {
		var event claudeEvent
		if json.Unmarshal(line, &event) == nil {
			stream.consume(event, roots, emit)
		}
	})
	return stream, err
}

func (stream *claudeStream) consume(event claudeEvent, roots []string, emit func(ActivityUpdate)) {
	switch event.Type {
	case "system":
		stream.system(event, emit)
	case "assistant":
		if event.Error != "" {
			stream.diagnostic = event.Error
			return
		}
		for _, block := range event.Message.Content {
			switch block.Type {
			case "tool_use":
				stream.toolStarted(block, event.ParentTool, roots, emit)
			case "text":
				if event.ParentTool == "" {
					if text := displayText(block.Text, 6000); text != "" {
						stream.finalMessage = text
						emit(ActivityUpdate{Kind: "message", Message: displayText(text, 1200)})
					}
				}
			}
		}
	case "user":
		for _, block := range event.Message.Content {
			if block.Type == "tool_result" {
				stream.toolCompleted(block, event.ToolUseResult, emit)
			}
		}
	case "result":
		stream.completed = event.Subtype == "success" && !event.IsError
		if stream.completed {
			if summary := displayText(event.Result, 6000); summary != "" {
				stream.finalMessage = summary
			}
		} else {
			stream.diagnostic += "\n" + strings.Join(event.Errors, "\n") + "\n" + event.Result
		}
	}
}

func (stream *claudeStream) toolStarted(block claudeBlock, parent string, roots []string, emit func(ActivityUpdate)) {
	if block.ID == "" || stream.tools[block.ID] != nil {
		return
	}
	if block.Name == "Agent" || block.Name == "Task" {
		stream.startSubagent(block.ID, block.Input.AgentType, parent, block.Input.InBackground, emit)
		return
	}
	if parent != "" {
		return
	}
	update := ActivityUpdate{itemID: "claude:" + block.ID, State: running}
	switch block.Name {
	case "Bash":
		update.Kind, update.Message = commandLabel(block.Input.Command)
	case "Edit", "Write", "MultiEdit":
		update.Kind, update.Message = "file", "File edit"
		update.Detail = projectRelativePath(block.Input.FilePath, roots)
	default:
		return
	}
	stream.tools[block.ID] = &claudeToolActivity{update: update}
	emit(update)
}

func (stream *claudeStream) startSubagent(id, agentType, parent string, background bool, emit func(ActivityUpdate)) {
	if item := stream.tools[id]; item != nil {
		item.background = item.background || background
		return
	}
	message := "Subagent"
	if claudeSkillName.MatchString(agentType) {
		message += " · " + agentType
	}
	delegator := "Claude Code"
	if item := stream.tools[parent]; item != nil {
		delegator = item.update.Message
	}
	update := ActivityUpdate{Kind: "subagent", Message: message, Detail: "Delegated by " + delegator, State: running, itemID: "claude:" + id}
	stream.tools[id] = &claudeToolActivity{update: update, background: background}
	emit(update)
}

func (stream *claudeStream) system(event claudeEvent, emit func(ActivityUpdate)) {
	switch event.Subtype {
	case "init":
		emit(ActivityUpdate{Kind: "status", Message: "Claude Code started working."})
	case "task_started":
		if event.TaskID == "" || (event.TaskType != "local_agent" && event.SubagentType == "") {
			return
		}
		id := event.ToolUseID
		if id == "" {
			id = "task:" + event.TaskID
		}
		stream.tasks[event.TaskID] = id
		stream.startSubagent(id, event.SubagentType, "", true, emit)
	case "task_updated", "task_notification":
		id := stream.tasks[event.TaskID]
		if id == "" {
			id = event.ToolUseID
		}
		task := stream.tools[id]
		if task == nil || task.update.Kind != "subagent" {
			return
		}
		status := event.Status
		if event.Subtype == "task_updated" {
			status = event.Patch.Status
		}
		switch status {
		case "completed":
			task.finish("succeeded", emit)
		case "failed":
			task.finish("failed", emit)
		case "stopped", "killed":
			task.finish(interrupted, emit)
		}
	}
}

func (stream *claudeStream) toolCompleted(block claudeBlock, raw json.RawMessage, emit func(ActivityUpdate)) {
	item := stream.tools[block.ToolUseID]
	if item == nil {
		return
	}
	if block.IsError {
		item.finish("failed", emit)
		return
	}
	if item.update.Kind == "subagent" {
		var result struct {
			Status string `json:"status"`
		}
		_ = json.Unmarshal(raw, &result)
		if item.background || result.Status == "async_launched" {
			return
		}
	}
	item.finish("succeeded", emit)
}

func (item *claudeToolActivity) finish(state string, emit func(ActivityUpdate)) {
	if item.update.State == running {
		item.update.State = state
		emit(item.update)
	}
}
