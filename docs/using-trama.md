# Using Trama

Choose **View → Theme → Light** or **Black** to change the app and editor together. Trama starts in Black and remembers your choice across launches.

## Open a project

Choose **Open Project** (⌘O) and select a folder inside a local Git repository. The overview shows the project analysis and recent tasks. On the first open, Trama writes an `Analysis.md` with the README overview, repository structure, likely entry points, toolchains, build and CI files, and detected tests. Subsequent visits load that report. Use **Regenerate** to update it from the current working tree or **Show Markdown** to reveal the file in Finder.

**Run and test locally** shows the currently detected setup, startup command, local URL and test command. Trama checks the current project on refresh, including after merging changes. Regenerating the Markdown also documents these commands in `Analysis.md`.

To start a project from scratch, choose **New Project** (⌘N) and select or create an empty folder. Trama runs `git init` and creates an empty initial commit using your Git identity so you can start a task immediately. If Git cannot create the commit, configure your Git name and email and use **Local Changes** to create the first commit.

## Start and review a task

1. Check out a branch with at least one commit and a clean working tree. Open **New task**, choose **Codex** or **Claude Code**, enter the change you want, and click **Start task**. Choose **Demo** to try the review workflow with a local demo task. [Codex setup](development.md#codex-setup) · [Claude Code setup](development.md#claude-code-setup)
2. Follow messages, file changes, checks, and errors in **Activity**. Expand a command group to inspect the individual entries. Use **Stop** to interrupt the task and review the changes made so far. Use **Restart** to continue the objective in the same worktree, including the previous review feedback.
3. Inspect **Diff** and use **Tests** to run a command in the temporary checkout. Trama suggests the test command from the reviewed files, including new test scripts introduced by the task. You can edit the command. Trama saves the result and its log for the version of the diff you tested.
4. In **Diff**, use the comment button next to a line or block to save a draft. In **Comments**, review, edit, or remove your drafts. Choose **Request changes** to send them with any general feedback and continue with the same agent in the same checkout. In the next review, mark each addressed comment as resolved. Review history keeps the feedback you sent. Run tests again after each revision.
5. In **Preview**, choose **Prepare preview**, then **Launch app** or **Open in browser**. Trama detects the recipe from the reviewed revision and prepares it in a fresh copy of those files. For other web servers, enter a **Custom server command** and its local HTTP URL. Use **Stop preview** to shut down a running web preview. Only run trusted projects because the displayed command can execute project code.
6. Choose **Accept to branch** to commit the reviewed changes onto a local `trama/<id>` branch using your Git name and email. Choose **Discard proposal** to remove the temporary checkout and its changes. Both actions delete the preview, as do rebuilding, requesting changes and quitting Trama.

To clarify the objective before work begins, enable **Brainstorm** in **New task** and choose **Generate questions**. Codex or Claude Code can ask up to five questions. Answer the ones that help, then choose **Start task**. Trama passes your answers to the agent and keeps them in the task history. Demo shows a sample question.

For Claude Code tasks, **Activity** shows replies as they arrive, along with file reads, searches, and other tool activity. The status shows how long it has been since the last update, including while Trama waits for a response.

Trama recognizes static HTML sites, Node.js build scripts (npm, pnpm, Yarn and Bun), Vite, Next.js and Nuxt development servers, Go HTTP servers with a known local address, Django projects, and `scripts/build-app.sh` for macOS apps. When supported by the server, Trama selects a separate loopback port for each task. For example, a Go webapp exposing `-addr` is started with `go run . -addr 127.0.0.1:$TRAMA_PORT` and tested with `go test ./...`. The preview server stays running while you try the feature and stops when the preview is stopped, replaced, or the task leaves review. App previews launch in a separate instance. Quit a launched app before replacing its build.

You can close the activity window while an agent works and choose **New task** to start another agent in a separate worktree of the same project. The **Tasks** page updates all running tasks. Select one to stop, restart, or open its review. Each task displays its worktree path and base commit. Trama highlights files shared by proposals in review or awaiting merge. Open worktrees are available for the current app session.

The **Tasks** page keeps a history of each objective, its summary, affected files, activity, and the latest test result when available. Choose **Review Go Changes** with **Codex** to add two review passes to a Go task, or select a committed project skill with **Claude Code**. [Skills and subagents](skills.md)

## Edit and manage repository files

Open **Repository → Project Files** to edit UTF-8 files up to 2 MiB. Save with ⌘S. If the file changed on disk while you were editing, Trama preserves your text when the save conflicts.

Open **Local Changes** from **Repository**, the worktree status in **Overview**, or the new-task form. Inspect staged, unstaged, and untracked files, stage individual files or all changes, and commit the staged changes. **Stash changes** saves the current changes, including untracked files. In **Stashes**, use **Apply** from a clean working tree to restore the files and their staged state while keeping the stash.

## Merge a proposal

**Repository** shows commits on the current branch and branches created from tasks, including ones already merged. Select a commit or branch to inspect its diff. You can copy a commit hash and restore a proposal branch deleted outside the app.

To merge a proposal, check out its target branch with a clean working tree and select the proposal in **Branches**. If the target has advanced since the task started, Trama checks the three-way merge first. If it finds a conflict, the proposed changes stay on the proposal branch. [Git merge-tree](https://git-scm.com/docs/git-merge-tree)

## Open a pull request

Use **Create PR** in **Repository → Branches** for an unmerged proposal. Trama prepares an editable draft from the task objective, recent activity, summary, changed files, and the matching test result when available. Review the draft for private information before publishing it.

**Push branch and create PR** pushes the reviewed commit to `origin` and opens a pull request against the original target branch. This requires a GitHub.com HTTPS or SSH origin, push access, and GitHub CLI signed in with `gh auth login`. If PR creation fails after the push, the remote branch remains available.

[Back to Trama](../README.md)
