package goal

import (
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"time"
)

type claudeStream struct {
	completed    bool
	finalMessage string
	diagnostic   string
	tools        map[string]*claudeToolActivity
	tasks        map[string]string
	partialText  strings.Builder
	lastPartial  time.Time
	model        string
}

type claudeToolActivity struct {
	update     ActivityUpdate
	background bool
	command    string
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
	Model         string          `json:"model"`
	Status        string          `json:"status"`
	Result        string          `json:"result"`
	IsError       bool            `json:"is_error"`
	Errors        []string        `json:"errors"`
	Error         string          `json:"error"`
	Event         claudePartial   `json:"event"`
	Patch         struct {
		Status string `json:"status"`
	} `json:"patch"`
	Message struct {
		Model   string        `json:"model"`
		Content []claudeBlock `json:"content"`
	} `json:"message"`
}

type claudePartial struct {
	Type         string `json:"type"`
	ContentBlock struct {
		Type string `json:"type"`
		Name string `json:"name"`
	} `json:"content_block"`
	Delta struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"delta"`
}

type claudeBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Name      string          `json:"name"`
	ID        string          `json:"id"`
	ToolUseID string          `json:"tool_use_id"`
	IsError   bool            `json:"is_error"`
	Content   json.RawMessage `json:"content"`
	Input     struct {
		Command      string `json:"command"`
		FilePath     string `json:"file_path"`
		Path         string `json:"path"`
		AgentType    string `json:"subagent_type"`
		Model        string `json:"model"`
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
	case "stream_event":
		if event.ParentTool == "" {
			stream.consumePartial(event.Event, emit)
		}
	case "assistant":
		if event.Error != "" {
			stream.diagnostic = event.Error
			return
		}
		if modelID.MatchString(event.Message.Model) {
			if event.ParentTool != "" {
				if item := stream.tools[event.ParentTool]; item != nil {
					item.reportModel(event.Message.Model, emit)
				}
			} else if event.Message.Model != stream.model {
				stream.reportPrimaryModel(event.Message.Model, emit)
			}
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

func (stream *claudeStream) consumePartial(event claudePartial, emit func(ActivityUpdate)) {
	publish := func(message string) { emit(ActivityUpdate{Message: message, transient: true}) }
	switch event.Type {
	case "message_start", "message_stop":
		stream.partialText.Reset()
		if event.Type == "message_start" {
			publish("Receiving a response from Claude Code…")
		} else {
			publish("")
		}
	case "content_block_start":
		switch event.ContentBlock.Type {
		case "text":
			stream.partialText.Reset()
			stream.lastPartial = time.Time{}
		case "thinking", "redacted_thinking":
			publish("Claude Code is analyzing the task…")
		case "tool_use":
			_, message := claudeToolLabel(event.ContentBlock.Name)
			if message == "" {
				message = "Preparing a tool call"
			}
			publish(message + "…")
		}
	case "content_block_delta":
		const maxPartialBytes = 2400
		remaining := maxPartialBytes - stream.partialText.Len()
		if event.Delta.Type != "text_delta" || remaining <= 0 {
			return
		}
		stream.partialText.WriteString(event.Delta.Text[:min(remaining, len(event.Delta.Text))])
		if time.Since(stream.lastPartial) >= 250*time.Millisecond {
			if text := displayText(stream.partialText.String(), 600); text != "" {
				stream.lastPartial = time.Now()
				publish(text)
			}
		}
	}
}

func claudeToolLabel(name string) (kind, message string) {
	switch name {
	case "Read":
		return "inspect", "Read a file"
	case "Glob":
		return "inspect", "Find project files"
	case "Grep":
		return "inspect", "Search project contents"
	case "Edit", "Write", "MultiEdit":
		return "file", "File edit"
	case "Bash":
		return "command", "Run a shell command"
	case "Agent", "Task":
		return "subagent", "Start a subagent"
	default:
		return "", ""
	}
}

func (stream *claudeStream) toolStarted(block claudeBlock, parent string, roots []string, emit func(ActivityUpdate)) {
	if block.ID == "" {
		return
	}
	if block.Name == "Agent" || block.Name == "Task" {
		stream.startSubagent(block.ID, block.Input.AgentType, parent, block.Input.Model, block.Input.InBackground, emit)
		return
	}
	if stream.tools[block.ID] != nil {
		return
	}
	if parent != "" {
		return
	}
	kind, message := claudeToolLabel(block.Name)
	if kind == "" {
		return
	}
	update := ActivityUpdate{Kind: kind, Message: message, itemID: "claude:" + block.ID, State: running}
	switch block.Name {
	case "Bash":
		update.Kind, update.Message = commandLabel(block.Input.Command)
	case "Read", "Edit", "Write", "MultiEdit":
		update.Detail = projectRelativePath(block.Input.FilePath, roots)
	case "Glob", "Grep":
		update.Detail = projectRelativePath(block.Input.Path, roots)
	}
	stream.tools[block.ID] = &claudeToolActivity{update: update, command: block.Input.Command}
	emit(update)
}

func (stream *claudeStream) startSubagent(id, agentType, parent, requestedModel string, background bool, emit func(ActivityUpdate)) {
	if item := stream.tools[id]; item != nil {
		item.background = item.background || background
		if modelID.MatchString(requestedModel) && item.update.RequestedModel != requestedModel {
			item.update.RequestedModel = requestedModel
			emit(item.update)
		}
		return
	}
	message := "Subagent"
	if claudeSkillName.MatchString(strings.ToLower(agentType)) {
		message += " · " + agentType
	}
	delegator := "Claude Code"
	if item := stream.tools[parent]; item != nil {
		delegator = item.update.Message
	}
	update := ActivityUpdate{Kind: "subagent", Message: message, Detail: "Delegated by " + delegator, State: running, itemID: "claude:" + id}
	if modelID.MatchString(requestedModel) {
		update.RequestedModel = requestedModel
	}
	stream.tools[id] = &claudeToolActivity{update: update, background: background}
	emit(update)
}

func (stream *claudeStream) reportPrimaryModel(model string, emit func(ActivityUpdate)) {
	if modelID.MatchString(model) {
		stream.model = model
	}
	emit(ActivityUpdate{Kind: "status", Message: "Claude Code started working.", Model: stream.model, itemID: "claude:primary"})
}

func (stream *claudeStream) system(event claudeEvent, emit func(ActivityUpdate)) {
	switch event.Subtype {
	case "init":
		stream.reportPrimaryModel(event.Model, emit)
	case "task_started":
		if event.TaskID == "" || (event.TaskType != "local_agent" && event.SubagentType == "") {
			return
		}
		id := event.ToolUseID
		if id == "" {
			id = "task:" + event.TaskID
		}
		stream.tasks[event.TaskID] = id
		stream.startSubagent(id, event.SubagentType, "", "", true, emit)
		stream.tools[id].reportModel(event.Model, emit)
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
		if item.update.State != running {
			return
		}
		item.update.Output = failureOutput(claudeFailureOutput(block.Content, raw))
		if item.update.Kind == "command" || item.update.Kind == "check" {
			item.update.Command = displayText(item.command, 8192)
		}
		item.command = ""
		item.finish("failed", emit)
		return
	}
	item.command = ""
	if item.update.Kind == "subagent" {
		var result struct {
			Status        string `json:"status"`
			ResolvedModel string `json:"resolvedModel"`
		}
		_ = json.Unmarshal(raw, &result)
		item.reportModel(result.ResolvedModel, emit)
		if item.background || result.Status == "async_launched" {
			return
		}
	}
	item.finish("succeeded", emit)
}

func claudeFailureOutput(content, raw json.RawMessage) string {
	var text string
	if json.Unmarshal(content, &text) == nil && text != "" {
		return text
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(content, &blocks) == nil {
		var messages []string
		for _, block := range blocks {
			if block.Type == "text" && block.Text != "" {
				messages = append(messages, block.Text)
			}
		}
		if len(messages) > 0 {
			return strings.Join(messages, "\n")
		}
	}
	var result struct {
		Stdout string `json:"stdout"`
		Stderr string `json:"stderr"`
	}
	if json.Unmarshal(raw, &result) == nil {
		return strings.TrimSpace(result.Stdout + "\n" + result.Stderr)
	}
	_ = json.Unmarshal(raw, &text)
	return text
}

func (item *claudeToolActivity) reportModel(model string, emit func(ActivityUpdate)) {
	if item.update.Kind == "subagent" && modelID.MatchString(model) && item.update.Model != model {
		item.update.Model = model
		emit(item.update)
	}
}

func (item *claudeToolActivity) finish(state string, emit func(ActivityUpdate)) {
	if item.update.State == running {
		item.update.State = state
		emit(item.update)
	}
}
