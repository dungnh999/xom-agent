CREATE TABLE runtime_agent (
    id TEXT PRIMARY KEY NOT NULL,
    name TEXT NOT NULL,
    instruction TEXT NOT NULL,
    enabled INTEGER NOT NULL CHECK (enabled IN (0, 1)),
    timeout INTEGER NOT NULL CHECK (timeout BETWEEN 15 AND 120)
) STRICT;

CREATE TABLE runtime_task (
    id TEXT PRIMARY KEY NOT NULL,
    run_id TEXT NOT NULL UNIQUE,
    agent_id TEXT NOT NULL REFERENCES runtime_agent(id),
    title TEXT NOT NULL,
    prompt TEXT NOT NULL,
    instruction TEXT NOT NULL,
    timeout INTEGER NOT NULL CHECK (timeout BETWEEN 15 AND 120),
    attempt INTEGER NOT NULL DEFAULT 1 CHECK (attempt BETWEEN 1 AND 4),
    state TEXT NOT NULL CHECK (state IN (
        'queued', 'dispatching', 'running', 'cancelling', 'paused',
        'passed', 'failed', 'timed_out', 'cancelled'
    )),
    code TEXT NOT NULL DEFAULT '',
    output TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
) STRICT;

CREATE UNIQUE INDEX runtime_one_active ON runtime_task ((1))
    WHERE state IN ('dispatching', 'running', 'cancelling');
CREATE INDEX runtime_task_state ON runtime_task (state, created_at);

CREATE TABLE runtime_event (
    id INTEGER PRIMARY KEY,
    task_id TEXT NOT NULL REFERENCES runtime_task(id),
    state TEXT NOT NULL,
    code TEXT NOT NULL,
    occurred_at INTEGER NOT NULL
) STRICT;
