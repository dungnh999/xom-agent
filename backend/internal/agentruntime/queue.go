package agentruntime

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"xom-agent/internal/workerrpc"
	"xom-agent/internal/workspace"
)

const active = "state IN ('dispatching','running','cancelling')"

func (s *Service) Run(ctx context.Context) {
	monitorDone := make(chan struct{})
	go func() { defer close(monitorDone); s.monitorAccounts(ctx) }()
	defer func() { <-monitorDone }()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		if err := s.step(ctx); err != nil && ctx.Err() == nil {
			slog.Error("runtime queue transition failed")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-s.wake:
		}
	}
}

func (s *Service) step(ctx context.Context) error {
	task, err := scanTask(s.db.QueryRowContext(ctx, taskQuery+"WHERE "+active))
	if errors.Is(err, errMissing) {
		task, err = s.claim(ctx)
	}
	if errors.Is(err, errMissing) {
		return nil
	}
	if err != nil {
		return err
	}
	input := workerrpc.Request{ID: task.runID}
	switch task.State {
	case "dispatching":
		input.Action, input.Instruction, input.Prompt, input.Timeout = "start", task.instruction, task.Prompt, task.timeout
		if task.workflowStep >= developerStep {
			input.Action = "develop"
			input.Source, err = developerSource(ctx, s.db, task)
			if err != nil {
				return err
			}
			input.References, err = s.developerReferences(ctx, task.ID)
			if err != nil {
				return err
			}
		}
		if task.revision {
			input.Action = "revise"
			input.References, err = s.revisionReferences(ctx, task.ID)
			if err != nil {
				return err
			}
		}
		if (task.revision || task.workflowStep == planStep || task.workflowStep == mockupStep || input.Action == "develop") && input.Timeout == defaultTaskTimeoutSeconds {
			input.Timeout = workerrpc.MaxTaskTimeoutSeconds
		}
	case "cancelling":
		input.Action = "cancel"
	default:
		input.Action = "status"
	}
	result, err := s.callWorker(ctx, task.AccountID, input)
	if err != nil {
		switch result.Code {
		case "sandbox_required":
			return s.transition(ctx, task, "paused", result.Code, "")
		case "invalid_request":
			if input.Action == "start" || input.Action == "develop" || input.Action == "revise" {
				return s.transition(ctx, task, "failed", "worker_rejected_request", "")
			}
		case "job_not_found":
			if input.Action == "status" {
				return s.transition(ctx, task, "failed", "worker_job_lost", "")
			}
		}
		// A timed out or unavailable RPC is not evidence that the task failed.
		return nil
	}
	if result.ID != task.runID {
		return errors.New("worker returned a different task")
	}
	switch result.State {
	case "running":
		if task.State == "dispatching" {
			return s.transition(ctx, task, "running", "", "")
		}
	case "cancelling":
		if task.State != "cancelling" {
			return s.transition(ctx, task, "cancelling", "", "")
		}
	case "passed", "failed", "cancelled", "timed_out":
		switch result.Code {
		case "usage_limited", "chatgpt_login_required", "sandbox_failed", "containment_failed":
			return s.transition(ctx, task, "paused", result.Code, "")
		default:
			return s.transition(ctx, task, result.State, result.Code, result.Output)
		}
	default:
		return errors.New("worker returned an unknown state")
	}
	return nil
}

func (s *Service) claim(ctx context.Context) (Task, error) {
	if !s.player.TryLock() {
		return Task{}, errMissing
	}
	defer s.player.Unlock()
	if s.player.conn != nil {
		return Task{}, errMissing
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Task{}, err
	}
	defer tx.Rollback()
	task, err := scanTask(tx.QueryRowContext(ctx, taskQuery+`
		WHERE state='queued'
		AND NOT EXISTS (SELECT 1 FROM runtime_task WHERE state IN ('dispatching','running','cancelling')
			OR (state='paused' AND code NOT IN ('usage_limited','chatgpt_login_required')))
		AND EXISTS (SELECT 1 FROM runtime_account account WHERE account.id=runtime_task.account_id
			AND account.enabled=1 AND account.blocked='' AND account.offline=0)
		AND EXISTS (SELECT 1 FROM runtime_agent a WHERE a.id=runtime_task.agent_id AND a.enabled=1)
		AND (
			workflow_step IS NULL OR workflow_step=1 OR
			(workflow_step<6 AND EXISTS (
				SELECT 1 FROM runtime_task previous
				WHERE previous.project_id=runtime_task.project_id AND previous.workflow_step=runtime_task.workflow_step-1
				AND previous.state='passed'
				AND (runtime_task.workflow_step<>? OR EXISTS (
					SELECT 1 FROM workflow_plan_review review WHERE review.task_id=previous.id
					AND review.run_id=previous.run_id AND review.decision='approved'
				))
			)) OR
			(workflow_step>=6 AND EXISTS (
				SELECT 1 FROM workflow_design_approval approved
				JOIN design_mockup_version mockup ON mockup.version=approved.mockup_run_id AND mockup.project_id=approved.project_id
				LEFT JOIN design_selection selection ON selection.project_id=approved.project_id
				WHERE approved.project_id=runtime_task.project_id
				AND (selection.version IS NULL OR selection.version=approved.mockup_run_id)
				AND runtime_task.workflow_step>=COALESCE(selection.developer_floor,6)
				AND (runtime_task.workflow_step=COALESCE(selection.developer_floor,6) OR EXISTS (
					SELECT 1 FROM runtime_task previous WHERE previous.project_id=runtime_task.project_id
					AND previous.workflow_step=runtime_task.workflow_step-1 AND previous.state='passed'
				))
			))
		)
		ORDER BY rowid LIMIT 1
	`, designStep))
	if err != nil {
		return Task{}, err
	}
	if task.workflowStep >= developerStep {
		task.Prompt, err = developerPrompt(ctx, tx, task)
		if err != nil {
			return Task{}, err
		}
	} else if task.workflowStep > 0 && task.workflowStep != mockupStep {
		task.Prompt, err = workflowPrompt(ctx, tx, task)
		if err != nil {
			return Task{}, err
		}
	}
	now := time.Now().Unix()
	if _, err := tx.ExecContext(ctx, "UPDATE runtime_task SET state='dispatching', prompt=?, updated_at=? WHERE id=?", task.Prompt, now, task.ID); err != nil {
		return Task{}, err
	}
	if err := record(ctx, tx, task.ID, "dispatching", "", now); err != nil {
		return Task{}, err
	}
	task.State = "dispatching"
	return task, tx.Commit()
}

func (s *Service) transition(ctx context.Context, task Task, state, code, output string) error {
	if state == "passed" && (task.workflowStep == mockupStep || task.revision) {
		normalized, err := normalizeMockup(output)
		if err != nil {
			state, code, output = "failed", "invalid_mockup", ""
		} else {
			output = normalized
		}
	}
	if task.State == "cancelling" && task.workflowStep >= developerStep && state == "passed" {
		state, code, output = "cancelled", "cancel_requested", ""
	}
	var build runnerResult
	var failedSource string
	if state == "passed" && task.workflowStep >= developerStep {
		files, parseErr := workspace.Parse(output)
		if parseErr == nil {
			result, buildErr := s.buildProject(ctx, files)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if buildErr != nil || !result.OK {
				failedSource = output
				state, code, output = "failed", "project_build_failed", result.Log
				if buildErr != nil {
					code, output = "runner_unavailable", "Không kết nối được môi trường build hoặc quá thời hạn."
				}
			} else {
				build = result
			}
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().Unix()
	if state == "passed" && task.workflowStep >= developerStep {
		// A stale response cannot publish a checkpoint for a cancelled/retried run.
		var current bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM runtime_task WHERE id=? AND run_id=? AND state=?)",
			task.ID, task.runID, task.State).Scan(&current); err != nil || !current {
			return err
		}
		if _, err := workspace.Parse(output); err != nil {
			state, code, output = "failed", "invalid_static_source", ""
		} else if err := s.saveCheckpoint(ctx, tx, task, output, now, build, ""); err != nil {
			state, code, output = "failed", "static_build_failed", ""
		} else {
			output = build.Log
		}
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE runtime_task SET state=?,code=?,output=?,updated_at=? WHERE id=? AND state=? AND run_id=?
	`, state, code, output, now, task.ID, task.State, task.runID)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil || n == 0 {
		return err
	}
	if failedSource != "" {
		if _, err := tx.ExecContext(ctx, "INSERT INTO workspace_attempt VALUES (?,?,?,?,?)", task.runID, task.ID, failedSource, output, now); err != nil {
			return err
		}
	}
	if err := record(ctx, tx, task.ID, state, code, now); err != nil {
		return err
	}
	if state == "paused" && (code == "usage_limited" || code == "chatgpt_login_required") {
		if _, err := tx.ExecContext(ctx, `UPDATE runtime_account SET blocked=?,last_error=?,hold_version=hold_version+1,
			quota_held_at_ms=CASE WHEN ?='usage_limited' THEN ? ELSE 0 END WHERE id=?`,
			code, code, code, time.Now().UnixMilli(), task.AccountID); err != nil {
			return err
		}
		if err := auditAccount(ctx, tx, task.AccountID, "account_paused", code, task.ID); err != nil {
			return err
		}
	} else if code != "" && code != "ok" && state != "cancelled" {
		if _, err := tx.ExecContext(ctx, "UPDATE runtime_account SET last_error=? WHERE id=?", code, task.AccountID); err != nil {
			return err
		}
	}
	if state == "passed" && task.revision {
		if _, err := tx.ExecContext(ctx, "UPDATE design_selection SET version=? WHERE project_id=?", task.runID, task.ProjectID); err != nil {
			return err
		}
		if err := auditDesign(ctx, tx, task.ProjectID, task.runID, "selected"); err != nil {
			return err
		}
	}
	if state == "passed" && task.workflowStep == designStep {
		if _, err := tx.ExecContext(ctx, "UPDATE project SET status='design_ready' WHERE id=?", task.ProjectID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Service) changeTask(ctx context.Context, id string, retry bool) error {
	return s.changeTaskAccount(ctx, id, retry, "")
}

func (s *Service) changeTaskAccount(ctx context.Context, id string, retry bool, alternate string) error {
	if alternate != "" {
		if !validAccount(alternate) || !retry {
			return errInvalid
		}
		info, err := s.callWorker(ctx, alternate, workerrpc.Request{Action: "account"})
		if err != nil || info.Auth != "authenticated" || !info.SandboxReady || info.Busy {
			return errState
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	task, err := scanTask(tx.QueryRowContext(ctx, taskQuery+" WHERE id=?", id))
	if err != nil {
		return err
	}
	now := time.Now().Unix()
	state, code := "cancelled", "cancel_requested"
	if retry {
		if task.Attempt >= 4 || (task.State != "paused" && task.State != "failed" && task.State != "timed_out" && task.State != "cancelled") {
			return errState
		}
		if task.revision {
			current, busy, err := selectedDesign(ctx, tx, task.ProjectID)
			if err != nil {
				return err
			}
			var allowed bool
			if err := tx.QueryRowContext(ctx, `
				SELECT (SELECT r.task_id FROM design_revision r JOIN runtime_task t ON t.id=r.task_id
					 WHERE t.project_id=? ORDER BY r.id DESC LIMIT 1)=? AND
					EXISTS(SELECT 1 FROM design_revision WHERE task_id=? AND base_version=?) AND
					NOT EXISTS(SELECT 1 FROM workflow_design_approval WHERE project_id=?)
			`, task.ProjectID, id, id, current, task.ProjectID).Scan(&allowed); err != nil {
				return err
			}
			if !allowed || (busy && task.State != "paused") {
				return errState
			}
		}
		if task.workflowStep >= developerStep {
			var floor int
			if err := tx.QueryRowContext(ctx, "SELECT COALESCE((SELECT developer_floor FROM design_selection WHERE project_id=?),6)",
				task.ProjectID).Scan(&floor); err != nil {
				return err
			}
			if task.workflowStep < floor {
				return errState
			}
		}
		var enabled bool
		if err := tx.QueryRowContext(ctx, "SELECT enabled FROM runtime_agent WHERE id=?", task.AgentID).Scan(&enabled); err != nil {
			return err
		}
		if !enabled {
			return errState
		}
		account := task.AccountID
		if alternate != "" {
			var assigned, blocked string
			if err := tx.QueryRowContext(ctx, `
				SELECT COALESCE((SELECT account_id FROM project WHERE id=?),agent.account_id), original.blocked
				FROM runtime_agent agent JOIN runtime_account original ON original.id=? WHERE agent.id=?
			`, task.ProjectID, task.AccountID, task.AgentID).Scan(&assigned, &blocked); err != nil {
				return err
			}
			if task.State != "failed" || task.Code != "worker_interrupted" || blocked != "" ||
				alternate != assigned || alternate == task.AccountID {
				return errState
			}
			account = alternate
		}
		var available bool
		if err := tx.QueryRowContext(ctx, "SELECT enabled=1 AND blocked='' FROM runtime_account WHERE id=?", account).Scan(&available); err != nil {
			return err
		}
		if !available {
			return errState
		}
		if task.State != "paused" {
			if err := requireQueueSpace(ctx, tx, 1); err != nil {
				return err
			}
		}
		state, code = "queued", ""
		_, err = tx.ExecContext(ctx, "UPDATE runtime_task SET state=?, code='', output='', attempt=attempt+1, run_id=?, updated_at=?,account_id=? WHERE id=?",
			state, randomID(), now, account, id)
		if err == nil && alternate != "" {
			err = auditAccount(ctx, tx, task.AccountID, "task_failover", "worker_interrupted", task.ID)
			code = "task_failover"
		}
	} else {
		switch task.State {
		case "queued", "paused":
		case "dispatching", "running":
			state = "cancelling"
		case "cancelling", "cancelled":
			return nil
		default:
			return errState
		}
		_, err = tx.ExecContext(ctx, "UPDATE runtime_task SET state=?,code=?,updated_at=? WHERE id=?", state, code, now, id)
	}
	if err != nil {
		return err
	}
	if err := record(ctx, tx, id, state, code, now); err != nil {
		return err
	}
	err = tx.Commit()
	if err == nil {
		s.notify()
	}
	return err
}
