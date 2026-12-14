---
name: review-go-changes
description: Implement a Go change, then delegate review of the proposed diff and its regression test coverage to two independent Codex subagents. Use when a Go task needs both kinds of review before handoff.
---

# Review Go Changes

Implement the requested change in the current worktree. Once there is a diff, start both subagents before waiting for either result. Give them the user objective and the same worktree diff against `HEAD`, including any relevant new files. Ask them to inspect and report findings without writing files or running commands that change the proposal.

- Start the correctness reviewer with `Go diff review:`. Ask it to trace affected callers and report concrete regressions with file references.
- Start the test reviewer with `Go test coverage:`. Ask it to compare changed behavior with existing tests and identify specific regression cases that are missing.

Wait for both reviewers before changing the diff. Confirm their findings, address issues within the objective, and run the relevant Go tests. In the final summary, identify findings you acted on, the checks you ran, and any review that could not finish. Leave the changes uncommitted for Trama's review.
