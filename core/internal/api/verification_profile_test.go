package api

import (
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

func verificationFixture(t *testing.T) (string, string) {
	t.Helper()
	root, _ := goalFixture(t)
	writeFixture(t, filepath.Join(root, ".gitignore"), "checks.log\ncheck-started\ncheck-release\n")
	writeFixture(t, filepath.Join(root, "go.mod"), "module example\n\ngo 1.25\n")
	fixtureGit(t, root, "add", ".")
	fixtureGit(t, root, "commit", "-m", "Configure fixture checks")
	return root, fixtureGit(t, root, "rev-parse", "HEAD")
}

func TestVerificationProfilePersistsAndRunsAllOrOne(t *testing.T) {
	root, base := verificationFixture(t)
	data := t.TempDir()
	open := map[string]string{"path": root}
	first := New("test-token", data)
	t.Cleanup(first.Close)
	p := responseAs[projectResponse](t, goalRequest(t, first, "POST", "/v1/projects/open", http.StatusOK, open))
	profilePath := "/v1/projects/" + p.ID + "/verification-profile"
	if p.VerificationProfile != nil || len(p.SuggestedChecks) == 0 || p.SuggestedChecks[0].Command != "go test ./..." {
		t.Fatalf("unexpected verification suggestions: %+v", p.SuggestedChecks)
	}
	profile := goal.VerificationProfile{Checks: []goal.ProfileCheck{
		{ID: "test", Name: "Tests", Command: "printf 'test\n' >> checks.log; printf 'test passed\n'", Automatic: true},
		{ID: "lint", Name: "Lint", Command: "printf 'lint\n' >> checks.log; printf 'lint error\n'; exit 7"},
		{ID: "build", Name: "Build", Command: "printf 'build\n' >> checks.log; printf 'build passed\n'", Automatic: true},
	}}
	invalid := goal.VerificationProfile{Checks: []goal.ProfileCheck{profile.Checks[0], profile.Checks[0]}}
	goalRequest(t, first, "PUT", profilePath, http.StatusBadRequest, invalid)
	goalRequest(t, first, "PUT", profilePath, http.StatusOK, profile)
	first.Close()

	api := New("test-token", data)
	t.Cleanup(api.Close)
	p = responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, open))
	if p.VerificationProfile == nil || !reflect.DeepEqual(*p.VerificationProfile, profile) {
		t.Fatalf("profile did not survive restart: %+v", p.VerificationProfile)
	}
	started := responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", http.StatusCreated,
		map[string]string{"projectId": p.ID, "prompt": "verify this proposal"}))
	taskPath := "/v1/projects/" + p.ID + "/tasks/" + started.ID
	path := "/v1/goals/" + started.ID
	diff := responseAs[repository.Proposal](t, goalRequest(t, api, "GET", path+"/diff", http.StatusOK, nil))
	if len(started.CheckResults) != 0 {
		t.Fatal("automatic verification ran while disabled")
	}
	goalRequest(t, api, "POST", path+"/verify-profile", http.StatusConflict, map[string]string{"revision": diff.Revision, "checkId": "unknown"})
	goalRequest(t, api, "POST", path+"/verify-profile", http.StatusOK, map[string]string{"revision": diff.Revision})
	finished := waitForTask(t, api, taskPath, func(info goal.Info) bool { return !info.ChecksRunning() })
	if len(finished.CheckResults) != 3 || finished.CheckResults[0].Result.Status != "passed" ||
		finished.CheckResults[1].Result.Status != "failed" || finished.CheckResults[1].Result.Output != "lint error\n" ||
		finished.CheckResults[2].Result.Status != "passed" {
		t.Fatalf("unexpected check results: %+v", finished.CheckResults)
	}
	for _, check := range finished.CheckResults {
		if check.Result.Revision != diff.Revision || check.Result.StartedAt == 0 || check.Result.FinishedAt < check.Result.StartedAt {
			t.Fatalf("check result is missing revision or timings: %+v", check)
		}
	}
	contents, err := os.ReadFile(filepath.Join(started.WorktreePath, "checks.log"))
	if err != nil || string(contents) != "test\nlint\nbuild\n" {
		t.Fatalf("the profile did not execute all checks in order: %q, %v", contents, err)
	}
	goalRequest(t, api, "POST", path+"/accept", http.StatusConflict, map[string]string{"revision": diff.Revision})
	profile.Checks[1].Command = "printf 'lint again\n' >> checks.log; printf 'fixed\n'"
	goalRequest(t, api, "PUT", profilePath, http.StatusOK, profile)
	goalRequest(t, api, "POST", path+"/verify-profile", http.StatusOK, map[string]string{"revision": diff.Revision, "checkId": "lint"})
	retried := waitForTask(t, api, taskPath, func(info goal.Info) bool { return !info.ChecksRunning() })
	if retried.CheckResults[1].Result.Status != "passed" || retried.CheckResults[1].Result.Output != "fixed\n" ||
		!reflect.DeepEqual(retried.CheckResults[0], finished.CheckResults[0]) ||
		!reflect.DeepEqual(retried.CheckResults[2], finished.CheckResults[2]) {
		t.Fatalf("single re-run changed other results: %+v", retried.CheckResults)
	}
	goalRequest(t, api, "POST", path+"/accept", http.StatusOK, map[string]string{"revision": diff.Revision})
	assertOriginal(t, root, base)
}

func TestAutomaticVerificationRunsOncePerRevision(t *testing.T) {
	root, base := verificationFixture(t)
	data := t.TempDir()
	open := map[string]string{"path": root}
	api := New("test-token", data)
	t.Cleanup(api.Close)
	p := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, open))
	profile := goal.VerificationProfile{Automatic: true, Checks: []goal.ProfileCheck{
		{ID: "auto", Name: "Automatic", Command: "printf 'automatic\n' >> checks.log; printf 'passed\n'", Automatic: true},
		{ID: "manual", Name: "Manual", Command: "printf 'manual\n' >> checks.log"},
	}}
	goalRequest(t, api, "PUT", "/v1/projects/"+p.ID+"/verification-profile", http.StatusOK, profile)
	task := responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", http.StatusCreated,
		map[string]string{"projectId": p.ID, "prompt": "automatic verification"}))
	taskPath := "/v1/projects/" + p.ID + "/tasks/" + task.ID
	path := "/v1/goals/" + task.ID
	first := waitForTask(t, api, taskPath, func(info goal.Info) bool { return !info.ChecksRunning() })
	if len(first.CheckResults) != 1 || first.CheckResults[0].CheckID != "auto" || first.CheckResults[0].Result.Status != "passed" ||
		len(first.AutomaticRevisions) != 1 {
		t.Fatalf("the automatic check was not scheduled on review entry: %+v", first)
	}
	for range 2 {
		goalRequest(t, api, "GET", path+"/diff", http.StatusOK, nil)
	}
	api.Close()

	reopened := New("test-token", data)
	t.Cleanup(reopened.Close)
	goalRequest(t, reopened, "POST", "/v1/projects/open", http.StatusOK, open)
	goalRequest(t, reopened, "GET", path+"/diff", http.StatusOK, nil)
	restored := responseAs[goal.Info](t, goalRequest(t, reopened, "GET", taskPath, http.StatusOK, nil))
	if !reflect.DeepEqual(restored.CheckResults, first.CheckResults) || restored.ChecksRunning() {
		t.Fatalf("reopened review repeated or lost its checks: %+v", restored.CheckResults)
	}
	goalRequest(t, reopened, "POST", path+"/revise", http.StatusOK, map[string]string{"revision": first.Revision, "feedback": "make another change"})
	second := waitForTask(t, reopened, taskPath, func(info goal.Info) bool {
		return info.State == "review" && !info.ChecksRunning() && info.Revision != first.Revision
	})
	if len(second.AutomaticRevisions) != 2 || len(second.CheckResults) != 2 ||
		second.CheckResults[0].Result.Revision != first.Revision || second.CheckResults[1].Result.Revision != second.Revision {
		t.Fatalf("new revision did not get its own automatic verification: %+v", second)
	}
	goalRequest(t, reopened, "GET", path+"/diff", http.StatusOK, nil)
	goalRequest(t, reopened, "POST", path+"/verify-profile", http.StatusOK, map[string]string{"revision": second.Revision, "checkId": "manual"})
	waitForTask(t, reopened, taskPath, func(info goal.Info) bool { return !info.ChecksRunning() })
	contents, err := os.ReadFile(filepath.Join(task.WorktreePath, "checks.log"))
	if err != nil || string(contents) != "automatic\nautomatic\nmanual\n" {
		t.Fatalf("unexpected automatic execution count: %q, %v", contents, err)
	}
	if err := os.Remove(filepath.Join(task.WorktreePath, "trama-proposal-2.md")); err != nil {
		t.Fatal(err)
	}
	reverted := responseAs[repository.Proposal](t, goalRequest(t, reopened, "GET", path+"/diff", http.StatusOK, nil))
	previous := responseAs[goal.Info](t, goalRequest(t, reopened, "GET", taskPath, http.StatusOK, nil))
	if reverted.Revision != first.Revision || previous.ChecksRunning() || !reflect.DeepEqual(previous.CheckResults[0], first.CheckResults[0]) ||
		len(previous.AutomaticRevisions) != 2 {
		t.Fatalf("returning to a checked revision lost its existing result: %+v", previous.CheckResults)
	}
	goalRequest(t, reopened, "POST", path+"/discard", http.StatusOK, nil)
	assertOriginal(t, root, base)
}

func TestVerificationKeepsResultsOnStartingRevisionWhenWorktreeChanges(t *testing.T) {
	root, base := verificationFixture(t)
	api := New("test-token", t.TempDir())
	t.Cleanup(api.Close)
	p := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root}))
	profile := goal.VerificationProfile{Automatic: true, Checks: []goal.ProfileCheck{
		{ID: "slow", Name: "Slow test", Command: "touch check-started; while [ ! -f check-release ]; do sleep 0.05; done; printf 'finished\n'", Automatic: true},
		{ID: "next", Name: "Next check", Command: "printf 'next\n' >> checks.log", Automatic: true},
	}}
	goalRequest(t, api, "PUT", "/v1/projects/"+p.ID+"/verification-profile", http.StatusOK, profile)
	task := responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", http.StatusCreated,
		map[string]string{"projectId": p.ID, "prompt": "proposal to verify"}))
	path, taskPath := "/v1/goals/"+task.ID, "/v1/projects/"+p.ID+"/tasks/"+task.ID
	waitForTask(t, api, taskPath, func(info goal.Info) bool {
		_, err := os.Stat(filepath.Join(task.WorktreePath, "check-started"))
		return info.ChecksRunning() && err == nil
	})
	diff := responseAs[repository.Proposal](t, goalRequest(t, api, "GET", path+"/diff", http.StatusOK, nil))
	goalRequest(t, api, "POST", path+"/discard", http.StatusConflict, nil)
	goalRequest(t, api, "POST", path+"/verify-profile", http.StatusConflict, map[string]string{"revision": diff.Revision})
	writeFixture(t, filepath.Join(task.WorktreePath, "external.txt"), "a new diff\n")
	writeFixture(t, filepath.Join(task.WorktreePath, "check-release"), "")
	finished := waitForTask(t, api, taskPath, func(info goal.Info) bool { return !info.ChecksRunning() })
	if finished.Revision == diff.Revision || len(finished.CheckResults) != 2 ||
		finished.CheckResults[0].Result.Status != "interrupted" || finished.CheckResults[0].Result.Revision != diff.Revision ||
		!strings.Contains(finished.CheckResults[0].Result.Output, "finished") ||
		finished.CheckResults[1].Result.Status != "interrupted" || finished.CheckResults[1].Result.StartedAt != 0 {
		t.Fatalf("results were relabeled or checks continued on a different revision: %+v", finished)
	}
	goalRequest(t, api, "GET", path+"/diff", http.StatusOK, nil)
	goalRequest(t, api, "POST", path+"/verify-profile", http.StatusOK, map[string]string{"revision": finished.Revision})
	retried := waitForTask(t, api, taskPath, func(info goal.Info) bool { return !info.ChecksRunning() })
	if len(retried.CheckResults) != 4 {
		t.Fatalf("prior results were lost: %+v", retried.CheckResults)
	}
	for _, check := range retried.CheckResults[2:] {
		if check.Result.Status != "passed" || check.Result.Revision != finished.Revision {
			t.Fatalf("check could not be rerun against the new diff: %+v", check)
		}
	}
	goalRequest(t, api, "POST", path+"/discard", http.StatusOK, nil)
	assertOriginal(t, root, base)
}

func TestParallelVerificationRecoversInterruptedRun(t *testing.T) {
	root, base := verificationFixture(t)
	data := t.TempDir()
	open := map[string]string{"path": root}
	api := New("test-token", data)
	t.Cleanup(api.Close)
	p := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, open))
	profile := goal.VerificationProfile{Automatic: true, Checks: []goal.ProfileCheck{
		{ID: "test", Name: "Tests", Command: "printf 'run\n' >> checks.log; touch check-started; while [ ! -f check-release ]; do sleep 0.05; done", Automatic: true},
	}}
	goalRequest(t, api, "PUT", "/v1/projects/"+p.ID+"/verification-profile", http.StatusOK, profile)
	start := func(prompt string) goal.Info {
		return responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", http.StatusCreated, map[string]string{"projectId": p.ID, "prompt": prompt}))
	}
	first, second := start("first"), start("second")
	taskPath := func(info goal.Info) string { return "/v1/projects/" + p.ID + "/tasks/" + info.ID }
	for _, task := range []goal.Info{first, second} {
		waitForTask(t, api, taskPath(task), func(info goal.Info) bool {
			_, err := os.Stat(filepath.Join(task.WorktreePath, "check-started"))
			return info.ChecksRunning() && err == nil
		})
	}
	writeFixture(t, filepath.Join(first.WorktreePath, "check-release"), "")
	waitForTask(t, api, taskPath(first), func(info goal.Info) bool { return !info.ChecksRunning() })
	pending := responseAs[goal.Info](t, goalRequest(t, api, "GET", taskPath(second), http.StatusOK, nil))
	if !pending.ChecksRunning() {
		t.Fatal("finishing the first task stopped the second task's check")
	}
	api.Close()
	archive := filepath.Join(projectdata.Directory(data, p.ID), "Tasks", second.ID+".json")
	saved, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	var stopped goal.Info
	if err := json.Unmarshal(saved, &stopped); err != nil {
		t.Fatal(err)
	}
	if stopped.ChecksRunning() || len(stopped.CheckResults) != 1 || stopped.CheckResults[0].Result.Status != "interrupted" {
		t.Fatalf("shutdown did not interrupt the verification: %+v", stopped.CheckResults)
	}
	// A hard crash can leave the archived step marked running.
	stopped.CheckResults[0].Result.Status = "running"
	stopped.CheckResults[0].Result.FinishedAt = 0
	saved, err = json.Marshal(stopped)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(archive, saved, 0600); err != nil {
		t.Fatal(err)
	}
	reopened := New("test-token", data)
	t.Cleanup(reopened.Close)
	goalRequest(t, reopened, "POST", "/v1/projects/open", http.StatusOK, open)
	path := "/v1/goals/" + second.ID
	review := responseAs[repository.Proposal](t, goalRequest(t, reopened, "GET", path+"/diff", http.StatusOK, nil))
	recovered := responseAs[goal.Info](t, goalRequest(t, reopened, "GET", taskPath(second), http.StatusOK, nil))
	if recovered.ChecksRunning() || recovered.CheckResults[0].Result.Status != "interrupted" ||
		recovered.CheckResults[0].Result.Revision != review.Revision || len(recovered.AutomaticRevisions) != 1 {
		t.Fatalf("interrupted check was repeated or lost on recovery: %+v", recovered.CheckResults)
	}
	writeFixture(t, filepath.Join(second.WorktreePath, "check-release"), "")
	goalRequest(t, reopened, "POST", path+"/verify-profile", http.StatusOK, map[string]string{"revision": review.Revision})
	retried := waitForTask(t, reopened, taskPath(second), func(info goal.Info) bool { return !info.ChecksRunning() })
	if retried.CheckResults[0].Result.Status != "passed" {
		t.Fatalf("explicit retry did not complete: %+v", retried.CheckResults)
	}
	contents, err := os.ReadFile(filepath.Join(second.WorktreePath, "checks.log"))
	if err != nil || string(contents) != "run\nrun\n" {
		t.Fatalf("expected one automatic run and one manual retry: %q, %v", contents, err)
	}
	goalRequest(t, reopened, "POST", "/v1/goals/"+first.ID+"/discard", http.StatusOK, nil)
	goalRequest(t, reopened, "POST", path+"/discard", http.StatusOK, nil)
	assertOriginal(t, root, base)
}
