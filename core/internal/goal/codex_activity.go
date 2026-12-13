package goal

import (
	"fmt"
	"path/filepath"
	"strings"
)

func (event codexEvent) commandActivity(state string) ActivityUpdate {
	kind, label := commandLabel(event.Item.Command)
	update := ActivityUpdate{Kind: kind, Message: label, State: state, ExitCode: event.Item.ExitCode, itemID: event.Item.ID}
	if state == "failed" {
		update.Detail = commandDiagnostic(event.Item.Output, event.Item.ExitCode)
	}
	return update
}

// Match simple invocations. Shell expressions can do more than their first executable suggests.
func commandLabel(command string) (kind, label string) {
	if strings.TrimSpace(command) == "" {
		return "command", ""
	}
	words := commandWords(command)
	if len(words) == 0 {
		return "command", "Comando shell"
	}
	name := filepath.Base(words[0])
	var subcommand string
	if len(words) > 1 {
		subcommand = words[1]
	}
	switch name {
	case "go":
		switch subcommand {
		case "test":
			for _, flag := range words[2:] {
				if key, _, _ := strings.Cut(flag, "="); key == "-cover" || key == "-coverprofile" || key == "-coverpkg" {
					return "check", "Copertura dei test Go"
				}
			}
			return "check", "Test Go"
		case "vet":
			return "check", "Analisi statica Go"
		case "build":
			return "check", "Compilazione Go"
		}
	case "swift", "cargo":
		language := "Swift"
		if name == "cargo" {
			language = "Rust"
		}
		if subcommand == "test" {
			return "check", "Test " + language
		}
		if subcommand == "build" {
			return "check", "Compilazione " + language
		}
	case "npm", "pnpm", "yarn":
		if subcommand == "test" || (len(words) > 2 && subcommand == "run" && words[2] == "test") {
			return "check", "Test con " + name
		}
	case "pytest":
		return "check", "Test Python"
	case "python", "python3":
		if len(words) > 2 && subcommand == "-m" && (words[2] == "pytest" || words[2] == "unittest") {
			return "check", "Test Python"
		}
	case "git":
		switch subcommand {
		case "status":
			return "command", "Controllo dello stato Git"
		case "diff":
			return "command", "Lettura del diff Git"
		case "log":
			return "command", "Lettura della cronologia Git"
		}
	case "rg", "grep":
		return "command", "Ricerca nel progetto"
	case "cat", "head", "tail":
		return "command", "Lettura di file"
	case "ls", "pwd":
		return "command", "Esplorazione delle cartelle"
	}
	return "command", "Comando shell"
}

func commandWords(command string) []string {
	command = strings.TrimSpace(command)
	words := strings.Fields(command)
	if len(words) >= 3 {
		switch filepath.Base(words[0]) {
		case "sh", "bash", "zsh":
			if words[1] == "-c" || words[1] == "-lc" {
				args := strings.TrimSpace(command[len(words[0]):])
				script := strings.TrimSpace(args[len(words[1]):])
				if len(script) < 2 || (script[0] != '\'' && script[0] != '"') || script[0] != script[len(script)-1] {
					return nil
				}
				command = script[1 : len(script)-1]
			}
		}
	}
	if strings.ContainsAny(command, "&;|<>`$\\\n\r()") {
		return nil
	}
	words = strings.Fields(command)
	for len(words) > 0 {
		name, _, found := strings.Cut(words[0], "=")
		if !found || !environmentName(name) {
			break
		}
		words = words[1:]
	}
	return words
}

func environmentName(name string) bool {
	if name == "" {
		return false
	}
	for i, char := range name {
		if char == '_' || (char >= 'A' && char <= 'Z') || (char >= 'a' && char <= 'z') || (i > 0 && char >= '0' && char <= '9') {
			continue
		}
		return false
	}
	return true
}

func commandDiagnostic(output string, code *int) string {
	text := strings.ToLower(output)
	switch {
	case (code != nil && *code == 127) || strings.Contains(text, "command not found"):
		return "Comando non trovato."
	case strings.Contains(text, "permission denied"), strings.Contains(text, "operation not permitted"):
		return "Permesso negato durante l’esecuzione."
	case strings.Contains(text, "no such file or directory"):
		return "Il comando richiede un file o una cartella assente."
	default:
		return ""
	}
}

func (event codexEvent) emitFileActivity(roots []string, emit func(ActivityUpdate)) {
	changes := event.Item.Changes
	if len(changes) == 0 {
		return
	}
	names := make([]string, 0, min(len(changes), 3))
	for _, change := range changes {
		if path := projectRelativePath(change.Path, roots); path != "" {
			names = append(names, path)
			if len(names) == 3 {
				break
			}
		}
	}
	if len(changes) == 1 {
		title := "File aggiornato"
		switch changes[0].Kind {
		case "add":
			title = "File aggiunto"
		case "delete":
			title = "File eliminato"
		}
		if len(names) == 1 {
			title += ": " + names[0]
		}
		emit(ActivityUpdate{Kind: "file", Message: title})
		return
	}
	detail := strings.Join(names, " · ")
	if detail != "" && len(names) < len(changes) {
		detail += " · …"
	}
	emit(ActivityUpdate{Kind: "file", Message: fmt.Sprintf("%d file aggiornati", len(changes)), Detail: detail})
}

func projectRelativePath(path string, roots []string) string {
	if filepath.IsAbs(path) {
		for _, root := range roots {
			if root == "" {
				continue
			}
			relative, err := filepath.Rel(root, path)
			if err == nil && filepath.IsLocal(relative) && relative != "." {
				return displayText(relative, 160)
			}
		}
		return ""
	}
	if !filepath.IsLocal(path) || filepath.Clean(path) == "." {
		return ""
	}
	return displayText(filepath.Clean(path), 160)
}
