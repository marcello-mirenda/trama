# Trama

Trama is a macOS app for working with a local Git repository. The overview brings together project information and task history. A task starts with an objective and can produce a proposal for review and integration into its original branch.

Open **Repository → Project Files** to edit UTF-8 files up to 2 MiB. The editor preserves your text if a disk change causes a save conflict. Codex can work on a task in a temporary worktree. Trama shows activity and per-file diffs so you can accept or discard the proposal as a whole.

## Development setup

You need macOS 14 or later, the Apple command-line tools with Swift 5.9 or later, Git, and Go 1.25 or later. The build script assembles a local app bundle for your machine's architecture.

```sh
./scripts/build-app.sh
open build/Trama.app
```

In Trama, choose **Open Project** (⌘O) and select a folder inside a Git repository. On first open, Trama creates `Analysis.md` with the README overview, repository structure, likely entry points, toolchains, build and CI files, and detected tests. Later opens reload the saved Markdown. **Regenerate** replaces the report using the current worktree. **Show Markdown** reveals it in Finder. Use **Project Files** to browse or edit files and ⌘S to save.

To try a proposal, check out a branch with at least one commit and a clean worktree. Choose **New task**, select **Codex**, enter your request, and click **Start task**. You can follow the activity and stop the agent while keeping changes made so far for review. In **Tests**, you can run a command in the temporary worktree and inspect its result and log. **Accept to branch** creates a commit containing the reviewed changes on a local `trama/<id>` branch using your Git name and email. **Discard proposal** removes the worktree.

Open **Local Changes** from **Repository**, the worktree status in **Overview**, or the new-task form. Review staged, unstaged, and untracked files, then stage individual files or all changes and commit the staged files. **Stash changes** saves the current changes, including untracked files. In **Stashes**, use **Apply** from a clean worktree to restore the files and their staged state while keeping the stash.

**Repository** shows commits on the current branch and branches created for tasks, including branches already merged. Select a branch or commit to see its diff in the adjacent pane. You can copy the hash, restore a proposal branch deleted outside the app, or merge into the target branch when it is checked out and clean. If the branch has advanced since the task started, Trama checks the three-way merge before updating the worktree. When a conflict occurs, the changes stay on the proposal branch. [Git merge-tree](https://git-scm.com/docs/git-merge-tree).

Trama uses the installed Codex CLI, including the version distributed with the ChatGPT app for macOS. Run `codex login` if the CLI needs you to sign in. Set `TRAMA_CODEX_PATH` to the absolute path of another CLI executable. Codex runs in the `workspace-write` sandbox with network access and interactive approvals disabled for agent commands. Select the **Demo** agent to exercise the Git workflow locally. [Codex non-interactive mode](https://learn.chatgpt.com/docs/non-interactive-mode), [Codex sandbox configuration](https://learn.chatgpt.com/docs/config-file/config-reference).

**Create PR** in **Repository → Branches** opens an editable draft for an unmerged task branch. Trama uses the saved objective, recent progress messages, implementation summary, changed files and matching test result when available. Review the text for private information. **Push branch and create PR** pushes the reviewed commit to `origin` and opens a pull request against the original target branch. This requires a GitHub.com HTTPS or SSH origin, Git push access and GitHub CLI signed in with `gh auth login`. If PR creation fails after the push, the remote branch remains available.

**Activity** highlights Codex messages, changed files, recognized checks, and errors. Each command has one entry for its status and result when available. Expand a background command group to inspect the individual entries. Full logs for checks started from Trama are available in **Tests**.

Trama saves project analysis and task history under `~/Library/Application Support/Trama/Projects/<project-id>/`, outside the repository. History includes the objective, summary, affected files, commit, and latest test result with its log. Set `TRAMA_DATA_DIR` to use a different data directory during development.

```sh
cd core
go test ./...
```

## Skills and subagents

A **skill** is a reusable workflow. Your task objective describes the change you want. The skill describes how the agent should approach that change, including which checks to run or which work to delegate. A skill directory contains a `SKILL.md` with YAML frontmatter (`name` and `description`) and Markdown instructions. Add supporting files alongside it when the workflow refers to scripts, examples, or reference material. [Codex skills](https://learn.chatgpt.com/docs/build-skills) · [Claude Code skills](https://code.claude.com/docs/en/skills)

### Browse and edit project skills

Open **Skills** in the project sidebar. Trama groups the project's `SKILL.md` files by provider and shows the subdirectory for skills nested in the repository.

| Provider | Skill path relative to the project or a subdirectory |
| --- | --- |
| Codex | `.agents/skills/<name>/SKILL.md` |
| Claude Code | `.claude/skills/<name>/SKILL.md` |

Select a skill to view and edit its Markdown. Use **Save File** or ⌘S to write it to the working tree. The list includes tracked files and untracked files that Git does not ignore. If the file changed on disk while you were editing, Trama preserves your text when the save conflicts. The editor supports both formats. Trama uses Codex to run skill-based tasks.

![Trama Skills sidebar listing Codex and Claude Code skills, with Review Go Changes open in the Markdown editor](docs/screenshots/skills.png)

### Run a task with Review Go Changes

1. Commit the skill file and any resources it needs on the branch you want to work from. Trama starts each task in a temporary Git worktree created from that branch's current commit, so saved edits become available to new tasks after you commit them. [Review Go Changes source](.agents/skills/review-go-changes/SKILL.md)
2. With a clean working tree, open **New task**, select **Codex**, and choose **Review Go Changes** under **Skill**. This picker entry appears when the skill is committed at `.agents/skills/review-go-changes/SKILL.md` on the checked-out branch. Trama explicitly invokes that copy in the task worktree and records the selection in task history.
3. Enter the change you want, such as “Preserve the previous configuration if a reload fails and add a regression test,” then click **Start task**.

![New task form with Codex, Review Go Changes, and an example objective about reloading configuration](docs/screenshots/new-task-skill.png)

**Review Go Changes** is the current picker entry. For another skill that Codex can discover from the task worktree, mention `$skill-name` in the objective. With **None**, Codex can still choose an available skill based on its description. [Codex skill invocation](https://learn.chatgpt.com/docs/build-skills#how-chatgpt-and-codex-use-skills)

### What the subagents do

Codex is the coordinator for this task. It implements the change, then asks two subagents to review the same diff against `HEAD`, including relevant new files. It starts both reviews before waiting for their results. [Codex subagents](https://learn.chatgpt.com/docs/agent-configuration/subagents)

- **Correctness reviewer** traces affected callers and reports concrete regressions with file references.
- **Test coverage reviewer** compares the changed behavior with existing tests and reports specific missing regression cases.

The reviewers inspect the task's worktree and return findings. Their review-only role comes from the skill instructions. The task sandbox governs tool permissions. Codex checks their findings, addresses issues within the objective, runs the relevant Go tests, and notes any unfinished reviews in its summary. The whole task produces one proposal for you to review in **Diff**.

**Activity** shows reviewer names and states as Codex reports them. A reviewer appears **In progress** after it starts. Its reported outcome then updates that row. **Result unavailable** means the run ended before Trama received a final status for that reviewer. Read **Summary** for the coordinator's findings and the checks it ran. Use **Tests** to run a verification command against the proposed diff. If you click **Stop**, Trama stops the task and keeps the changes made so far available for review.

![Task activity with the correctness reviewer marked Succeeded and the test coverage reviewer still In progress](docs/screenshots/multiagent-activity.png)

When writing a skill that delegates, give each subagent a focused question, the files or diff to inspect, and the evidence to return. State which agent may edit files and when the coordinator should wait, verify the findings, and run tests. If a limited task needs its own skill, include that skill's path in the assignment so the subagent can read its instructions in the worktree.

## Project structure

| Path | Responsibility |
| --- | --- |
| `core/cmd/tramad` | Child process, handshake, and HTTP listener on an ephemeral port at `127.0.0.1` |
| `core/internal/api` | JSON API authenticated with a per-launch random token |
| `core/internal/repository` | Project files, worktrees, diffs, and Git integration |
| `core/internal/analysis` | Generating and loading the local Markdown analysis |
| `core/internal/goal` | Tasks, Codex adapter, demo agent, archive, and verification |
| `macos/Sources/Trama` | SwiftUI app, open document, process management, and HTTP client |

The app sends the token to `tramad` through a pipe and reads the port from stdout. Open or reload a project with `POST /v1/projects/open` or `GET /v1/projects/{id}` and regenerate its Markdown with `POST /v1/projects/{id}/analysis`. Access project files with `GET` or `PUT /v1/projects/{id}/files?path=…`. The `PUT` requires the version of the content you read and returns `409` if the file changed. The file tree includes tracked regular files and untracked regular files that Git does not ignore.

The proposal workflow uses `GET /v1/agents`, `POST /v1/goals`, `GET /v1/goals/{id}/diff`, and `POST /v1/goals/{id}/cancel`, `/verify`, `/accept`, or `/discard`. The UI collects updates while Codex runs and archives them with the task. The Go service allows one open task per repository and creates its temporary worktree with a detached HEAD. On acceptance, it reconstructs the reviewed tree and atomically creates the branch and a Git ref to the exact commit. Proposal diff and merge actions are available under `/v1/projects/{id}/proposals/{proposal}`. Test results are tied to the tree that was actually tested. On normal shutdown, the service removes open worktrees and records their tasks as interrupted. [Git worktree](https://git-scm.com/docs/git-worktree), [Git update-ref](https://git-scm.com/docs/git-update-ref).

For project-specific skill options, use `GET /v1/agents?projectId=<id>` and read the selected agent's `skills` list. Include its `skillId` in `POST /v1/goals` to select a skill explicitly. The `skillId` is also present in the task response and history when a skill was selected in Trama.

## MVP design notes

- **Acceptance and merge are separate operations.** Tests compare the proposal branch tree to the reviewed tree and verify that acceptance preserves `HEAD` and the checked-out files. They also cover merging several proposals from the same commit and stopping a merge when changes conflict.
- **Activity and review have separate sources.** Normalized events describe the agent's activity. The review diff comes from the worktree relative to its base, including when the agent reports an error. A task enters review with an outcome of `completed`, `interrupted`, or `failed`, and partial changes remain available. A future SQLite and SSE implementation can persist events before publishing them and use a monotonic cursor for resuming the stream.
- **Permissions and cancellation are part of the adapter contract.** Codex and Claude Code both document non-interactive modes and structured output. Each task works in a separate Git worktree. Each CLI needs verification of its access rules, launch from Finder, and child process termination. The verification command is tied to the reviewed proposal, so changes to the diff invalidate its result. [Codex](https://learn.chatgpt.com/docs/non-interactive-mode), [Claude Code](https://code.claude.com/docs/en/headless), [Claude Code permissions](https://code.claude.com/docs/en/permissions).

Claude Code support and signed distribution are planned for later phases.
