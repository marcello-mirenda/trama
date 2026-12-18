package api

import (
	"context"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"trama/core/internal/goal"
)

func TestGoWebPreviewFromReviewedRevision(t *testing.T) {
	root, base := goalFixture(t)
	handler := newHandler("test-token", runnerFunc(func(_ context.Context, dir, prompt string) (string, error) {
		writeFixture(t, filepath.Join(dir, "go.mod"), "module example.com/webapp\n\ngo 1.25\n")
		writeFixture(t, filepath.Join(dir, "main.go"), `package main
import ("flag"; "fmt"; "net/http"; "os")
func main() {
  addr := flag.String("addr", "127.0.0.1:8080", "listen address")
  flag.Parse()
  server := &http.Server{Addr: *addr, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
    content, _ := os.ReadFile("message.txt")
    fmt.Fprintf(w, "%s %s", content, r.URL.Query().Get("name"))
  })}
  if err := server.ListenAndServe(); err != nil { panic(err) }
}`)
		writeFixture(t, filepath.Join(dir, "message.txt"), prompt)
		writeFixture(t, filepath.Join(dir, "main_test.go"), "package main\nimport \"testing\"\nfunc TestOK(t *testing.T) {}\n")
		return "Go web app", nil
	}), t.TempDir())
	t.Cleanup(handler.Close)
	project := responseAs[projectResponse](t, goalRequest(t, handler, "POST", "/v1/projects/open", http.StatusOK, map[string]string{"path": root}))
	start := func(prompt string) (goal.Info, goal.ReviewResult) {
		t.Helper()
		task := responseAs[goal.Info](t, goalRequest(t, handler, "POST", "/v1/goals", http.StatusCreated, map[string]string{"projectId": project.ID, "prompt": prompt}))
		if task.LocalCommands == nil || task.LocalCommands.TestCommand != "go test ./..." || task.LocalCommands.RunCommand != "go run ." {
			t.Fatalf("missing startup or test instructions: %+v", task.LocalCommands)
		}
		review := responseAs[goal.ReviewResult](t, goalRequest(t, handler, "GET", "/v1/goals/"+task.ID+"/diff", http.StatusOK, nil))
		if review.PreviewCommand != "go run . -addr 127.0.0.1:$TRAMA_PORT" {
			t.Fatalf("missing Go preview: %+v", review)
		}
		return task, review
	}
	preview := func(task goal.Info, review goal.ReviewResult, expected string) string {
		t.Helper()
		result := responseAs[goal.Info](t, goalRequest(t, handler, "POST", "/v1/goals/"+task.ID+"/preview", http.StatusOK, map[string]string{"revision": review.Revision}))
		if result.Build == nil || result.Build.Status != "passed" || result.PreviewURL == "" {
			t.Fatalf("preview failed: %+v", result.Build)
		}
		resp, err := http.Get(result.PreviewURL + "?name=Ada")
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || string(body) != expected+" Ada" {
			t.Fatalf("wrong reviewed response %q: %v", body, err)
		}
		return result.PreviewURL
	}
	first, review := start("first")
	second, otherReview := start("second")
	firstURL := preview(first, review, "first")
	secondURL := preview(second, otherReview, "second")
	if firstURL == secondURL {
		t.Fatal("parallel tasks shared a preview port")
	}
	firstPath := "/v1/goals/" + first.ID
	verified := responseAs[goal.Info](t, goalRequest(t, handler, "POST", firstPath+"/verify", http.StatusOK, map[string]string{"command": review.LocalCommands.TestCommand}))
	if verified.Verification == nil || verified.Verification.Status != "passed" {
		t.Fatalf("test command failed: %+v", verified.Verification)
	}
	goalRequest(t, handler, "DELETE", firstPath+"/preview", http.StatusOK, nil)
	if resp, err := http.Get(firstURL); err == nil {
		resp.Body.Close()
		t.Fatal("stopped server still running")
	}
	if resp, err := http.Get(secondURL); err != nil {
		t.Fatal("stopping a task affected another preview", err)
	} else {
		resp.Body.Close()
	}
	goalRequest(t, handler, "POST", firstPath+"/preview", http.StatusBadRequest, map[string]string{"revision": review.Revision, "command": "go run .", "url": "http://example.com:8080/"})
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	customURL := "http://" + listener.Addr().String() + "/"
	custom := map[string]string{"revision": review.Revision, "command": "go run . -addr 127.0.0.1:$TRAMA_PORT", "url": customURL}
	occupied := responseAs[goal.Info](t, goalRequest(t, handler, "POST", firstPath+"/preview", http.StatusOK, custom))
	if occupied.Build == nil || occupied.Build.Status != "failed" || occupied.PreviewURL != "" {
		t.Fatalf("occupied port was accepted: %+v", occupied.Build)
	}
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	manual := responseAs[goal.Info](t, goalRequest(t, handler, "POST", firstPath+"/preview", http.StatusOK, custom))
	if manual.Build == nil || manual.Build.Status != "passed" || manual.PreviewURL != customURL {
		t.Fatalf("custom preview failed: %+v", manual.Build)
	}
	firstURL = preview(first, review, "first")
	if resp, err := http.Get(customURL); err == nil && firstURL != customURL {
		resp.Body.Close()
		t.Fatal("rebuilding left the custom server running")
	} else if err == nil {
		resp.Body.Close()
	}
	goalRequest(t, handler, "POST", firstPath+"/discard", http.StatusOK, nil)
	if resp, err := http.Get(firstURL); err == nil {
		resp.Body.Close()
		t.Fatal("discard left server running")
	}
	secondPath := "/v1/goals/" + second.ID
	accepted := responseAs[goal.Info](t, goalRequest(t, handler, "POST", secondPath+"/accept", http.StatusOK, map[string]string{"revision": otherReview.Revision}))
	if accepted.State != "queued" {
		t.Fatalf("accept failed: %+v", accepted)
	}
	if resp, err := http.Get(secondURL); err == nil {
		resp.Body.Close()
		t.Fatal("accept left server running")
	}
	assertOriginal(t, root, base)
	goalRequest(t, handler, "POST", "/v1/projects/"+project.ID+"/proposals/"+second.ID+"/merge", http.StatusOK, nil)
	current := responseAs[projectResponse](t, goalRequest(t, handler, "GET", "/v1/projects/"+project.ID, http.StatusOK, nil))
	if current.LocalCommands.RunCommand != "go run ." || current.LocalCommands.RunURL != "http://127.0.0.1:8080/" {
		t.Fatalf("live project commands stayed stale: %+v", current.LocalCommands)
	}
	current = responseAs[projectResponse](t, goalRequest(t, handler, "POST", "/v1/projects/"+project.ID+"/analysis", http.StatusOK, nil))
	if current.Analysis == nil || !strings.Contains(current.Analysis.Markdown, "`go run .`") || !strings.Contains(current.Analysis.Markdown, "`go test ./...`") {
		t.Fatalf("analysis missing run and test documentation: %+v", current.Analysis)
	}
}
