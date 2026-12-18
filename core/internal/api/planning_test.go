package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"trama/core/internal/goal"
)

func TestProjectDocumentsAndPlanOrchestration(t *testing.T) {
	root, base := goalFixture(t)
	data := t.TempDir()
	api := New("test-token", data)
	t.Cleanup(api.Close)
	open := map[string]string{"path": root}
	project := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, open))
	projectPath := "/v1/projects/" + project.ID
	get := func(id string) goal.Info {
		return responseAs[goal.Info](t, goalRequest(t, api, "GET", projectPath+"/tasks/"+id, http.StatusOK, nil))
	}
	approve := func(info goal.Info) goal.Info {
		path := "/v1/goals/" + info.ID
		review := responseAs[goal.ReviewResult](t, goalRequest(t, api, "GET", path+"/diff", http.StatusOK, nil))
		return responseAs[goal.Info](t, goalRequest(t, api, "POST", path+"/accept", http.StatusOK, map[string]string{"revision": review.Revision}))
	}
	materialize := func(source goal.Info, items []int) []goal.Info {
		return responseAs[[]goal.Info](t, goalRequest(t, api, "POST", projectPath+"/tasks/"+source.ID+"/follow-ups", http.StatusOK,
			map[string][]int{"items": items}))
	}
	start := func(draft goal.Info, status int) goal.Info {
		response := goalRequest(t, api, "POST", "/v1/goals", status, map[string]string{"projectId": project.ID, "draftId": draft.ID})
		if status != http.StatusCreated {
			return goal.Info{}
		}
		return responseAs[goal.Info](t, response)
	}

	analysis := responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", http.StatusCreated,
		map[string]string{"projectId": project.ID, "prompt": "Investigate reload", "kind": "analysis"}))
	goalRequest(t, api, "POST", projectPath+"/tasks/"+analysis.ID+"/follow-ups", http.StatusConflict, map[string][]int{"items": {0}})
	analysis = approve(analysis)
	if analysis.DocumentPath == "" || filepath.Dir(analysis.DocumentPath) != filepath.Join(data, "Projects", project.ID, "Documents") {
		t.Fatalf("analysis did not become a project document: %+v", analysis)
	}
	contents, err := os.ReadFile(analysis.DocumentPath)
	if err != nil || string(contents) != analysis.Result.Markdown {
		t.Fatalf("approved document content: %q, %v", contents, err)
	}
	if err := os.Remove(analysis.DocumentPath); err != nil {
		t.Fatal(err)
	}
	if restored := get(analysis.ID); restored.DocumentPath != analysis.DocumentPath {
		t.Fatal("missing document could not be regenerated")
	}
	if contents, err := os.ReadFile(analysis.DocumentPath); err != nil || string(contents) != analysis.Result.Markdown {
		t.Fatal("regenerated document differs")
	}
	writeFixture(t, analysis.DocumentPath, "# User notes\n")
	if edited := get(analysis.ID); !edited.DocumentModified || edited.Result.Markdown != analysis.Result.Markdown {
		t.Fatal("edited document was not distinguished from the approved report")
	}
	if contents, err := os.ReadFile(analysis.DocumentPath); err != nil || string(contents) != "# User notes\n" {
		t.Fatal("project document edits were overwritten")
	}

	planning := materialize(analysis, []int{0})[0]
	if planning.State != "planned" || planning.Kind != goal.Planning || planning.WorktreePath != "" || planning.SourceTaskID != analysis.ID {
		t.Fatalf("analysis did not create an editable planning task: %+v", planning)
	}
	if repeated := materialize(analysis, []int{0}); len(repeated) != 1 || repeated[0].ID != planning.ID {
		t.Fatal("duplicate planning task")
	}
	planning = responseAs[goal.Info](t, goalRequest(t, api, "PUT", projectPath+"/tasks/"+planning.ID+"/draft", http.StatusOK,
		map[string]string{"prompt": "Plan safe reload", "agentId": "demo"}))
	api.Close()
	api = New("test-token", data)
	t.Cleanup(api.Close)
	goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, open)
	if restored := get(planning.ID); restored.Prompt != "Plan safe reload" || restored.State != "planned" {
		t.Fatalf("draft not persisted: %+v", restored)
	}
	planning = start(planning, http.StatusCreated)
	if planning.State != "review" || planning.Prompt != "Plan safe reload" || planning.SourceItem == nil || *planning.SourceItem != 0 {
		t.Fatalf("unexpected planning result: %+v", planning)
	}
	if repeated := start(planning, http.StatusCreated); repeated.ID != planning.ID || repeated.WorktreePath != planning.WorktreePath {
		t.Fatal("retry created another execution")
	}
	planning = approve(planning)
	if contents, err := os.ReadFile(planning.DocumentPath); err != nil || !strings.Contains(string(contents), "Prerequisites: [1]") {
		t.Fatalf("plan document omits task dependencies: %q, %v", contents, err)
	}
	goalRequest(t, api, "POST", projectPath+"/tasks/"+planning.ID+"/follow-ups", http.StatusBadRequest, map[string][]int{"items": {3}})

	children := materialize(planning, []int{2}) // The prerequisite is materialized together with the requested item.
	if len(children) != 2 || children[0].Kind != goal.Development || children[1].Kind != goal.Review ||
		len(children[1].DependsOn) != 1 || children[1].DependsOn[0] != children[0].ID || children[0].State != "planned" || children[1].State != "planned" {
		t.Fatalf("plan was not materialized with its dependency: %+v", children)
	}
	if again := materialize(planning, nil); len(again) != 2 || again[0].ID != children[0].ID || again[1].ID != children[1].ID {
		t.Fatal("plan conversion was duplicated")
	}
	start(children[1], http.StatusConflict)
	fixtureGit(t, root, "branch", "unrelated", base)
	development := start(children[0], http.StatusCreated)
	development = approve(development)
	if development.State != "queued" {
		t.Fatalf("development task should await merge: %+v", development)
	}
	start(children[1], http.StatusConflict)
	goalRequest(t, api, "POST", projectPath+"/proposals/"+development.ID+"/merge", http.StatusOK, nil)
	fixtureGit(t, root, "switch", "unrelated")
	start(children[1], http.StatusConflict)
	if blocked := get(children[1].ID); blocked.State != "planned" || blocked.WorktreePath != "" {
		t.Fatalf("blocked task changed: %+v", blocked)
	}
	fixtureGit(t, root, "switch", "main")
	review := start(children[1], http.StatusCreated)
	if review.State != "review" || review.BaseCommit != fixtureGit(t, root, "rev-parse", "HEAD") {
		t.Fatalf("dependent task used the wrong base: %+v", review)
	}
	review = approve(review)
	finding := materialize(review, []int{1})[0]
	if finding.Kind != goal.Development || finding.State != "planned" || finding.SourceTaskID != review.ID || finding.Title != "Sample finding" {
		t.Fatalf("finding was not converted into a development task: %+v", finding)
	}
	if repeated := materialize(review, []int{1}); repeated[0].ID != finding.ID {
		t.Fatal("duplicate finding conversion")
	}
	if discarded := responseAs[goal.Info](t, goalRequest(t, api, "DELETE", projectPath+"/tasks/"+finding.ID+"/draft", http.StatusOK, nil)); discarded.State != "discarded" {
		t.Fatalf("discarded draft remains planned: %+v", discarded)
	}
	start(finding, http.StatusConflict)
	api.Close()
	api = New("test-token", data)
	t.Cleanup(api.Close)
	snapshot := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", http.StatusOK, open))
	if len(snapshot.Tasks) != 5 || len(snapshot.Proposals) != 1 || get(finding.ID).State != "discarded" {
		t.Fatalf("project history did not restore the workflow: %+v", snapshot.Tasks)
	}
	restored := responseAs[goal.Info](t, goalRequest(t, api, "POST", projectPath+"/tasks/"+finding.ID+"/draft/restore", http.StatusOK, nil))
	if restored.State != "planned" || restored.ID != finding.ID {
		t.Fatalf("draft was not restored: %+v", restored)
	}
	if got := fixtureGit(t, root, "status", "--porcelain"); got != "" {
		t.Fatalf("workflow left the original checkout dirty: %s", got)
	}
}
