# <img src="docs/trama-icon.png" width="36" height="36" alt=""> Trama

Trama is a native macOS app for assigning development, analysis, review, and planning tasks to Codex or Claude Code. Each task keeps its objective, brainstorm answers, agent activity, review feedback, and results together.

## A task in Trama

> Preserve the previous configuration if a reload fails and add a regression test.

1. **Define the task.** Open a Git project with a clean working tree, choose **Development** and an agent in **New task**. Enable **Brainstorm** to let the agent ask up to five questions before it starts. The answers give the agent context for the work in its own Git worktree.
2. **Review and try the changes.** Follow **Activity**, inspect **Diff**, and run **Tests** for the current revision. Use **Preview** to launch a supported macOS build in a separate instance or open a compatible web build on a local address. [Supported preview recipes](docs/using-trama.md#start-and-review-a-task)
3. **Iterate or integrate.** Choose **Request changes** to continue with the same agent in the same worktree. When the proposal is ready, use **Accept to branch**, then merge it in Trama or open a pull request. You can also discard the proposal.

Choose **Analysis**, **Review**, or **Planning** to produce a report, findings, or a plan. Approved Markdown results appear in **Documents**. Convert findings or entire plans into persistent follow-up tasks with prerequisites, and start ready tasks from **Tasks**. [Task types](docs/using-trama.md#analysis-review-and-planning-tasks)

Use the **Skills** sidebar to create, edit, or delete project skills for Codex and Claude Code. The **Review Go Changes** skill asks two Codex subagents to check correctness and test coverage in parallel. [Skills and subagents](docs/skills.md)

Switch the app and editor between **Light** and **Black** under **View → Theme**. Trama remembers your choice.

## Screenshots

The screenshots show **Config Lab**, a demo Git project with a small Go configuration loader and a web status page.

| Overview | Tasks |
| --- | --- |
| [![Config Lab overview with project analysis and a task in review](docs/screenshots/overview.png)](docs/screenshots/overview.png) | [![Project task history with the current proposal and earlier tasks](docs/screenshots/tasks.png)](docs/screenshots/tasks.png) |

| Skills | Repository |
| --- | --- |
| [![Codex and Claude Code skills with Review Go Changes open in the editor](docs/screenshots/skills.png)](docs/screenshots/skills.png) | [![Task branches with the deployment checklist branch and its diff selected](docs/screenshots/repository.png)](docs/screenshots/repository.png) |

<details>
<summary>Task setup and review</summary>

| New task | Brainstorm |
| --- | --- |
| [![New task form with Codex, Review Go Changes, and Brainstorm enabled](docs/screenshots/new-task-skill.png)](docs/screenshots/new-task-skill.png) | [![Brainstorm questions about configuration reload behavior](docs/screenshots/brainstorm.png)](docs/screenshots/brainstorm.png) |

| Activity | Summary |
| --- | --- |
| [![Codex activity with file changes and two reviewers showing their status](docs/screenshots/multiagent-activity.png)](docs/screenshots/multiagent-activity.png) | [![Task review summary with the objective, result, and changed files](docs/screenshots/review-summary.png)](docs/screenshots/review-summary.png) |

| Diff | Tests |
| --- | --- |
| [![Review diff showing that a failed reload returns the current configuration](docs/screenshots/review-diff.png)](docs/screenshots/review-diff.png) | [![Tests tab showing a passing Go regression test for the reviewed revision](docs/screenshots/review-tests.png)](docs/screenshots/review-tests.png) |

| Preview |
| --- |
| [![Preview tab with the Config Lab site ready to open in the browser](docs/screenshots/task-preview.png)](docs/screenshots/task-preview.png) |

</details>

<details>
<summary>Project files and local changes</summary>

| Project Files | Local Changes |
| --- | --- |
| [![Project file tree with config.go open in the editor](docs/screenshots/project-files.png)](docs/screenshots/project-files.png) | [![Local Changes showing a staged README edit and an untracked notes file](docs/screenshots/local-changes.png)](docs/screenshots/local-changes.png) |

</details>

## Try it

On macOS 14 or later, build and open the app after installing the prerequisites. [Build requirements and agent setup](docs/development.md#build-and-run)

```sh
./scripts/build-app.sh
open build/Trama.app
```

## Guides

- [Using Trama](docs/using-trama.md)
- [Skills and subagents](docs/skills.md)
- [Development and configuration](docs/development.md)
- [Architecture and local API](docs/architecture.md)
