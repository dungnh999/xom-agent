CREATE TABLE design_revision (
    id INTEGER PRIMARY KEY,
    task_id TEXT NOT NULL UNIQUE REFERENCES runtime_task(id),
    base_version TEXT NOT NULL REFERENCES runtime_task(run_id),
    feedback TEXT NOT NULL
) STRICT;

CREATE TABLE design_reference (
    revision_id INTEGER NOT NULL REFERENCES design_revision(id),
    position INTEGER NOT NULL,
    media_type TEXT NOT NULL,
    data BLOB NOT NULL,
    PRIMARY KEY (revision_id, position)
) STRICT;

CREATE TABLE design_selection (
    project_id TEXT PRIMARY KEY NOT NULL REFERENCES project(id),
    version TEXT NOT NULL REFERENCES runtime_task(run_id),
    developer_floor INTEGER NOT NULL
) STRICT;

CREATE TABLE design_audit (
    id INTEGER PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES project(id),
    version TEXT NOT NULL REFERENCES runtime_task(run_id),
    action TEXT NOT NULL CHECK (action IN ('approved','approval_invalidated','selected','revision_requested')),
    occurred_at INTEGER NOT NULL
) STRICT;

INSERT INTO design_audit (project_id, version, action, occurred_at)
SELECT project_id, mockup_run_id, 'approved', approved_at FROM workflow_design_approval;

CREATE VIEW design_mockup_version AS
SELECT t.project_id, t.run_id AS version, t.id AS task_id, t.output, t.updated_at,
       COALESCE(r.id, 0) AS revision_id
FROM runtime_task t LEFT JOIN design_revision r ON r.task_id=t.id
WHERE t.state='passed' AND t.output<>'' AND (t.workflow_step=5 OR r.id IS NOT NULL);
