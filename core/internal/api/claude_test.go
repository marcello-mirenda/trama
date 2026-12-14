package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"trama/core/internal/goal"
	"trama/core/internal/repository"
)

func TestClaudeTaskUsesCommittedSkillAndProducesProposal(t *testing.T) {
	root, _ := goalFixture(t)
	const skillPath = ".claude/skills/check-change/SKILL.md"
	if err := os.MkdirAll(filepath.Dir(filepath.Join(root, skillPath)), 0700); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, filepath.Join(root, skillPath), "Review the changes.\n")
	fixtureGit(t, root, "add", "--", skillPath)
	fixtureGit(t, root, "commit", "-m", "Add Claude skill")
	base := fixtureGit(t, root, "rev-parse", "HEAD")
	cli := filepath.Join(t.TempDir(), "claude")
	writeFixture(t, cli, `#!/bin/sh
set -eu
test "$PWD" != "$TRAMA_TEST_PROJECT"
test -f .claude/skills/check-change/SKILL.md
case "$*" in *'--restricted --permission-mode dontAsk'*'"failIfUnavailable":true'*) ;; *) exit 1 ;; esac
case "$(cat)" in *'Read and follow .claude/skills/check-change/SKILL.md'*'Add a test file'*) ;; *) exit 1 ;; esac
cat <<'EOF'
{"type":"system","subtype":"init"}
{"type":"assistant","message":{"content":[{"type":"tool_use","id":"spawn","name":"Agent","input":{"subagent_type":"reviewer","run_in_background":true}}]}}
{"type":"system","subtype":"task_started","task_type":"local_agent","task_id":"review","tool_use_id":"spawn"}
{"type":"assistant","parent_tool_use_id":"spawn","message":{"content":[{"type":"text","text":"Private subagent message"}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"spawn","content":"Private initial tool output"}]},"tool_use_result":{"status":"async_launched"}}
{"type":"system","subtype":"task_notification","task_id":"review","status":"completed"}
{"type":"assistant","message":{"content":[{"type":"tool_use","id":"write","name":"Write","input":{"file_path":"test.txt","content":"Private file contents"}}]}}
EOF
printf '%s\n' 'Claude proposal' > test.txt
cat <<'EOF'
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"write"}]}}
{"type":"result","subtype":"success","is_error":false,"result":"Added a test file."}
EOF
`)
	if err := os.Chmod(cli, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TRAMA_CLAUDE_PATH", cli)
	t.Setenv("TRAMA_TEST_PROJECT", root)
	api := New("test-token", t.TempDir())
	t.Cleanup(api.Close)
	project := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root}))
	agents := responseAs[[]goal.Agent](t, goalRequest(t, api, "GET", "/v1/agents?projectId="+project.ID, http.StatusOK, nil))
	if len(agents) != 3 || agents[1].ID != "claude" || !agents[1].Available || len(agents[1].Skills) != 1 || agents[1].Skills[0].ID != "check-change" {
		t.Fatalf("Claude Code or its committed skill is missing: %+v", agents)
	}
	request := map[string]string{"projectId": project.ID, "agentId": "claude", "prompt": "Add a test file", "skillId": "check-change"}
	started := responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", http.StatusCreated, request))
	taskPath := "/v1/projects/" + project.ID + "/tasks/" + started.ID
	finished := waitForTask(t, api, taskPath, func(info goal.Info) bool { return info.State == "review" })
	if finished.AgentID != "claude" || finished.SkillID != "check-change" || finished.Outcome != "completed" || finished.Summary != "Added a test file." {
		t.Fatalf("unexpected task result: %+v", finished)
	}
	activity := finished.Activity
	if len(activity) != 4 || activity[1].Kind != "subagent" || activity[1].State != "succeeded" || activity[2].Kind != "file" || activity[2].Detail != "test.txt" {
		t.Fatalf("unexpected Claude Code activity: %+v", activity)
	}
	if strings.Contains(goalRequest(t, api, "GET", taskPath, http.StatusOK, nil).Body.String(), "Private") {
		t.Fatal("task history contains raw tool or subagent messages")
	}
	path := "/v1/goals/" + started.ID
	diff := responseAs[repository.Proposal](t, goalRequest(t, api, "GET", path+"/diff", http.StatusOK, nil))
	if len(diff.Files) != 1 || diff.Files[0].Path != "test.txt" || !strings.Contains(diff.Files[0].Patch, "+Claude proposal") {
		t.Fatalf("unexpected Claude Code proposal: %+v", diff)
	}
	goalRequest(t, api, "POST", path+"/discard", http.StatusOK, nil)
	assertOriginal(t, root, base)
}
