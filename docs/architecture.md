# Architecture and local API

## Project structure

| Path | Responsibility |
| --- | --- |
| `core/cmd/tramad` | Daemon startup, handshake, and loopback HTTP listener |
| `core/internal/api` | JSON API and per-launch authentication |
| `core/internal/repository` | Project files, worktrees, diffs, and Git integration |
| `core/internal/analysis` | Generating and loading the project analysis Markdown |
| `core/internal/goal` | Task lifecycle, Codex, Claude Code and Demo adapters, history, and verification |
| `macos/Sources/Trama` | SwiftUI app, file editor, daemon management, and HTTP client |

## Daemon and API

The app starts `tramad` and sends a per-launch random token over a pipe. The daemon listens on an ephemeral port at `127.0.0.1` and reports the port on stdout. The app uses the token to authenticate local HTTP requests.

| Operation | Endpoint |
| --- | --- |
| Open a repository | `POST /v1/projects/open` |
| Create a Git project in an empty folder | `POST /v1/projects/create` |
| Read a project snapshot | `GET /v1/projects/{id}` |
| Regenerate the project analysis | `POST /v1/projects/{id}/analysis` |
| Read or save a project file | `GET` or `PUT /v1/projects/{id}/files?path=…` |
| List available agents and project skill options | `GET /v1/agents?projectId=<id>` |
| Start a task | `POST /v1/goals` |
| Inspect the proposal | `GET /v1/goals/{id}/diff` |
| Continue the task or build a local preview | POST /v1/goals/{id}/revise with revision and feedback, or POST /v1/goals/{id}/preview with revision |
| Stop a running preview | `DELETE /v1/goals/{id}/preview` |
| Stop, restart, test, accept, or discard a task | `POST /v1/goals/{id}/cancel`, `/restart`, `/verify`, `/accept`, or `/discard` |
| Inspect a proposal branch | `GET /v1/projects/{id}/proposals/{proposal}/diff` |
| Merge or restore a proposal branch | `POST /v1/projects/{id}/proposals/{proposal}/merge` or `/restore` |
| Prepare or create a pull request | `GET` or `POST /v1/projects/{id}/proposals/{proposal}/pull-request` |

Project snapshots list tracked regular files and untracked regular files that Git does not ignore. A file `PUT` requires the version read from disk and returns `409` if the content changed. For project skill options, read the selected agent's `skills` list. Include its `skillId` in `POST /v1/goals` to select a skill explicitly. The task response and history carry that ID when a skill was selected in Trama.

Project snapshots and task reviews include `localCommands` with detected setup, run, URL and test instructions. A task's commands are detected from its reviewed Git tree. A web preview runs in an exported copy of that revision, with a managed process and a loopback HTTP address. A preview request can also include a custom `command` and `url` for a foreground local server.

## Task lifecycle

The Go service supports concurrent tasks in a repository. Each task has its own detached worktree at the target branch's current commit, agent process and review state. Project snapshots list tasks by ID. The daemon collects normalized activity events while the agent runs and archives them with the task. The proposal diff comes from the worktree relative to its base. A task enters review with an outcome of `completed`, `interrupted`, or `failed`, with any partial changes available in the diff. Restarting a task in review starts a new invocation of the same agent in its existing worktree, preserving partial changes, clarification answers, feedback and activity. Prior review, test and preview results are invalidated. During normal shutdown, the service removes open worktrees and records their tasks as interrupted. [Git worktree](https://git-scm.com/docs/git-worktree)

Accepting a proposal reconstructs the reviewed tree and atomically creates a local branch and a Git ref to the exact commit. Merging is a separate operation. Tests compare the proposal branch with the reviewed tree, check that acceptance preserves `HEAD` and the checked-out files, and cover sequential proposals and merge conflicts. Verification results are tied to the tree that was tested. Any change to the diff invalidates that result. [Git update-ref](https://git-scm.com/docs/git-update-ref)

## Adapter behavior and future work

Sandbox rules, launch from Finder, and child process termination are part of the adapter contract. Codex and Claude Code stream JSON activity records into the same task history. Trama computes the reviewed changes from Git for both runners. Signed distribution is planned. [Codex CLI](https://learn.chatgpt.com/docs/non-interactive-mode) · [Claude Code headless mode](https://code.claude.com/docs/en/headless) · [Claude Code permissions](https://code.claude.com/docs/en/permissions)

A future SQLite and SSE implementation could persist activity before publishing it and use a monotonic cursor for resuming the stream.

[Back to Trama](../README.md)
