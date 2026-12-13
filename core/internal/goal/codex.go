package goal

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
)

var ErrCodexUnavailable = errors.New("Codex CLI unavailable")

type CodexRunner struct {
	Executable string
}

func resolveCodex() (CodexRunner, error) {
	if override := os.Getenv("TRAMA_CODEX_PATH"); override != "" {
		if filepath.IsAbs(override) {
			if executable, err := exec.LookPath(override); err == nil {
				return CodexRunner{Executable: executable}, nil
			}
		}
		return CodexRunner{}, ErrCodexUnavailable
	}
	if executable, err := exec.LookPath("codex"); err == nil {
		return CodexRunner{Executable: executable}, nil
	}
	const embedded = "ChatGPT.app/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS/codex"
	candidates := []string{"/opt/homebrew/bin/codex", "/usr/local/bin/codex", filepath.Join("/Applications", embedded)}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates, filepath.Join(home, ".local/bin/codex"), filepath.Join(home, "Applications", embedded))
	}
	for _, candidate := range candidates {
		if executable, err := exec.LookPath(candidate); err == nil {
			return CodexRunner{Executable: executable}, nil
		}
	}
	return CodexRunner{}, ErrCodexUnavailable
}

func (runner CodexRunner) Run(ctx context.Context, directory, prompt string, emit func(ActivityUpdate)) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	scratch, err := os.MkdirTemp(filepath.Dir(directory), "codex-temp-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(scratch)
	cmd := localCommand(ctx, runner.Executable,
		"--ask-for-approval", "never",
		"-c", "sandbox_workspace_write.network_access=false",
		"-c", "sandbox_workspace_write.exclude_slash_tmp=true",
		"-c", "sandbox_workspace_write.exclude_tmpdir_env_var=true",
		"-c", "sandbox_workspace_write.writable_roots=["+strconv.Quote(scratch)+"]",
		"exec", "--sandbox", "workspace-write", "--ignore-user-config", "--ephemeral", "--color", "never", "--json", "--cd", directory, "-")
	cmd.Dir = directory
	cmd.Env = append(cmd.Environ(), "TMPDIR="+scratch)
	cmd.Stdin = strings.NewReader("Lavora in questa copia di lavoro. Lascia le modifiche sul disco senza creare commit o fare push: Trama le mostrerà in revisione. Riassumi le modifiche e i test effettivamente eseguiti.\n\nObiettivo:\n" + prompt)
	stderr := &testOutput{}
	cmd.Stderr = stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		_ = stdout.Close()
		return "", fmt.Errorf("avvio di Codex: %w", err)
	}
	stream, readErr := readCodex(stdout, emit)
	if readErr != nil {
		cancel()
	}
	waitErr := cmd.Wait()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return "", codexFailure("Codex ha raggiunto il limite di tempo dell’esecuzione.")
	}
	if readErr != nil || waitErr != nil || stream.failed || !stream.completed {
		return "", codexError(stream.diagnostic + "\n" + stderr.buffer.String())
	}
	if stream.finalMessage == "" {
		return "Codex ha terminato. Controlla il diff e i test nella revisione.", nil
	}
	return stream.finalMessage, nil
}

type codexFailure string

func (failure codexFailure) Error() string { return string(failure) }

func codexError(diagnostic string) error {
	text := strings.ToLower(diagnostic)
	switch {
	case strings.Contains(text, "unauthorized"), strings.Contains(text, "not logged in"), strings.Contains(text, "token refresh"), strings.Contains(text, "401"):
		return codexFailure("La sessione Codex richiede un nuovo accesso. Esegui `codex login` e riprova.")
	case strings.Contains(text, "usage limit"), strings.Contains(text, "rate limit"), strings.Contains(text, "quota"), strings.Contains(text, "429"):
		return codexFailure("Codex ha segnalato un limite di utilizzo. Riprova quando il servizio sarà disponibile.")
	case strings.Contains(text, "unexpected argument"), strings.Contains(text, "unrecognized subcommand"), strings.Contains(text, "invalid value"):
		return codexFailure("La CLI di Codex non supporta le opzioni richieste da Trama. Aggiorna la CLI e riprova.")
	case strings.Contains(text, "connection"), strings.Contains(text, "disconnected"), strings.Contains(text, "network"):
		return codexFailure("Codex non è riuscito a completare la connessione. Controlla la rete e riprova.")
	default:
		return codexFailure("Codex ha terminato con un errore. Puoi controllare nel diff le modifiche già prodotte.")
	}
}

type codexStream struct {
	finalMessage string
	diagnostic   string
	completed    bool
	failed       bool
}

type codexEvent struct {
	Type    string `json:"type"`
	Message string `json:"message"`
	Error   struct {
		Message string `json:"message"`
	} `json:"error"`
	Item struct {
		Type     string `json:"type"`
		Text     string `json:"text"`
		ExitCode *int   `json:"exit_code"`
		Changes  []struct {
			Path string `json:"path"`
		} `json:"changes"`
	} `json:"item"`
}

func readCodex(input io.Reader, emit func(ActivityUpdate)) (codexStream, error) {
	reader := bufio.NewReaderSize(input, 256*1024)
	var stream codexStream
	skipping := false
	for {
		line, err := reader.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			skipping = true
			continue
		}
		if !skipping && len(line) > 0 {
			var event codexEvent
			if json.Unmarshal(line, &event) == nil {
				stream.consume(event, emit)
			}
		}
		skipping = false
		if errors.Is(err, io.EOF) {
			return stream, nil
		}
		if err != nil {
			return stream, err
		}
	}
}

func (stream *codexStream) consume(event codexEvent, emit func(ActivityUpdate)) {
	switch event.Type {
	case "turn.started":
		emit(ActivityUpdate{Kind: "status", Message: "Codex ha iniziato a lavorare."})
	case "turn.completed":
		stream.completed = true
	case "turn.failed":
		stream.failed = true
		stream.diagnostic = event.Error.Message
	case "error":
		stream.diagnostic = event.Message
	case "item.started":
		if event.Item.Type == "command_execution" {
			emit(ActivityUpdate{Kind: "command", Message: "Codex sta eseguendo un comando."})
		}
	case "item.completed":
		switch event.Item.Type {
		case "agent_message":
			if summary := displayText(event.Item.Text, 6000); summary != "" {
				stream.finalMessage = summary
				emit(ActivityUpdate{Kind: "message", Message: displayText(summary, 1200)})
			}
		case "file_change":
			if count := len(event.Item.Changes); count == 1 {
				path := displayText(event.Item.Changes[0].Path, 240)
				if path != "" {
					emit(ActivityUpdate{Kind: "file", Message: "File aggiornato: " + path})
				}
			} else if count > 1 {
				emit(ActivityUpdate{Kind: "file", Message: fmt.Sprintf("Codex ha aggiornato %d file.", count)})
			}
		case "command_execution":
			if event.Item.ExitCode != nil {
				emit(ActivityUpdate{Kind: "command", Message: fmt.Sprintf("Comando terminato con codice %d.", *event.Item.ExitCode)})
			}
		}
	}
}

func displayText(value string, limit int) string {
	value = strings.TrimSpace(strings.Map(func(char rune) rune {
		if unicode.IsControl(char) && char != '\n' && char != '\t' {
			return -1
		}
		return char
	}, value))
	chars := []rune(value)
	if len(chars) > limit {
		return string(chars[:limit]) + "…"
	}
	return value
}
