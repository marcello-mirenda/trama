package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"trama/core/internal/goal"
	"trama/core/internal/repository"
)

func TestCreateProject(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	config := filepath.Join(home, ".gitconfig")
	writeFixture(t, config, "[user]\nname = Trama Test\nemail = test@example.test\n[init]\ndefaultBranch = main\n")
	handler := New("test-token", t.TempDir())
	t.Cleanup(handler.Close)
	create := func(path string, status int) *httptest.ResponseRecorder {
		return goalRequest(t, handler, "POST", "/v1/projects/create", status, map[string]string{"path": path})
	}
	root := filepath.Join(t.TempDir(), "New Project")
	project := responseAs[projectResponse](t, create(root, http.StatusOK))
	if project.Branch != "main" || project.Dirty || len(project.Files) != 0 || len(project.Commits) != 1 || project.Analysis == nil || project.Tasks == nil || len(project.Tasks) != 0 {
		t.Fatalf("unexpected new project: %+v", project)
	}
	base := project.Commits[0].Hash
	if project.Commits[0].Subject != "Initial commit" || fixtureGit(t, root, "rev-parse", "HEAD") != base {
		t.Fatal("new project did not create its initial commit")
	}
	create(root, http.StatusConflict)
	assertOriginal(t, root, base)
	opened := responseAs[projectResponse](t, goalRequest(t, handler, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root}))
	if opened.ID != project.ID {
		t.Fatal("opening the new project returned a different project ID")
	}
	task := responseAs[goal.Info](t, goalRequest(t, handler, "POST", "/v1/goals", http.StatusCreated, map[string]string{"projectId": project.ID, "prompt": "Create a first file"}))
	if task.State != "review" || task.BaseCommit != base || len(task.Files) != 1 {
		t.Fatalf("could not start a task in the empty project: %+v", task)
	}
	goalRequest(t, handler, "POST", "/v1/goals/"+task.ID+"/discard", http.StatusOK, nil)

	nonempty := t.TempDir()
	writeFixture(t, filepath.Join(nonempty, "existing.txt"), "keep this file")
	create(nonempty, http.StatusConflict)
	if _, err := os.Stat(filepath.Join(nonempty, ".git")); !os.IsNotExist(err) {
		t.Fatalf("creation modified a nonempty directory: %v", err)
	}
	create("relative-project", http.StatusBadRequest)

	// An initialized project remains usable even if Git cannot create a commit yet.
	writeFixture(t, config, "[user]\nuseConfigOnly = true\nname =\nemail =\n[init]\ndefaultBranch = main\n")
	empty := t.TempDir()
	withoutIdentity := responseAs[projectResponse](t, create(empty, http.StatusOK))
	if withoutIdentity.Branch != "main" || withoutIdentity.Commits == nil || len(withoutIdentity.Commits) != 0 || len(withoutIdentity.Warnings) == 0 {
		t.Fatalf("unexpected project without Git identity: %+v", withoutIdentity)
	}
	fixtureGit(t, empty, "config", "user.name", "Trama Test")
	fixtureGit(t, empty, "config", "user.email", "test@example.test")
	changesURL := "/v1/projects/" + withoutIdentity.ID + "/changes"
	goalRequest(t, handler, "POST", changesURL, http.StatusOK, repository.LocalAction{Action: "commit", Message: "First commit"})
	changes := responseAs[repository.LocalChanges](t, goalRequest(t, handler, "GET", changesURL, http.StatusOK, nil))
	if !changes.HasHead || changes.Dirty {
		t.Fatalf("could not create the first empty commit: %+v", changes)
	}
	goalRequest(t, handler, "POST", changesURL, http.StatusConflict, repository.LocalAction{Action: "commit", Message: "Another empty commit"})
}

func TestInitializeExistingProject(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	writeFixture(t, filepath.Join(home, ".gitconfig"), "[user]\nname = Trama Test\nemail = test@example.test\n[init]\ndefaultBranch = main\n")
	handler := New("test-token", t.TempDir())
	t.Cleanup(handler.Close)

	root := t.TempDir()
	path := filepath.Join(root, "README.md")
	writeFixture(t, path, "# Existing project\n")
	request := func(action, directory string, status int) *httptest.ResponseRecorder {
		t.Helper()
		return goalRequest(t, handler, "POST", "/v1/projects/"+action, status, map[string]string{"path": directory})
	}

	failure := responseAs[errorResponse](t, request("open", root, http.StatusUnprocessableEntity))
	if failure.Code != "repository_missing" {
		t.Fatalf("opening a non-repository must offer initialization: %+v", failure)
	}
	if _, err := os.Stat(filepath.Join(root, ".git")); !os.IsNotExist(err) {
		t.Fatalf("opening unexpectedly initialized Git: %v", err)
	}

	project := responseAs[projectResponse](t, request("initialize", root, http.StatusOK))
	if project.Branch != "main" || !project.Dirty || !slices.Equal(project.Files, []string{"README.md"}) ||
		project.Commits == nil || len(project.Commits) != 0 || len(project.Warnings) == 0 || project.Analysis == nil {
		t.Fatalf("unexpected initialized project: %+v", project)
	}
	if contents, err := os.ReadFile(path); err != nil || string(contents) != "# Existing project\n" {
		t.Fatalf("initialization changed existing files: %q, %v", contents, err)
	}

	changesURL := "/v1/projects/" + project.ID + "/changes"
	changes := responseAs[repository.LocalChanges](t, goalRequest(t, handler, "GET", changesURL, http.StatusOK, nil))
	if changes.HasHead || changes.HasStaged || len(changes.Files) != 1 || changes.Files[0].Area != repository.Untracked {
		t.Fatalf("existing files should be available for the first commit: %+v", changes)
	}
	goalRequest(t, handler, "POST", changesURL, http.StatusOK, repository.LocalAction{Action: "stageAll"})
	goalRequest(t, handler, "POST", changesURL, http.StatusOK, repository.LocalAction{Action: "commit", Message: "First commit"})
	base := fixtureGit(t, root, "rev-parse", "HEAD")

	reopened := responseAs[projectResponse](t, request("initialize", root, http.StatusOK))
	if reopened.ID != project.ID || len(reopened.Commits) != 1 || reopened.Commits[0].Hash != base {
		t.Fatalf("initializing an existing repository altered its history: %+v", reopened)
	}
	subfolder := filepath.Join(root, "nested")
	if err := os.Mkdir(subfolder, 0700); err != nil {
		t.Fatal(err)
	}
	nested := responseAs[projectResponse](t, request("open", subfolder, http.StatusOK))
	if nested.ID != project.ID {
		t.Fatalf("opening a subfolder returned a different project: %+v", nested)
	}

	broken := t.TempDir()
	marker := filepath.Join(broken, ".git")
	writeFixture(t, marker, "broken Git metadata")
	failure = responseAs[errorResponse](t, request("open", broken, http.StatusUnprocessableEntity))
	if failure.Code != "" {
		t.Fatalf("invalid Git metadata should not offer initialization: %+v", failure)
	}
	request("initialize", broken, http.StatusUnprocessableEntity)
	if contents, err := os.ReadFile(marker); err != nil || string(contents) != "broken Git metadata" {
		t.Fatalf("initialization altered existing Git metadata: %q, %v", contents, err)
	}
}

func TestProjectEditor(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, output)
		}
	}
	git("init", "--template=", "--initial-branch=main")
	git("-c", "user.name=Trama Test", "-c", "user.email=test@example.test", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "Initial commit")
	name := "src/file + example.txt"
	file := filepath.Join(root, name)
	if err := os.Mkdir(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, file, "before\r\n")
	git("add", "--", name)
	git("-c", "user.name=Trama Test", "-c", "user.email=test@example.test", "-c", "commit.gpgsign=false", "commit", "-m", "Fixture")

	handler := New("test-token", t.TempDir())
	request := func(method, path, token string, body any) *httptest.ResponseRecorder {
		t.Helper()
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, path, strings.NewReader(string(data)))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		return response
	}
	open := map[string]string{"path": filepath.Dir(file)}
	assertStatus(t, request("POST", "/v1/projects/open", "", open), http.StatusUnauthorized)
	assertStatus(t, request("POST", "/v1/projects/open", "test-token", map[string]string{"path": t.TempDir()}), http.StatusUnprocessableEntity)
	response := request("POST", "/v1/projects/open", "test-token", open)
	assertStatus(t, response, http.StatusOK)
	project := responseAs[repository.Snapshot](t, response)
	if len(project.Commits) != 2 || project.Commits[0].Subject != "Fixture" || project.Commits[1].Subject != "Initial commit" {
		t.Fatalf("unexpected commit order: %+v", project.Commits)
	}
	if project.Commits[0].Author != "Trama Test" || project.Commits[0].Hash == "" || project.Commits[0].Date == "" {
		t.Fatalf("unexpected history: %+v", project.Commits)
	}
	if project.Branch != "main" || project.Dirty || !slices.Equal(project.Files, []string{name}) {
		t.Fatalf("unexpected project: %+v", project)
	}

	projectURL := "/v1/projects/" + project.ID
	t.Run("skills", func(t *testing.T) {
		for _, provider := range []string{".agents", ".claude"} {
			skill := provider + "/skills/my-skill/SKILL.md"
			endpoint := projectURL + "/skills?path=" + url.QueryEscape(skill)
			response := request("POST", endpoint, "test-token", nil)
			assertStatus(t, response, http.StatusOK)
			doc := responseAs[repository.Document](t, response)
			if !strings.Contains(doc.Content, `name: "my-skill"`) || doc.Version == "" {
				t.Fatal(doc)
			}
			assertStatus(t, request("POST", endpoint, "test-token", nil), http.StatusConflict)
			assertStatus(t, request("DELETE", endpoint, "test-token", map[string]string{"version": "old"}), http.StatusConflict)
			assertStatus(t, request("DELETE", endpoint, "test-token", map[string]string{"version": doc.Version}), http.StatusOK)
			if _, err := os.Stat(filepath.Join(root, skill)); !os.IsNotExist(err) {
				t.Fatal(err)
			}
		}
		assertStatus(t, request("POST", projectURL+"/skills?path=other/skills/test/SKILL.md", "test-token", nil), http.StatusBadRequest)
	})
	fileURL := projectURL + "/files?path=" + url.QueryEscape(name)
	response = request("GET", fileURL, "test-token", nil)
	assertStatus(t, response, http.StatusOK)
	doc := responseAs[repository.Document](t, response)
	if doc.Content != "before\r\n" || doc.Version == "" {
		t.Fatalf("unexpected document: %+v", doc)
	}
	update := repository.Document{Content: "after\n", Version: doc.Version}
	response = request("PUT", fileURL, "test-token", update)
	assertStatus(t, response, http.StatusOK)
	saved := responseAs[repository.Document](t, response)
	if saved.Content != update.Content || saved.Version == doc.Version {
		t.Fatalf("unexpected save response: %+v", saved)
	}
	contents, err := os.ReadFile(file)
	if err != nil || string(contents) != update.Content {
		t.Fatalf("unexpected saved bytes: %q, %v", contents, err)
	}
	info, err := os.Stat(file)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("save changed file permissions: %v, %v", info, err)
	}
	response = request("GET", projectURL, "test-token", nil)
	assertStatus(t, response, http.StatusOK)
	if !responseAs[repository.Snapshot](t, response).Dirty {
		t.Fatal("edit did not update Git status")
	}

	writeFixture(t, file, "external edit\n")
	assertStatus(t, request("PUT", fileURL, "test-token", saved), http.StatusConflict)
	if contents, err := os.ReadFile(file); err != nil || string(contents) != "external edit\n" {
		t.Fatalf("stale save overwrote the file: %q, %v", contents, err)
	}

	outside := filepath.Join(t.TempDir(), "outside.txt")
	writeFixture(t, outside, "outside\n")
	if err := os.Symlink(outside, filepath.Join(root, "link.txt")); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, filepath.Join(root, "binary"), "\x00\xff")
	for _, target := range []string{"link.txt", "binary"} {
		assertStatus(t, request("GET", projectURL+"/files?path="+target, "test-token", nil), http.StatusUnprocessableEntity)
	}
	for _, target := range []string{"../outside.txt", ".git/config", ".GIT/config"} {
		assertStatus(t, request("GET", projectURL+"/files?path="+target, "test-token", nil), http.StatusBadRequest)
	}
}

func writeFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func assertStatus(t *testing.T, response *httptest.ResponseRecorder, want int) {
	t.Helper()
	if response.Code != want {
		t.Fatalf("got HTTP %d, want %d: %s", response.Code, want, response.Body)
	}
}

func responseAs[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()
	var result T
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}
