# <img src="docs/trama-icon.png" width="36" height="36" alt=""> Trama

Trama is a native macOS workspace for orchestrating software development with Codex and Claude Code. Talk to a project supervisor, delegate independent work to agents, follow their progress, and review the results before integrating changes into Git. Conversations, task history, documents, feedback and verification results stay with the project.

[![Trama Supervisor coordinating two workers and tracking independent subagent reviews](docs/screenshots/supervisor.png)](docs/screenshots/supervisor.png)

## Work with the supervisor

**Supervisor** is the project's conversation space and the starting point for new work. Choose Codex or Claude Code as the supervisor and describe what you need.

- Ask questions, clarify requirements, and delegate implementation, analysis, planning or review tasks.
- Follow model choices, worker activity, subagent starts and results, verification checks, and proposals ready for review.
- Ask for a status update while work is running. Stop or restart a task, or request changes to an existing proposal through the conversation.
- Open linked tasks for detailed diffs and verification. Unread progress updates appear in the sidebar while you work elsewhere.

Press **Enter** to send a message and **Shift+Enter** to insert a new line. The conversation is saved with each project. [Supervisor workflow](docs/using-trama.md#work-with-the-supervisor)

## Automatic model routing with Jev

Choose Codex or Claude Code and let Jev select a model at runtime based on the task and assignment. Configure a TypeSafe API key once in **Model routing**. The key is stored in the macOS Keychain and shared across projects.

Jev selects models for supervisor replies, brainstorm questions and task executions. Native agents can consult the routing tool before spawning individual subagents. **Activity** records Jev's choices and confidence alongside the model reported by the CLI. Provider defaults are used if routing is unavailable. [Model routing](docs/using-trama.md#automatic-model-routing)

[<img src="docs/screenshots/model-routing.png" width="520" alt="Jev model routing configuration with a configured API key">](docs/screenshots/model-routing.png)

## From analysis to implementation

| Task type | Deliverable |
| --- | --- |
| **Analysis** | An evidence-based Markdown report, archived in the project's **Documents** library on approval. |
| **Planning** | An implementation plan with actionable tasks and prerequisites. |
| **Development** | A reviewed Git proposal with code changes, tests and a local preview. |
| **Review** | Findings with severity and file references, convertible into development tasks. |

1. **Investigate.** Create an Analysis task and approve its report. Open the document in **Documents** and choose **Create planning task**.
2. **Plan.** Review the proposed work, then choose **Create all tasks**. The resulting drafts keep their source report, task type and prerequisites.
3. **Execute.** In **Tasks → Planned**, configure individual agents or choose **Start ready** to launch unblocked tasks. A development prerequisite must be merged before its dependent task can start. Report prerequisites must be approved.
4. **Review.** Approve implementation proposals and reports. Turn an actionable review finding into a new Development task with one click.

The planned tasks and approved documents are saved with the project and restored when you reopen Trama. [Task types and workflow](docs/using-trama.md#analysis-review-and-planning-tasks)

## Development and review

Open a Git project with a clean working tree and delegate development through **Supervisor** or choose an agent in **New task**. Every running task uses its own Git worktree. Enable **Brainstorm** for questions about the objective and select a committed project skill when it fits the work.

- Follow **Activity**, inspect **Diff**, compare saved review revisions, and annotate individual lines or blocks in **Comments**.
- Run the project's verification profile in **Tests**. Use **Preview** to try a supported macOS or web build. [Supported preview recipes](docs/using-trama.md#start-and-review-a-task)
- Use **Request changes** to iterate with the same agent in the same worktree. When ready, choose **Accept to branch**, then merge the proposal or create a pull request.
- Manage Codex and Claude Code project skills in **Skills**. The Review Go Changes skill delegates correctness and test coverage to two independent Codex subagents. [Skills and subagents](docs/skills.md)

Choose **Light** or **Black** under **View → Theme**. Trama remembers your choice.

## Screenshots

These screenshots use the current Trama interface with **Config Lab**, a sample Git project containing a Go configuration loader and a web status page. The example conversation delegates a reload fix and documentation, follows the reviewers, and inspects the proposed changes.

| Supervisor status update | Project overview |
| --- | --- |
| [![Supervisor answering a status question while workers continue independently](docs/screenshots/supervisor-progress.png)](docs/screenshots/supervisor-progress.png) | [![Config Lab overview with local commands, verification checks and a development task in review](docs/screenshots/overview.png)](docs/screenshots/overview.png) |

| Documents | Planning |
| --- | --- |
| [![Project document library showing the approved reload implementation plan](docs/screenshots/documents.png)](docs/screenshots/documents.png) | [![Approved implementation plan with a Create all tasks action and explicit prerequisites](docs/screenshots/planning-result.png)](docs/screenshots/planning-result.png) |

| Planned tasks | Analysis review |
| --- | --- |
| [![Planned task list with a blocked review, its prerequisite and a Start ready action](docs/screenshots/planned-tasks.png)](docs/screenshots/planned-tasks.png) | [![Analysis report ready for approval](docs/screenshots/analysis-result.png)](docs/screenshots/analysis-result.png) |

| Review findings | Task history |
| --- | --- |
| [![Approved review with severity, code reference and Create task action](docs/screenshots/review-finding.png)](docs/screenshots/review-finding.png) | [![Linked project task history with filtered views and a development task in review](docs/screenshots/tasks.png)](docs/screenshots/tasks.png) |

<details>
<summary>Task setup and review</summary>

| Analysis task setup | Development task setup |
| --- | --- |
| [![New task form with Analysis selected as the task type](docs/screenshots/new-task-analysis.png)](docs/screenshots/new-task-analysis.png) | [![New task form with Codex, automatic Jev routing, Review Go Changes and Brainstorm enabled](docs/screenshots/new-task-skill.png)](docs/screenshots/new-task-skill.png) |

| Brainstorm | Activity |
| --- | --- |
| [![Brainstorm questions about configuration reload behavior](docs/screenshots/brainstorm.png)](docs/screenshots/brainstorm.png) | [![Codex activity showing Jev decisions, confidence and individually selected reviewer models](docs/screenshots/multiagent-activity.png)](docs/screenshots/multiagent-activity.png) |

| Summary | Full proposal diff |
| --- | --- |
| [![Task review summary with the objective, result, and changed files](docs/screenshots/review-summary.png)](docs/screenshots/review-summary.png) | [![Review diff showing that a failed reload returns the current configuration](docs/screenshots/review-diff.png)](docs/screenshots/review-diff.png) |

| Compare review revisions | Tests |
| --- | --- |
| [![Comparison of two saved review revisions showing the validation change](docs/screenshots/review-revisions.png)](docs/screenshots/review-revisions.png) | [![Tests tab showing passing Go checks for the reviewed revision](docs/screenshots/review-tests.png)](docs/screenshots/review-tests.png) |

| Comments | Preview |
| --- | --- |
| [![Line-level draft feedback ready to send to the agent](docs/screenshots/review-comments.png)](docs/screenshots/review-comments.png) | [![Preview tab with the Config Lab site ready to open in the browser](docs/screenshots/task-preview.png)](docs/screenshots/task-preview.png) |

</details>

<details>
<summary>Skills, repository and project files</summary>

| Skills | Repository |
| --- | --- |
| [![Codex and Claude Code skills with Review Go Changes open in the editor](docs/screenshots/skills.png)](docs/screenshots/skills.png) | [![Task branches with the deployment checklist branch and its diff selected](docs/screenshots/repository.png)](docs/screenshots/repository.png) |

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
