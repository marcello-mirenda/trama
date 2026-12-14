# Trama

Trama is a macOS app for managing tasks on a software project, assigning them to coding agents, and integrating the changes you approve. Each task keeps the original request, the agent’s activity, and the test results together, so you can see what was done and which checks ran.

## A task in Trama

> Preserve the previous configuration if a reload fails and add a regression test.

1. **Assign the work.** Open your Git project with a clean working tree, create a **New task**, and choose **Codex** or **Claude Code**. The agent implements the change in a separate checkout.
2. **Review the result.** Follow **Activity**, inspect the diff, and run tests. For a Go task in Codex, the **Review Go Changes** skill asks two subagents to check correctness and test coverage in parallel.
3. **Choose how it lands.** Accept the proposal onto a local branch, then merge it in Trama or open a pull request. You can also discard the proposal.

| Assign a task to Codex | Follow the implementation and review |
| --- | --- |
| [![New task form with Codex and Review Go Changes selected](docs/screenshots/new-task-skill.png)](docs/screenshots/new-task-skill.png) | [![Task activity with two reviewers and their current status](docs/screenshots/multiagent-activity.png)](docs/screenshots/multiagent-activity.png) |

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
