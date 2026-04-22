# Agent Workflow

This repository uses lightweight project-memory docs so agentic tasks can continue without rediscovering the whole epic.

## Start here

1. Read `docs/STATUS.md`.
2. Open the current epic folder named in that file.
3. Read that epic's `EPIC.md`.
4. Open the task named as `Next task` in `docs/STATUS.md`.

## Documentation layout

- `docs/STATUS.md`: global project status, current epic, and next task ID.
- `docs/epics/<epic-id>/EPIC.md`: canonical epic definition.
- `docs/epics/<epic-id>/tasks/TASK-XXXX.md`: one task per file.

The older `docs/EPIC-0.md` file is retained as source material, but new work should use the canonical epic folder.

## Task statuses

- `done`: implemented. Keep the task description and add a concise "What was done" section.
- `open`: refined and ready to implement.
- `draft`: not yet refined against the current codebase.

Before implementing a `draft` task, first analyze the current implementation in relation to that task, then rewrite the task description so it is concrete and implementation-ready. After refinement, change the status to `open`. After implementation, change it to `done` and add what was actually done.

## Updating status

After completing a task:

1. Update that task file to `Status: done`.
2. Add a concise "What was done" note.
3. Update `docs/STATUS.md` with the new next task ID.
4. Leave unrelated task files alone unless the completed work changes their scope.

If verification could not be run, document that in the task file and final response.
