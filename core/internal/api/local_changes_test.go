package api

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"trama/core/internal/goal"
	"trama/core/internal/repository"
)

func TestLocalChangesStashUnblocksTaskAndRestoresIndex(t *testing.T) {
	root, base := goalFixture(t)
	api := New("test-token", t.TempDir())
	t.Cleanup(api.Close)
	project := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root}))
	changesURL := "/v1/projects/" + project.ID + "/changes"
	changes := func() repository.LocalChanges {
		return responseAs[repository.LocalChanges](t, goalRequest(t, api, "GET", changesURL, http.StatusOK, nil))
	}
	update := func(status int, action repository.LocalAction) {
		goalRequest(t, api, "POST", changesURL, status, action)
	}
	start := map[string]string{"projectId": project.ID, "prompt": "Try the task after stashing"}
	const newPath = "new + # file.txt"
	excludes := filepath.Join(t.TempDir(), "exclude")
	writeFixture(t, excludes, "ignored.txt\n")
	fixtureGit(t, root, "config", "core.excludesFile", excludes)
	writeFixture(t, filepath.Join(root, "ignored.txt"), "keep ignored work\n")
	fixtureGit(t, root, "config", "status.showUntrackedFiles", "no")
	writeFixture(t, filepath.Join(root, newPath), "untracked text\n")
	updated := responseAs[projectResponse](t, goalRequest(t, api, "GET", "/v1/projects/"+project.ID, http.StatusOK, nil))
	if !updated.Dirty {
		t.Fatal("an untracked file must be visible to the task readiness check")
	}
	goalRequest(t, api, "POST", "/v1/goals", http.StatusConflict, start)

	writeFixture(t, filepath.Join(root, "edit.txt"), "staged text\n")
	update(http.StatusOK, repository.LocalAction{Action: "stage", Path: "edit.txt"})
	update(http.StatusOK, repository.LocalAction{Action: "unstage", Path: "edit.txt"})
	if got := fixtureGit(t, root, "diff", "--cached", "--name-only"); got != "" {
		t.Fatalf("unstaging left an index diff: %s", got)
	}
	update(http.StatusOK, repository.LocalAction{Action: "stage", Path: "edit.txt"})
	writeFixture(t, filepath.Join(root, "edit.txt"), "unstaged text\n")
	if current := changes(); !current.Dirty || !current.HasHead || current.InProgress || len(current.Files) != 3 || len(current.Stashes) != 0 {
		t.Fatalf("unexpected local changes: %+v", current)
	}
	for _, want := range []struct{ path, area, text string }{
		{"edit.txt", "staged", "+staged text"},
		{"edit.txt", "unstaged", "+unstaged text"},
		{newPath, "untracked", "+untracked text"},
	} {
		params := url.Values{"area": {want.area}, "path": {want.path}}.Encode()
		file := responseAs[repository.ChangedFile](t, goalRequest(t, api, "GET", changesURL+"/diff?"+params, http.StatusOK, nil))
		if file.Path != want.path || !strings.Contains(file.Patch, want.text) {
			t.Fatalf("wrong diff for %s %s: %+v", want.area, want.path, file)
		}
	}

	update(http.StatusOK, repository.LocalAction{Action: "stash"})
	update(http.StatusOK, repository.LocalAction{Action: "stash"})
	clean := changes()
	if clean.Dirty || len(clean.Files) != 0 || len(clean.Stashes) != 1 {
		t.Fatalf("stash did not clean the worktree exactly once: %+v", clean)
	}
	assertOriginal(t, root, base)
	if _, err := os.Stat(filepath.Join(root, "ignored.txt")); err != nil {
		t.Fatalf("stash touched an ignored file: %v", err)
	}
	started := responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", http.StatusCreated, start))
	goalRequest(t, api, "POST", "/v1/goals/"+started.ID+"/discard", http.StatusOK, nil)

	update(http.StatusOK, repository.LocalAction{Action: "applyStash", Stash: clean.Stashes[0].Commit})
	if restored := changes(); len(restored.Files) != 3 || len(restored.Stashes) != 1 || restored.Stashes[0].Commit != clean.Stashes[0].Commit {
		t.Fatalf("applying the stash did not restore the changes and keep a copy: %+v", restored)
	}
	update(http.StatusConflict, repository.LocalAction{Action: "applyStash", Stash: clean.Stashes[0].Commit})
	if indexText := fixtureGit(t, root, "show", ":edit.txt"); indexText != "staged text" {
		t.Fatalf("staging state was lost: %s", indexText)
	}
	update(http.StatusOK, repository.LocalAction{Action: "commit", Message: "Save staged work"})
	if text := fixtureGit(t, root, "show", "HEAD:edit.txt"); text != "staged text" {
		t.Fatalf("commit did not use the index: %s", text)
	}
	if remaining := changes(); !remaining.Dirty || len(remaining.Files) != 2 {
		t.Fatalf("committing staged files consumed other edits: %+v", remaining)
	}
	update(http.StatusOK, repository.LocalAction{Action: "stageAll"})
	update(http.StatusOK, repository.LocalAction{Action: "commit", Message: "Save remaining work"})
	if done := changes(); done.Dirty || len(done.Stashes) != 1 {
		t.Fatalf("unexpected final state: %+v", done)
	}
	if text := fixtureGit(t, root, "show", "HEAD:"+newPath); text != "untracked text" {
		t.Fatalf("untracked text was not restored by the stash: %s", text)
	}
}

func TestFailedStashApplyKeepsSavedCopy(t *testing.T) {
	root, _ := goalFixture(t)
	api := New("test-token", t.TempDir())
	t.Cleanup(api.Close)
	project := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root}))
	changesURL := "/v1/projects/" + project.ID + "/changes"
	writeFixture(t, filepath.Join(root, "edit.txt"), "stashed edit\n")
	goalRequest(t, api, "POST", changesURL, http.StatusOK, repository.LocalAction{Action: "stash"})
	saved := responseAs[repository.LocalChanges](t, goalRequest(t, api, "GET", changesURL, http.StatusOK, nil))
	if len(saved.Stashes) != 1 {
		t.Fatalf("expected a saved stash: %+v", saved)
	}
	writeFixture(t, filepath.Join(root, "edit.txt"), "conflicting incoming edit\n")
	fixtureGit(t, root, "commit", "-am", "Change stash target")
	goalRequest(t, api, "POST", changesURL, http.StatusConflict, repository.LocalAction{Action: "applyStash", Stash: saved.Stashes[0].Commit})
	state := responseAs[repository.LocalChanges](t, goalRequest(t, api, "GET", changesURL, http.StatusOK, nil))
	if len(state.Stashes) != 1 || state.Stashes[0].Commit != saved.Stashes[0].Commit {
		t.Fatalf("failed apply lost the saved copy: %+v", state)
	}
	if contents := fixtureGit(t, root, "show", saved.Stashes[0].Commit+":edit.txt"); contents != "stashed edit" {
		t.Fatalf("saved stash contents changed: %s", contents)
	}
}

func TestStashOperationsProtectIgnoredFiles(t *testing.T) {
	root, _ := goalFixture(t)
	api := New("test-token", t.TempDir())
	t.Cleanup(api.Close)
	project := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root}))
	changesURL := "/v1/projects/" + project.ID + "/changes"
	const path = "ignored-dir/collision.txt"
	if err := os.Mkdir(filepath.Join(root, "ignored-dir"), 0700); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, filepath.Join(root, ".gitignore"), "ignored-dir/\n")
	writeFixture(t, filepath.Join(root, path), "staged file\n")
	fixtureGit(t, root, "add", "--force", ".gitignore", path)
	fixtureGit(t, root, "commit", "-m", "Add ignored-by-default path")
	fixtureGit(t, root, "rm", "--cached", "--", path)
	writeFixture(t, filepath.Join(root, path), "ignored replacement\n")
	response := goalRequest(t, api, "POST", changesURL, http.StatusConflict, repository.LocalAction{Action: "stash"})
	if !strings.Contains(response.Body.String(), "overwrite an ignored path") {
		t.Fatalf("unexpected error: %s", response.Body)
	}
	contents, err := os.ReadFile(filepath.Join(root, path))
	if err != nil || string(contents) != "ignored replacement\n" {
		t.Fatalf("stashing changed an ignored file: %q, %v", contents, err)
	}

	fixtureGit(t, root, "commit", "-m", "Untrack ignored path")
	writeFixture(t, filepath.Join(root, path), "stashed addition\n")
	fixtureGit(t, root, "add", "--force", "--", path)
	goalRequest(t, api, "POST", changesURL, http.StatusOK, repository.LocalAction{Action: "stash"})
	saved := responseAs[repository.LocalChanges](t, goalRequest(t, api, "GET", changesURL, http.StatusOK, nil))
	if len(saved.Stashes) != 1 || saved.Dirty {
		t.Fatalf("unexpected clean state after stashing: %+v", saved)
	}
	if err := os.MkdirAll(filepath.Join(root, "ignored-dir"), 0700); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, filepath.Join(root, path), "ignored working copy\n")
	apply := repository.LocalAction{Action: "applyStash", Stash: saved.Stashes[0].Commit}
	response = goalRequest(t, api, "POST", changesURL, http.StatusConflict, apply)
	if !strings.Contains(response.Body.String(), "overwrite an ignored path") {
		t.Fatalf("unexpected error: %s", response.Body)
	}
	contents, err = os.ReadFile(filepath.Join(root, path))
	if err != nil || string(contents) != "ignored working copy\n" {
		t.Fatalf("applying the stash changed an ignored file: %q, %v", contents, err)
	}
	if err := os.Rename(filepath.Join(root, path), filepath.Join(root, "ignored-dir", "keep.txt")); err != nil {
		t.Fatal(err)
	}
	goalRequest(t, api, "POST", changesURL, http.StatusOK, apply)
	contents, err = os.ReadFile(filepath.Join(root, "ignored-dir", "keep.txt"))
	if err != nil || string(contents) != "ignored working copy\n" {
		t.Fatalf("applying the stash changed an unrelated ignored file: %q, %v", contents, err)
	}
}
