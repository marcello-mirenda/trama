package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"trama/core/internal/goal"
	"trama/core/internal/repository"
)

type runnerFunc func(context.Context, string, string) (string, error)

func (run runnerFunc) Run(ctx context.Context, directory, prompt string, _ func(goal.ActivityUpdate)) (string, error) {
	return run(ctx, directory, prompt)
}

func TestGoalSavesOnlyTheReviewedTreeAndMergesExplicitly(t *testing.T) {
	root, base := goalFixture(t)
	var checkout string
	api := newHandler("test-token", runnerFunc(func(_ context.Context, directory, prompt string) (string, error) {
		checkout = directory
		writeFixture(t, filepath.Join(directory, "edit.txt"), prompt+"\n")
		writeFixture(t, filepath.Join(directory, "new + file.txt"), "added file\n")
		return "Edit, add, and delete files.", os.Remove(filepath.Join(directory, "delete.txt"))
	}), t.TempDir())
	t.Cleanup(api.Close)
	project := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root}))
	start := map[string]string{"projectId": project.ID, "prompt": "test edit"}
	writeFixture(t, filepath.Join(root, "edit.txt"), "edit on the original branch\n")
	goalRequest(t, api, "POST", "/v1/goals", http.StatusConflict, start)
	fixtureGit(t, root, "restore", "--", "edit.txt")
	g := responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", http.StatusCreated, start))
	path := "/v1/goals/" + g.ID
	if g.State != "review" || g.BaseCommit != base || g.Branch != "main" || g.Outcome != "completed" {
		t.Fatalf("unexpected goal: %+v", g)
	}
	tasks := responseAs[projectResponse](t, goalRequest(t, api, "GET", "/v1/projects/"+project.ID, http.StatusOK, nil)).Tasks
	if len(tasks) != 1 || tasks[0].ID != g.ID || tasks[0].State != "review" {
		t.Fatalf("project did not expose its proposal: %+v", tasks)
	}
	assertOriginal(t, root, base)
	goalRequest(t, api, "POST", path+"/accept", http.StatusConflict, map[string]string{"revision": "unreviewed"})
	diff := responseAs[repository.Proposal](t, goalRequest(t, api, "GET", path+"/diff", http.StatusOK, nil))
	assertDiff(t, diff, "test edit")
	accept := map[string]string{"revision": diff.Revision}

	// An edit to the private worktree invalidates the previously displayed proposal.
	writeFixture(t, filepath.Join(checkout, "edit.txt"), "edit after review\n")
	goalRequest(t, api, "POST", path+"/accept", http.StatusConflict, accept)
	assertOriginal(t, root, base)
	updated := responseAs[repository.Proposal](t, goalRequest(t, api, "GET", path+"/diff", http.StatusOK, nil))
	assertDiff(t, updated, "edit after review")
	if diff.Revision == updated.Revision {
		t.Fatal("revised content did not change the proposal ID")
	}
	goalRequest(t, api, "POST", path+"/accept", http.StatusConflict, accept)
	accept["revision"] = updated.Revision

	branchPath := "/v1/projects/" + project.ID + "/proposals/" + g.ID
	fixtureGit(t, root, "switch", "-c", "another-branch")
	writeFixture(t, filepath.Join(root, "untracked.txt"), "keep this file\n")
	finished := responseAs[goal.Info](t, goalRequest(t, api, "POST", path+"/accept", http.StatusOK, accept))
	if finished.State != "queued" || finished.ProposalBranch == "" || finished.Warning != "" || fixtureGit(t, root, "rev-parse", "HEAD") != base {
		t.Fatalf("proposal was not saved separately: %+v", finished)
	}
	if fixtureGit(t, root, "rev-parse", "--abbrev-ref", "HEAD") != "another-branch" || fixtureGit(t, root, "status", "--porcelain") != "?? untracked.txt" {
		t.Fatal("accept changed the checked-out branch or uncommitted files")
	}
	if fixtureGit(t, root, "rev-parse", finished.ProposalBranch+"^{tree}") != updated.Revision || fixtureGit(t, root, "rev-parse", finished.ProposalBranch+"^") != base {
		t.Fatal("the proposal branch does not contain exactly the reviewed tree and original parent")
	}
	if _, err := os.Stat(checkout); !os.IsNotExist(err) {
		t.Fatalf("accept left the private checkout: %v", err)
	}
	if retry := responseAs[goal.Info](t, goalRequest(t, api, "POST", path+"/accept", http.StatusOK, accept)); retry.Commit != finished.Commit {
		t.Fatal("accept retry produced a different commit")
	}
	goalRequest(t, api, "POST", branchPath+"/merge", http.StatusConflict, nil)
	fixtureGit(t, root, "switch", "main")
	goalRequest(t, api, "POST", branchPath+"/merge", http.StatusConflict, nil)
	if err := os.Remove(filepath.Join(root, "untracked.txt")); err != nil {
		t.Fatal(err)
	}
	assertOriginal(t, root, base)
	fixtureGit(t, root, "branch", "-f", finished.ProposalBranch, base)
	goalRequest(t, api, "POST", branchPath+"/merge", http.StatusConflict, nil)
	goalRequest(t, api, "POST", branchPath+"/restore", http.StatusConflict, nil)
	fixtureGit(t, root, "branch", "-D", finished.ProposalBranch)
	goalRequest(t, api, "POST", branchPath+"/merge", http.StatusConflict, nil)
	goalRequest(t, api, "POST", branchPath+"/restore", http.StatusOK, nil)
	storedDiff := responseAs[repository.Proposal](t, goalRequest(t, api, "GET", branchPath+"/diff", http.StatusOK, nil))
	assertDiff(t, storedDiff, "edit after review")
	if storedDiff.Revision != updated.Revision {
		t.Fatal("branch diff changed the reviewed revision")
	}
	merged := responseAs[repository.MergeResult](t, goalRequest(t, api, "POST", branchPath+"/merge", http.StatusOK, nil))
	if merged.Commit != finished.Commit || fixtureGit(t, root, "rev-parse", "HEAD") != finished.Commit {
		t.Fatalf("fast-forward did not integrate the reviewed branch: %+v", merged)
	}
	if fixtureGit(t, root, "rev-parse", "HEAD^{tree}") != updated.Revision || fixtureGit(t, root, "rev-parse", "HEAD^") != base {
		t.Fatal("accepted commit does not contain exactly the reviewed tree and original parent")
	}
	if state := fixtureGit(t, root, "status", "--porcelain"); state != "" {
		t.Fatalf("merge left the destination dirty: %s", state)
	}
	if retry := responseAs[repository.MergeResult](t, goalRequest(t, api, "POST", branchPath+"/merge", http.StatusOK, nil)); !retry.AlreadyMerged {
		t.Fatal("merge retry did not recognize an integrated branch")
	}
}

func TestDemoGoalDiscardRemovesOnlyItsWorktree(t *testing.T) {
	root, base := goalFixture(t)
	linked := filepath.Join(t.TempDir(), "linked")
	fixtureGit(t, root, "worktree", "add", "-b", "linked-branch", linked)
	api := New("test-token", t.TempDir())
	t.Cleanup(api.Close)
	project := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root}))
	start := map[string]string{"projectId": project.ID, "prompt": "test discard"}
	before := fixtureGit(t, root, "worktree", "list", "--porcelain")
	g := responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", http.StatusCreated, start))
	linkedProject := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": linked}))
	other := responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", http.StatusCreated, map[string]string{"projectId": linkedProject.ID, "prompt": "concurrent task"}))
	if other.WorktreePath == g.WorktreePath || other.Branch != "linked-branch" {
		t.Fatalf("linked project did not get its own worktree: %+v", other)
	}
	if len(g.Files) != 1 || len(other.Files) != 1 || g.Files[0].Path != other.Files[0].Path {
		t.Fatal("affected paths should be available to compare proposals before loading their diffs")
	}
	path := "/v1/goals/" + g.ID
	diff := responseAs[repository.Proposal](t, goalRequest(t, api, "GET", path+"/diff", http.StatusOK, nil))
	if len(diff.Files) != 1 || diff.Files[0].Path != "trama-proposal.md" || !strings.Contains(diff.Files[0].Patch, "+test discard") {
		t.Fatalf("unexpected demo proposal: %+v", diff)
	}
	if fixtureGit(t, root, "worktree", "list", "--porcelain") == before {
		t.Fatal("the demo did not create an isolated worktree")
	}
	assertOriginal(t, root, base)
	if _, err := os.Stat(filepath.Join(root, "trama-proposal.md")); !os.IsNotExist(err) {
		t.Fatalf("the proposed file appeared in the original worktree: %v", err)
	}
	discard := responseAs[goal.Info](t, goalRequest(t, api, "POST", path+"/discard", http.StatusOK, nil))
	if discard.State != "discarded" || fixtureGit(t, root, "worktree", "list", "--porcelain") == before {
		t.Fatalf("discard did not retain the other worktree: %+v", discard)
	}
	if len(discard.ReviewRevisions) != 0 || fixtureGit(t, root, "for-each-ref", "refs/trama/reviews/"+g.ID+"/") != "" {
		t.Fatal("discard left snapshots for the discarded proposal")
	}
	if _, err := os.Stat(g.WorktreePath); !os.IsNotExist(err) {
		t.Fatalf("discard did not remove the selected worktree: %v", err)
	}
	otherPath := "/v1/goals/" + other.ID
	goalRequest(t, api, "GET", otherPath+"/diff", http.StatusOK, nil)
	goalRequest(t, api, "POST", otherPath+"/discard", http.StatusOK, nil)
	if fixtureGit(t, root, "worktree", "list", "--porcelain") != before {
		t.Fatal("discard left a temporary worktree")
	}
	goalRequest(t, api, "GET", path+"/diff", http.StatusConflict, nil)
	assertOriginal(t, root, base)
	pending := responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", http.StatusCreated, start))
	api.Close()
	if _, err := os.Stat(pending.WorktreePath); err != nil {
		t.Fatalf("close did not preserve the open goal's worktree: %v", err)
	}
	assertOriginal(t, root, base)
	assertOriginal(t, linked, base)
}

func TestMergeQueuedBranchesBuildsCleanMergeAndPreservesConflicts(t *testing.T) {
	root, base := goalFixture(t)
	api := newHandler("test-token", runnerFunc(func(_ context.Context, directory, prompt string) (string, error) {
		file := "edit.txt"
		if prompt == "second edit" {
			file = "keep.txt"
		}
		return prompt, os.WriteFile(filepath.Join(directory, file), []byte(prompt+"\n"), 0600)
	}), t.TempDir())
	t.Cleanup(api.Close)
	project := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root}))
	projectPath := "/v1/projects/" + project.ID
	initial := responseAs[repository.Proposal](t, goalRequest(t, api, "GET", projectPath+"/commits/"+base+"/diff", http.StatusOK, nil))
	if len(initial.Files) != 3 || initial.Files[0].Status != "A" || initial.Revision != base {
		t.Fatalf("initial commit diff is incomplete: %+v", initial)
	}
	accept := func(prompt string) goal.Info {
		t.Helper()
		started := responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", http.StatusCreated,
			map[string]string{"projectId": project.ID, "prompt": prompt}))
		goalPath := "/v1/goals/" + started.ID
		review := responseAs[repository.Proposal](t, goalRequest(t, api, "GET", goalPath+"/diff", http.StatusOK, nil))
		return responseAs[goal.Info](t, goalRequest(t, api, "POST", goalPath+"/accept", http.StatusOK, map[string]string{"revision": review.Revision}))
	}
	first := accept("first edit")
	second := accept("second edit")
	conflict := accept("conflicting edit")
	assertOriginal(t, root, base)
	branchPath := projectPath + "/proposals/"
	goalRequest(t, api, "POST", branchPath+first.ID+"/merge", http.StatusOK, nil)
	secondMerge := responseAs[repository.MergeResult](t, goalRequest(t, api, "POST", branchPath+second.ID+"/merge", http.StatusOK, nil))
	if parents := fixtureGit(t, root, "show", "-s", "--format=%P", "HEAD"); parents != first.Commit+" "+second.Commit {
		t.Fatalf("unexpected merge parents: %s", parents)
	}
	for path, want := range map[string]string{"edit.txt": "first edit\n", "keep.txt": "second edit\n"} {
		data, err := os.ReadFile(filepath.Join(root, path))
		if err != nil || string(data) != want {
			t.Fatalf("after merge, %s contains %q: %v", path, data, err)
		}
	}
	denied := goalRequest(t, api, "POST", branchPath+conflict.ID+"/merge", http.StatusConflict, nil)
	if !strings.Contains(denied.Body.String(), "has conflicts") {
		t.Fatalf("conflict is not reported: %s", denied.Body)
	}
	assertOriginal(t, root, secondMerge.Commit)
	if tip := fixtureGit(t, root, "rev-parse", conflict.ProposalBranch); tip != conflict.Commit {
		t.Fatal("the conflicting proposal branch was changed")
	}
	project = responseAs[projectResponse](t, goalRequest(t, api, "GET", projectPath, http.StatusOK, nil))
	if len(project.Commits) == 0 || project.Commits[0].Hash != secondMerge.Commit {
		t.Fatalf("merge commit is missing from history: %+v", project.Commits)
	}
	statuses := map[string]string{}
	for _, branch := range project.Proposals {
		statuses[branch.ID] = branch.Status
	}
	if statuses[first.ID] != "merged" || statuses[second.ID] != "merged" || statuses[conflict.ID] != "ready" {
		t.Fatalf("unexpected queue statuses: %+v", statuses)
	}
}

func goalFixture(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	fixtureGit(t, root, "init", "--template=", "--initial-branch=main")
	fixtureGit(t, root, "config", "user.name", "Trama Test")
	fixtureGit(t, root, "config", "user.email", "test@example.test")
	fixtureGit(t, root, "config", "commit.gpgsign", "false")
	writeFixture(t, filepath.Join(root, "edit.txt"), "original text\n")
	writeFixture(t, filepath.Join(root, "delete.txt"), "delete this file\n")
	writeFixture(t, filepath.Join(root, "keep.txt"), "keep this file\n")
	fixtureGit(t, root, "add", ".")
	fixtureGit(t, root, "commit", "-m", "Fixture")
	return root, fixtureGit(t, root, "rev-parse", "HEAD")
}

func fixtureGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, output)
	}
	return strings.TrimSpace(string(output))
}

func goalRequest(t *testing.T, api http.Handler, method, path string, status int, body any) *httptest.ResponseRecorder {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, strings.NewReader(string(data)))
	req.Header.Set("Authorization", "Bearer test-token")
	response := httptest.NewRecorder()
	api.ServeHTTP(response, req)
	assertStatus(t, response, status)
	return response
}

func assertOriginal(t *testing.T, root, head string) {
	t.Helper()
	if fixtureGit(t, root, "rev-parse", "HEAD") != head || fixtureGit(t, root, "status", "--porcelain") != "" {
		t.Fatal("the original working tree or HEAD changed")
	}
}

func assertDiff(t *testing.T, proposal repository.Proposal, updatedText string) {
	t.Helper()
	if len(proposal.Files) != 3 || proposal.Revision == "" {
		t.Fatalf("unexpected diff: %+v", proposal)
	}
	files := make(map[string]repository.ChangedFile, len(proposal.Files))
	for _, file := range proposal.Files {
		files[file.Path] = file
	}
	for _, want := range []struct{ path, status, content string }{
		{"delete.txt", "D", "-delete this file"},
		{"edit.txt", "M", "+" + updatedText},
		{"new + file.txt", "A", "+added file"},
	} {
		got := files[want.path]
		if got.Path != want.path || got.Status != want.status || !strings.Contains(got.Patch, want.content) {
			t.Fatalf("unexpected patch: %+v", got)
		}
	}
}

func TestRepeatedReviewAndLocalPreview(t *testing.T) {
	root, _ := goalFixture(t)
	writeFixture(t, filepath.Join(root, "index.html"), "original")
	fixtureGit(t, root, "add", ".")
	fixtureGit(t, root, "commit", "-m", "site")
	base := fixtureGit(t, root, "rev-parse", "HEAD")
	api := newHandler("test-token", runnerFunc(func(_ context.Context, dir, prompt string) (string, error) {
		file := filepath.Join(dir, "index.html")
		old, err := os.ReadFile(file)
		if err != nil {
			return "", err
		}
		return "updated", os.WriteFile(file, append(old, prompt...), 0644)
	}), t.TempDir())
	defer api.Close()
	project := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", 200, map[string]string{"path": root}))
	g := responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", 201, map[string]any{"projectId": project.ID, "prompt": "initial", "clarifications": []goal.Clarification{{Question: "Which?", Answer: "blue"}}}))
	path := "/v1/goals/" + g.ID
	var last string
	for i, message := range []string{"first", "second", ""} {
		diff := responseAs[repository.Proposal](t, goalRequest(t, api, "GET", path+"/diff", 200, nil))
		req := map[string]string{"revision": diff.Revision}
		for range 2 {
			preview := responseAs[goal.Info](t, goalRequest(t, api, "POST", path+"/preview", 200, req))
			if last != "" {
				if resp, err := http.Get(last); err == nil {
					resp.Body.Close()
					t.Fatal("old preview still running")
				}
			}
			last = preview.PreviewURL
			resp, err := http.Get(last)
			if err != nil {
				t.Fatalf("%v %+v", err, preview)
			}
			data, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil || !strings.HasPrefix(string(data), "originalinitial") || strings.Count(string(data), "blue") != i+1 || strings.Count(string(data), "Previous agent summary: updated") != i*(i+1)/2 || i == 2 && (!strings.Contains(string(data), "second") || strings.Count(string(data), "first") != 2) {
				t.Fatalf("unexpected preview %q", data)
			}
		}
		if message == "" {
			break
		}
		goalRequest(t, api, "POST", path+"/verify", 200, map[string]string{"command": "true"})
		goalRequest(t, api, "POST", path+"/revise", 400, map[string]string{"revision": diff.Revision, "feedback": " "})
		goalRequest(t, api, "POST", path+"/revise", 409, map[string]string{"revision": "stale", "feedback": message})
		req["feedback"] = message
		running := responseAs[goal.Info](t, goalRequest(t, api, "POST", path+"/revise", 200, req))
		if running.ID != g.ID || running.State != "running" || running.Verification != nil || running.Revision != "" || running.Build != nil || running.PreviewURL != "" {
			t.Fatalf("stale revision: %+v", running)
		}
		deadline := time.Now().Add(5 * time.Second)
		for running.State == "running" {
			if time.Now().After(deadline) {
				t.Fatal("revision timed out")
			}
			time.Sleep(10 * time.Millisecond)
			running = responseAs[goal.Info](t, goalRequest(t, api, "GET", "/v1/projects/"+project.ID+"/tasks/"+g.ID, 200, nil))
		}
		goalRequest(t, api, "POST", path+"/preview", 409, map[string]string{"revision": diff.Revision})
	}
	goalRequest(t, api, "POST", path+"/discard", 200, nil)
	if resp, err := http.Get(last); err == nil {
		resp.Body.Close()
		t.Fatal("discard left preview running")
	}
	assertOriginal(t, root, base)
}

func TestAppPreviewLifecycle(t *testing.T) {
	root, _ := goalFixture(t)
	scripts := filepath.Join(root, "scripts")
	if err := os.Mkdir(scripts, 0755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\nset -e\nmkdir -p build/Test.app\ncp edit.txt build/Test.app/content\nif [ \"$FAIL_BUILD\" = yes ]; then echo broken; exit 1; fi\n"
	if err := os.WriteFile(filepath.Join(scripts, "build-app.sh"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	fixtureGit(t, root, "add", ".")
	fixtureGit(t, root, "commit", "-m", "app")
	base := fixtureGit(t, root, "rev-parse", "HEAD")
	api := newHandler("test-token", runnerFunc(func(_ context.Context, dir, prompt string) (string, error) {
		return "updated", os.WriteFile(filepath.Join(dir, "edit.txt"), []byte(prompt), 0644)
	}), t.TempDir())
	defer api.Close()
	project := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", 200, map[string]string{"path": root}))
	for _, decision := range []string{"discard", "accept"} {
		g := responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", 201, map[string]string{"projectId": project.ID, "prompt": "reviewed"}))
		path := "/v1/goals/" + g.ID
		diff := responseAs[repository.Proposal](t, goalRequest(t, api, "GET", path+"/diff", 200, nil))
		req := map[string]string{"revision": diff.Revision}
		build := func() goal.Info {
			return responseAs[goal.Info](t, goalRequest(t, api, "POST", path+"/preview", 200, req))
		}
		t.Setenv("FAIL_BUILD", "yes")
		if failed := build(); failed.Build == nil || failed.Build.Status != "failed" || failed.PreviewURL != "" || !strings.Contains(failed.Build.Output, "broken") {
			t.Fatalf("failure: %+v", failed)
		}
		t.Setenv("FAIL_BUILD", "no")
		var last string
		checkRemoved := func() {
			if last != "" {
				if _, err := os.Stat(last); !os.IsNotExist(err) {
					t.Fatalf("artifact left at %s", last)
				}
			}
		}
		for range 2 {
			result := build()
			checkRemoved()
			app, err := url.Parse(result.PreviewURL)
			if err != nil || app.Scheme != "file" {
				t.Fatalf("preview: %+v", result)
			}
			last = app.Path
			content, err := os.ReadFile(filepath.Join(last, "content"))
			if err != nil || string(content) != "reviewed" {
				t.Fatalf("content %q: %v", content, err)
			}
		}
		closed := responseAs[goal.Info](t, goalRequest(t, api, "POST", path+"/"+decision, 200, req))
		checkRemoved()
		if decision == "accept" && fixtureGit(t, root, "rev-parse", closed.Commit+"^{tree}") != diff.Revision {
			t.Fatal("accepted build artifacts")
		}
		assertOriginal(t, root, base)
	}
}

func TestAnalyzeNpmPreview(t *testing.T) {
	root, _ := goalFixture(t)
	api := newHandler("test-token", goal.DemoRunner{}, t.TempDir())
	defer api.Close()
	manifest := filepath.Join(root, "package.json")
	writeFixture(t, manifest, `{"scripts":{"build":"vite build"}}`)
	project := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", 200, map[string]string{"path": root}))
	check := func(want bool) {
		t.Helper()
		if project.Analysis == nil || strings.Contains(project.Analysis.Markdown, "npm ci && npm run build") != want {
			t.Fatalf("expected preview %v, got %+v", want, project.Analysis)
		}
	}
	check(false)
	writeFixture(t, filepath.Join(root, "package-lock.json"), "{}")
	regenerate := func() {
		project = responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/"+project.ID+"/analysis", 200, nil))
	}
	regenerate()
	check(true)
	writeFixture(t, manifest, "{}")
	regenerate()
	check(false)
}

func TestPreviewRecipeFollowsReviewedTree(t *testing.T) {
	root, base := goalFixture(t)
	var checkout string
	api := newHandler("test-token", runnerFunc(func(_ context.Context, dir, _ string) (string, error) {
		checkout = dir
		writeFixture(t, filepath.Join(dir, "package.json"), `{"scripts":{"build":"vite build"}}`)
		writeFixture(t, filepath.Join(dir, "package-lock.json"), "{}")
		return "Add a web build", nil
	}), t.TempDir())
	defer api.Close()
	project := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", 200, map[string]string{"path": root}))
	if strings.Contains(project.Analysis.Markdown, "Local preview") {
		t.Fatal("the saved analysis should predate the proposed build")
	}
	started := responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", 201, map[string]string{
		"projectId": project.ID, "prompt": "Add a web build",
	}))
	path := "/v1/goals/" + started.ID
	review := responseAs[goal.ReviewResult](t, goalRequest(t, api, "GET", path+"/diff", 200, nil))
	if review.PreviewCommand != "npm ci && npm run build" {
		t.Fatalf("missing recipe for the newly added files: %+v", review)
	}
	writeFixture(t, filepath.Join(checkout, "package.json"), `{"scripts":{}}`)
	changed := responseAs[goal.ReviewResult](t, goalRequest(t, api, "GET", path+"/diff", 200, nil))
	if changed.Revision == review.Revision || changed.PreviewCommand != "" {
		t.Fatalf("review kept an obsolete recipe: %+v", changed)
	}
	goalRequest(t, api, "POST", path+"/preview", 409, map[string]string{"revision": review.Revision})
	goalRequest(t, api, "POST", path+"/preview", 422, map[string]string{"revision": changed.Revision})
	assertOriginal(t, root, base)
}
