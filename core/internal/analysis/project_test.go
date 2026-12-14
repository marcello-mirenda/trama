package analysis

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"trama/core/internal/repository"
)

func TestLoadPreservesEditedReport(t *testing.T) {
	dir := t.TempDir()
	snapshot := repository.Snapshot{Root: "/projects/example", Branch: "main", Files: []string{"core/go.mod", "core/main_test.go", "core/main.go"}}
	report, err := Load(dir, nil, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"# example", "**Go**", "core/go.mod", "## Detected tests", "core/main_test.go"} {
		if !strings.Contains(report.Markdown, part) {
			t.Errorf("missing %q in %s", part, report.Markdown)
		}
	}
	path := filepath.Join(dir, "Analysis.md")
	const edited = "# Personal notes\n"
	if err := os.WriteFile(path, []byte(edited), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir, nil, repository.Snapshot{})
	if err != nil || got != (Report{Path: path, Markdown: edited}) {
		t.Fatalf("reload: %+v, %v", got, err)
	}
}

func TestLoadMarkdownLimits(t *testing.T) {
	for _, tc := range []struct {
		name, content string
		valid         bool
	}{
		{"exact limit", strings.Repeat("¢", maxMarkdown/2), true},
		{"too large", strings.Repeat("a", maxMarkdown+1), false},
		{"invalid UTF-8", "\xff", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "Analysis.md"), []byte(tc.content), 0600); err != nil {
				t.Fatal(err)
			}
			got, err := Load(dir, nil, repository.Snapshot{})
			if (err == nil) != tc.valid || (tc.valid && got.Markdown != tc.content) {
				t.Fatalf("got %d bytes, error %v", len(got.Markdown), err)
			}
		})
	}
}

func TestPreviewRecipeAllowlist(t *testing.T) {
	for _, tt := range []struct {
		files []string
		want  string
	}{
		{[]string{"scripts/build-app.sh"}, AppBuild},
		{[]string{"package.json", "package-lock.json"}, WebBuild},
		{[]string{"package.json"}, ""},
		{[]string{"index.html"}, StaticSite},
		{[]string{"preview.sh"}, ""},
	} {
		manifest := func() (string, error) { return `{"scripts":{"build":"vite build"}}`, nil }
		if got := detectBuild(tt.files, manifest); got != tt.want {
			t.Errorf("files %v: got %q, want %q", tt.files, got, tt.want)
		}
	}
}
