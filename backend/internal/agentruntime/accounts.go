package agentruntime

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"xom-agent/internal/workerrpc"
)

type accountView struct {
	ID              string                   `json:"id"`
	Enabled         bool                     `json:"enabled"`
	Status          string                   `json:"status"`
	CheckedAt       int64                    `json:"checkedAt,omitempty"`
	TaskID          string                   `json:"taskId,omitempty"`
	TaskTitle       string                   `json:"taskTitle,omitempty"`
	LastError       string                   `json:"lastError,omitempty"`
	Quota           *workerrpc.QuotaSnapshot `json:"quota,omitempty"`
	SandboxReady    bool                     `json:"sandboxReady"`
	CanResume       bool                     `json:"canResume"`
	HoldVersion     int64                    `json:"holdVersion"`
	Busy            bool                     `json:"busy"`
	QuotaRefreshing bool                     `json:"quotaRefreshing,omitempty"`
}

func validAccount(id string) bool {
	return id == "01" || id == "02"
}

func (s *Service) callWorker(ctx context.Context, account string, request workerrpc.Request) (workerrpc.Result, error) {
	worker := s.workers[account]
	if worker == nil {
		return workerrpc.Result{}, errors.New("worker unavailable")
	}
	return worker.Call(ctx, request)
}

func (s *Service) account(ctx context.Context, id string) (accountView, error) {
	view := accountView{ID: id, Status: "offline"}
	var blocked string
	err := s.db.QueryRowContext(ctx, `
		SELECT enabled, blocked, last_error, hold_version, checked_at,
			COALESCE((SELECT id FROM runtime_task WHERE account_id=a.id AND `+active+`), ''),
			COALESCE((SELECT title FROM runtime_task WHERE account_id=a.id AND `+active+`), '')
		FROM runtime_account a WHERE id=?
	`, id).Scan(&view.Enabled, &blocked, &view.LastError, &view.HoldVersion, &view.CheckedAt, &view.TaskID, &view.TaskTitle)
	if err != nil {
		return view, err
	}
	if !view.Enabled {
		view.Status = "disabled"
		return view, nil
	}
	info, err := s.callWorker(ctx, id, workerrpc.Request{Action: "account"})
	if err != nil {
		if view.LastError == "" {
			view.LastError = "worker_offline"
		}
		return view, nil
	}
	view.SandboxReady = info.SandboxReady
	view.Busy, view.QuotaRefreshing = info.Busy, info.QuotaRefreshing
	if info.Quota.Fresh(time.Now()) {
		view.Quota = info.Quota
	}
	view.CheckedAt = max(view.CheckedAt, info.CheckedAt)
	view.CanResume = blocked != "" && info.Auth == "authenticated" && info.SandboxReady && !info.Busy
	switch {
	case blocked == "usage_limited":
		view.Status = "quota_limited"
	case view.TaskID != "":
		view.Status = "running"
	case info.Busy && !info.QuotaRefreshing:
		view.Status = "checking"
	case info.Auth == "login_required" || blocked == "chatgpt_login_required":
		view.Status = "login_required"
	case !info.SandboxReady:
		if view.LastError == "" {
			view.LastError = "sandbox_required"
		}
	case info.Auth == "authenticated":
		view.Status = "ready"
	default:
		view.Status = "login_required"
	}
	return view, nil
}

func auditAccount(ctx context.Context, tx *sql.Tx, id, state, code, subject string) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO runtime_activity (account_id,state,code,occurred_at,subject) VALUES (?,?,?,?,?)
	`, id, state, code, time.Now().Unix(), subject)
	return err
}

func (s *Service) setAccountEnabled(ctx context.Context, id string, enabled bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE runtime_account SET enabled=? WHERE id=? AND enabled<>?
		AND NOT EXISTS (SELECT 1 FROM runtime_task WHERE account_id=? AND `+active+`)`, enabled, id, enabled, id)
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil || count == 0 {
		if err != nil {
			return err
		}
		return errState
	}
	state := "account_disabled"
	if enabled {
		state = "account_enabled"
	}
	if err := auditAccount(ctx, tx, id, state, "", ""); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.notify()
	return nil
}

func (s *Service) assignAccount(ctx context.Context, subject, id, account string) error {
	if subject == "agent" && !validAccount(account) || subject == "project" && account != "" && !validAccount(account) {
		return errInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if account != "" {
		var enabled bool
		if err := tx.QueryRowContext(ctx, "SELECT enabled FROM runtime_account WHERE id=?", account).Scan(&enabled); err != nil {
			return err
		}
		if !enabled {
			return errState
		}
	}
	query := "UPDATE runtime_agent SET account_id=? WHERE id=?"
	if subject == "project" {
		query = "UPDATE project SET account_id=NULLIF(?, '') WHERE id=?"
	}
	result, err := tx.ExecContext(ctx, query, account, id)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return errMissing
	}
	auditID, code := account, ""
	if account == "" {
		auditID, code = "01", "inherit_agent"
	}
	if err := auditAccount(ctx, tx, auditID, subject+"_account_assigned", code, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) resumeAccount(ctx context.Context, id string, confirmed bool, version int64) error {
	if !confirmed || version < 1 {
		return errInvalid
	}
	info, err := s.callWorker(ctx, id, workerrpc.Request{Action: "account"})
	if err != nil {
		return errState
	}
	return s.restoreQueue(ctx, id, version, info, false)
}

func (s *Service) restoreQueue(ctx context.Context, id string, version int64, info workerrpc.Result, automatic bool) error {
	if info.Auth != "authenticated" || !info.SandboxReady || info.Busy {
		return errState
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var blocked string
	var heldAt int64
	err = tx.QueryRowContext(ctx, "SELECT blocked,quota_held_at_ms FROM runtime_account WHERE id=? AND enabled=1 AND hold_version=?", id, version).Scan(&blocked, &heldAt)
	if errors.Is(err, sql.ErrNoRows) || err == nil && blocked == "" {
		return errState
	}
	if err != nil {
		return err
	}
	event := "account_resumed"
	if automatic {
		quota := info.Quota
		if blocked != "usage_limited" || heldAt == 0 || !quota.Fresh(time.Now()) ||
			quota.ReadAtMillis <= heldAt || quota.UsageAllowed == nil || !*quota.UsageAllowed {
			return errState
		}
		event = "account_auto_resumed"
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT id FROM runtime_task WHERE account_id=? AND state='paused' AND code=? AND attempt<4
	`, id, blocked)
	if err != nil {
		return err
	}
	var tasks []string
	for rows.Next() {
		var task string
		if err := rows.Scan(&task); err != nil {
			rows.Close()
			return err
		}
		tasks = append(tasks, task)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	now := time.Now().Unix()
	for _, task := range tasks {
		if _, err := tx.ExecContext(ctx, `
			UPDATE runtime_task SET state='queued',code='',run_id=?,attempt=attempt+1,updated_at=? WHERE id=?
		`, randomID(), now, task); err != nil {
			return err
		}
		if err := record(ctx, tx, task, "queued", event, now); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, "UPDATE runtime_account SET blocked='', offline=0, quota_held_at_ms=0 WHERE id=?", id); err != nil {
		return err
	}
	if err := auditAccount(ctx, tx, id, event, blocked, ""); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.notify()
	return nil
}

func (s *Service) observeAccount(ctx context.Context, id string, info workerrpc.Result, offline bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `
		UPDATE runtime_account SET offline=?, last_error=CASE WHEN ? THEN 'worker_offline' ELSE last_error END
		WHERE id=? AND offline<>?
	`, offline, offline, id, offline)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n > 0 {
		state := "worker_reconnected"
		if offline {
			state = "worker_offline"
		}
		if err := auditAccount(ctx, tx, id, state, "", ""); err != nil {
			return err
		}
	}
	if !offline && info.CheckedAt > 0 && (info.Auth == "authenticated" || info.Auth == "login_required" || info.Auth == "unknown") {
		var previous string
		var checkedAt int64
		if err := tx.QueryRowContext(ctx, "SELECT auth_status,checked_at FROM runtime_account WHERE id=?", id).Scan(&previous, &checkedAt); err != nil {
			return err
		}
		if info.CheckedAt > checkedAt || info.CheckedAt == checkedAt && info.Auth != previous {
			if _, err := tx.ExecContext(ctx, "UPDATE runtime_account SET auth_status=?,checked_at=? WHERE id=?", info.Auth, info.CheckedAt, id); err != nil {
				return err
			}
			if info.Auth != previous {
				if err := auditAccount(ctx, tx, id, "account_auth_changed", info.Auth, ""); err != nil {
					return err
				}
			}
		}
	}
	return tx.Commit()
}

func (s *Service) monitorAccounts(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		for _, id := range []string{"01", "02"} {
			var enabled bool
			var blocked string
			var holdVersion int64
			if err := s.db.QueryRowContext(ctx, "SELECT enabled,blocked,hold_version FROM runtime_account WHERE id=?", id).
				Scan(&enabled, &blocked, &holdVersion); err != nil || !enabled {
				continue
			}
			info, err := s.callWorker(ctx, id, workerrpc.Request{Action: "account"})
			if err := s.observeAccount(ctx, id, info, err != nil); err != nil && ctx.Err() == nil {
				slog.Error("could not record worker connectivity")
			}
			if err == nil && blocked == "usage_limited" && info.Quota != nil && info.Quota.UsageAllowed != nil && *info.Quota.UsageAllowed {
				if err := s.restoreQueue(ctx, id, holdVersion, info, true); err != nil && !errors.Is(err, errState) && ctx.Err() == nil {
					slog.Error("could not restore quota-paused queue")
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
