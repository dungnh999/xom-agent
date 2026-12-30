package agentruntime

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"xom-agent/internal/workerrpc"
)

const (
	planStep   = 3
	designStep = 4
)

var planningSteps = [...]struct{ agent, title, prompt string }{
	{"leader", "Phân tích yêu cầu", "Phân tích mục tiêu, phạm vi, dữ kiện và câu hỏi cần Owner xác nhận."},
	{"research", "Nghiên cứu", "Đề xuất phương án và ghi rõ nguồn hoặc giả định. Không bịa giá, thông số hay liên kết."},
	{"leader", "Lập kế hoạch (PRD)", "Viết PRD để Owner duyệt, tối đa khoảng 500 từ. Trình bày mục tiêu, phạm vi, thứ tự triển khai, tiêu chí nghiệm thu và quyết định cần duyệt. Dùng dữ liệu đã có. Ghi ngắn các giả định và câu hỏi còn mở."},
	{"designer", "Đề xuất thiết kế", "Dựa trên kế hoạch đã duyệt, mô tả thiết kế, bố cục, responsive và tiêu chí UI để Owner xem xét. Chỉ trả văn bản."},
}

type workflowStage struct {
	Step        int    `json:"step"`
	ID          string `json:"id"`
	AgentID     string `json:"agentId"`
	Title       string `json:"title"`
	State       string `json:"state"`
	AccountID   string `json:"accountId"`
	BlockReason string `json:"blockReason,omitempty"`
}

type planReview struct {
	State   string `json:"state"`
	Version string `json:"version,omitempty"`
	Output  string `json:"output,omitempty"`
}

type workflowView struct {
	Stages []workflowStage `json:"stages"`
	Plan   planReview      `json:"plan"`
}

func (s *Service) workflow(ctx context.Context, projectID string) (workflowView, error) {
	if err := requireProject(ctx, s.db, projectID); err != nil {
		return workflowView{}, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT workflow_step, id, agent_id, title, state, account_id,
			CASE WHEN state IN ('queued','dispatching','running','cancelling','paused') THEN
			  COALESCE((SELECT CASE WHEN enabled=0 THEN 'account_disabled' WHEN blocked<>'' THEN blocked
			                        WHEN offline=1 THEN 'worker_offline' ELSE '' END
			            FROM runtime_account WHERE id=runtime_task.account_id), '') ELSE '' END,
			CASE WHEN workflow_step=? AND state='passed' THEN run_id ELSE '' END,
			CASE WHEN workflow_step=? AND state='passed' THEN output ELSE '' END,
			EXISTS(SELECT 1 FROM workflow_plan_review review
				WHERE review.task_id=runtime_task.id AND review.run_id=runtime_task.run_id AND review.decision='approved')
		FROM runtime_task WHERE project_id=? AND workflow_step IS NOT NULL ORDER BY workflow_step
	`, planStep, planStep, projectID)
	if err != nil {
		return workflowView{}, err
	}
	defer rows.Close()
	result := workflowView{Stages: []workflowStage{}, Plan: planReview{State: "waiting"}}
	for rows.Next() {
		var stage workflowStage
		var approved bool
		var version, output string
		if err := rows.Scan(&stage.Step, &stage.ID, &stage.AgentID, &stage.Title, &stage.State, &stage.AccountID, &stage.BlockReason, &version, &output, &approved); err != nil {
			return workflowView{}, err
		}
		if stage.Step == planStep && stage.State == "passed" {
			result.Plan = planReview{State: "pending", Version: version, Output: output}
			if approved {
				result.Plan.State = "approved"
			}
		}
		result.Stages = append(result.Stages, stage)
	}
	return result, rows.Err()
}

func (s *Service) startWorkflow(ctx context.Context, projectID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var mode string
	var started bool
	err = tx.QueryRowContext(ctx, `
		SELECT mode, EXISTS(SELECT 1 FROM runtime_task WHERE project_id=project.id AND workflow_step IS NOT NULL)
		FROM project WHERE id=?
	`, projectID).Scan(&mode, &started)
	if errors.Is(err, sql.ErrNoRows) {
		return errProjectMissing
	}
	if err != nil || started {
		return err
	}
	if mode == "manual" {
		return errState
	}
	if err := requireQueueSpace(ctx, tx, len(planningSteps)); err != nil {
		return err
	}
	for i, stage := range planningSteps {
		if _, err := insertTask(ctx, tx, stage.agent, stage.title, stage.prompt, projectID, i+1); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.notify()
	return nil
}

func (s *Service) reviewPlan(ctx context.Context, projectID, version, decision, feedback string) error {
	feedback = strings.TrimSpace(feedback)
	if decision != "approved" && decision != "changes_requested" ||
		decision == "approved" && feedback != "" ||
		decision == "changes_requested" && !workerrpc.ValidText(feedback, 1000) {
		return errInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := requireProject(ctx, tx, projectID); err != nil {
		return err
	}
	plan, err := scanTask(tx.QueryRowContext(ctx, taskQuery+"WHERE project_id=? AND workflow_step=?", projectID, planStep))
	if errors.Is(err, errMissing) {
		return errState
	}
	if err != nil {
		return err
	}
	if plan.State != "passed" || plan.runID != version || decision == "approved" && strings.TrimSpace(plan.Output) == "" {
		return errState
	}
	var decided bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM workflow_plan_review WHERE run_id=?)", version).Scan(&decided); err != nil {
		return err
	}
	if decided {
		return errState
	}
	now := time.Now().Unix()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO workflow_plan_review (run_id, task_id, decision, feedback, output, decided_at) VALUES (?,?,?,?,?,?)
	`, version, plan.ID, decision, feedback, plan.Output, now); err != nil {
		return err
	}
	if decision == "approved" {
		if _, err := tx.ExecContext(ctx, "UPDATE project SET status='designing' WHERE id=?", projectID); err != nil {
			return err
		}
	} else {
		if err := requireQueueSpace(ctx, tx, 1); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE runtime_task SET run_id=?, state='queued', attempt=1, code='', output='', updated_at=? WHERE id=?
		`, randomID(), now, plan.ID); err != nil {
			return err
		}
		if err := record(ctx, tx, plan.ID, "queued", "plan_revision_requested", now); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.notify()
	return nil
}

func workflowPrompt(ctx context.Context, tx *sql.Tx, task Task) (string, error) {
	stage := planningSteps[task.workflowStep-1]
	var name, kind, requirements, reference string
	if err := tx.QueryRowContext(ctx, "SELECT name, kind, requirements, reference_url FROM project WHERE id=?", task.ProjectID).
		Scan(&name, &kind, &requirements, &reference); err != nil {
		return "", err
	}
	var prompt strings.Builder
	prompt.WriteString(stage.prompt + "\nViết bằng ngôn ngữ của yêu cầu Owner. Không chỉnh sửa tệp hoặc triển khai.\n")
	prompt.WriteString("Dự án: " + name + " (" + kind + ")\nYêu cầu Owner:\n" + excerpt(requirements, 3000))
	if reference != "" {
		prompt.WriteString("\nURL tham khảo do Owner cung cấp: " + excerpt(reference, 220))
	}
	for step := 1; step < task.workflowStep; step++ {
		if task.workflowStep == designStep && step != planStep {
			continue
		}
		var output string
		if err := tx.QueryRowContext(ctx, "SELECT output FROM runtime_task WHERE project_id=? AND workflow_step=?",
			task.ProjectID, step).Scan(&output); err != nil {
			return "", err
		}
		budget := 950
		if task.workflowStep == designStep {
			budget = 3800
		}
		prompt.WriteString("\n\nKết quả bước " + strconv.Itoa(step) + ":\n" + excerpt(output, budget))
	}
	if task.workflowStep == planStep {
		var feedback, original string
		err := tx.QueryRowContext(ctx, `
			SELECT feedback, output FROM workflow_plan_review WHERE task_id=? AND decision='changes_requested' ORDER BY rowid DESC LIMIT 1
		`, task.ID).Scan(&feedback, &original)
		switch {
		case err == nil:
			prompt.WriteString("\n\nBản trước:\n" + excerpt(original, 1000) + "\nOwner yêu cầu sửa:\n" + feedback)
		case !errors.Is(err, sql.ErrNoRows):
			return "", err
		}
	}
	return prompt.String(), nil
}

func excerpt(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	for !utf8.RuneStart(value[limit]) {
		limit--
	}
	return value[:limit] + "\n[Đã rút gọn]"
}
