package api

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"trama/core/internal/goal"
	"trama/core/internal/repository"
)

func TestBrainstormPrecedesTaskAndSuppliesAnswers(t *testing.T) {
	root, base := goalFixture(t)
	executable := filepath.Join(t.TempDir(), "codex-fixture")
	script := `#!/bin/sh
set -eu
input=$(cat)
case "$*" in
    *--output-schema*)
        test ! -e .git
        case "$input" in *'Analyze the task objective'*'Improve search'*) ;; *) exit 1 ;; esac
        cat <<'EOF'
{"type":"item.completed","item":{"type":"agent_message","text":"{\"questions\":[\"Which records should search cover?\",\"Which records should search cover?\",\"What response time is required?\",\"What ordering should matches use?\",\"Should partial matches count?\",\"Which languages are in scope?\",\"Should filters be preserved?\"]}"}}
{"type":"turn.completed"}
EOF
        ;;
    *)
        test -f .git
        case "$input" in
            *'Improve search'*'Which records should search cover?'*'Only published records.'*) ;;
            *) exit 1 ;;
        esac
        case "$input" in *'What response time is required?'*) exit 1 ;; esac
        printf '%s\n' 'Search published records' > search.txt
        printf '%s\n' '{"type":"turn.completed"}'
        ;;
esac
`
	if err := os.WriteFile(executable, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TRAMA_CODEX_PATH", executable)
	dataRoot := t.TempDir()
	handler := New("test-token", dataRoot)
	t.Cleanup(handler.Close)
	project := responseAs[projectResponse](t, goalRequest(t, handler, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root}))
	projectPath := "/v1/projects/" + project.ID
	before := fixtureGit(t, root, "worktree", "list", "--porcelain")
	questions := responseAs[[]string](t, goalRequest(t, handler, "POST", projectPath+"/brainstorm", http.StatusOK,
		map[string]string{"prompt": "Improve search", "agentId": "codex"}))
	if len(questions) != 5 || questions[0] != "Which records should search cover?" || questions[4] != "Which languages are in scope?" {
		t.Fatalf("unexpected questions: %q", questions)
	}
	latestProject := responseAs[projectResponse](t, goalRequest(t, handler, "GET", projectPath, http.StatusOK, nil))
	if latestProject.ActiveGoal != nil || len(latestProject.Tasks) != 0 || fixtureGit(t, root, "worktree", "list", "--porcelain") != before {
		t.Fatal("requesting questions must leave tasks and worktrees untouched")
	}

	request := map[string]any{
		"projectId": project.ID, "agentId": "codex", "prompt": "Improve search",
		"clarifications": []goal.Clarification{{Question: questions[0], Answer: strings.Repeat("x", goal.MaxClarificationBytes+1)}},
	}
	goalRequest(t, handler, "POST", "/v1/goals", http.StatusBadRequest, request)
	answer := goal.Clarification{Question: questions[0], Answer: "Only published records."}
	request["clarifications"] = []goal.Clarification{
		{Question: answer.Question, Answer: " " + answer.Answer + " "}, {Question: questions[1], Answer: " "},
	}
	started := responseAs[goal.Info](t, goalRequest(t, handler, "POST", "/v1/goals", http.StatusCreated, request))
	finished := waitForTask(t, handler, projectPath+"/tasks/"+started.ID, func(info goal.Info) bool { return info.State == "review" })
	if finished.Outcome != "completed" || finished.Prompt != "Improve search" || !slices.Equal(finished.Clarifications, []goal.Clarification{answer}) {
		t.Fatalf("unexpected task with answers: %+v", finished)
	}
	goalPath := "/v1/goals/" + started.ID
	diff := responseAs[repository.Proposal](t, goalRequest(t, handler, "GET", goalPath+"/diff", http.StatusOK, nil))
	if len(diff.Files) != 1 || diff.Files[0].Path != "search.txt" {
		t.Fatalf("unexpected proposal: %+v", diff)
	}
	goalRequest(t, handler, "POST", goalPath+"/discard", http.StatusOK, nil)
	reopened := New("test-token", dataRoot)
	t.Cleanup(reopened.Close)
	history := responseAs[projectResponse](t, goalRequest(t, reopened, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root})).Tasks
	if len(history) != 1 || !slices.Equal(history[0].Clarifications, []goal.Clarification{answer}) {
		t.Fatalf("archived task is missing the answer: %+v", history)
	}
	assertOriginal(t, root, base)
}

func TestClaudeBrainstormAcceptsZeroQuestions(t *testing.T) {
	root, _ := goalFixture(t)
	executable := filepath.Join(t.TempDir(), "claude-fixture")
	script := `#!/bin/sh
set -eu
test ! -e .git
case "$*" in *--json-schema*) ;; *) exit 1 ;; esac
case "$(cat)" in
    *'Malformed output'*) result='{}' ;;
    *'Clear objective'*) result='{"questions":[]}' ;;
    *) exit 1 ;;
esac
printf '{"type":"result","subtype":"success","structured_output":%s}\n' "$result"
`
	if err := os.WriteFile(executable, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TRAMA_CLAUDE_PATH", executable)
	handler := New("test-token", t.TempDir())
	t.Cleanup(handler.Close)
	project := responseAs[projectResponse](t, goalRequest(t, handler, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root}))
	path := "/v1/projects/" + project.ID + "/brainstorm"
	goalRequest(t, handler, "POST", path, http.StatusBadGateway, map[string]string{"prompt": "Malformed output", "agentId": "claude"})
	questions := responseAs[[]string](t, goalRequest(t, handler, "POST", path, http.StatusOK,
		map[string]string{"prompt": "Clear objective", "agentId": "claude"}))
	if questions == nil || len(questions) != 0 {
		t.Fatalf("expected an empty questions array, got %#v", questions)
	}
}
