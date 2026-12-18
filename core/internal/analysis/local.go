package analysis

import (
	"context"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"trama/core/internal/repository"
)

const (
	AppBuild = "./scripts/build-app.sh"
	Port     = "$TRAMA_PORT"
)

type PreviewKind string

const (
	PreviewStatic PreviewKind = "static"
	PreviewBuild  PreviewKind = "webBuild"
	PreviewApp    PreviewKind = "app"
	PreviewServer PreviewKind = "server"
)

type PreviewRecipe struct {
	Kind      PreviewKind
	Command   string
	Directory string // relative location of the static site or build output
	URL       string // loopback HTTP address, with Port replaced by Trama for each launch
}

type LocalCommands struct {
	SetupCommand string        `json:"setupCommand,omitempty"`
	RunCommand   string        `json:"runCommand,omitempty"`
	RunURL       string        `json:"runURL,omitempty"`
	TestCommand  string        `json:"testCommand,omitempty"`
	Preview      PreviewRecipe `json:"-"`
}

func ProjectCommands(project *repository.Project, snapshot repository.Snapshot) LocalCommands {
	return detectCommands(snapshot.Files, func(name string) (string, error) {
		if project == nil {
			return "", repository.ErrUnsupportedFile
		}
		doc, err := project.ReadFile(name)
		return doc.Content, err
	})
}

func ReviewedCommands(ctx context.Context, worktree *repository.Worktree, revision string) (LocalCommands, error) {
	files, err := worktree.TreeFiles(ctx, revision)
	if err != nil {
		return LocalCommands{}, err
	}
	return detectCommands(files, func(name string) (string, error) {
		return worktree.ReadTreeFile(ctx, revision, name)
	}), nil
}

func detectCommands(files []string, read func(string) (string, error)) LocalCommands {
	var result LocalCommands
	if slices.Contains(files, "scripts/build-app.sh") {
		result.RunCommand = AppBuild
		result.Preview = PreviewRecipe{Kind: PreviewApp, Command: AppBuild, Directory: "."}
	}

	// Prefer a runnable application at the repository root, then in a subdirectory.
	var candidates []string
	for _, name := range files {
		switch path.Base(name) {
		case "package.json", "go.mod", "pyproject.toml", "requirements.txt", "Cargo.toml", "Package.swift":
			if !excludedPath(name) {
				candidates = append(candidates, name)
			}
		}
	}
	slices.SortFunc(candidates, func(a, b string) int {
		if depth := strings.Count(a, "/") - strings.Count(b, "/"); depth != 0 {
			return depth
		}
		return strings.Compare(a, b)
	})
	for _, name := range candidates[:min(24, len(candidates))] {
		dir := path.Dir(name)
		var commands LocalCommands
		switch path.Base(name) {
		case "package.json":
			commands = nodeCommands(dir, files, read)
		case "go.mod":
			commands = goCommands(dir, files, read)
		case "pyproject.toml", "requirements.txt":
			commands = pythonCommands(dir, files)
		case "Cargo.toml":
			commands.TestCommand = inDirectory(dir, "cargo test")
			if slices.Contains(files, path.Join(dir, "src/main.rs")) {
				commands.RunCommand = inDirectory(dir, "cargo run")
			}
		case "Package.swift":
			commands.TestCommand = inDirectory(dir, "swift test")
		}
		if result.TestCommand == "" {
			result.TestCommand = commands.TestCommand
		}
		if commands.RunCommand != "" && (result.RunCommand == "" || (result.Preview.Kind == "" && commands.Preview.Kind != "")) {
			result.RunCommand, result.SetupCommand, result.RunURL = commands.RunCommand, commands.SetupCommand, commands.RunURL
			if commands.TestCommand != "" {
				result.TestCommand = commands.TestCommand
			}
		}
		if result.Preview.Kind == "" {
			result.Preview = commands.Preview
		}
	}
	// Use documented Makefile entry points when a language-specific recipe was not found.
	if slices.Contains(files, "Makefile") {
		if content, err := read("Makefile"); err == nil {
			if result.TestCommand == "" && makeTarget(content, "test") {
				result.TestCommand = "make test"
			}
			if result.Preview.Kind == "" && (result.RunCommand == "" || result.RunURL == "") {
				for _, target := range []string{"run", "dev", "serve", "start"} {
					if !makeTarget(content, target) {
						continue
					}
					address := documentedURL(".", files, read)
					if result.RunCommand == "" || address != "" {
						result.RunCommand, result.RunURL = "make "+target, address
						if address != "" {
							result.Preview = PreviewRecipe{Kind: PreviewServer, Command: result.RunCommand, URL: address}
						}
					}
					break
				}
			}
		}
	}

	if result.Preview.Kind == "" && result.RunCommand == "" {
		for _, index := range []string{"index.html", "public/index.html", "www/index.html"} {
			if slices.Contains(files, index) && !slices.Contains(files, "package.json") {
				result.RunCommand = "Open " + index
				result.Preview = PreviewRecipe{Kind: PreviewStatic, Command: "Preview " + index, Directory: path.Dir(index)}
				break
			}
		}
	}
	return result
}

func makeTarget(content, target string) bool {
	for line := range strings.SplitSeq(content, "\n") {
		before, after, found := strings.Cut(line, ":")
		if found && before == target && !strings.HasPrefix(strings.TrimSpace(after), "=") {
			return true
		}
	}
	return false
}

func excludedPath(name string) bool {
	for part := range strings.SplitSeq(name, "/") {
		switch part {
		case "node_modules", "vendor", "dist", "build", ".venv", "venv":
			return true
		}
		if strings.HasPrefix(part, ".") {
			return true
		}
	}
	return false
}

func inDirectory(dir, command string) string {
	if dir == "." || command == "" {
		return command
	}
	return "cd " + shellQuote(dir) + " && " + command
}

func shellQuote(value string) string { return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'" }

func nodeCommands(dir string, files []string, read func(string) (string, error)) LocalCommands {
	content, err := read(path.Join(dir, "package.json"))
	var pkg struct {
		Scripts        map[string]string `json:"scripts"`
		PackageManager string            `json:"packageManager"`
	}
	if err != nil || json.Unmarshal([]byte(content), &pkg) != nil {
		return LocalCommands{}
	}
	manager, _, _ := strings.Cut(pkg.PackageManager, "@")
	if manager == "" {
		switch {
		case slices.Contains(files, path.Join(dir, "pnpm-lock.yaml")):
			manager = "pnpm"
		case slices.Contains(files, path.Join(dir, "yarn.lock")):
			manager = "yarn"
		case slices.Contains(files, path.Join(dir, "bun.lock")), slices.Contains(files, path.Join(dir, "bun.lockb")):
			manager = "bun"
		default:
			manager = "npm"
		}
	}
	var install string
	switch manager {
	case "npm":
		install = "npm install --no-package-lock"
		if slices.Contains(files, path.Join(dir, "package-lock.json")) || slices.Contains(files, path.Join(dir, "npm-shrinkwrap.json")) {
			install = "npm ci"
		}
	case "pnpm":
		install = "pnpm install"
		if slices.Contains(files, path.Join(dir, "pnpm-lock.yaml")) {
			install += " --frozen-lockfile"
		}
	case "yarn":
		install = "yarn install"
	case "bun":
		install = "bun install"
	default:
		return LocalCommands{}
	}
	result := LocalCommands{SetupCommand: inDirectory(dir, install)}
	if test := strings.TrimSpace(pkg.Scripts["test"]); test != "" && !strings.Contains(test, "no test specified") {
		result.TestCommand = inDirectory(dir, install+" && CI=1 "+manager+" run test")
	}
	for _, script := range []string{"dev", "start", "serve"} {
		body := strings.TrimSpace(pkg.Scripts[script])
		if body == "" {
			continue
		}
		run := manager + " run " + script
		setup := install
		args := ""
		defaultPort := ""
		switch {
		case strings.HasPrefix(body, "vite") && !strings.HasPrefix(body, "vite build"):
			args, defaultPort = "--host 127.0.0.1 --port ", "5173"
		case strings.HasPrefix(body, "next dev"):
			args, defaultPort = "--hostname 127.0.0.1 --port ", "3000"
		case strings.HasPrefix(body, "next start") && strings.TrimSpace(pkg.Scripts["build"]) != "":
			args, defaultPort = "--hostname 127.0.0.1 --port ", "3000"
			setup += " && " + manager + " run build"
		case strings.HasPrefix(body, "nuxt dev"):
			args, defaultPort = "--host 127.0.0.1 --port ", "3000"
		}
		if args != "" {
			if manager == "npm" {
				run += " --"
			}
			result.RunCommand = inDirectory(dir, run+" "+args+defaultPort)
			result.RunURL = "http://127.0.0.1:" + defaultPort + "/"
			extra := ""
			if strings.HasPrefix(body, "vite") {
				extra = " --strictPort"
			}
			result.SetupCommand = inDirectory(dir, setup)
			result.Preview = PreviewRecipe{Kind: PreviewServer, Command: inDirectory(dir, setup+" && "+run+" "+args+Port+extra), URL: "http://127.0.0.1:" + Port + "/"}
			return result
		}
		if result.RunCommand == "" {
			result.RunCommand = inDirectory(dir, run)
			result.RunURL = documentedURL(dir, files, read)
			if result.RunURL != "" {
				result.Preview = PreviewRecipe{Kind: PreviewServer, Command: inDirectory(dir, install+" && "+run), URL: result.RunURL}
				return result
			}
		}
	}
	if strings.TrimSpace(pkg.Scripts["build"]) != "" {
		command := inDirectory(dir, install+" && "+manager+" run build")
		if result.RunCommand == "" {
			result.RunCommand = command
		}
		result.Preview = PreviewRecipe{Kind: PreviewBuild, Command: command, Directory: dir}
	}
	return result
}

// A server and its address flag must come from the same executable Go package.
func goCommands(dir string, files []string, read func(string) (string, error)) LocalCommands {
	result := LocalCommands{TestCommand: inDirectory(dir, "go test ./...")}
	var mains []string
	for _, name := range files {
		if path.Base(name) == "main.go" && (path.Dir(name) == dir || strings.HasPrefix(name, path.Join(dir, "cmd")+"/")) {
			mains = append(mains, path.Dir(name))
		}
	}
	slices.SortFunc(mains, func(a, b string) int { return len(a) - len(b) })
	for _, main := range mains[:min(8, len(mains))] {
		if main != dir && slices.Contains(files, path.Join(main, "go.mod")) {
			continue
		}
		mainPackage, web, addressFlag, address := false, false, "", ""
		var sources []string
		for _, name := range files {
			if path.Dir(name) == main && strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") {
				sources = append(sources, name)
			}
		}
		for _, name := range sources[:min(24, len(sources))] {
			content, err := read(name)
			if err != nil {
				continue
			}
			file, err := parser.ParseFile(token.NewFileSet(), name, content, 0)
			if err != nil || file.Name.Name != "main" {
				continue
			}
			mainPackage = true
			ast.Inspect(file, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				selector, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if selector.Sel.Name == "ListenAndServe" {
					web = true
					if len(call.Args) > 0 {
						if value := goString(call.Args[0]); localURL(value) != "" {
							address = localURL(value)
						}
					}
				}
				if selector.Sel.Name == "String" || selector.Sel.Name == "StringVar" {
					pkg, ok := selector.X.(*ast.Ident)
					if !ok || pkg.Name != "flag" {
						return true
					}
					args := call.Args
					if selector.Sel.Name == "StringVar" && len(args) > 0 {
						args = args[1:]
					}
					if len(args) >= 2 {
						flag, value := goString(args[0]), goString(args[1])
						if (flag == "addr" || flag == "address" || flag == "listen") && localURL(value) != "" {
							addressFlag, address = flag, localURL(value)
						}
					}
				}
				return true
			})
		}
		if !mainPackage {
			continue
		}
		run := "go run ."
		if main != dir {
			relative := strings.TrimPrefix(main, dir+"/")
			run = "go run " + shellQuote("./"+relative)
		}
		if !web && addressFlag == "" {
			address = documentedURL(dir, files, read)
			web = address != ""
		}
		if !web {
			if result.RunCommand == "" {
				result.RunCommand = inDirectory(dir, run)
			}
			continue
		}
		result.RunCommand = inDirectory(dir, run)
		if address == "" {
			address = documentedURL(dir, files, read)
		}
		result.RunURL = address
		if addressFlag != "" {
			result.Preview = PreviewRecipe{Kind: PreviewServer, Command: inDirectory(dir, run+" -"+addressFlag+" 127.0.0.1:"+Port), URL: "http://127.0.0.1:" + Port + "/"}
		} else if address != "" {
			result.Preview = PreviewRecipe{Kind: PreviewServer, Command: result.RunCommand, URL: address}
		}
		return result
	}
	return result
}

func goString(expr ast.Expr) string {
	literal, ok := expr.(*ast.BasicLit)
	if !ok || literal.Kind != token.STRING {
		return ""
	}
	value, _ := strconv.Unquote(literal.Value)
	return value
}

var localAddress = regexp.MustCompile(`^(?:127\.0\.0\.1|localhost|0\.0\.0\.0)?:([0-9]{1,5})$`)
var readmeAddress = regexp.MustCompile(`http://(?:localhost|127\.0\.0\.1):[0-9]{1,5}`)

func localURL(address string) string {
	if matches := localAddress.FindStringSubmatch(address); len(matches) == 2 {
		port, _ := strconv.Atoi(matches[1])
		if port > 0 && port <= 65535 {
			return "http://127.0.0.1:" + matches[1] + "/"
		}
	}
	return ""
}

func documentedURL(dir string, files []string, read func(string) (string, error)) string {
	for _, name := range []string{"README.md", "README"} {
		file := path.Join(dir, name)
		if slices.Contains(files, file) {
			content, err := read(file)
			if err == nil {
				if address := readmeAddress.FindString(content); address != "" {
					return localURL(strings.TrimPrefix(address, "http://"))
				}
			}
		}
	}
	return ""
}

func pythonCommands(dir string, files []string) LocalCommands {
	result := LocalCommands{}
	python, setup := "python3", ""
	if slices.Contains(files, path.Join(dir, "requirements.txt")) {
		python = ".venv/bin/python"
		setup = "python3 -m venv .venv && " + python + " -m pip install -r requirements.txt"
		result.SetupCommand = inDirectory(dir, setup)
	}
	if slices.Contains(files, path.Join(dir, "manage.py")) {
		result.RunCommand = inDirectory(dir, python+" manage.py runserver 127.0.0.1:8000")
		result.RunURL = "http://127.0.0.1:8000/"
		result.TestCommand = inDirectory(dir, python+" manage.py test")
		command := python + " manage.py runserver 127.0.0.1:" + Port + " --noreload"
		if setup != "" {
			command = setup + " && " + command
		}
		result.Preview = PreviewRecipe{Kind: PreviewServer, Command: inDirectory(dir, command), URL: "http://127.0.0.1:" + Port + "/"}
	}
	for _, name := range files {
		if strings.HasSuffix(name, ".py") && (strings.HasPrefix(name, path.Join(dir, "tests")+"/") || path.Dir(name) == dir && isTest(name)) {
			if result.TestCommand == "" {
				result.TestCommand = inDirectory(dir, python+" -m pytest")
			}
			break
		}
	}
	return result
}
