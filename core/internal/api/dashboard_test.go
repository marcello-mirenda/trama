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
	writeFixture(t, filepath.Join(root, "README.md"), "# Progetto\n\nUn editor locale per il team.\n")
	writeFixture(t, filepath.Join(root, "go.mod"), "module esempio\n\ngo 1.25\n")
	writeFixture(t, filepath.Join(root, "project_test.go"), "package esempio\n")
	fixtureGit(t, root, "add", ".")
	fixtureGit(t, root, "commit", "-m", "Documenta il progetto")
	base := fixtureGit(t, root, "rev-parse", "HEAD")
	api := New("test-token", data)
	t.Cleanup(api.Close)
	open := map[string]string{"path": root}
	snapshot := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, open))
	if snapshot.Analysis == nil || snapshot.Dirty || len(snapshot.Tasks) != 0 {
		t.Fatalf("unexpected first overview: %+v", snapshot)
	}
	for _, text := range []string{"Un editor locale per il team.", "**Go**", "project_test.go"} {
		if !strings.Contains(snapshot.Analysis.Markdown, text) {
			t.Fatalf("analysis missing %q: %s", text, snapshot.Analysis.Markdown)
		}
	}
	expectedPath := filepath.Join(data, "Projects", snapshot.ID, "Analisi.md")
	if snapshot.Analysis.Path != expectedPath {
		t.Fatalf("wrong Markdown location: %s", snapshot.Analysis.Path)
	}
	assertOriginal(t, root, base)
	writeFixture(t, expectedPath, "# Progetto\n\n## Appunti\n\nNota da conservare.\n")

	started := responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", http.StatusCreated,
		map[string]string{"projectId": snapshot.ID, "prompt": "Aggiungi una proposta al progetto"}))
	path := "/v1/goals/" + started.ID
	proposal := responseAs[repository.Proposal](t, goalRequest(t, api, "GET", path+"/diff", http.StatusOK, nil))
	failed := responseAs[goal.Info](t, goalRequest(t, api, "POST", path+"/verify", http.StatusOK,
		map[string]string{"command": "test -f trama-proposta.md && printf 'test fallito\\n'; exit 7"}))
	if test := failed.Verification; test == nil || test.Status != "failed" || test.ExitCode == nil || *test.ExitCode != 7 || test.Output != "test fallito\n" {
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
	if dashboard.Analysis == nil || !strings.Contains(dashboard.Analysis.Markdown, "Nota da conservare.") || dashboard.Dirty || dashboard.ActiveGoal != nil {
		t.Fatalf("unexpected reopened project: %+v", dashboard)
	}
	if len(dashboard.Tasks) != 1 || dashboard.Tasks[0].ID != started.ID || dashboard.Tasks[0].Verification == nil ||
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
		detail.Verification == nil || detail.Verification.Output != "test fallito\n" || detail.Verification.Revision != proposal.Revision {
		t.Fatalf("archived task is incomplete: %+v", detail)
	}
	if _, err := os.Stat(filepath.Join(root, "Analisi.md")); !os.IsNotExist(err) {
		t.Fatalf("analysis unexpectedly appeared in the checkout: %v", err)
	}
}
