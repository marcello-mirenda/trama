# Development and configuration

## Build and run

Use macOS 14 or later with the Apple command-line tools, Swift 5.9 or later, Git, and Go 1.25 or later. Run the build script from the repository root. It assembles `Trama.app` for your machine's architecture.

```sh
./scripts/build-app.sh
open build/Trama.app
```

Choose **Open Project** to load a local Git repository. [Using Trama](using-trama.md#open-a-project)

## Codex setup

Trama uses the installed Codex CLI, including the version distributed with the ChatGPT app for macOS. Run `codex login` if the CLI needs you to sign in. Set `TRAMA_CODEX_PATH` to an absolute executable path to choose a different installation. Trama runs Codex in `workspace-write` mode and disables network access and interactive approvals for agent commands. [Codex non-interactive mode](https://learn.chatgpt.com/docs/non-interactive-mode) · [Codex sandbox configuration](https://learn.chatgpt.com/docs/config-file/config-reference)

## Claude Code setup

Install Claude Code and run `claude auth login`, then select **Claude Code** in **New task**. Trama looks for `claude` on `PATH` and in common install locations, including `~/.local/bin/claude`. Set `TRAMA_CLAUDE_PATH` to an absolute executable path to choose a different installation. Use a current CLI that supports `--restricted`. [Claude Code CLI reference](https://code.claude.com/docs/en/cli-reference)

Trama runs Claude Code in restricted print mode with structured activity events and a Bash sandbox. The session denies interactive approval requests and requires the sandbox to be available. It uses the worktree and a temporary directory for task edits and protects the repository’s shared Git metadata. The CLI uses local credentials and retains any applicable organization policy. [Headless mode](https://code.claude.com/docs/en/headless) · [Bash sandboxing](https://code.claude.com/docs/en/sandbox-reference)

## Local data

Trama stores project analysis and task history outside the repository at `~/Library/Application Support/Trama/Projects/<project-id>/`. Saved tasks include the objective, summary, affected files, commit when available, and the latest test result and log. Set `TRAMA_DATA_DIR` to use a different data directory during development.

## Run the Go tests

```sh
cd core
go test ./...
```

[Back to Trama](../README.md)
