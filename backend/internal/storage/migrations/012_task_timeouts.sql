-- Replace only the two constrained columns. Keep FK targets, history and active IDs.
ALTER TABLE runtime_agent RENAME COLUMN timeout TO old_timeout;
ALTER TABLE runtime_agent ADD COLUMN timeout INTEGER NOT NULL DEFAULT 120 CHECK(timeout BETWEEN 15 AND 1800);
ALTER TABLE runtime_agent ADD COLUMN mockup_timeout INTEGER NOT NULL DEFAULT 600 CHECK(mockup_timeout BETWEEN 15 AND 1800);
UPDATE runtime_agent SET timeout = CASE
    WHEN old_timeout < 120 THEN old_timeout
    WHEN id IN ('leader','research') THEN 300
    WHEN id IN ('designer','qa') THEN 600
    WHEN id='developer' THEN 900 ELSE old_timeout END,
    mockup_timeout = CASE WHEN id='designer' AND old_timeout<120 THEN old_timeout ELSE 600 END;
ALTER TABLE runtime_agent DROP COLUMN old_timeout;

ALTER TABLE runtime_task RENAME COLUMN timeout TO old_timeout;
ALTER TABLE runtime_task ADD COLUMN timeout INTEGER NOT NULL DEFAULT 120 CHECK(timeout BETWEEN 15 AND 1800);
-- Reproduce the old dispatch override for historical and already dispatched runs.
UPDATE runtime_task SET timeout = CASE WHEN old_timeout=120 AND (
    workflow_step=3 OR workflow_step>=5 OR EXISTS(SELECT 1 FROM design_revision WHERE task_id=runtime_task.id)
) THEN 300 ELSE old_timeout END;
ALTER TABLE runtime_task DROP COLUMN old_timeout;
ALTER TABLE runtime_task ADD COLUMN started_ms INTEGER NOT NULL DEFAULT 0;
ALTER TABLE runtime_task ADD COLUMN duration_ms INTEGER NOT NULL DEFAULT 0;
CREATE TRIGGER reset_run_clock AFTER UPDATE OF run_id ON runtime_task WHEN NEW.run_id<>OLD.run_id
BEGIN
    UPDATE runtime_task SET started_ms=0,duration_ms=0 WHERE id=NEW.id;
END;
