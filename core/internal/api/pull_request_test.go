package api

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"trama/core/internal/goal"
	"trama/core/internal/repository"
)

func TestPullRequest(t *testing.T) {
	root, base := goalFixture(t)
	api := New("test-token", t.TempDir())
	t.Cleanup(api.Close)
	project := responseAs[projectResponse](t, goalRequest(t, api, "POST", "/v1/projects/open", 200, map[string]string{"path": root}))
	started := responseAs[goal.Info](t, goalRequest(t, api, "POST", "/v1/goals", 201, map[string]string{"projectId": project.ID, "prompt": "Document the workflow"}))
	path := "/v1/goals/" + started.ID
	diff := responseAs[repository.Proposal](t, goalRequest(t, api, "GET", path+"/diff", 200, nil))
	accepted := responseAs[goal.Info](t, goalRequest(t, api, "POST", path+"/accept", 200, map[string]string{"revision": diff.Revision}))
	url := "/v1/projects/" + project.ID + "/proposals/" + started.ID + "/pull-request"
	goalRequest(t, api, "GET", url, 409, nil)
	fixtureGit(t, root, "remote", "add", "origin", "git@github.com:example/demo.git")
	draft := responseAs[pullRequestDraft](t, goalRequest(t, api, "GET", url, 200, nil))
	if draft.Title != started.Prompt || draft.Repository != "example/demo" || draft.Commit != accepted.Commit || !strings.Contains(draft.Body, accepted.Summary) || !strings.Contains(draft.Body, "## Changed files") {
		t.Fatalf("bad draft: %+v", draft)
	}

	bin := t.TempDir()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("REAL_GIT", git)
	t.Setenv("BIN", bin)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	scripts := map[string]string{
		"git": `case " $* " in
 *" push "*) echo "$*" > "$BIN/push"; exit 0 ;;
 *) exec "$REAL_GIT" "$@" ;;
esac`,
		"gh": `if [ "$1" = auth ]; then exit 0; fi
echo "$*" > "$BIN/pr"
cat > "$BIN/body"
echo https://github.com/example/demo/pull/42`,
	}
	for name, script := range scripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	draft.Commit = base
	goalRequest(t, api, "POST", url, 409, draft)
	if _, err := os.Stat(filepath.Join(bin, "push")); !os.IsNotExist(err) {
		t.Fatal("pushed stale proposal")
	}
	draft.Commit = accepted.Commit
	draft.Body = "Edited description\nwith details"
	result := responseAs[map[string]string](t, goalRequest(t, api, "POST", url, 200, draft))
	if !strings.HasSuffix(result["url"], "/pull/42") {
		t.Fatal(result)
	}
	for file, want := range map[string]string{"body": draft.Body, "push": accepted.Commit + ":refs/heads/" + accepted.ProposalBranch, "pr": "--repo github.com/example/demo --base main --head " + accepted.ProposalBranch + " --title " + draft.Title + " --body-file -"} {
		data, err := os.ReadFile(filepath.Join(bin, file))
		if err != nil || !strings.Contains(string(data), want) {
			t.Fatalf("%s: %s %v", file, data, err)
		}
	}
	assertOriginal(t, root, base)
}

func TestPullRequestDescription(t *testing.T) {
	task := goal.Info{Summary: "Final summary", Revision: "abc", Activity: []goal.Activity{
		{ActivityUpdate: goal.ActivityUpdate{Kind: "message", Message: "Implementation rationale"}},
		{ActivityUpdate: goal.ActivityUpdate{Kind: "command", Message: "private"}},
		{ActivityUpdate: goal.ActivityUpdate{Kind: "message", Message: "Final summary"}},
	}, Verification: &goal.Verification{Revision: "abc", Status: "failed", Command: "go test", Output: "private"}}
	body := pullRequestDescription(task)
	if strings.Count(body, task.Summary) != 1 || !strings.Contains(body, "Implementation rationale") || strings.Contains(body, "private") || !strings.Contains(body, "failed — `go test`") {
		t.Fatal(body)
	}
	task.Revision = "new"
	if strings.Contains(pullRequestDescription(task), "go test") {
		t.Fatal("included stale verification")
	}
}
