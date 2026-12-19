package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"trama/core/internal/goal"
	"trama/core/internal/projectdata"
	"trama/core/internal/repository"
)

func TestRecoverReviewSnapshotFromOlderArchive(t *testing.T) {
	root, _ := goalFixture(t)
	data := t.TempDir()
	open := map[string]string{"path": root}
	api := New("test-token", data)
	p := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, open))
	task := responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", http.StatusCreated,
		map[string]string{"projectId": p.ID, "prompt": "Older proposal"}))
	api.Close()

	// Reproduce a task saved before review revision history existed.
	path := filepath.Join(projectdata.Directory(data, p.ID), "Tasks", task.ID+".json")
	task.ReviewRevisions = nil
	encoded, err := json.Marshal(task)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded, 0600); err != nil {
		t.Fatal(err)
	}
	fixtureGit(t, root, "update-ref", "-d", "refs/trama/reviews/"+task.ID+"/"+task.Revision)
	writeFixture(t, filepath.Join(task.WorktreePath, "trama-proposal.md"), "Updated proposal\n")

	reopened := New("test-token", data)
	t.Cleanup(reopened.Close)
	goalRequest(t, reopened, "POST", "/v1/projects/open", http.StatusOK, open)
	goalPath := "/v1/goals/" + task.ID
	review := responseAs[goal.ReviewResult](t, goalRequest(t, reopened, "GET", goalPath+"/diff", http.StatusOK, nil))
	if len(review.ReviewRevisions) != 2 || review.ReviewRevisions[0].Revision != task.Revision || review.Revision == task.Revision {
		t.Fatalf("older review was not recovered: %+v", review.ReviewRevisions)
	}
	diff := responseAs[repository.Proposal](t, goalRequest(t, reopened, "GET",
		goalPath+"/comparison?from="+task.Revision+"&revision="+review.Revision, http.StatusOK, nil))
	if len(diff.Files) != 1 || !strings.Contains(diff.Files[0].Patch, "+Updated proposal") {
		t.Fatalf("recovered review could not be compared: %+v", diff)
	}
}

func TestCompareReviewRevisionsAfterReopening(t *testing.T) {
	root, base := goalFixture(t)
	data := t.TempDir()
	round := 0
	runner := runnerFunc(func(_ context.Context, directory, _ string) (string, error) {
		round++
		switch round {
		case 1:
			writeFixture(t, filepath.Join(directory, "edit.txt"), "first revision\n")
			writeFixture(t, filepath.Join(directory, "transient.txt"), "transient\n")
			return "First revision", os.Remove(filepath.Join(directory, "delete.txt"))
		case 2:
			writeFixture(t, filepath.Join(directory, "edit.txt"), "original text\n")
			writeFixture(t, filepath.Join(directory, "delete.txt"), "delete this file\n")
			writeFixture(t, filepath.Join(directory, "second.txt"), "second revision\n")
			return "Second revision", os.Remove(filepath.Join(directory, "transient.txt"))
		case 3:
			writeFixture(t, filepath.Join(directory, "third.txt"), "third revision\n")
			return "Third revision", os.Remove(filepath.Join(directory, "second.txt"))
		default:
			return "No additional changes", nil
		}
	})
	api := newHandler("test-token", runner, data)
	t.Cleanup(api.Close)
	p := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root}))
	task := responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", http.StatusCreated,
		map[string]string{"projectId": p.ID, "prompt": "Prepare a proposal"}))
	path := "/v1/goals/" + task.ID
	taskPath := "/v1/projects/" + p.ID + "/tasks/" + task.ID
	review := func() goal.ReviewResult {
		return responseAs[goal.ReviewResult](t, goalRequest(t, api, "GET", path+"/diff", http.StatusOK, nil))
	}
	first := review()
	commentID := "D40A6A74-F2AB-4B12-B833-25C41415CB89"
	comment := map[string]any{"id": commentID, "revision": first.Revision, "path": "edit.txt", "text": "Restore original text",
		"status": "draft", "location": map[string]any{"line": map[string]any{"side": "proposed", "number": 1}}}
	goalRequest(t, api, "PUT", path+"/comments/"+commentID, http.StatusOK, comment)
	revise := func(previous goal.ReviewResult, drafts []string) goal.ReviewResult {
		goalRequest(t, api, "POST", path+"/revise", http.StatusOK,
			map[string]any{"revision": previous.Revision, "feedback": "Refine the proposal", "draftIds": drafts})
		waitForTask(t, api, taskPath, func(info goal.Info) bool { return info.State == "review" })
		return review()
	}
	second := revise(first, []string{commentID})
	third := revise(second, nil)
	if len(third.ReviewRevisions) != 3 {
		t.Fatalf("expected three snapshots, got %+v", third.ReviewRevisions)
	}
	for i, revision := range []string{first.Revision, second.Revision, third.Revision} {
		if third.ReviewRevisions[i].Number != i+1 || third.ReviewRevisions[i].Revision != revision {
			t.Fatalf("unexpected review sequence: %+v", third.ReviewRevisions)
		}
	}
	if len(third.Files) != 1 || third.Files[0].Path != "third.txt" {
		t.Fatalf("base comparison did not reflect the final proposal: %+v", third.Files)
	}
	if refreshed := review(); !reflect.DeepEqual(refreshed.ReviewRevisions, third.ReviewRevisions) {
		t.Fatal("refresh created a duplicate review snapshot")
	}
	api.Close()
	fixtureGit(t, root, "gc", "--prune=now")

	api = newHandler("test-token", runner, data)
	t.Cleanup(api.Close)
	goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root})
	if restored := review(); !reflect.DeepEqual(restored.ReviewRevisions, third.ReviewRevisions) {
		t.Fatalf("review sequence changed after reopening: %+v", restored.ReviewRevisions)
	}
	comparisonPath := func(from, revision string) string {
		return path + "/comparison?from=" + from + "&revision=" + revision
	}
	compare := func(from, revision string) repository.Proposal {
		return responseAs[repository.Proposal](t, goalRequest(t, api, "GET", comparisonPath(from, revision), http.StatusOK, nil))
	}
	fromFirst := compare(first.Revision, third.Revision)
	files := make(map[string]repository.ChangedFile)
	for _, file := range fromFirst.Files {
		files[file.Path] = file
	}
	if fromFirst.Revision != third.Revision || len(files) != 4 ||
		files["delete.txt"].Status != "A" || files["transient.txt"].Status != "D" ||
		files["edit.txt"].Status != "M" || !strings.Contains(files["edit.txt"].Patch, "-first revision\n+original text") ||
		files["third.txt"].Status != "A" {
		t.Fatalf("comparison with the first revision is incorrect: %+v", fromFirst)
	}
	fromSecond := compare(second.Revision, third.Revision)
	if len(fromSecond.Files) != 2 || fromSecond.Files[0].Path != "second.txt" || fromSecond.Files[0].Status != "D" ||
		fromSecond.Files[1].Path != "third.txt" || fromSecond.Files[1].Status != "A" {
		t.Fatalf("comparison with the second revision is incorrect: %+v", fromSecond)
	}
	goalRequest(t, api, "GET", comparisonPath(first.Revision, second.Revision), http.StatusConflict, nil)
	goalRequest(t, api, "GET", comparisonPath(base, third.Revision), http.StatusNotFound, nil)
	saved := responseAs[goal.Info](t, goalRequest(t, api, "GET", taskPath, http.StatusOK, nil))
	if len(saved.ReviewComments) != 1 || saved.ReviewComments[0].Revision != first.Revision ||
		saved.ReviewComments[0].Status != "sent" || saved.SavedDiff == nil || !reflect.DeepEqual(*saved.SavedDiff, third.Proposal) {
		t.Fatalf("comparison changed the review or comment anchor: %+v", saved)
	}

	// A review round with identical contents still has its own entry.
	fourth := revise(third, nil)
	if len(fourth.ReviewRevisions) != 4 || fourth.Revision != third.Revision {
		t.Fatalf("identical review round was lost: %+v", fourth.ReviewRevisions)
	}
	if identical := compare(third.Revision, fourth.Revision); len(identical.Files) != 0 {
		t.Fatalf("identical revisions produced a diff: %+v", identical)
	}
	accepted := responseAs[goal.Info](t, goalRequest(t, api, "POST", path+"/accept", http.StatusOK,
		map[string]string{"revision": fourth.Revision}))
	if fixtureGit(t, root, "rev-parse", accepted.ProposalBranch+"^{tree}") != fourth.Revision {
		t.Fatal("acceptance used a different tree after comparing revisions")
	}
	assertOriginal(t, root, base)
}
