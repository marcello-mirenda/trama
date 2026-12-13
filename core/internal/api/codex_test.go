package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"trama/core/internal/goal"
	"trama/core/internal/repository"
)

func TestCancelCodexRetainsPartialProposal(t *testing.T) {
	root, base := goalFixture(t)
	executable := filepath.Join(t.TempDir(), "codex-fixture")
	script := `#!/bin/sh
printf '%s\n' '{"type":"turn.started"}'
printf '%s\n' 'proposta parziale' > partial.txt
printf '%s\n' '{"type":"item.completed","item":{"type":"file_change","changes":[{"path":"partial.txt"}]}}'
sleep 30
`
	if err := os.WriteFile(executable, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TRAMA_CODEX_PATH", executable)
	api := New("test-token", t.TempDir())
	t.Cleanup(api.Close)
	project := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root}))
	started := responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", http.StatusCreated,
		map[string]string{"projectId": project.ID, "agentId": "codex", "prompt": "Scrivi un file di prova"}))
	if started.AgentID != "codex" || started.State != "running" {
		t.Fatalf("unexpected initial state: %+v", started)
	}
	path := "/v1/goals/" + started.ID
	taskPath := "/v1/projects/" + project.ID + "/tasks/" + started.ID
	goalRequest(t, api, "GET", path+"/diff", http.StatusConflict, nil)
	waitForTask(t, api, taskPath, func(info goal.Info) bool {
		for _, event := range info.Activity {
			if event.Kind == "file" {
				return true
			}
		}
		return false
	})
	stopping := responseAs[goal.Info](t, goalRequest(t, api, "POST", path+"/cancel", http.StatusOK, nil))
	if !stopping.StopRequested {
		t.Fatal("cancellation was not recorded")
	}
	finished := waitForTask(t, api, taskPath, func(info goal.Info) bool { return info.State == "review" })
	if finished.Outcome != "interrupted" {
		t.Fatalf("unexpected outcome: %s", finished.Outcome)
	}
	review := responseAs[repository.Proposal](t, goalRequest(t, api, "GET", path+"/diff", http.StatusOK, nil))
	if len(review.Files) != 1 || review.Files[0].Path != "partial.txt" || !strings.Contains(review.Files[0].Patch, "+proposta parziale") {
		t.Fatalf("partial changes are missing: %+v", review)
	}
	goalRequest(t, api, "POST", path+"/discard", http.StatusOK, nil)
	assertOriginal(t, root, base)
}

func waitForTask(t *testing.T, api http.Handler, path string, ready func(goal.Info) bool) goal.Info {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	var latest goal.Info
	for time.Now().Before(deadline) {
		latest = responseAs[goal.Info](t, goalRequest(t, api, "GET", path, http.StatusOK, nil))
		if ready(latest) {
			return latest
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for task: %+v", latest)
	return goal.Info{}
}
