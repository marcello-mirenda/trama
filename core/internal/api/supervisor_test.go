package api

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"trama/core/internal/goal"
)

func TestSupervisorDelegatesAndReportsWorkerActivity(t *testing.T) {
	t.Setenv("TYPESAFE_API_KEY", "")
	root, base := goalFixture(t)
	release := filepath.Join(t.TempDir(), "release")
	t.Setenv("TRAMA_SUPERVISOR_TEST_RELEASE", release)
	cli := filepath.Join(t.TempDir(), "codex")
	script := `#!/bin/sh
set -eu
input=$(cat)
case "$*" in
    *--output-schema*)
        test ! -e .git
        case "$input" in
            *'You are Trama'*) ;;
            *) exit 1 ;;
        esac
        case "$input" in
            *'Use teal instead'*)
                target=$(printf '%s' "$input" | sed -n 's/.*"tasks":\[{"id":"\([0-9a-f]*\)".*/\1/p')
                test -n "$target"
                result=$(printf '{"reply":"I will ask the worker to adjust the existing proposal.","actions":[{"type":"revise","taskId":"%s","prompt":"Use teal instead","agentId":"","kind":"","skillId":"","sourceTaskId":""}]}' "$target") ;;
            *'Give me a status update'*)
                case "$input" in *'Correctness reviewer succeeded'*) ;; *) exit 1 ;; esac
                result='{"reply":"The correctness reviewer succeeded and the task is ready for review.","actions":[]}' ;;
            *'What is running now?'*)
                case "$input" in *'Correctness reviewer running'*) ;; *) exit 1 ;; esac
                result='{"reply":"The correctness reviewer is running.","actions":[]}' ;;
            *'Implement the color setting'*)
                case "$input" in *'@README.md'*'palette.txt'*'Color specification: ocean blue'*) ;; *) exit 1 ;; esac
                result='{"reply":"I will delegate the implementation.","actions":[{"type":"start","agentId":"codex","kind":"development","prompt":"Implement the color setting","taskId":"","skillId":"","sourceTaskId":""}]}' ;;
            *) exit 1 ;;
        esac
        # Escape the structured response into the CLI's agent_message event.
        escaped=$(printf '%s' "$result" | sed 's/"/\\"/g')
        printf '{"type":"item.completed","item":{"type":"agent_message","text":"%s"}}\n' "$escaped"
        printf '%s\n' '{"type":"turn.completed"}'
        ;;
    *)
        test -f .git
        case "$input" in *'Implement the color setting'*) ;; *) exit 1 ;; esac
        printf '%s\n' '{"type":"turn.started","model":"gpt-6.2-sol"}'
        printf '%s\n' '{"type":"item.started","item":{"id":"a","type":"collab_tool_call","tool":"spawn_agent","prompt":"Go diff review: inspect the change","model":"gpt-6.3-astra","receiver_thread_ids":["review"]}}'
        for i in $(seq 1 100); do [ -f "$TRAMA_SUPERVISOR_TEST_RELEASE" ] && break; sleep 0.05; done
        [ -f "$TRAMA_SUPERVISOR_TEST_RELEASE" ]
        printf '%s\n' '{"type":"item.completed","item":{"id":"wait","type":"collab_tool_call","tool":"wait","agents_states":{"review":{"status":"completed","model":"gpt-6.3-astra"}}}}'
        case "$input" in
            *'Use teal instead'*) printf '%s\n' 'teal color setting' > color.txt ;;
            *) printf '%s\n' 'color setting implemented' > color.txt ;;
        esac
        printf '%s\n' '{"type":"item.completed","item":{"type":"agent_message","text":"The color setting is implemented."}}' '{"type":"turn.completed"}'
        ;;
esac
`
	if err := os.WriteFile(cli, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TRAMA_CODEX_PATH", cli)
	dataRoot := t.TempDir()
	handler := New("test-token", dataRoot)
	t.Cleanup(handler.Close)
	project := responseAs[projectResponse](t, goalRequest(t, handler, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root}))
	path := "/v1/projects/" + project.ID + "/supervisor"
	read := func(api http.Handler) goal.SupervisorSnapshot {
		return responseAs[goal.SupervisorSnapshot](t, goalRequest(t, api, "GET", path, http.StatusOK, nil))
	}
	await := func(ready func(goal.SupervisorSnapshot) bool) goal.SupervisorSnapshot {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		var state goal.SupervisorSnapshot
		for time.Now().Before(deadline) {
			state = read(handler)
			if ready(state) {
				return state
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for supervisor: %+v", state)
		return state
	}
	initial := read(handler)
	if len(initial.Messages) != 0 || initial.Pending {
		t.Fatalf("unexpected initial state: %+v", initial)
	}
	request := goal.SupervisorRequest{ID: strings.Repeat("a", 32), Message: "Implement the color setting using @README.md", AgentID: "codex",
		Attachments: []goal.SupervisorAttachment{{Name: "palette.txt", Content: "Color specification: ocean blue"}}}
	invalid := request
	invalid.Attachments = []goal.SupervisorAttachment{{Name: "large.txt", Content: strings.Repeat("x", 17*1024)}}
	goalRequest(t, handler, "POST", path, http.StatusBadRequest, invalid)
	goalRequest(t, handler, "POST", path, http.StatusOK, request)
	delegated := await(func(state goal.SupervisorSnapshot) bool { return !state.Pending && len(state.Messages) == 2 })
	if len(delegated.Tasks) != 1 || len(delegated.Messages[1].TaskIDs) != 1 || delegated.Messages[1].TaskIDs[0] != delegated.Tasks[0].ID {
		t.Fatalf("supervisor did not delegate: %+v", delegated)
	}
	id := delegated.Tasks[0].ID
	await(func(state goal.SupervisorSnapshot) bool {
		return slices.ContainsFunc(state.Updates, func(event goal.SupervisorUpdate) bool {
			return event.TaskID == id && event.Kind == "subagent" && event.State == "running"
		})
	})
	goalRequest(t, handler, "POST", path, http.StatusOK, goal.SupervisorRequest{ID: strings.Repeat("c", 32), Message: "What is running now?", AgentID: "codex"})
	live := await(func(state goal.SupervisorSnapshot) bool { return !state.Pending && len(state.Messages) == 4 })
	if live.Tasks[0].State != "running" || !strings.Contains(live.Messages[3].Text, "reviewer is running") {
		t.Fatalf("supervisor did not report live work: %+v", live)
	}
	if err := os.WriteFile(release, nil, 0600); err != nil {
		t.Fatal(err)
	}
	finished := await(func(state goal.SupervisorSnapshot) bool {
		return len(state.Tasks) == 1 && state.Tasks[0].State == "review"
	})
	if !slices.ContainsFunc(finished.Updates, func(update goal.SupervisorUpdate) bool {
		return update.TaskID == id && update.Kind == "subagent" && update.State == "succeeded" && update.Model == "gpt-6.3-astra"
	}) || !slices.ContainsFunc(finished.Updates, func(update goal.SupervisorUpdate) bool {
		return update.TaskID == id && strings.Contains(update.Text, "ready for review")
	}) {
		t.Fatalf("missing worker progress: %+v", finished.Updates)
	}
	goalRequest(t, handler, "POST", path, http.StatusOK, request)
	if state := read(handler); len(state.Tasks) != 1 || len(state.Messages) != 4 {
		t.Fatalf("retry duplicated work: %+v", state)
	}
	goalRequest(t, handler, "POST", path, http.StatusOK, goal.SupervisorRequest{ID: strings.Repeat("b", 32), Message: "Give me a status update", AgentID: "codex"})
	answered := await(func(state goal.SupervisorSnapshot) bool { return !state.Pending && len(state.Messages) == 6 })
	if !strings.Contains(answered.Messages[5].Text, "correctness reviewer succeeded") || len(answered.Tasks) != 1 {
		t.Fatalf("unexpected status reply: %+v", answered)
	}
	goalRequest(t, handler, "POST", path, http.StatusOK, goal.SupervisorRequest{ID: strings.Repeat("d", 32), Message: "Use teal instead", AgentID: "codex"})
	revised := await(func(state goal.SupervisorSnapshot) bool { return !state.Pending && len(state.Messages) == 8 })
	if len(revised.Messages[7].TaskIDs) != 1 || revised.Messages[7].TaskIDs[0] != id || len(revised.Tasks) != 1 {
		t.Fatalf("revision launched a new task: %+v", revised)
	}
	worker := waitForTask(t, handler, "/v1/projects/"+project.ID+"/tasks/"+id, func(info goal.Info) bool { return info.State == "review" && len(info.Feedback) == 1 })
	if worker.Feedback[0].Feedback != "Use teal instead" || worker.Outcome != "completed" {
		t.Fatalf("feedback was not applied: %+v", worker)
	}
	handler.Close()
	reopened := New("test-token", dataRoot)
	t.Cleanup(reopened.Close)
	goalRequest(t, reopened, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root})
	recovered := read(reopened)
	if len(recovered.Messages) != 8 || len(recovered.Tasks) != 1 || !slices.ContainsFunc(recovered.Updates, func(update goal.SupervisorUpdate) bool {
		return update.Kind == "subagent" && update.State == "succeeded"
	}) {
		t.Fatalf("supervisor history did not survive reopening: %+v", recovered)
	}
	if !slices.Equal(recovered.Messages[0].Attachments, request.Attachments) || recovered.Messages[0].Text != request.Message {
		t.Fatalf("supervisor did not preserve the attachment and reference: %+v", recovered.Messages[0])
	}
	goalRequest(t, reopened, "POST", "/v1/goals/"+id+"/discard", http.StatusOK, nil)
	assertOriginal(t, root, base)
}
