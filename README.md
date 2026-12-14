# <img src="docs/trama-icon.png" width="36" height="36" alt=""> Trama

Trama is a native macOS app for assigning coding tasks to Codex or Claude Code and reviewing their changes in Git. Each task keeps its objective, brainstorm answers, agent activity, review feedback, and test results together.

## A task in Trama

> Preserve the previous configuration if a reload fails and add a regression test.

1. **Define the task.** Open a Git project with a clean working tree and choose an agent in **New task**. Enable **Brainstorm** to let the agent ask up to five questions before it starts. The answers give the agent context for the work in its own Git worktree.
2. **Review and try the changes.** Follow **Activity**, inspect **Diff**, and run **Tests** for the current revision. Use **Preview** to launch a supported macOS build in a separate instance or open a compatible web build on a local address. [Supported preview recipes](docs/using-trama.md#start-and-review-a-task)
3. **Iterate or integrate.** Choose **Request changes** to continue with the same agent in the same worktree. When the proposal is ready, use **Accept to branch**, then merge it in Trama or open a pull request. You can also discard the proposal.

| Set up a task with Brainstorm | Try the reviewed revision locally |
| --- | --- |
| [![New task form with Codex, Review Go Changes, and Brainstorm enabled](docs/screenshots/new-task-skill.png)](docs/screenshots/new-task-skill.png) | [![Task review with the Preview tab open and a web preview ready to open in the browser](docs/screenshots/task-preview.png)](docs/screenshots/task-preview.png) |

Use the **Skills** sidebar to create, edit, or delete project skills for Codex and Claude Code. The **Review Go Changes** skill asks two Codex subagents to check correctness and test coverage in parallel. [Skills and subagents](docs/skills.md)

Switch the app and editor between **Light** and **Black** under **View → Theme**. Trama remembers your choice.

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
