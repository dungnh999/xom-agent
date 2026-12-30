CREATE TABLE workflow_design_approval (
    project_id TEXT PRIMARY KEY NOT NULL REFERENCES project(id),
    design_run_id TEXT NOT NULL REFERENCES runtime_task(run_id),
    mockup_run_id TEXT NOT NULL REFERENCES runtime_task(run_id),
    approved_at INTEGER NOT NULL
) STRICT;
