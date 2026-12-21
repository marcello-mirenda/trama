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

func TestAutomaticReviewRepairsChecksAndFindingsBeforeApproval(t *testing.T) {
	root, base := goalFixture(t)
	executable := filepath.Join(t.TempDir(), "codex-fixture")
	script := `#!/bin/sh
set -eu
input=$(cat)
case "$input" in
    *'Independently review the proposed changes'*)
        test -d .git
        test -f project/feature.txt
        grep -q 'feature.txt' changes.diff
        grep -q 'ready' project/feature.txt
        artifact=$(printf '%s\n' "$input" | sed -n 's/.*artifact \(trama-result-[0-9a-f]*\.json\) at the root.*/\1/p')
        test -n "$artifact"
        # Modify the review copy to check that it cannot change the original.
        if grep -q 'reviewed' project/feature.txt; then
            printf '%s\n' '{"markdown":"No remaining findings.","items":[]}' > "$artifact"
        else
            printf '%s\n' '{"markdown":"Add the missing final behavior.","items":[{"title":"Missing final behavior","objective":"Include the reviewed marker in feature.txt.","kind":"development","severity":"medium","file":"feature.txt","line":1}]}' > "$artifact"
        fi
        printf '%s\n' 'review-only modification' > project/feature.txt
        ;;
    *'Automatic repair 2 of 2'*)
        printf '%s\n' 'ready reviewed' > feature.txt
        ;;
    *'Automatic repair 1 of 2'*)
        printf '%s\n' 'ready' > feature.txt
        ;;
    *)
        printf '%s\n' 'broken' > feature.txt
        ;;
esac
printf '%s\n' '{"type":"item.completed","item":{"type":"agent_message","text":"Finished."}}' '{"type":"turn.completed"}'
`
	if err := os.WriteFile(executable, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TRAMA_CODEX_PATH", executable)
	data := t.TempDir()
	handler := New("test-token", data)
	t.Cleanup(handler.Close)
	project := responseAs[projectResponse](t, goalRequest(t, handler, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root}))
	profile := goal.VerificationProfile{Automatic: true, ReviewAgent: "codex", FixAttempts: 2, Checks: []goal.ProfileCheck{
		{ID: "test", Name: "Tests", Command: "grep -q ready feature.txt", Automatic: true},
	}}
	projectPath := "/v1/projects/" + project.ID
	goalRequest(t, handler, "PUT", projectPath+"/verification-profile", http.StatusOK, profile)
	started := responseAs[goal.Info](t, goalRequest(t, handler, "POST", "/v1/goals", http.StatusCreated,
		map[string]string{"projectId": project.ID, "agentId": "codex", "prompt": "Implement the feature"}))
	taskPath := projectPath + "/tasks/" + started.ID
	path := "/v1/goals/" + started.ID
	finished := waitForTask(t, handler, taskPath, func(info goal.Info) bool {
		return info.State == "review" && !info.ChecksRunning() && info.AutomaticFixes == 2
	})
	if len(finished.ReviewRevisions) != 3 || len(finished.AutomaticRevisions) != 3 || len(finished.CheckResults) != 6 ||
		finished.FailedChecks(finished.Revision) {
		t.Fatalf("unexpected automatic workflow result: %+v", finished)
	}
	if finished.CheckResults[0].Result.Status != "failed" || finished.CheckResults[1].Result.Status != "interrupted" ||
		finished.CheckResults[3].Result.Status != "failed" || finished.CheckResults[5].Result.Status != "passed" {
		t.Fatalf("unexpected check or review history: %+v", finished.CheckResults)
	}
	contents, err := os.ReadFile(filepath.Join(started.WorktreePath, "feature.txt"))
	if err != nil || string(contents) != "ready reviewed\n" {
		t.Fatalf("reviewer changed the proposal: %q, %v", contents, err)
	}
	diff := responseAs[repository.Proposal](t, goalRequest(t, handler, "GET", path+"/diff", http.StatusOK, nil))
	if len(diff.Files) != 1 || !strings.Contains(diff.Files[0].Patch, "+ready reviewed") {
		t.Fatalf("unexpected final diff: %+v", diff)
	}
	handler.Close()
	reopened := New("test-token", data)
	t.Cleanup(reopened.Close)
	goalRequest(t, reopened, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root})
	restored := responseAs[goal.Info](t, goalRequest(t, reopened, "GET", taskPath, http.StatusOK, nil))
	if restored.AutomaticFixes != 2 || restored.ChecksRunning() || len(restored.CheckResults) != 6 {
		t.Fatalf("unexpected restored workflow: %+v", restored)
	}
	goalRequest(t, reopened, "GET", path+"/diff", http.StatusOK, nil)
	goalRequest(t, reopened, "POST", path+"/accept", http.StatusOK, map[string]string{"revision": diff.Revision})
	assertOriginal(t, root, base)
}

func TestAutomaticRepairStopsAtConfiguredLimit(t *testing.T) {
	root, base := goalFixture(t)
	handler := New("test-token", t.TempDir())
	t.Cleanup(handler.Close)
	project := responseAs[projectResponse](t, goalRequest(t, handler, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root}))
	projectPath := "/v1/projects/" + project.ID
	profile := goal.VerificationProfile{Automatic: true, FixAttempts: 1, Checks: []goal.ProfileCheck{
		{ID: "test", Name: "Tests", Command: "exit 1", Automatic: true},
	}}
	goalRequest(t, handler, "PUT", projectPath+"/verification-profile", http.StatusOK, profile)
	started := responseAs[goal.Info](t, goalRequest(t, handler, "POST", "/v1/goals", http.StatusCreated,
		map[string]string{"projectId": project.ID, "agentId": "demo", "prompt": "Try a repair"}))
	taskPath := projectPath + "/tasks/" + started.ID
	path := "/v1/goals/" + started.ID
	finished := waitForTask(t, handler, taskPath, func(info goal.Info) bool {
		return info.State == "review" && !info.ChecksRunning() && info.AutomaticFixes == 1
	})
	if len(finished.ReviewRevisions) != 2 || !finished.FailedChecks(finished.Revision) {
		t.Fatalf("the unsuccessful repair should remain available for review: %+v", finished)
	}
	diff := responseAs[repository.Proposal](t, goalRequest(t, handler, "GET", path+"/diff", http.StatusOK, nil))
	goalRequest(t, handler, "POST", path+"/accept", http.StatusConflict, map[string]string{"revision": diff.Revision})
	goalRequest(t, handler, "POST", path+"/discard", http.StatusOK, nil)
	assertOriginal(t, root, base)
}
