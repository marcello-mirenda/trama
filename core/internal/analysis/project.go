package analysis

import (
	"errors"
	"fmt"
	"io"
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
	path := filepath.Join(dir, "Analisi.md")
	markdown, err := readMarkdown(path)
	if errors.Is(err, os.ErrNotExist) {
		generated := summarize(project, snapshot)
		err = projectdata.Write(path, []byte(generated), false)
		switch {
		case err == nil:
			markdown = generated
		case errors.Is(err, os.ErrExist):
			markdown, err = readMarkdown(path)
		}
	}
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
		return "", errors.New("analisi Markdown oltre il limite o non UTF-8")
	}
	return string(content), nil
}

func summarize(project *repository.Project, snapshot repository.Snapshot) string {
	var report strings.Builder
	fmt.Fprintf(&report, "# %s\n\n", filepath.Base(snapshot.Root))
	if intro := readmeIntro(project, snapshot.Files); intro != "" {
		fmt.Fprintf(&report, "## Dal README\n\n%s\n\n", intro)
	}

	dirs := map[string]int{}
	var tests []string
	manifests := map[string][]string{}
	for _, path := range snapshot.Files {
		if first, _, nested := strings.Cut(path, "/"); nested {
			dirs[first]++
		}
		if stack := technology(path); stack != "" {
			manifests[stack] = append(manifests[stack], path)
		}
		if isTest(path) {
			tests = append(tests, path)
		}
	}

	report.WriteString("## Tecnologie rilevate\n\n")
	if len(manifests) == 0 {
		report.WriteString("Nessun manifesto riconosciuto nei file visibili a Git.\n\n")
	}
	var stacks []string
	for stack := range manifests {
		stacks = append(stacks, stack)
	}
	slices.Sort(stacks)
	for _, stack := range stacks {
		paths := manifests[stack]
		fmt.Fprintf(&report, "- **%s** · %s\n", stack, examples(paths, 3))
	}

	fmt.Fprintf(&report, "\n## Struttura\n\n%d file visibili a Git sul ramo %s.\n\n", len(snapshot.Files), code(snapshot.Branch))
	var folders []string
	for folder := range dirs {
		folders = append(folders, folder)
	}
	slices.SortFunc(folders, func(a, b string) int {
		if dirs[a] == dirs[b] {
			return strings.Compare(a, b)
		}
		return dirs[b] - dirs[a]
	})
	for _, folder := range folders[:min(8, len(folders))] {
		fmt.Fprintf(&report, "- %s · %d file\n", code(folder+"/"), dirs[folder])
	}

	report.WriteString("\n## Test individuati\n\n")
	if len(tests) == 0 {
		report.WriteString("Nessun file di test riconosciuto dai nomi e dai percorsi.\n")
	} else {
		fmt.Fprintf(&report, "%d file corrispondono alle convenzioni delle suite di test.\n\n", len(tests))
		for _, path := range tests[:min(8, len(tests))] {
			fmt.Fprintf(&report, "- %s\n", code(path))
		}
	}
	return report.String()
}

func readmeIntro(project *repository.Project, paths []string) string {
	var source string
	for _, path := range paths {
		switch strings.ToLower(path) {
		case "readme.md", "readme", "readme.txt", "readme.rst":
			source = path
		}
		if source != "" {
			break
		}
	}
	if source == "" {
		return ""
	}
	doc, err := project.ReadFile(source)
	if err != nil {
		return ""
	}
	var paragraph []string
	var fence string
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
			continue
		}
		if line == "" || strings.ContainsAny(line[:1], "#<[-*=>|") || strings.HasPrefix(line, "![") {
			if len(paragraph) > 0 {
				break
			}
			continue
		}
		paragraph = append(paragraph, line)
		if len(paragraph) == 4 {
			break
		}
	}
	intro := []rune(strings.Join(paragraph, " "))
	if len(intro) > 480 {
		return string(intro[:480]) + "…"
	}
	return string(intro)
}

func technology(path string) string {
	name := filepath.Base(path)
	switch name {
	case "go.mod":
		return "Go"
	case "Package.swift":
		return "Swift Package Manager"
	case "package.json":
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
	case "Dockerfile", "compose.yaml", "docker-compose.yml":
		return "Container"
	case "project.pbxproj":
		return "Xcode"
	}
	if strings.HasSuffix(name, ".csproj") {
		return ".NET"
	}
	return ""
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

func examples(paths []string, limit int) string {
	values := make([]string, 0, min(len(paths), limit))
	for _, path := range paths[:min(len(paths), limit)] {
		values = append(values, code(path))
	}
	result := strings.Join(values, ", ")
	if len(paths) > limit {
		result += fmt.Sprintf(" e altri %d", len(paths)-limit)
	}
	return result
}

func code(value string) string {
	value = strings.NewReplacer("\n", " ", "\r", " ", "`", "′").Replace(value)
	return "`" + value + "`"
}
