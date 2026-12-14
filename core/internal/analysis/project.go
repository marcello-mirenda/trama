package analysis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"trama/core/internal/projectdata"
	"trama/core/internal/repository"
)

const maxMarkdown = 512 * 1024

type Report struct {
	Path     string `json:"path"`
	Markdown string `json:"markdown"`
}

func Load(dir string, project *repository.Project, snapshot repository.Snapshot) (Report, error) {
	path := filepath.Join(dir, "Analysis.md")
	markdown, err := readMarkdown(path)
	if !errors.Is(err, os.ErrNotExist) {
		return Report{Path: path, Markdown: markdown}, err
	}
	report, err := writeReport(path, project, snapshot, false)
	if errors.Is(err, os.ErrExist) {
		markdown, err = readMarkdown(path)
		return Report{Path: path, Markdown: markdown}, err
	}
	return report, err
}

func Regenerate(dir string, project *repository.Project, snapshot repository.Snapshot) (Report, error) {
	return writeReport(filepath.Join(dir, "Analysis.md"), project, snapshot, true)
}

func writeReport(path string, project *repository.Project, snapshot repository.Snapshot, replace bool) (Report, error) {
	markdown := summarize(project, snapshot)
	err := projectdata.Write(path, []byte(markdown), replace)
	return Report{Path: path, Markdown: markdown}, err
}

func readMarkdown(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	content, err := io.ReadAll(io.LimitReader(file, maxMarkdown+1))
	if err != nil {
		return "", err
	}
	if len(content) > maxMarkdown || !utf8.Valid(content) {
		return "", errors.New("Markdown analysis exceeds the size limit or is not UTF-8")
	}
	return string(content), nil
}

func summarize(project *repository.Project, snapshot repository.Snapshot) string {
	folders := map[string]int{}
	var rootFiles, entryPoints, documentation []string
	manifests := map[string][]string{}
	tests := map[string][]string{}
	tooling := map[string][]string{}
	var readme string

	for _, path := range snapshot.Files {
		name := filepath.Base(path)
		first, rest, nested := strings.Cut(path, "/")
		if nested {
			folders[first]++
			if second, _, hasSubfolder := strings.Cut(rest, "/"); hasSubfolder {
				folders[first+"/"+second]++
			}
		} else {
			rootFiles = append(rootFiles, path)
		}
		if stack := technology(name); stack != "" {
			manifests[stack] = append(manifests[stack], path)
		}
		if isTest(path) {
			area := "."
			if nested {
				area = first + "/"
			}
			tests[area] = append(tests[area], path)
		} else if isEntryPoint(name) {
			entryPoints = append(entryPoints, path)
		}
		rootReadme := !nested && isReadme(name)
		if !rootReadme && isDocumentation(first, name) {
			documentation = append(documentation, path)
		}
		if rootReadme && (readme == "" || strings.EqualFold(name, "README.md")) {
			readme = path
		}
		if kind := toolingKind(path, name); kind != "" {
			tooling[kind] = append(tooling[kind], path)
		}
	}

	var report strings.Builder
	readmeContent := readmeDetails(project, readme, snapshot.Files)
	fmt.Fprintf(&report, "# %s\n\n## Overview\n\n", singleLine(filepath.Base(snapshot.Root)))
	if cmd := detectBuild(snapshot.Files, func() (string, error) {
		if project == nil {
			return "", repository.ErrUnsupportedFile
		}
		doc, err := project.ReadFile("package.json")
		return doc.Content, err
	}); cmd != "" {
		fmt.Fprintln(&report, buildPrefix+code(cmd))
	}
	if readme != "" {
		fmt.Fprintf(&report, "- **README** · %s", code(readme))
		if readmeContent.intro != "" {
			fmt.Fprintf(&report, " — %s", readmeContent.intro)
		}
		report.WriteByte('\n')
		writePaths(&report, "README topics", readmeContent.topics, 6)
	}
	writePaths(&report, "Documentation", documentation, 5)
	branch := snapshot.Branch
	if branch == "(detached)" {
		branch = "Detached HEAD"
	}
	status := "clean worktree"
	if snapshot.Dirty {
		status = "local changes present"
	}
	fmt.Fprintf(&report, "- **Git snapshot** · %s · %s · %d visible files\n", code(branch), status, len(snapshot.Files))
	if len(snapshot.Commits) > 0 {
		commit := snapshot.Commits[0]
		fmt.Fprintf(&report, "- **Latest commit** · %s · %s\n", code(commit.Hash[:min(8, len(commit.Hash))]), code(commit.Subject))
	}

	report.WriteString("\n## Structure and entry points\n\n")
	writePaths(&report, "Root files", rootFiles, 6)
	var topLevel []string
	children := map[string][]string{}
	for folder := range folders {
		if first, _, nested := strings.Cut(folder, "/"); nested {
			children[first] = append(children[first], folder)
		} else {
			topLevel = append(topLevel, folder)
		}
	}
	byFileCount := func(a, b string) int {
		if folders[a] == folders[b] {
			return strings.Compare(a, b)
		}
		return folders[b] - folders[a]
	}
	slices.SortFunc(topLevel, byFileCount)
	for _, folder := range topLevel[:min(8, len(topLevel))] {
		fmt.Fprintf(&report, "- **%s** · %d files", code(folder+"/"), folders[folder])
		subfolders := children[folder]
		if len(subfolders) > 0 {
			slices.SortFunc(subfolders, byFileCount)
			fmt.Fprintf(&report, " · %s", examples(subfolders, 3))
		}
		report.WriteByte('\n')
	}
	if len(topLevel) > 8 {
		fmt.Fprintf(&report, "- %d more top-level directories\n", len(topLevel)-8)
	}
	writePaths(&report, "Likely entry points", entryPoints, 6)
	if len(readmeContent.components) > 0 {
		report.WriteString("\n### Documented components\n\n")
		for _, component := range readmeContent.components {
			fmt.Fprintf(&report, "- %s\n", component)
		}
	}
	if len(snapshot.Files) == 0 {
		report.WriteString("No regular files visible to Git.\n")
	}

	report.WriteString("\n## Detected technologies\n\n")
	if len(manifests) == 0 {
		report.WriteString("No recognized language or toolchain manifests.\n")
	}
	for _, stack := range slices.Sorted(maps.Keys(manifests)) {
		paths := manifests[stack]
		writePaths(&report, stack, paths, 4)
		for _, path := range paths[:min(3, len(paths))] {
			if details := manifestDetails(project, path); len(details) > 0 {
				fmt.Fprintf(&report, "  - %s · %s\n", code(path), strings.Join(details, " · "))
			}
		}
	}

	report.WriteString("\n## Build and automation\n\n")
	if len(tooling) == 0 {
		report.WriteString("No build scripts, CI workflows, or lint and formatting configs detected by path.\n")
	}
	for _, kind := range []string{"Build and scripts", "CI workflows", "Lint and formatting"} {
		writePaths(&report, kind, tooling[kind], 6)
	}

	report.WriteString("\n## Detected tests\n\n")
	if len(tests) == 0 {
		report.WriteString("No test files were recognized by name or path.\n")
	} else {
		count := 0
		for _, paths := range tests {
			count += len(paths)
		}
		fmt.Fprintf(&report, "%d files match test naming or directory conventions.\n\n", count)
		areas := slices.Sorted(maps.Keys(tests))
		for _, area := range areas[:min(8, len(areas))] {
			paths := tests[area]
			fmt.Fprintf(&report, "- **%s** · %d files · %s\n", code(area), len(paths), examples(paths, 4))
		}
		if len(areas) > 8 {
			fmt.Fprintf(&report, "- %d more areas with test files\n", len(areas)-8)
		}
	}
	return report.String()
}

type readmeSummary struct {
	intro      string
	topics     []string
	components []string
}

func readmeDetails(project *repository.Project, source string, files []string) readmeSummary {
	var summary readmeSummary
	if project == nil || source == "" {
		return summary
	}
	doc, err := project.ReadFile(source)
	if err != nil {
		return summary
	}
	var paragraph []string
	var fence string
	introComplete := false
	for line := range strings.SplitSeq(doc.Content, "\n") {
		line = strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(line, fence) {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			fence = line[:3]
			introComplete = introComplete || len(paragraph) > 0
			continue
		}
		if title, ok := strings.CutPrefix(line, "## "); ok {
			withoutClosingHashes := strings.TrimRight(title, "#")
			if strings.HasSuffix(withoutClosingHashes, " ") {
				title = withoutClosingHashes
			}
			if title = strings.TrimSpace(title); title != "" {
				summary.topics = append(summary.topics, title)
			}
		}
		if len(summary.components) < 8 && strings.HasPrefix(line, "|") {
			if component := documentedComponent(line, files); component != "" {
				summary.components = append(summary.components, component)
			}
		}
		if line == "" || strings.ContainsAny(line[:1], "#<[-*=>|") || strings.HasPrefix(line, "![") {
			introComplete = introComplete || len(paragraph) > 0
			continue
		}
		if !introComplete {
			paragraph = append(paragraph, line)
			introComplete = len(paragraph) == 4
		}
	}
	summary.intro = abbreviate(strings.Join(paragraph, " "), 480)
	return summary
}

func documentedComponent(row string, files []string) string {
	path, remainder, ok := strings.Cut(strings.TrimPrefix(row, "|"), "|")
	if !ok {
		return ""
	}
	path = strings.TrimSpace(path)
	if len(path) < 3 || path[0] != '`' || path[len(path)-1] != '`' {
		return ""
	}
	path = strings.TrimSuffix(path[1:len(path)-1], "/")
	description, _, _ := strings.Cut(remainder, "|")
	description = strings.TrimSpace(description)
	if path == "" || description == "" {
		return ""
	}
	_, isFile := slices.BinarySearch(files, path)
	index, _ := slices.BinarySearch(files, path+"/")
	if !isFile && (index == len(files) || !strings.HasPrefix(files[index], path+"/")) {
		return ""
	}
	return "**" + code(path) + "** · " + abbreviate(description, 240)
}

func isReadme(name string) bool {
	switch strings.ToLower(name) {
	case "readme.md", "readme", "readme.txt", "readme.rst":
		return true
	}
	return false
}

func isDocumentation(first, name string) bool {
	switch strings.ToLower(first) {
	case "doc", "docs", "documentation":
		switch strings.ToLower(filepath.Ext(name)) {
		case ".md", ".mdx", ".rst", ".adoc", ".txt":
			return true
		}
	}
	if isReadme(name) {
		return true
	}
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	switch strings.ToLower(stem) {
	case "contributing", "architecture", "changelog":
		return true
	}
	return false
}

func isEntryPoint(name string) bool {
	switch name {
	case "main.go", "main.swift", "main.rs", "main.py", "__main__.py", "Main.java", "Program.cs",
		"main.js", "main.jsx", "main.ts", "main.tsx", "index.html":
		return true
	}
	return strings.HasSuffix(name, "App.swift")
}

func toolingKind(path, name string) string {
	if strings.HasPrefix(path, ".github/workflows/") && (strings.HasSuffix(name, ".yml") || strings.HasSuffix(name, ".yaml")) {
		return "CI workflows"
	}
	switch name {
	case ".gitlab-ci.yml", "Jenkinsfile", "azure-pipelines.yml", "bitrise.yml":
		return "CI workflows"
	case "Makefile", "GNUmakefile", "justfile", "Taskfile.yml", "Taskfile.yaml", "CMakeLists.txt", "gradlew":
		return "Build and scripts"
	case ".swiftlint.yml", ".swiftformat", ".golangci.yml", ".golangci.yaml", "ruff.toml", ".ruff.toml",
		"rustfmt.toml", ".prettierrc", ".editorconfig", "biome.json":
		return "Lint and formatting"
	}
	if strings.HasPrefix(path, ".circleci/") && (name == "config.yml" || name == "config.yaml") {
		return "CI workflows"
	}
	if strings.HasPrefix(name, "eslint.config.") || strings.HasPrefix(name, ".eslintrc") || strings.HasPrefix(name, ".prettierrc.") {
		return "Lint and formatting"
	}
	if strings.HasPrefix(path, "scripts/") && strings.HasSuffix(name, ".sh") {
		return "Build and scripts"
	}
	return ""
}

func technology(name string) string {
	switch name {
	case "go.mod":
		return "Go"
	case "Package.swift":
		return "Swift Package Manager"
	case "package.json", "deno.json", "deno.jsonc":
		return "JavaScript / TypeScript"
	case "Cargo.toml":
		return "Rust"
	case "pyproject.toml", "requirements.txt", "setup.py":
		return "Python"
	case "pom.xml", "build.gradle", "build.gradle.kts":
		return "JVM"
	case "Gemfile":
		return "Ruby"
	case "composer.json":
		return "PHP"
	case "Dockerfile", "compose.yml", "compose.yaml", "docker-compose.yml", "docker-compose.yaml":
		return "Container"
	case "project.pbxproj":
		return "Xcode"
	}
	if strings.HasSuffix(name, ".csproj") {
		return ".NET"
	}
	return ""
}

func manifestDetails(project *repository.Project, path string) []string {
	if project == nil {
		return nil
	}
	name := filepath.Base(path)
	switch name {
	case "go.mod", "Package.swift", "package.json":
	default:
		return nil
	}
	doc, err := project.ReadFile(path)
	if err != nil {
		return nil
	}
	var details []string
	add := func(label, value string) {
		if value != "" {
			details = append(details, label+" "+code(value))
		}
	}
	switch name {
	case "go.mod":
		for line := range strings.SplitSeq(doc.Content, "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			switch fields[0] {
			case "module":
				add("module", fields[1])
			case "go":
				add("Go", fields[1])
			case "toolchain":
				add("toolchain", fields[1])
			}
			if len(details) == 3 {
				break
			}
		}
	case "Package.swift":
		first, _, _ := strings.Cut(doc.Content, "\n")
		if version, ok := strings.CutPrefix(strings.TrimSpace(first), "// swift-tools-version:"); ok {
			add("Swift tools", strings.TrimSpace(version))
		}
	case "package.json":
		var manifest struct {
			Name           string            `json:"name"`
			PackageManager string            `json:"packageManager"`
			Engines        map[string]string `json:"engines"`
			Scripts        map[string]string `json:"scripts"`
		}
		if json.Unmarshal([]byte(doc.Content), &manifest) == nil {
			add("package", manifest.Name)
			add("package manager", manifest.PackageManager)
			add("Node.js", manifest.Engines["node"])
			if scripts := slices.Sorted(maps.Keys(manifest.Scripts)); len(scripts) > 0 {
				details = append(details, "scripts "+examples(scripts, 6))
			}
		}
	}
	return details
}

func isTest(path string) bool {
	path = strings.ToLower(path)
	name := filepath.Base(path)
	for part := range strings.SplitSeq(path, "/") {
		if part == "tests" || part == "test" || part == "__tests__" {
			return true
		}
	}
	return strings.HasSuffix(name, "_test.go") || strings.HasSuffix(name, "tests.swift") ||
		strings.Contains(name, ".test.") || strings.Contains(name, ".spec.") ||
		(strings.HasSuffix(name, ".py") && strings.HasPrefix(name, "test_"))
}

func writePaths(report *strings.Builder, label string, paths []string, limit int) {
	if len(paths) > 0 {
		fmt.Fprintf(report, "- **%s** · %s\n", label, examples(paths, limit))
	}
}

func examples(paths []string, limit int) string {
	values := make([]string, 0, min(len(paths), limit))
	for _, path := range paths[:min(len(paths), limit)] {
		values = append(values, code(path))
	}
	result := strings.Join(values, ", ")
	if len(paths) > limit {
		result += fmt.Sprintf(" and %d more", len(paths)-limit)
	}
	return result
}

func code(value string) string {
	return "`" + strings.ReplaceAll(abbreviate(singleLine(value), 200), "`", "′") + "`"
}

func singleLine(value string) string {
	return strings.NewReplacer("\n", " ", "\r", " ").Replace(value)
}

func abbreviate(value string, limit int) string {
	for index := range value {
		if limit == 0 {
			return value[:index] + "…"
		}
		limit--
	}
	return value
}

const (
	AppBuild    = "./scripts/build-app.sh"
	WebBuild    = "npm ci && npm run build"
	StaticSite  = "Preview index.html"
	buildPrefix = "- **Local preview** · "
)

func PreviewCommand(ctx context.Context, worktree *repository.Worktree, revision string) (string, error) {
	files, err := worktree.TreeFiles(ctx, revision, "scripts/build-app.sh", "package.json", "package-lock.json", "index.html")
	if err != nil {
		return "", err
	}
	return detectBuild(files, func() (string, error) {
		return worktree.ReadTreeFile(ctx, revision, "package.json")
	}), nil
}

func detectBuild(files []string, manifest func() (string, error)) string {
	if slices.Contains(files, "scripts/build-app.sh") {
		return AppBuild
	}
	if slices.Contains(files, "package.json") {
		if slices.Contains(files, "package-lock.json") {
			content, err := manifest()
			var pkg struct{ Scripts map[string]string }
			if err == nil && json.Unmarshal([]byte(content), &pkg) == nil && strings.TrimSpace(pkg.Scripts["build"]) != "" {
				return WebBuild
			}
		}
		return ""
	}
	if slices.Contains(files, "index.html") {
		return StaticSite
	}
	return ""
}
