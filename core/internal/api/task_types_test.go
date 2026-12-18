package api

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"trama/core/internal/goal"
)

func TestReportTasksApproveRecoverAndCreateFollowUps(t *testing.T) {
	root, _ := goalFixture(t)
	writeFixture(t, filepath.Join(root, ".gitignore"), "*.json\n")
	fixtureGit(t, root, "add", ".gitignore")
	fixtureGit(t, root, "commit", "-m", "Ignore JSON artifacts")
	base := fixtureGit(t, root, "rev-parse", "HEAD")
	data := t.TempDir()
	api := New("test-token", data)
	t.Cleanup(api.Close)
	open := map[string]string{"path": root}
	project := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, open))
	projectPath := "/v1/projects/" + project.ID
	profile := goal.VerificationProfile{Automatic: true, Checks: []goal.ProfileCheck{
		{ID: "auto", Name: "Automatic", Command: "false", Automatic: true},
	}}
	goalRequest(t, api, "PUT", projectPath+"/verification-profile", http.StatusOK, profile)
	goalRequest(t, api, "POST", "/v1/goals", http.StatusBadRequest, map[string]string{
		"projectId": project.ID, "prompt": "invalid", "kind": "other",
	})
	goalRequest(t, api, "POST", projectPath+"/brainstorm", http.StatusBadRequest, map[string]string{
		"prompt": "invalid", "kind": "other",
	})

	approved := make(map[goal.TaskKind]goal.Info)
	for _, kind := range []goal.TaskKind{goal.Analysis, goal.Review, goal.Planning} {
		started := responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", http.StatusCreated,
			map[string]string{"projectId": project.ID, "prompt": "Investigate reload", "kind": string(kind)}))
		if started.Kind != kind || started.State != "review" || started.Result == nil || started.ResultError != "" || len(started.CheckResults) != 0 {
			t.Fatalf("unexpected result for %s: %+v", kind, started)
		}
		path := "/v1/goals/" + started.ID
		taskPath := projectPath + "/tasks/" + started.ID
		review := responseAs[goal.ReviewResult](t, goalRequest(t, api, "GET", path+"/diff", http.StatusOK, nil))
		if review.Result == nil || review.Result.Markdown != started.Result.Markdown || review.ResultError != "" || len(review.Files) != 1 {
			t.Fatalf("the reviewed result was not captured: %+v", review)
		}
		goalRequest(t, api, "POST", path+"/verify", http.StatusConflict, map[string]string{"command": "true"})
		goalRequest(t, api, "POST", path+"/verify-profile", http.StatusConflict, map[string]string{"revision": review.Revision})
		goalRequest(t, api, "POST", path+"/preview", http.StatusConflict, map[string]string{"revision": review.Revision})
		goalRequest(t, api, "POST", "/v1/goals", http.StatusConflict, map[string]string{
			"projectId": project.ID, "prompt": "follow-up before approval", "sourceTaskId": started.ID,
		})

		if kind == goal.Analysis {
			goalRequest(t, api, "POST", path+"/revise", http.StatusOK, map[string]string{"revision": review.Revision, "feedback": "Include more evidence"})
			waitForTask(t, api, taskPath, func(info goal.Info) bool { return info.State == "review" })
			updated := responseAs[goal.ReviewResult](t, goalRequest(t, api, "GET", path+"/diff", http.StatusOK, nil))
			if updated.Revision == review.Revision || updated.Result == nil || !strings.Contains(updated.Result.Markdown, "Include more evidence") {
				t.Fatalf("revision didn't update the result: %+v", updated)
			}
			goalRequest(t, api, "POST", path+"/accept", http.StatusConflict, map[string]string{"revision": review.Revision})
			review = updated
		}
		if kind == goal.Planning {
			api.Close()
			api = New("test-token", data)
			t.Cleanup(api.Close)
			goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, open)
			restored := responseAs[goal.Info](t, goalRequest(t, api, "GET", taskPath, http.StatusOK, nil))
			if restored.Kind != kind || restored.Result == nil || len(restored.Result.Items) != 2 || restored.Revision != review.Revision {
				t.Fatalf("planning review did not survive restart: %+v", restored)
			}
			review = responseAs[goal.ReviewResult](t, goalRequest(t, api, "GET", path+"/diff", http.StatusOK, nil))
		}
		result := responseAs[goal.Info](t, goalRequest(t, api, "POST", path+"/accept", http.StatusOK, map[string]string{"revision": review.Revision}))
		if result.State != "accepted" || result.Result == nil || result.ProposalBranch != "" || result.Commit != "" || result.WorktreePath != "" {
			t.Fatalf("approval must archive the document: %+v", result)
		}
		if _, err := os.Stat(started.WorktreePath); !os.IsNotExist(err) {
			t.Fatalf("approved worktree still exists: %v", err)
		}
		goalRequest(t, api, "POST", path+"/accept", http.StatusOK, map[string]string{"revision": review.Revision})
		approved[kind] = result
	}
	api.Close()
	api = New("test-token", data)
	t.Cleanup(api.Close)
	snapshot := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, open))
	if len(snapshot.Tasks) != 3 || len(snapshot.Proposals) != 0 {
		t.Fatalf("reports must be preserved in task history: %+v", snapshot)
	}
	for kind, result := range approved {
		restored := responseAs[goal.Info](t, goalRequest(t, api, "GET", projectPath+"/tasks/"+result.ID, http.StatusOK, nil))
		if restored.Kind != kind || restored.State != "accepted" || restored.Result == nil || restored.Result.Markdown != result.Result.Markdown {
			t.Fatalf("approved result did not survive restart: %+v", restored)
		}
	}
	profile.Automatic = false
	goalRequest(t, api, "PUT", projectPath+"/verification-profile", http.StatusOK, profile)
	for _, kind := range []goal.TaskKind{goal.Review, goal.Planning} {
		source := approved[kind]
		item := source.Result.Items[0]
		child := responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", http.StatusCreated,
			map[string]string{"projectId": project.ID, "prompt": item.Objective, "kind": string(item.Kind), "sourceTaskId": source.ID}))
		if child.SourceTaskID != source.ID || child.Kind != goal.Development || child.Prompt != item.Objective {
			t.Fatalf("follow-up task was not associated with its source: %+v", child)
		}
		if child.SavedDiff == nil || len(child.SavedDiff.Files) != 1 || !strings.Contains(child.SavedDiff.Files[0].Patch, "+Source report:") ||
			!strings.Contains(child.SavedDiff.Files[0].Patch, "+# Demo "+string(kind)) {
			t.Fatalf("follow-up agent did not receive the source report: %+v", child)
		}
		goalRequest(t, api, "POST", "/v1/goals/"+child.ID+"/discard", http.StatusOK, nil)
	}
	assertOriginal(t, root, base)
	if fixtureGit(t, root, "status", "--porcelain") != "" {
		t.Fatal("report tasks changed the project checkout")
	}
}

func TestReportApprovalRequiresValidArtifactAndExactRevision(t *testing.T) {
	root, base := goalFixture(t)
	artifact := regexp.MustCompile(`trama-result-[a-f0-9]{32}\.json`)
	api := newHandler("test-token", runnerFunc(func(_ context.Context, directory, prompt string) (string, error) {
		name := artifact.FindString(prompt)
		if name == "" || !strings.Contains(prompt, "Trama task type: review") || !strings.Contains(prompt, "severity") {
			t.Fatalf("runner didn't receive the result contract: %s", prompt)
		}
		writeFixture(t, filepath.Join(directory, name), `{"markdown":"# Findings","items":[{"title":"bad finding"}]}`)
		return "done", nil
	}), t.TempDir())
	t.Cleanup(api.Close)
	project := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root}))
	started := responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", http.StatusCreated,
		map[string]string{"projectId": project.ID, "prompt": "Review the loader", "kind": "review"}))
	path := "/v1/goals/" + started.ID
	review := func() goal.ReviewResult {
		return responseAs[goal.ReviewResult](t, goalRequest(t, api, "GET", path+"/diff", http.StatusOK, nil))
	}
	invalid := review()
	if invalid.Result != nil || invalid.ResultError == "" {
		t.Fatalf("invalid findings were accepted: %+v", invalid)
	}
	goalRequest(t, api, "POST", path+"/accept", http.StatusConflict, map[string]string{"revision": invalid.Revision})
	resultPath := filepath.Join(started.WorktreePath, "trama-result-"+started.ID+".json")
	writeFixture(t, resultPath, `{"markdown":"# Findings","items":[]}`)
	writeFixture(t, filepath.Join(started.WorktreePath, "edit.txt"), "unrelated changes")
	extra := review()
	if extra.Result == nil || extra.ResultError == "" {
		t.Fatalf("additional edits should block document approval: %+v", extra)
	}
	goalRequest(t, api, "POST", path+"/accept", http.StatusConflict, map[string]string{"revision": extra.Revision})
	fixtureGit(t, started.WorktreePath, "restore", "--source=HEAD", "--staged", "--worktree", "edit.txt")
	valid := review()
	if valid.Result == nil || valid.ResultError != "" {
		t.Fatalf("clean review should be approvable: %+v", valid)
	}
	writeFixture(t, resultPath, `{"markdown":"# Updated findings","items":[]}`)
	goalRequest(t, api, "POST", path+"/accept", http.StatusConflict, map[string]string{"revision": valid.Revision})
	valid = review()
	accepted := responseAs[goal.Info](t, goalRequest(t, api, "POST", path+"/accept", http.StatusOK, map[string]string{"revision": valid.Revision}))
	if accepted.Result == nil || accepted.Result.Markdown != "# Updated findings" {
		t.Fatalf("approval did not archive the reviewed content: %+v", accepted)
	}
	assertOriginal(t, root, base)
}

func TestReportTasksUseBothAgentAdapters(t *testing.T) {
	root, base := goalFixture(t)
	for _, agent := range []string{"codex", "claude"} {
		t.Run(agent, func(t *testing.T) {
			cli := filepath.Join(t.TempDir(), agent)
			script := `#!/bin/sh
set -eu
prompt=$(cat)
case "$prompt" in *'Follow the task type and result artifact instructions.'*'Trama task type: analysis.'*) ;; *) exit 1 ;; esac
case "$prompt" in *'Document changed startup instructions'*) exit 1 ;; esac
artifact=$(printf '%s\n' "$prompt" | grep -Eo 'trama-result-[a-f0-9]{32}\.json' | head -n 1)
test -n "$artifact"
printf '%s\n' '{"markdown":"# Analysis","items":[]}' > "$artifact"
`
			if agent == "codex" {
				script += `printf '%s\n' '{"type":"turn.completed"}'` + "\n"
			} else {
				script += `printf '%s\n' '{"type":"result","subtype":"success","is_error":false,"result":"Report prepared."}'` + "\n"
			}
			if err := os.WriteFile(cli, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("TRAMA_"+strings.ToUpper(agent)+"_PATH", cli)
			api := New("test-token", t.TempDir())
			t.Cleanup(api.Close)
			project := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root}))
			started := responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", http.StatusCreated,
				map[string]string{"projectId": project.ID, "agentId": agent, "prompt": "Investigate reload", "kind": "analysis"}))
			taskPath := "/v1/projects/" + project.ID + "/tasks/" + started.ID
			finished := waitForTask(t, api, taskPath, func(info goal.Info) bool { return info.State == "review" })
			if finished.Outcome != "completed" || finished.Result == nil || finished.Result.Markdown != "# Analysis" || finished.ResultError != "" {
				t.Fatalf("agent did not produce the requested report: %+v", finished)
			}
			path := "/v1/goals/" + started.ID
			review := responseAs[goal.ReviewResult](t, goalRequest(t, api, "GET", path+"/diff", http.StatusOK, nil))
			goalRequest(t, api, "POST", path+"/accept", http.StatusOK, map[string]string{"revision": review.Revision})
			assertOriginal(t, root, base)
		})
	}
}
