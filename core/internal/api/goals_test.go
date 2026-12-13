package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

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
	goalRequest(t, api, "POST", "/v1/goals", http.StatusConflict, start)
	active := responseAs[projectResponse](t, goalRequest(t, api, "GET", "/v1/projects/"+project.ID, http.StatusOK, nil)).ActiveGoal
	if active == nil || active.ID != g.ID {
		t.Fatalf("project did not expose its proposal: %+v", active)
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
	goalRequest(t, api, "POST", "/v1/goals", http.StatusConflict, map[string]string{"projectId": linkedProject.ID, "prompt": "concurrent task"})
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
	if discard.State != "discarded" || fixtureGit(t, root, "worktree", "list", "--porcelain") != before {
		t.Fatalf("discard did not remove the private worktree: %+v", discard)
	}
	goalRequest(t, api, "GET", path+"/diff", http.StatusConflict, nil)
	assertOriginal(t, root, base)
	goalRequest(t, api, "POST", "/v1/goals", http.StatusCreated, start)
	api.Close()
	if fixtureGit(t, root, "worktree", "list", "--porcelain") != before {
		t.Fatal("close did not remove the open goal's worktree")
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
