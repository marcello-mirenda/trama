# Skills and subagents

A **skill** is a reusable workflow. Your task objective describes the change you want. The skill describes how the agent should approach that change, including which checks to run or which work to delegate. A skill directory contains a `SKILL.md` with YAML frontmatter (`name` and `description`) and Markdown instructions. Add supporting files alongside it when the workflow refers to scripts, examples, or reference material. [Codex skills](https://learn.chatgpt.com/docs/build-skills) · [Claude Code skills](https://code.claude.com/docs/en/skills)

## Browse and edit project skills

Open **Skills** in the project sidebar. Trama groups the project's `SKILL.md` files by provider and shows the subdirectory for skills nested in the repository.

| Provider | Skill path relative to the project or a subdirectory |
| --- | --- |
| Codex | `.agents/skills/<name>/SKILL.md` |
| Claude Code | `.claude/skills/<name>/SKILL.md` |

Choose **New Skill**, select a provider, and enter a name to create a starter file at the project root. Select a skill and confirm **Delete Skill** to remove only its `SKILL.md`. Supporting files stay in place.

Select a skill to view and edit its Markdown. Use **Save File** or ⌘S to write it to the working tree. The list includes tracked files and untracked files that Git does not ignore. If Git ignores the new file, it opens in the editor but stays out of the list until you track it or change the ignore rules and refresh. If the file changed on disk while you were editing, Trama preserves your text when the save conflicts.

![Trama Skills sidebar listing Codex and Claude Code skills, with Review Go Changes open in the Markdown editor](screenshots/skills.png)

## Run a task with Review Go Changes

1. Commit the skill file and any resources it needs on the branch you want to work from. Trama starts each task in a temporary Git worktree created from that branch's current commit, so saved edits become available to new tasks after you commit them. [Review Go Changes source](../.agents/skills/review-go-changes/SKILL.md)
2. With a clean working tree, open **New task**, select **Codex**, and choose **Review Go Changes** under **Skill**. This picker entry appears when the skill is committed at `.agents/skills/review-go-changes/SKILL.md` on the checked-out branch. Trama explicitly invokes that copy in the task worktree and records the selection in task history.
3. Enter the change you want, such as “Preserve the previous configuration if a reload fails and add a regression test,” then click **Start task**. If **Brainstorm** is enabled, choose **Generate questions** first and answer any questions that help clarify the objective.

![New task form with Codex, Review Go Changes, and an example objective about reloading configuration](screenshots/new-task-skill.png)

**Review Go Changes** is the Codex picker entry. For another skill that Codex can discover from the task worktree, mention `$skill-name` in the objective. With **None**, Codex can still choose an available skill based on its description. [Codex skill invocation](https://learn.chatgpt.com/docs/build-skills#how-chatgpt-and-codex-use-skills)

## What the subagents do

Codex is the coordinator for this task. It implements the change, then asks two subagents to review the same diff against `HEAD`, including relevant new files. It starts both reviews before waiting for their results. [Codex subagents](https://learn.chatgpt.com/docs/agent-configuration/subagents)

- **Correctness reviewer** traces affected callers and reports concrete regressions with file references.
- **Test coverage reviewer** compares the changed behavior with existing tests and reports specific missing regression cases.

With the root-level **Review Go Changes** skill selected in **Skills**, choose **Reviewer models…** to set the model and reasoning for each reviewer. You can override either reviewer for an individual task via **New task → Models…**. The project defaults apply to future tasks when this skill is selected. Leave either reviewer's settings empty to use the normal subagent defaults.

The reviewers inspect the task's worktree and return findings. Their review-only role comes from the skill instructions. The task sandbox governs tool permissions. Codex checks their findings, addresses issues within the objective, runs the relevant Go tests, and notes any unfinished reviews in its summary. The whole task produces one proposal for you to review in **Diff**.

**Activity** shows reviewer names and states as Codex reports them. A reviewer appears **In progress** after it starts. Its reported outcome then updates that row. **Result unavailable** means the run ended before Trama received a final status for that reviewer. Read **Summary** for the coordinator's findings and the checks it ran. Use **Tests** to run a verification command against the proposed diff. If you click **Stop**, Trama stops the task and keeps the changes made so far available for review.

![Task activity with the correctness reviewer marked Succeeded and the test coverage reviewer still In progress](screenshots/multiagent-activity.png)

When writing a skill that delegates, give each subagent a focused question, the files or diff to inspect, and the evidence to return. State which agent may edit files and when the coordinator should wait, verify the findings, and run tests. If a limited task needs its own skill, include that skill's path in the assignment so the subagent can read its instructions in the worktree.

## Use a skill with Claude Code

Commit `.claude/skills/<name>/SKILL.md` at the repository root, then choose **Claude Code** and the skill in **New task**. Trama records the selection in task history and asks Claude Code to read and follow the committed Markdown from the task worktree. The restricted session uses the skill as task instructions. Claude Code can delegate work to subagents during the task, and Trama shows their reported states in **Activity**. [Claude Code setup](development.md#claude-code-setup)

[Back to Trama](../README.md)
