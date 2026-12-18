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
| Materialize approved report items | `POST /v1/projects/{id}/tasks/{task}/follow-ups` |
| Edit, discard, or restore a planned task | `PUT` or `DELETE /v1/projects/{id}/tasks/{task}/draft`, or `POST /v1/projects/{id}/tasks/{task}/draft/restore` |
| Regenerate the project analysis | `POST /v1/projects/{id}/analysis` |
| Read or save a project file | `GET` or `PUT /v1/projects/{id}/files?path=…` |
| List available agents and project skill options | `GET /v1/agents?projectId=<id>` |
| Start a task | `POST /v1/goals` |
| Inspect the proposal | `GET /v1/goals/{id}/diff` |
| Continue the task or build a local preview | POST /v1/goals/{id}/revise with revision and feedback, or POST /v1/goals/{id}/preview with revision |
| Stop a running preview | `DELETE /v1/goals/{id}/preview` |
| Stop, restart, test, accept, or discard a task | `POST /v1/goals/{id}/cancel`, `/restart`, `/verify`, `/accept`, or `/discard` |
| Read or save a project's verification profile | `GET` or `PUT /v1/projects/{id}/verification-profile` |
| Read or save a project's execution profile | `GET` or `PUT /v1/projects/{id}/execution-profile` |
| Run all configured checks or one check | `POST /v1/goals/{id}/verify-profile` with `revision` and an optional `checkId` |
| Save or remove a review comment | `PUT` or `DELETE /v1/goals/{id}/comments/{comment}` |
| Inspect a proposal branch | `GET /v1/projects/{id}/proposals/{proposal}/diff` |
| Merge or restore a proposal branch | `POST /v1/projects/{id}/proposals/{proposal}/merge` or `/restore` |
| Prepare or create a pull request | `GET` or `POST /v1/projects/{id}/proposals/{proposal}/pull-request` |

Project snapshots list tracked regular files and untracked regular files that Git does not ignore. A file `PUT` requires the version read from disk and returns `409` if the content changed. For project skill options, read the selected agent's `skills` list. Include its `skillId` in `POST /v1/goals` to select a skill explicitly. The task response and history carry that ID when a skill was selected in Trama.

Task and brainstorm requests accept a `kind` of `development`, `analysis`, `review` or `planning`. Omitted kinds and older archives use `development`. A report task may be followed by a new task whose start request specifies the approved task's `sourceTaskId`.

Project snapshots and task reviews include `localCommands` with detected setup, run, URL and test instructions. A task's commands are detected from its reviewed Git tree. A web preview runs in an exported copy of that revision, with a managed process and a loopback HTTP address. A preview request can also include a custom `command` and `url` for a foreground local server.

## Task lifecycle

The Go service supports concurrent tasks in a repository. Each task has its own detached worktree at the target branch's current commit, agent process and review state. Project snapshots list tasks by ID. The daemon collects normalized activity events while the agent runs and archives them with the task. The proposal diff comes from the worktree relative to its base. A task enters review with an outcome of `completed`, `interrupted`, or `failed`, with any partial changes available in the diff. Restarting a task in review starts a new invocation of the same agent in its existing worktree, preserving partial changes, clarification answers, feedback and activity. Profile check results retain their original revision, while the custom test and preview are reset. [Git worktree](https://git-scm.com/docs/git-worktree)

Open tasks use worktrees in Trama's project data folder. During shutdown, the service stops agent processes and previews and keeps their worktrees and archives. Opening a project validates each saved worktree registration and reconstructs its latest review, including comments and test results. Interrupted runs wait for an explicit restart. An exclusive file lock prevents a second daemon from attaching while a worktree is still in use. If a checkout is missing, its last saved diff and history remain available.

Accepting a proposal reconstructs the reviewed tree and atomically creates a local branch and a Git ref to the exact commit. Merging is a separate operation. Tests compare the proposal branch with the reviewed tree, check that acceptance preserves `HEAD` and the checked-out files, and cover sequential proposals and merge conflicts. Verification results are tied to the tree that was tested. Any change to the diff invalidates that result. [Git update-ref](https://git-scm.com/docs/git-update-ref)

For Analysis, Review and Planning, the agent writes a JSON artifact with Markdown and structured follow-up items to its private worktree. Trama validates the artifact from the reviewed Git tree and exposes it in the diff response and task detail. The accept endpoint requires the exact reviewed revision and archives the result before removing the worktree. Additional changes prevent approval. Report approval does not create a branch, and development verification and preview endpoints are unavailable for these tasks.

Approved report archives are the source of truth for the project document library. Trama materializes their Markdown in the project's data directory under `Documents` and reconstructs a missing file from the saved result. Follow-up creation uses stable per-report item IDs, making retries idempotent. Planned tasks persist in the existing task archive with their source item, editable objective, agent configuration and prerequisite IDs. Starting a draft using `draftId` in the start request preserves its ID. Prerequisite development proposals must be merged and included in the exact starting commit; prerequisite document tasks must be approved. The plan can be prepared and persisted before any agent is started.

Verification profiles are stored per project. The background runner executes an ordered snapshot of the saved commands in the reviewed worktree. It archives the latest result for each check and revision and checks the tree before and after each command. A changed tree interrupts the remaining checks and keeps the original revision on the recorded results. The task archive also records revisions for which automatic verification has been scheduled, preventing duplicate runs after reopening or a crash.

Execution profiles are stored per project in Trama's data directory. Each provider has primary and subagent model and reasoning settings. Codex also has overrides for the two reviewers of Review Go Changes. An optional `execution` object on the start-task or brainstorm request replaces the project defaults for that invocation. Task history records the resolved configuration for restarts and review rounds, including after daemon recovery. Codex receives inline configuration overrides and temporary TOML role files. Claude Code receives command-line model and effort settings and subagent environment variables. Activity records distinguish reported models from requested models when the CLI provides that information.

## Adapter behavior and future work

Sandbox rules, launch from Finder, and child process termination are part of the adapter contract. Codex and Claude Code stream JSON activity records into the same task history. Trama computes the reviewed changes from Git for both runners. Signed distribution is planned. [Codex CLI](https://learn.chatgpt.com/docs/non-interactive-mode) · [Claude Code headless mode](https://code.claude.com/docs/en/headless) · [Claude Code permissions](https://code.claude.com/docs/en/permissions)

A future SQLite and SSE implementation could persist activity before publishing it and use a monotonic cursor for resuming the stream.

[Back to Trama](../README.md)
