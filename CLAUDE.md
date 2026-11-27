# CLAUDE.md

## Backlog

Work may be tracked in a local `backlog/` directory in Backlog.md format (tasks in `backlog/tasks/`, decisions in
`backlog/decisions/`, Definition of Done in `backlog/config.yml`). It is a separate git repository nested in the
project root and is not part of this repository (it is excluded, so it may not exist in your clone). Commit task
changes in the backlog repository, not here; a finished task therefore means two commits, one per repository.

Use the `backlog` skill (`/backlog`) to add, start, finish or check tasks. Without the skill: keep the file format of
the existing files, mark a task Done only after its acceptance criteria and the Definition of Done were verified, and
record what was done in its Implementation Notes.
