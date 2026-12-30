CREATE TABLE project (
    id TEXT PRIMARY KEY NOT NULL,
    name TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('clone_improve', 'idea', 'existing')),
    reference_url TEXT NOT NULL DEFAULT '',
    requirements TEXT NOT NULL,
    mode TEXT NOT NULL CHECK (mode IN ('semi_auto', 'manual', 'auto_build')),
    status TEXT NOT NULL DEFAULT 'planning',
    created_at INTEGER NOT NULL
) STRICT;

CREATE INDEX project_created ON project (created_at DESC, id DESC);
