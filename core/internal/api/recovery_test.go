package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"trama/core/internal/goal"
	"trama/core/internal/projectdata"
	"trama/core/internal/repository"
)

func TestRecoverParallelReviewsWithCommentsAndVerification(t *testing.T) {
	root, base := goalFixture(t)
	data := t.TempDir()
	open := map[string]string{"path": root}
	api := New("test-token", data)
	t.Cleanup(api.Close)
	p := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, open))
	start := func(prompt string) goal.Info {
		return responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", http.StatusCreated,
			map[string]string{"projectId": p.ID, "prompt": prompt}))
	}
	first, second := start("first"), start("second")
	firstPath, secondPath := "/v1/goals/"+first.ID, "/v1/goals/"+second.ID
	taskPath := "/v1/projects/" + p.ID + "/tasks/" + first.ID
	diff := responseAs[repository.Proposal](t, goalRequest(t, api, "GET", firstPath+"/diff", http.StatusOK, nil))
	lineID := "D40A6A74-F2AB-4B12-B833-25C41415CB89"
	blockID := "CB6F374E-CE67-478B-B4B8-49C43554A12C"
	line := map[string]any{"id": lineID, "revision": diff.Revision, "path": diff.Files[0].Path, "text": "Change the title", "status": "draft",
		"location": map[string]any{"line": map[string]any{"side": "proposed", "number": 1}}}
	linePath := firstPath + "/comments/" + lineID
	goalRequest(t, api, "PUT", linePath, http.StatusOK, line)
	goalRequest(t, api, "POST", firstPath+"/revise", http.StatusOK, map[string]any{
		"revision": diff.Revision, "feedback": "Change the title", "draftIds": []string{lineID},
	})
	waitForTask(t, api, taskPath, func(info goal.Info) bool { return info.State == "review" })
	diff = responseAs[repository.Proposal](t, goalRequest(t, api, "GET", firstPath+"/diff", http.StatusOK, nil))
	line["status"] = "resolved"
	goalRequest(t, api, "PUT", linePath, http.StatusOK, line)
	block := map[string]any{"id": blockID, "revision": diff.Revision, "path": diff.Files[0].Path, "text": "Improve this block", "status": "draft",
		"location": map[string]any{"hunk": map[string]any{"base": map[string]int{"start": 0, "count": 0}, "proposed": map[string]int{"start": 1, "count": 3}}}}
	goalRequest(t, api, "PUT", firstPath+"/comments/"+blockID, http.StatusOK, block)
	verified := responseAs[goal.Info](t, goalRequest(t, api, "POST", firstPath+"/verify", http.StatusOK,
		map[string]string{"command": "printf 'verified\n'"}))
	worktrees := fixtureGit(t, root, "worktree", "list", "--porcelain")
	api.Close()

	reopened := New("test-token", data)
	t.Cleanup(reopened.Close)
	for range 2 {
		snapshot := responseAs[projectResponse](t, goalRequest(t, reopened, "POST", "/v1/projects/open", http.StatusOK, open))
		if len(snapshot.Tasks) != 2 || snapshot.Tasks[0].State != "review" || snapshot.Tasks[1].State != "review" {
			t.Fatalf("reviews were not restored: %+v", snapshot.Tasks)
		}
	}
	if fixtureGit(t, root, "worktree", "list", "--porcelain") != worktrees {
		t.Fatal("reopening created or removed a worktree")
	}
	restored := responseAs[goal.Info](t, goalRequest(t, reopened, "GET", taskPath, http.StatusOK, nil))
	if restored.ID != first.ID || restored.WorktreePath != first.WorktreePath || restored.Revision != diff.Revision ||
		!reflect.DeepEqual(restored.Verification, verified.Verification) || !reflect.DeepEqual(restored.ReviewComments, verified.ReviewComments) ||
		len(restored.Feedback) != 1 || restored.SavedDiff == nil || !reflect.DeepEqual(*restored.SavedDiff, diff) {
		t.Fatalf("restored review is incomplete: %+v", restored)
	}
	actual := responseAs[repository.Proposal](t, goalRequest(t, reopened, "GET", firstPath+"/diff", http.StatusOK, nil))
	if !reflect.DeepEqual(actual, diff) {
		t.Fatal("restored diff changed")
	}
	line["status"] = "sent"
	goalRequest(t, reopened, "PUT", linePath, http.StatusOK, line)
	goalRequest(t, reopened, "DELETE", firstPath+"/comments/"+blockID, http.StatusOK, nil)
	goalRequest(t, reopened, "POST", firstPath+"/accept", http.StatusOK, map[string]string{"revision": diff.Revision})
	if _, err := os.Stat(first.WorktreePath); !os.IsNotExist(err) {
		t.Fatalf("accepted worktree still exists: %v", err)
	}
	if _, err := os.Stat(second.WorktreePath); err != nil {
		t.Fatalf("acceptance removed the parallel review: %v", err)
	}
	goalRequest(t, reopened, "POST", secondPath+"/discard", http.StatusOK, nil)
	if _, err := os.Stat(second.WorktreePath); !os.IsNotExist(err) {
		t.Fatalf("discarded worktree still exists: %v", err)
	}
	assertOriginal(t, root, base)
}

func TestRecoverInterruptedAndExternallyChangedTasks(t *testing.T) {
	root, base := goalFixture(t)
	data := t.TempDir()
	api := New("test-token", data)
	p := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root}))
	start := func(prompt string) goal.Info {
		return responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", http.StatusCreated,
			map[string]string{"projectId": p.ID, "prompt": prompt}))
	}
	changed, missing, interrupted := start("changed"), start("missing"), start("interrupted")
	diff := func(info goal.Info) repository.Proposal {
		return responseAs[repository.Proposal](t, goalRequest(t, api, "GET", "/v1/goals/"+info.ID+"/diff", http.StatusOK, nil))
	}
	changedDiff, missingDiff := diff(changed), diff(missing)
	goalRequest(t, api, "POST", "/v1/goals/"+changed.ID+"/verify", http.StatusOK, map[string]string{"command": "true"})
	api.Close()
	writeFixture(t, filepath.Join(changed.WorktreePath, "external.txt"), "external edit\n")
	fixtureGit(t, root, "worktree", "remove", "--force", missing.WorktreePath)
	// Simulate the last archive written immediately before a daemon crash
	// during agent execution, without starting a second process.
	archive := filepath.Join(projectdata.Directory(data, p.ID), "Tasks", interrupted.ID+".json")
	interrupted.State, interrupted.Outcome, interrupted.Revision = "running", "running", ""
	interrupted.SavedDiff = nil
	encoded, err := json.Marshal(interrupted)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(archive, encoded, 0600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		reopened := New("test-token", data)
		goalRequest(t, reopened, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root})
		task := func(info goal.Info) goal.Info {
			return responseAs[goal.Info](t, goalRequest(t, reopened, "GET", "/v1/projects/"+p.ID+"/tasks/"+info.ID, http.StatusOK, nil))
		}
		actual := task(changed)
		if actual.State != "review" || actual.WorktreePath != changed.WorktreePath || actual.Revision == changedDiff.Revision ||
			actual.Verification == nil || actual.Verification.Revision != changedDiff.Revision || !strings.Contains(actual.Warning, "changed") {
			t.Fatalf("external changes were not recovered correctly: %+v", actual)
		}
		lost := task(missing)
		if lost.State != "interrupted" || lost.Revision != "" || lost.SavedDiff == nil ||
			!reflect.DeepEqual(*lost.SavedDiff, missingDiff) || !strings.Contains(lost.Warning, "missing") {
			t.Fatalf("missing worktree did not preserve the saved diff: %+v", lost)
		}
		stopped := task(interrupted)
		if stopped.State != "review" || stopped.Outcome != "interrupted" || stopped.WorktreePath != interrupted.WorktreePath || stopped.Revision == "" {
			t.Fatalf("interrupted run could not be recovered: %+v", stopped)
		}
		reopened.Close()
	}
	final := New("test-token", data)
	t.Cleanup(final.Close)
	goalRequest(t, final, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root})
	path := "/v1/goals/" + interrupted.ID
	goalRequest(t, final, "POST", path+"/restart", http.StatusOK, nil)
	finished := waitForTask(t, final, "/v1/projects/"+p.ID+"/tasks/"+interrupted.ID, func(info goal.Info) bool { return info.State == "review" })
	if finished.WorktreePath != interrupted.WorktreePath || len(finished.Files) != 2 {
		t.Fatalf("resume did not use the existing checkout: %+v", finished)
	}
	goalRequest(t, final, "POST", path+"/discard", http.StatusOK, nil)
	goalRequest(t, final, "POST", "/v1/goals/"+changed.ID+"/discard", http.StatusOK, nil)
	assertOriginal(t, root, base)
}

func TestRecoveryWaitsForPreviousDaemon(t *testing.T) {
	root, base := goalFixture(t)
	data := t.TempDir()
	open := map[string]string{"path": root}
	first := New("test-token", data)
	t.Cleanup(first.Close)
	p := responseAs[projectResponse](t, goalRequest(t, first, "POST", "/v1/projects/open", http.StatusOK, open))
	started := responseAs[goal.Info](t, goalRequest(t, first, "POST", "/v1/goals", http.StatusCreated,
		map[string]string{"projectId": p.ID, "prompt": "keep the review"}))
	worktrees := fixtureGit(t, root, "worktree", "list", "--porcelain")
	second := New("test-token", data)
	t.Cleanup(second.Close)
	snapshot := responseAs[projectResponse](t, goalRequest(t, second, "POST", "/v1/projects/open", http.StatusOK, open))
	if len(snapshot.Tasks) != 1 || snapshot.Tasks[0].State != "interrupted" || !strings.Contains(snapshot.Tasks[0].Warning, "still in use") {
		t.Fatalf("the second daemon attached to an active worktree: %+v", snapshot.Tasks)
	}
	first.Close()
	snapshot = responseAs[projectResponse](t, goalRequest(t, second, "GET", "/v1/projects/"+p.ID, http.StatusOK, nil))
	if len(snapshot.Tasks) != 1 || snapshot.Tasks[0].State != "review" || snapshot.Tasks[0].WorktreePath != started.WorktreePath ||
		fixtureGit(t, root, "worktree", "list", "--porcelain") != worktrees {
		t.Fatalf("refresh did not recover the released review: %+v", snapshot.Tasks)
	}
	goalRequest(t, second, "POST", "/v1/goals/"+started.ID+"/discard", http.StatusOK, nil)
	assertOriginal(t, root, base)
}

func TestCloseRunningTaskPreservesPartialChanges(t *testing.T) {
	root, base := goalFixture(t)
	data := t.TempDir()
	started := make(chan struct{})
	runner := runnerFunc(func(ctx context.Context, directory, _ string) (string, error) {
		if err := os.WriteFile(filepath.Join(directory, "partial.txt"), []byte("partial change\n"), 0600); err != nil {
			return "", err
		}
		close(started)
		<-ctx.Done()
		return "", ctx.Err()
	})
	// Demo runs synchronously. Start it in a goroutine and close the daemon
	// while the runner is still blocked.
	api := newHandler("test-token", runner, data)
	t.Cleanup(api.Close)
	project := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root}))
	done := make(chan *httptest.ResponseRecorder, 1)
	body, err := json.Marshal(map[string]string{"projectId": project.ID, "prompt": "partial"})
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		request := httptest.NewRequest("POST", "/v1/goals", strings.NewReader(string(body)))
		request.Header.Set("Authorization", "Bearer test-token")
		response := httptest.NewRecorder()
		api.ServeHTTP(response, request)
		done <- response
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("runner did not create its partial file")
	}
	api.Close()
	response := <-done
	assertStatus(t, response, http.StatusCreated)
	original := responseAs[goal.Info](t, response)
	reopened := New("test-token", data)
	t.Cleanup(reopened.Close)
	goalRequest(t, reopened, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root})
	info := responseAs[goal.Info](t, goalRequest(t, reopened, "GET", "/v1/projects/"+project.ID+"/tasks/"+original.ID, http.StatusOK, nil))
	if info.State != "review" || info.Outcome != "interrupted" || info.SavedDiff == nil ||
		len(info.SavedDiff.Files) != 1 || !strings.Contains(info.SavedDiff.Files[0].Patch, "+partial change") {
		t.Fatalf("shutdown lost the partial changes: %+v", info)
	}
	assertOriginal(t, root, base)
}
