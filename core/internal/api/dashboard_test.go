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

func TestProjectAnalysisAndTaskSurviveRestart(t *testing.T) {
	root, _ := goalFixture(t)
	data := t.TempDir()
	writeFixture(t, filepath.Join(root, "README.md"), "# Project\n\nA local editor for the team.\n")
	writeFixture(t, filepath.Join(root, "go.mod"), "module example\n\ngo 1.25\n")
	writeFixture(t, filepath.Join(root, "project_test.go"), "package example\n")
	fixtureGit(t, root, "add", ".")
	fixtureGit(t, root, "commit", "-m", "Document the project")
	base := fixtureGit(t, root, "rev-parse", "HEAD")
	api := New("test-token", data)
	t.Cleanup(api.Close)
	open := map[string]string{"path": root}
	snapshot := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, open))
	if snapshot.Analysis == nil || snapshot.Dirty || len(snapshot.Tasks) != 0 {
		t.Fatalf("unexpected first overview: %+v", snapshot)
	}
	for _, text := range []string{"A local editor for the team.", "**Go**", "project_test.go"} {
		if !strings.Contains(snapshot.Analysis.Markdown, text) {
			t.Fatalf("analysis missing %q: %s", text, snapshot.Analysis.Markdown)
		}
	}
	expectedPath := filepath.Join(data, "Projects", snapshot.ID, "Analysis.md")
	if snapshot.Analysis.Path != expectedPath {
		t.Fatalf("wrong Markdown location: %s", snapshot.Analysis.Path)
	}
	assertOriginal(t, root, base)
	writeFixture(t, expectedPath, "# Project\n\n## Notes\n\nKeep this note.\n")

	started := responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", http.StatusCreated,
		map[string]string{"projectId": snapshot.ID, "prompt": "Add a proposal to the project"}))
	path := "/v1/goals/" + started.ID
	proposal := responseAs[repository.Proposal](t, goalRequest(t, api, "GET", path+"/diff", http.StatusOK, nil))
	failed := responseAs[goal.Info](t, goalRequest(t, api, "POST", path+"/verify", http.StatusOK,
		map[string]string{"command": "test -f trama-proposal.md && printf 'test failed\\n'; exit 7"}))
	if test := failed.Verification; test == nil || test.Status != "failed" || test.ExitCode == nil || *test.ExitCode != 7 || test.Output != "test failed\n" {
		t.Fatalf("failed check was not recorded: %+v", test)
	}
	request := map[string]any{"revision": proposal.Revision}
	goalRequest(t, api, "POST", path+"/accept", http.StatusConflict, request)
	assertOriginal(t, root, base)
	request["confirmFailedTests"] = true
	accepted := responseAs[goal.Info](t, goalRequest(t, api, "POST", path+"/accept", http.StatusOK, request))
	if accepted.State != "queued" || accepted.Revision != proposal.Revision || accepted.Commit == "" || accepted.ProposalBranch == "" {
		t.Fatalf("acceptance with acknowledgement failed: %+v", accepted)
	}
	api.Close()

	reopened := New("test-token", data)
	t.Cleanup(reopened.Close)
	dashboard := responseAs[projectResponse](t, goalRequest(t, reopened, "POST", "/v1/projects/open", http.StatusOK, open))
	if dashboard.Analysis == nil || !strings.Contains(dashboard.Analysis.Markdown, "Keep this note.") || dashboard.Dirty {
		t.Fatalf("unexpected reopened project: %+v", dashboard)
	}
	if len(dashboard.Tasks) != 1 || dashboard.Tasks[0].State != "queued" || dashboard.Tasks[0].ID != started.ID || dashboard.Tasks[0].Verification == nil ||
		dashboard.Tasks[0].Verification.Output != "" || len(dashboard.Tasks[0].Files) != 1 {
		t.Fatalf("unexpected task summary: %+v", dashboard.Tasks)
	}
	if len(dashboard.Proposals) != 1 || dashboard.Proposals[0].Branch != accepted.ProposalBranch || dashboard.Proposals[0].Status != "ready" {
		t.Fatalf("accepted branch did not survive restart: %+v", dashboard.Proposals)
	}
	assertOriginal(t, root, base)
	goalRequest(t, reopened, "POST", "/v1/projects/"+snapshot.ID+"/proposals/"+started.ID+"/merge", http.StatusOK, nil)
	detail := responseAs[goal.Info](t, goalRequest(t, reopened, "GET", "/v1/projects/"+snapshot.ID+"/tasks/"+started.ID, http.StatusOK, nil))
	if detail.State != "accepted" || detail.Prompt != started.Prompt || detail.Summary == "" || detail.Commit != accepted.Commit ||
		detail.Verification == nil || detail.Verification.Output != "test failed\n" || detail.Verification.Revision != proposal.Revision {
		t.Fatalf("archived task is incomplete: %+v", detail)
	}
	if _, err := os.Stat(filepath.Join(root, "Analysis.md")); !os.IsNotExist(err) {
		t.Fatalf("analysis unexpectedly appeared in the checkout: %v", err)
	}
}

func TestRegenerateProjectAnalysisUsesCurrentWorktree(t *testing.T) {
	root, _ := goalFixture(t)
	api := New("test-token", t.TempDir())
	t.Cleanup(api.Close)
	writeFixture(t, filepath.Join(root, "README.md"), "# Project\n\nOriginal description.\n")
	opened := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK,
		map[string]string{"path": root}))
	if opened.Analysis == nil || !strings.Contains(opened.Analysis.Markdown, "Original description.") {
		t.Fatalf("unexpected initial analysis: %+v", opened.Analysis)
	}

	readme := "# Project\n\nUpdated description.\n\n## Development setup\n\n## Structure\n\n" +
		"| Path | Responsibility |\n| --- | --- |\n| `app/src` | Main application code |\n| `missing` | Stale component |\n"
	files := map[string]string{
		"README.md":                  readme,
		"app/package.json":           `{"name":"example-app","engines":{"node":">=22"},"scripts":{"build":"node build.js","test":"node --test"}}`,
		"app/src/main.ts":            "export {}\n",
		"app/src/main.test.ts":       "export {}\n",
		".github/workflows/test.yml": "name: Tests\n",
		"scripts/build.sh":           "#!/bin/sh\n",
	}
	for path, content := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, path)), 0700); err != nil {
			t.Fatal(err)
		}
		writeFixture(t, filepath.Join(root, path), content)
	}
	status := fixtureGit(t, root, "status", "--porcelain")
	projectURL := "/v1/projects/" + opened.ID
	cached := responseAs[projectResponse](t, goalRequest(t, api, "GET", projectURL, http.StatusOK, nil))
	if cached.Analysis == nil || *cached.Analysis != *opened.Analysis {
		t.Fatalf("ordinary refresh replaced the saved report: %+v", cached.Analysis)
	}

	result := responseAs[projectResponse](t, goalRequest(t, api, "POST", projectURL+"/analysis", http.StatusOK, nil))
	if result.Analysis == nil || result.Analysis.Path != opened.Analysis.Path || !result.Dirty {
		t.Fatalf("unexpected regeneration result: %+v", result)
	}
	for _, expected := range []string{
		"Updated description.", "Development setup", "## Structure and entry points", "app/src/main.ts",
		"### Documented components", "Main application code",
		"example-app", "Node.js `>=22`", "scripts `build`, `test`", ".github/workflows/test.yml",
		"scripts/build.sh", "app/src/main.test.ts", "local changes present",
	} {
		if !strings.Contains(result.Analysis.Markdown, expected) {
			t.Errorf("regenerated report missing %q:\n%s", expected, result.Analysis.Markdown)
		}
	}
	if strings.Contains(result.Analysis.Markdown, "Original description.") {
		t.Error("regenerated report contains the previous description")
	}
	if strings.Contains(result.Analysis.Markdown, "Stale component") {
		t.Error("regenerated report includes a documented path missing from the worktree")
	}
	saved, err := os.ReadFile(result.Analysis.Path)
	if err != nil || string(saved) != result.Analysis.Markdown {
		t.Fatalf("regenerated report was not saved: %v", err)
	}
	reloaded := responseAs[projectResponse](t, goalRequest(t, api, "GET", projectURL, http.StatusOK, nil))
	if reloaded.Analysis == nil || *reloaded.Analysis != *result.Analysis {
		t.Fatalf("regenerated report was not reloaded: %+v", reloaded.Analysis)
	}
	if got := fixtureGit(t, root, "status", "--porcelain"); got != status {
		t.Fatalf("regeneration changed the worktree: %s", got)
	}
}
