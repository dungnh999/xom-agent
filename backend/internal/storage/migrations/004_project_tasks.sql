ALTER TABLE runtime_task ADD COLUMN project_id TEXT REFERENCES project(id);

CREATE INDEX runtime_task_project ON runtime_task (project_id);
