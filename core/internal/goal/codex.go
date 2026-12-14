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
	Executable      string
	reviewGoChanges bool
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
	instructions := "Work in this worktree. Leave the changes uncommitted for review and do not push. Write progress updates and the final summary in English. Summarize what changed, why the implementation works, and the tests you actually ran."
	if runner.reviewGoChanges {
		skillPath, err := filepath.EvalSymlinks(filepath.Join(directory, reviewGoSkillPath))
		if err != nil {
			return "", codexFailure("The Review Go Changes skill is missing from this task's worktree.")
		}
		instructions += "\nUse [$" + reviewGoSkillID + "](" + skillPath + ") to complete the objective. Read " + reviewGoSkillPath + " in this worktree if needed."
	}
	cmd.Stdin = strings.NewReader(instructions + "\n\nObjective:\n" + prompt)
	stderr := &testOutput{}
	cmd.Stderr = stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		_ = stdout.Close()
		return "", fmt.Errorf("start Codex: %w", err)
	}
	stream, readErr := readCodex(stdout, directory, emit)
	if readErr != nil {
		cancel()
	}
	waitErr := cmd.Wait()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return "", codexFailure("Codex reached the run time limit.")
	}
	if readErr != nil || waitErr != nil || stream.failed || !stream.completed {
		return "", codexError(stream.diagnostic + "\n" + stderr.buffer.String())
	}
	if stream.finalMessage == "" {
		return "Codex finished. Review the diff and test results.", nil
	}
	return stream.finalMessage, nil
}

type codexFailure string

func (failure codexFailure) Error() string { return string(failure) }

func codexError(diagnostic string) error {
	text := strings.ToLower(diagnostic)
	switch {
	case strings.Contains(text, "unauthorized"), strings.Contains(text, "not logged in"), strings.Contains(text, "token refresh"), strings.Contains(text, "401"):
		return codexFailure("Sign in to Codex by running `codex login`, then try again.")
	case strings.Contains(text, "usage limit"), strings.Contains(text, "rate limit"), strings.Contains(text, "quota"), strings.Contains(text, "429"):
		return codexFailure("Codex reached a usage limit. Try again when usage is available.")
	case strings.Contains(text, "unexpected argument"), strings.Contains(text, "unrecognized subcommand"), strings.Contains(text, "invalid value"):
		return codexFailure("This version of the Codex CLI does not support Trama's options. Update the CLI and try again.")
	case strings.Contains(text, "connection"), strings.Contains(text, "disconnected"), strings.Contains(text, "network"):
		return codexFailure("Codex could not connect. Check your network connection and try again.")
	default:
		return codexFailure("Codex encountered an error. Review the diff for changes made so far.")
	}
}

type codexStream struct {
	finalMessage string
	diagnostic   string
	completed    bool
	failed       bool
	spawns       map[string]*ActivityUpdate
	subagents    map[string]*ActivityUpdate
}

type codexEvent struct {
	Type    string `json:"type"`
	Message string `json:"message"`
	Error   struct {
		Message string `json:"message"`
	} `json:"error"`
	Item struct {
		ID       string `json:"id"`
		Type     string `json:"type"`
		Text     string `json:"text"`
		Command  string `json:"command"`
		Status   string `json:"status"`
		Output   string `json:"aggregated_output"`
		ExitCode *int   `json:"exit_code"`
		codexCollaboration
		Changes []struct {
			Path string `json:"path"`
			Kind string `json:"kind"`
		} `json:"changes"`
	} `json:"item"`
}

func readCodex(input io.Reader, directory string, emit func(ActivityUpdate)) (codexStream, error) {
	reader := bufio.NewReaderSize(input, 256*1024)
	canonical, _ := filepath.EvalSymlinks(directory)
	roots := []string{directory, canonical}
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
				stream.consume(event, roots, emit)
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

func (stream *codexStream) consume(event codexEvent, roots []string, emit func(ActivityUpdate)) {
	if event.Item.Type == "collab_tool_call" {
		stream.consumeCollaboration(event, emit)
		return
	}
	switch event.Type {
	case "turn.started":
		emit(ActivityUpdate{Kind: "status", Message: "Codex started working."})
	case "turn.completed":
		stream.completed = true
	case "turn.failed":
		stream.failed = true
		stream.diagnostic = event.Error.Message
	case "error":
		stream.diagnostic = event.Message
	case "item.started":
		if event.Item.Type == "command_execution" && event.Item.ID != "" {
			emit(event.commandActivity(running))
		}
	case "item.completed":
		switch event.Item.Type {
		case "agent_message":
			if summary := displayText(event.Item.Text, 6000); summary != "" {
				stream.finalMessage = summary
				emit(ActivityUpdate{Kind: "message", Message: displayText(summary, 1200)})
			}
		case "file_change":
			event.emitFileActivity(roots, emit)
		case "command_execution":
			state := "finished"
			if event.Item.Status == "failed" || (event.Item.ExitCode != nil && *event.Item.ExitCode != 0) {
				state = "failed"
			} else if event.Item.ExitCode != nil {
				state = "succeeded"
			}
			emit(event.commandActivity(state))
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
