ALTER TABLE workspace_checkpoint ADD COLUMN web TEXT NOT NULL DEFAULT '';
ALTER TABLE workspace_checkpoint ADD COLUMN build_log TEXT NOT NULL DEFAULT '';
ALTER TABLE workspace_checkpoint ADD COLUMN restored_from TEXT REFERENCES workspace_checkpoint(run_id);
CREATE TABLE workspace_import (
    project_id TEXT PRIMARY KEY REFERENCES project(id),
    repository TEXT NOT NULL,
    revision TEXT NOT NULL,
    bundle TEXT NOT NULL,
    git_commit TEXT NOT NULL,
    imported_at INTEGER NOT NULL
) STRICT;
CREATE TABLE developer_reference (
    task_id TEXT NOT NULL REFERENCES runtime_task(id),
    position INTEGER NOT NULL,
    media_type TEXT NOT NULL,
    data BLOB NOT NULL,
    PRIMARY KEY(task_id,position)
) STRICT;
CREATE TABLE workspace_attempt (
    run_id TEXT PRIMARY KEY,
    task_id TEXT NOT NULL REFERENCES runtime_task(id),
    bundle TEXT NOT NULL,
    build_log TEXT NOT NULL,
    created_at INTEGER NOT NULL
) STRICT;
CREATE TABLE developer_revision (
    task_id TEXT PRIMARY KEY REFERENCES runtime_task(id),
    base_version TEXT NOT NULL REFERENCES workspace_checkpoint(run_id),
    feedback TEXT NOT NULL,
    requested_at INTEGER NOT NULL
) STRICT;
