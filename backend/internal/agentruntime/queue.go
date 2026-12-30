package agentruntime

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"xom-agent/internal/workerrpc"
)

const active = "state IN ('dispatching','running','cancelling')"

func (s *Service) Run(ctx context.Context) {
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
		if (task.workflowStep == planStep || task.workflowStep == mockupStep) && input.Timeout == defaultTaskTimeoutSeconds {
			input.Timeout = workerrpc.MaxTaskTimeoutSeconds
		}
	case "cancelling":
		input.Action = "cancel"
	default:
		input.Action = "status"
	}
	result, err := s.worker.Call(ctx, input)
	if err != nil {
		switch result.Code {
		case "sandbox_required":
			return s.transition(ctx, task, "paused", result.Code, "")
		case "invalid_request":
			if input.Action == "start" {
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
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Task{}, err
	}
	defer tx.Rollback()
	task, err := scanTask(tx.QueryRowContext(ctx, taskQuery+`
		WHERE state='queued'
		AND NOT EXISTS (SELECT 1 FROM runtime_task WHERE state IN ('dispatching','running','cancelling','paused'))
		AND EXISTS (SELECT 1 FROM runtime_agent a WHERE a.id=runtime_task.agent_id AND a.enabled=1)
		AND (workflow_step IS NULL OR workflow_step=1 OR EXISTS (
			SELECT 1 FROM runtime_task previous
			WHERE previous.project_id=runtime_task.project_id AND previous.workflow_step=runtime_task.workflow_step-1
			  AND previous.state='passed'
			  AND (runtime_task.workflow_step<>? OR EXISTS (
				SELECT 1 FROM workflow_plan_review review
				WHERE review.task_id=previous.id AND review.run_id=previous.run_id AND review.decision='approved'
			  ))
		))
		ORDER BY rowid LIMIT 1
	`, designStep))
	if err != nil {
		return Task{}, err
	}
	if task.workflowStep > 0 && task.workflowStep != mockupStep {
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
	if state == "passed" && task.workflowStep == mockupStep {
		normalized, err := normalizeMockup(output)
		if err != nil {
			state, code, output = "failed", "invalid_mockup", ""
		} else {
			output = normalized
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().Unix()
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
	if err := record(ctx, tx, task.ID, state, code, now); err != nil {
		return err
	}
	if state == "passed" && task.workflowStep == designStep {
		if _, err := tx.ExecContext(ctx, "UPDATE project SET status='design_ready' WHERE id=?", task.ProjectID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Service) changeTask(ctx context.Context, id string, retry bool) error {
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
		var enabled bool
		if err := tx.QueryRowContext(ctx, "SELECT enabled FROM runtime_agent WHERE id=?", task.AgentID).Scan(&enabled); err != nil {
			return err
		}
		if !enabled {
			return errState
		}
		if task.State != "paused" {
			if err := requireQueueSpace(ctx, tx, 1); err != nil {
				return err
			}
		}
		state, code = "queued", ""
		_, err = tx.ExecContext(ctx, "UPDATE runtime_task SET state=?, code='', output='', attempt=attempt+1, run_id=?, updated_at=? WHERE id=?",
			state, randomID(), now, id)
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
