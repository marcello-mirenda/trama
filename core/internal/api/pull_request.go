package api

import (
	"net/http"
	"strings"

	"trama/core/internal/goal"
)

type pullRequestDraft struct {
	Repository string `json:"repository"`
	Commit     string `json:"commit"`
	Title      string `json:"title"`
	Body       string `json:"body"`
}

func (s server) pullRequest(w http.ResponseWriter, r *http.Request) {
	p, err := s.repositories.Project(r.PathValue("id"))
	if err != nil {
		respond(w, nil, err)
		return
	}
	id := r.PathValue("proposal")
	if r.Method == http.MethodPost {
		var d pullRequestDraft
		if !decode(w, r, 512<<10, &d) {
			return
		}
		d.Title = strings.TrimSpace(d.Title)
		if d.Title == "" || strings.ContainsAny(d.Title, "\r\n\x00") || len([]rune(d.Title)) > 256 || strings.TrimSpace(d.Body) == "" || len([]rune(d.Body)) > 65536 {
			problem(w, http.StatusBadRequest, "Enter a single-line title (up to 256 characters) and description (up to 65536 characters).")
			return
		}
		link, err := p.CreatePullRequest(r.Context(), id, d.Commit, d.Repository, d.Title, d.Body)
		respond(w, map[string]string{"url": link}, err)
		return
	}
	b, err := p.ProposalStatus(r.Context(), id)
	if err != nil {
		respond(w, nil, err)
		return
	}
	repo, err := p.GitHubOrigin(r.Context())
	if err != nil {
		respond(w, nil, err)
		return
	}
	d := pullRequestDraft{Repository: repo, Commit: b.Commit, Title: b.Branch, Body: "## Implementation\n\n"}
	if task, err := s.goals.Task(p.ID(), id); err == nil && task.Commit == b.Commit {
		title, _, _ := strings.Cut(strings.TrimSpace(task.Prompt), "\n")
		chars := []rune(title)
		d.Title = string(chars[:min(100, len(chars))])
		d.Body = pullRequestDescription(task)
	}
	respond(w, d, nil)
}

func pullRequestDescription(task goal.Info) string {
	sections := []string{"## Objective", task.Prompt, "## Implementation"}
	var notes []string
	for _, event := range task.Activity {
		if event.Kind == "message" && event.Message != "" && !strings.HasPrefix(task.Summary, strings.TrimSuffix(event.Message, "…")) {
			notes = append(notes, event.Message)
		}
	}
	sections = append(sections, notes[max(0, len(notes)-4):]...)
	if task.Summary != "" {
		sections = append(sections, task.Summary)
	}
	var files []string
	for _, file := range task.Files[:min(len(task.Files), 40)] {
		files = append(files, "- "+file.Status+" `"+file.Path+"`")
	}
	if len(files) < len(task.Files) {
		files = append(files, "- …")
	}
	if len(files) > 0 {
		sections = append(sections, "## Changed files", strings.Join(files, "\n"))
	}
	var checks []string
	if v := task.Verification; v != nil && v.Revision == task.Revision {
		checks = append(checks, v.Status+" — `"+v.Command+"`")
	}
	for _, check := range task.CheckResults {
		if check.Result.Revision == task.Revision {
			checks = append(checks, check.Name+" — "+check.Result.Status+" — `"+check.Result.Command+"`")
		}
	}
	if len(checks) > 0 {
		sections = append(sections, "## Verification", strings.Join(checks, "\n\n"))
	}
	return strings.Join(sections, "\n\n")
}
