CREATE TABLE runtime_account (
    id TEXT PRIMARY KEY NOT NULL CHECK (id IN ('01','02')),
    enabled INTEGER NOT NULL CHECK (enabled IN (0,1)),
    blocked TEXT NOT NULL DEFAULT '',
    last_error TEXT NOT NULL DEFAULT '',
    offline INTEGER NOT NULL DEFAULT 0 CHECK (offline IN (0,1)),
    hold_version INTEGER NOT NULL DEFAULT 1,
    checked_at INTEGER NOT NULL DEFAULT 0,
    auth_status TEXT NOT NULL DEFAULT '' CHECK (auth_status IN ('','authenticated','login_required','unknown'))
) STRICT;
INSERT INTO runtime_account (id, enabled, blocked, last_error)
VALUES ('01',1,
    COALESCE((SELECT code FROM runtime_task WHERE state='paused' AND code IN ('usage_limited','chatgpt_login_required') ORDER BY updated_at DESC LIMIT 1),''),
    COALESCE((SELECT code FROM runtime_task WHERE state='paused' ORDER BY updated_at DESC LIMIT 1),'')
), ('02',0,'','');

ALTER TABLE runtime_agent ADD COLUMN account_id TEXT NOT NULL DEFAULT '01' CHECK (account_id IN ('01','02'));
ALTER TABLE project ADD COLUMN account_id TEXT REFERENCES runtime_account(id);
ALTER TABLE runtime_task ADD COLUMN account_id TEXT NOT NULL DEFAULT '01' CHECK (account_id IN ('01','02'));

CREATE TABLE runtime_activity (
    id INTEGER PRIMARY KEY,
    task_id TEXT REFERENCES runtime_task(id),
    account_id TEXT NOT NULL REFERENCES runtime_account(id),
    state TEXT NOT NULL,
    code TEXT NOT NULL,
    occurred_at INTEGER NOT NULL,
    subject TEXT NOT NULL DEFAULT ''
) STRICT;

INSERT INTO runtime_activity (id, task_id, account_id, state, code, occurred_at)
SELECT id,task_id,'01',state,code,occurred_at FROM runtime_event ORDER BY id;

CREATE TRIGGER runtime_event_activity AFTER INSERT ON runtime_event
BEGIN
    INSERT INTO runtime_activity (task_id,account_id,state,code,occurred_at)
    SELECT NEW.task_id,account_id,NEW.state,NEW.code,NEW.occurred_at FROM runtime_task WHERE id=NEW.task_id;
END;
