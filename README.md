# Trama

Trama lets you give Codex a coding task and review the result as a Git diff on your Mac. Codex works in a separate checkout, so you can inspect and test the proposal before it reaches your branch.

## How it works

1. Open a local Git repository with a clean working tree. Start a **New task**, choose **Codex**, and describe the change.
2. Follow **Activity** as Codex works. Open **Diff** to inspect the proposed changes and **Tests** to run a check.
3. Accept the proposal onto a local branch when it is ready, then merge it or open a pull request. You can also discard the proposal.

| Start a task | Follow its activity |
| --- | --- |
| [![New task form with Codex and Review Go Changes selected](docs/screenshots/new-task-skill.png)](docs/screenshots/new-task-skill.png) | [![Task activity with two reviewers and their current status](docs/screenshots/multiagent-activity.png)](docs/screenshots/multiagent-activity.png) |

## Try it

On macOS 14 or later, build and open the app after installing the prerequisites. [Build requirements and Codex setup](docs/development.md#build-and-run)

```sh
./scripts/build-app.sh
open build/Trama.app
```

## Guides

- [Using Trama](docs/using-trama.md)
- [Skills and subagents](docs/skills.md)
- [Development and configuration](docs/development.md)
- [Architecture and local API](docs/architecture.md)
