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

func TestGoalAcceptsOnlyTheReviewedTreeOnTheOriginalBranch(t *testing.T) {
	root, base := goalFixture(t)
	var checkout string
	api := newHandler("test-token", runnerFunc(func(_ context.Context, directory, prompt string) (string, error) {
		checkout = directory
		writeFixture(t, filepath.Join(directory, "edit.txt"), prompt+"\n")
		writeFixture(t, filepath.Join(directory, "new + file.txt"), "file aggiunto\n")
		return "Modifica, aggiunta ed eliminazione.", os.Remove(filepath.Join(directory, "delete.txt"))
	}), t.TempDir())
	t.Cleanup(api.Close)
	project := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root}))
	start := map[string]string{"projectId": project.ID, "prompt": "modifica di prova"}
	writeFixture(t, filepath.Join(root, "edit.txt"), "modifica sul ramo originale\n")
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
	assertDiff(t, diff, "modifica di prova")
	accept := map[string]string{"revision": diff.Revision}

	// An edit to the private worktree invalidates the previously displayed proposal.
	writeFixture(t, filepath.Join(checkout, "edit.txt"), "modifica dopo la revisione\n")
	goalRequest(t, api, "POST", path+"/accept", http.StatusConflict, accept)
	assertOriginal(t, root, base)
	updated := responseAs[repository.Proposal](t, goalRequest(t, api, "GET", path+"/diff", http.StatusOK, nil))
	assertDiff(t, updated, "modifica dopo la revisione")
	if diff.Revision == updated.Revision {
		t.Fatal("revised content did not change the proposal ID")
	}
	goalRequest(t, api, "POST", path+"/accept", http.StatusConflict, accept)
	accept["revision"] = updated.Revision

	fixtureGit(t, root, "switch", "-c", "altro-ramo")
	goalRequest(t, api, "POST", path+"/accept", http.StatusConflict, accept)
	assertOriginal(t, root, base)
	fixtureGit(t, root, "switch", "main")
	fixtureGit(t, root, "commit", "--allow-empty", "-m", "Avanza HEAD")
	advanced := fixtureGit(t, root, "rev-parse", "HEAD")
	goalRequest(t, api, "POST", path+"/accept", http.StatusConflict, accept)
	assertOriginal(t, root, advanced)
	fixtureGit(t, root, "reset", "--keep", base)
	writeFixture(t, filepath.Join(root, "untracked.txt"), "da preservare\n")
	goalRequest(t, api, "POST", path+"/accept", http.StatusConflict, accept)
	if err := os.Remove(filepath.Join(root, "untracked.txt")); err != nil {
		t.Fatal(err)
	}

	finished := responseAs[goal.Info](t, goalRequest(t, api, "POST", path+"/accept", http.StatusOK, accept))
	if finished.State != "accepted" || finished.Warning != "" || fixtureGit(t, root, "rev-parse", "HEAD") != finished.Commit {
		t.Fatalf("proposal was not integrated: %+v", finished)
	}
	if fixtureGit(t, root, "rev-parse", "HEAD^{tree}") != updated.Revision || fixtureGit(t, root, "rev-parse", "HEAD^") != base {
		t.Fatal("accepted commit does not contain exactly the reviewed tree and original parent")
	}
	if state := fixtureGit(t, root, "status", "--porcelain"); state != "" {
		t.Fatalf("accept left the destination dirty: %s", state)
	}
	if _, err := os.Stat(checkout); !os.IsNotExist(err) {
		t.Fatalf("accept left the private checkout: %v", err)
	}
	retry := responseAs[goal.Info](t, goalRequest(t, api, "POST", path+"/accept", http.StatusOK, accept))
	if retry.Commit != finished.Commit {
		t.Fatal("retry produced a different commit")
	}
}

func TestDemoGoalDiscardRemovesOnlyItsWorktree(t *testing.T) {
	root, base := goalFixture(t)
	linked := filepath.Join(t.TempDir(), "linked")
	fixtureGit(t, root, "worktree", "add", "-b", "ramo-collegato", linked)
	api := New("test-token", t.TempDir())
	t.Cleanup(api.Close)
	project := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root}))
	start := map[string]string{"projectId": project.ID, "prompt": "test dello scarto"}
	before := fixtureGit(t, root, "worktree", "list", "--porcelain")
	g := responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", http.StatusCreated, start))
	linkedProject := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": linked}))
	goalRequest(t, api, "POST", "/v1/goals", http.StatusConflict, map[string]string{"projectId": linkedProject.ID, "prompt": "obiettivo concorrente"})
	path := "/v1/goals/" + g.ID
	diff := responseAs[repository.Proposal](t, goalRequest(t, api, "GET", path+"/diff", http.StatusOK, nil))
	if len(diff.Files) != 1 || diff.Files[0].Path != "trama-proposta.md" || !strings.Contains(diff.Files[0].Patch, "+test dello scarto") {
		t.Fatalf("unexpected demo proposal: %+v", diff)
	}
	if fixtureGit(t, root, "worktree", "list", "--porcelain") == before {
		t.Fatal("the demo did not create an isolated worktree")
	}
	assertOriginal(t, root, base)
	if _, err := os.Stat(filepath.Join(root, "trama-proposta.md")); !os.IsNotExist(err) {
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

func goalFixture(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	fixtureGit(t, root, "init", "--template=", "--initial-branch=main")
	fixtureGit(t, root, "config", "user.name", "Trama Test")
	fixtureGit(t, root, "config", "user.email", "test@example.test")
	fixtureGit(t, root, "config", "commit.gpgsign", "false")
	writeFixture(t, filepath.Join(root, "edit.txt"), "testo originale\n")
	writeFixture(t, filepath.Join(root, "delete.txt"), "da eliminare\n")
	writeFixture(t, filepath.Join(root, "keep.txt"), "da conservare\n")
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
		{"delete.txt", "D", "-da eliminare"},
		{"edit.txt", "M", "+" + updatedText},
		{"new + file.txt", "A", "+file aggiunto"},
	} {
		got := files[want.path]
		if got.Path != want.path || got.Status != want.status || !strings.Contains(got.Patch, want.content) {
			t.Fatalf("unexpected patch: %+v", got)
		}
	}
}
