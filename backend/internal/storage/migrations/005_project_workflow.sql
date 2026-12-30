ALTER TABLE runtime_task ADD COLUMN workflow_step INTEGER
    CHECK (workflow_step IS NULL OR (workflow_step > 0 AND project_id IS NOT NULL));

CREATE UNIQUE INDEX runtime_task_workflow_step ON runtime_task (project_id, workflow_step) WHERE workflow_step IS NOT NULL;

CREATE TABLE workflow_plan_review (
    run_id TEXT PRIMARY KEY NOT NULL,
    task_id TEXT NOT NULL REFERENCES runtime_task(id),
    decision TEXT NOT NULL CHECK (decision IN ('approved','changes_requested')),
    feedback TEXT NOT NULL,
    output TEXT NOT NULL,
    decided_at INTEGER NOT NULL
) STRICT;

CREATE INDEX workflow_plan_review_task ON workflow_plan_review (task_id);
