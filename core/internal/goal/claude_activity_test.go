package goal

import (
	"strings"
	"testing"
)

func TestClaudeStreamRetainsFailedToolDetails(t *testing.T) {
	input := strings.Join([]string{
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"a","name":"Bash","input":{"command":"go test ./..."}}]}}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"b","name":"Bash","input":{"command":"echo private"}}]}}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"c","name":"Bash","input":{"command":"missing-command"}}]}}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"d","name":"Read","input":{"file_path":"missing.txt"}}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"a","is_error":true,"content":[{"type":"text","text":"Exit code 1"},{"type":"text","text":"FAIL: TestExample"}]}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"b","content":"private output"}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"c","is_error":true}]},"tool_use_result":{"stderr":"command not found"}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"d","is_error":true,"content":"File not found"}]}}`,
	}, "\n")
	var task execution
	_, err := readClaude(strings.NewReader(input), "/checkout", task.addEvent)
	activity := task.info.Activity
	if err != nil || len(activity) != 4 {
		t.Fatalf("unexpected activity: %+v, %v", activity, err)
	}
	if activity[0].State != "failed" || activity[0].Kind != "check" ||
		activity[0].Command != "go test ./..." || activity[0].Output != "Exit code 1\nFAIL: TestExample" ||
		activity[1].State != "succeeded" || activity[1].Command != "" || activity[1].Output != "" ||
		activity[2].State != "failed" || activity[2].Command != "missing-command" || activity[2].Output != "command not found" ||
		activity[3].State != "failed" || activity[3].Output != "File not found" {
		t.Fatalf("unexpected failure details: %+v", activity)
	}
}
