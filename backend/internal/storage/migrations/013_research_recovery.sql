-- v12 already upgraded the old Research default. Keep Owner overrides.
UPDATE runtime_agent SET timeout=300 WHERE id='growth' AND timeout=120;

-- Only exhausted Pipeline runs present during this upgrade receive a manual retry.
-- Keep the expired ID for journal correlation. No state change or automatic dispatch.
ALTER TABLE runtime_task ADD COLUMN expired_research_run TEXT;
UPDATE runtime_task SET expired_research_run=run_id
WHERE agent_id='research' AND workflow_step=2 AND state='timed_out'
  AND code='deadline' AND timeout=120 AND attempt=4;

ALTER TABLE runtime_task RENAME COLUMN attempt TO old_attempt;
ALTER TABLE runtime_task ADD COLUMN attempt INTEGER NOT NULL DEFAULT 1
  CHECK (attempt BETWEEN 1 AND 4 OR (attempt=5 AND expired_research_run IS NOT NULL AND expired_research_run<>run_id));
UPDATE runtime_task SET attempt=old_attempt;
ALTER TABLE runtime_task DROP COLUMN old_attempt;
