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

func TestLocalCommands(t *testing.T) {
	for _, tt := range []struct {
		name                   string
		files                  map[string]string
		preview, test, address string
	}{
		{"macOS", map[string]string{"scripts/build-app.sh": "", "core/go.mod": "module x"}, AppBuild, "cd 'core' && go test ./...", ""},
		{"npm build", map[string]string{"package.json": `{"scripts":{"build":"vite build"}}`, "package-lock.json": "{}"}, "npm ci && npm run build", "", ""},
		{"npm without a lock", map[string]string{"package.json": `{"scripts":{"build":"vite build"}}`}, "npm install --no-package-lock && npm run build", "", ""},
		{"Vite", map[string]string{"web/package.json": `{"scripts":{"dev":"vite","test":"vitest run"}}`, "web/pnpm-lock.yaml": ""}, "cd 'web' && pnpm install --frozen-lockfile && pnpm run dev --host 127.0.0.1 --port $TRAMA_PORT --strictPort", "cd 'web' && pnpm install --frozen-lockfile && CI=1 pnpm run test", "http://127.0.0.1:5173/"},
		{"static", map[string]string{"index.html": ""}, "Preview index.html", "", ""},
		{"unknown", map[string]string{"preview.sh": ""}, "", "", ""},
		{"documented Makefile", map[string]string{"Makefile": "run:\n\techo serve\ntest:\n\techo test\n", "README.md": "Open http://localhost:9000/"}, "make run", "make test", "http://127.0.0.1:9000/"},
		{"Go web server", map[string]string{"go.mod": "module web", "main.go": "package main\nimport (\"flag\"; \"net/http\")\nfunc main(){ addr:=flag.String(\"addr\",\"127.0.0.1:8080\",\"address\"); flag.Parse(); server:= &http.Server{Addr:*addr}; server.ListenAndServe() }"}, "go run . -addr 127.0.0.1:$TRAMA_PORT", "go test ./...", "http://127.0.0.1:8080/"},
		{"Go CLI", map[string]string{"go.mod": "module cli", "main.go": "package main\nfunc main(){}"}, "", "go test ./...", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var names []string
			for name := range tt.files {
				names = append(names, name)
			}
			got := detectCommands(names, func(name string) (string, error) { return tt.files[name], nil })
			if got.Preview.Command != tt.preview || got.TestCommand != tt.test || got.RunURL != tt.address {
				t.Fatalf("unexpected commands: %+v", got)
			}
		})
	}
}
