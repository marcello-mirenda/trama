# <img src="docs/trama-icon.png" width="36" height="36" alt=""> Trama

Trama is a native macOS workspace for orchestrating software development with Codex and Claude Code. Investigate a problem, turn the findings into a plan, run independent tasks in parallel, and review the results before integrating them into Git. Objectives, agent activity, documents, feedback and verification results stay with the project.

## Work with the supervisor

**Supervisor** is the project's conversation space. Describe the change or question, and the supervisor can clarify the request, delegate work to Codex or Claude Code, and report worker and subagent progress while tasks run. Ask about status, request revisions to reviewed work, or stop and restart a task in the conversation. Open linked tasks for detailed diffs and verification. [Supervisor workflow](docs/using-trama.md#work-with-the-supervisor)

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

Open a Git project with a clean working tree and choose an agent in **New task**. Every running task uses its own Git worktree. Enable **Brainstorm** to clarify the objective, select a project skill, and let Jev select primary and subagent models at runtime. Add a TypeSafe API key in **Model routing** to enable automatic selection. [Model routing](docs/using-trama.md#automatic-model-routing)

- Follow **Activity**, inspect **Diff**, and annotate individual lines or blocks in **Comments**.
- Run the project's verification profile in **Tests**. Use **Preview** to try a supported macOS or web build. [Supported preview recipes](docs/using-trama.md#start-and-review-a-task)
- Use **Request changes** to iterate with the same agent in the same worktree. When ready, choose **Accept to branch**, then merge the proposal or create a pull request.
- Manage Codex and Claude Code project skills in **Skills**. The Review Go Changes skill delegates correctness and test coverage to two independent Codex subagents. [Skills and subagents](docs/skills.md)

Choose **Light** or **Black** under **View → Theme**. Trama remembers your choice.

## Screenshots

The screenshots show **Config Lab**, a demo Git project with a Go configuration loader and a web status page. The example workflow investigates failed reloads, plans a fix and regression tests, then reviews the implementation.

| Project overview | Documents |
| --- | --- |
| [![Config Lab overview with local commands, verification checks and an active development task](docs/screenshots/overview.png)](docs/screenshots/overview.png) | [![Project document library showing an approved configuration reload analysis](docs/screenshots/documents.png)](docs/screenshots/documents.png) |

| Planning | Planned tasks |
| --- | --- |
| [![Approved implementation plan with a Create all tasks action and explicit prerequisites](docs/screenshots/planning-result.png)](docs/screenshots/planning-result.png) | [![Planned task list with a blocked review, its prerequisite and a Start ready action](docs/screenshots/planned-tasks.png)](docs/screenshots/planned-tasks.png) |

| Analysis review | Review findings |
| --- | --- |
| [![Analysis report ready for approval](docs/screenshots/analysis-result.png)](docs/screenshots/analysis-result.png) | [![Approved review with severity, code reference and Create task action](docs/screenshots/review-finding.png)](docs/screenshots/review-finding.png) |

| Task history | Analysis task setup |
| --- | --- |
| [![Linked project task history with filtered views and a development task in review](docs/screenshots/tasks.png)](docs/screenshots/tasks.png) | [![New task form with Analysis selected as the task type](docs/screenshots/new-task-analysis.png)](docs/screenshots/new-task-analysis.png) |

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
