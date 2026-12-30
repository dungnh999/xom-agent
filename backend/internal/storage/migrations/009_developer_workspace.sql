CREATE TABLE workspace_checkpoint (
    run_id TEXT PRIMARY KEY NOT NULL,
    project_id TEXT NOT NULL REFERENCES project(id),
    task_id TEXT NOT NULL REFERENCES runtime_task(id),
    step INTEGER NOT NULL,
    git_commit TEXT NOT NULL,
    diff TEXT NOT NULL,
    bundle TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    UNIQUE(project_id, step)
) STRICT;

CREATE TABLE workspace_review (
    run_id TEXT PRIMARY KEY NOT NULL REFERENCES workspace_checkpoint(run_id),
    decision TEXT NOT NULL CHECK(decision IN ('approved','changes_requested')),
    feedback TEXT NOT NULL,
    decided_at INTEGER NOT NULL
) STRICT;
