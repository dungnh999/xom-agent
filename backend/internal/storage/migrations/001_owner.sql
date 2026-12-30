CREATE TABLE owner (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    name TEXT NOT NULL,
    email TEXT NOT NULL,
    workspace TEXT NOT NULL,
    password_hash BLOB NOT NULL
) STRICT;

CREATE TABLE owner_bootstrap (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    token_hash BLOB NOT NULL,
    expires_at INTEGER NOT NULL
) STRICT;

CREATE TABLE owner_session (
    token_hash BLOB PRIMARY KEY NOT NULL,
    owner_id INTEGER NOT NULL REFERENCES owner(id) ON DELETE CASCADE,
    expires_at INTEGER NOT NULL
) STRICT;

CREATE INDEX owner_session_expiry ON owner_session(expires_at);

CREATE TABLE owner_login_limit (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    failures INTEGER NOT NULL DEFAULT 0,
    last_failure INTEGER NOT NULL DEFAULT 0,
    retry_at INTEGER NOT NULL DEFAULT 0
) STRICT;

INSERT INTO owner_login_limit (id) VALUES (1);

CREATE TABLE auth_audit (
    id INTEGER PRIMARY KEY,
    action TEXT NOT NULL,
    occurred_at INTEGER NOT NULL
) STRICT;
