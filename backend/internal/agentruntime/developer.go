package agentruntime

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"xom-agent/internal/workerrpc"
	"xom-agent/internal/workspace"
)

const developerStep = 6

type developerArtifact struct {
	Version string           `json:"version"`
	Commit  string           `json:"commit"`
	Diff    string           `json:"diff"`
	Files   workspace.Bundle `json:"files"`
	Preview string           `json:"preview"`
	Build   string           `json:"build"`
}

type developerHistory struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
	Step    int    `json:"step"`
}

type developerView struct {
	Kind            string             `json:"kind"`
	ApprovedVersion string             `json:"approvedVersion,omitempty"`
	CanStart        bool               `json:"canStart"`
	State           string             `json:"state,omitempty"`
	Review          string             `json:"review,omitempty"`
	TaskID          string             `json:"taskId,omitempty"`
	History         []developerHistory `json:"history"`
	Artifact        *developerArtifact `json:"artifact,omitempty"`
}

func (s *Service) developerView(ctx context.Context, id, version string) (developerView, error) {
	view := developerView{History: []developerHistory{}}
	var floor int
	err := s.db.QueryRowContext(ctx, `
		SELECT p.kind, COALESCE(a.mockup_run_id,''), COALESCE(d.developer_floor,6)
		FROM project p LEFT JOIN workflow_design_approval a ON a.project_id=p.id
		LEFT JOIN design_selection d ON d.project_id=p.id WHERE p.id=?`, id).Scan(&view.Kind, &view.ApprovedVersion, &floor)
	if errors.Is(err, sql.ErrNoRows) {
		return view, errProjectMissing
	}
	if err != nil {
		return view, err
	}
	var step int
	var runID, review string
	err = s.db.QueryRowContext(ctx, `
		SELECT id, state, workflow_step, run_id,
			COALESCE((SELECT decision FROM workspace_review WHERE run_id=runtime_task.run_id),'')
		FROM runtime_task WHERE project_id=? AND workflow_step>=? ORDER BY workflow_step DESC LIMIT 1
	`, id, floor).Scan(&view.TaskID, &view.State, &step, &runID, &review)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return view, err
	}
	view.CanStart = view.ApprovedVersion != "" && view.Kind == "idea" && step == 0
	rows, err := s.db.QueryContext(ctx, "SELECT run_id,git_commit,step FROM workspace_checkpoint WHERE project_id=? ORDER BY step DESC", id)
	if err != nil {
		return view, err
	}
	defer rows.Close()
	for rows.Next() {
		var row developerHistory
		if err := rows.Scan(&row.Version, &row.Commit, &row.Step); err != nil {
			return view, err
		}
		view.History = append(view.History, row)
	}
	if err := rows.Err(); err != nil {
		return view, err
	}
	rows.Close()
	if version == "" && len(view.History) != 0 {
		version = view.History[0].Version
	}
	if version == "" {
		return view, nil
	}
	artifact := developerArtifact{Version: version, Build: workspace.BuildReport}
	var raw string
	err = s.db.QueryRowContext(ctx, "SELECT git_commit,diff,bundle FROM workspace_checkpoint WHERE project_id=? AND run_id=?",
		id, version).Scan(&artifact.Commit, &artifact.Diff, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return view, errMissing
	}
	if err != nil {
		return view, err
	}
	artifact.Files, err = workspace.Parse(raw)
	if err != nil {
		return view, err
	}
	artifact.Preview = workspace.Preview(artifact.Files)
	view.Artifact = &artifact
	if version == runID && view.State == "passed" && step > floor && view.ApprovedVersion != "" {
		view.Review = review
		if review == "" {
			view.Review = "pending"
		}
	}
	return view, nil
}

func (s *Service) startDeveloper(ctx context.Context, id, version string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var kind, approved string
	var floor int
	var started bool
	err = tx.QueryRowContext(ctx, `
		SELECT p.kind, COALESCE(a.mockup_run_id,''), COALESCE(d.developer_floor,6),
			EXISTS(SELECT 1 FROM runtime_task WHERE project_id=p.id AND workflow_step>=COALESCE(d.developer_floor,6))
		FROM project p LEFT JOIN workflow_design_approval a ON a.project_id=p.id
		LEFT JOIN design_selection d ON d.project_id=p.id WHERE p.id=?
	`, id).Scan(&kind, &approved, &floor, &started)
	if errors.Is(err, sql.ErrNoRows) {
		return errProjectMissing
	}
	if err != nil {
		return err
	}
	if kind != "idea" || approved == "" || approved != version {
		return errState
	}
	if started {
		return nil
	}
	if err := requireQueueSpace(ctx, tx, 2); err != nil {
		return err
	}
	if _, err := insertTask(ctx, tx, "developer", "Triển khai trang tĩnh", "Tạo bản đầu theo thiết kế đã duyệt.", id, floor); err != nil {
		return err
	}
	if _, err := insertTask(ctx, tx, "developer", "Hoàn thiện và build preview", "Rà soát responsive, nội dung và accessibility. Hoàn thiện bản đưa Owner duyệt.", id, floor+1); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE project SET status='developing' WHERE id=?", id); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.notify()
	return nil
}

func developerPrompt(ctx context.Context, tx *sql.Tx, task Task) (string, error) {
	var requirements, plan, design, mockup, previous, feedback string
	var floor int
	err := tx.QueryRowContext(ctx, `
		SELECT p.requirements, plan.output, design.output, mockup.output, COALESCE(d.developer_floor,6),
			COALESCE((SELECT bundle FROM workspace_checkpoint WHERE project_id=p.id AND step=? AND step>=COALESCE(d.developer_floor,6)),''),
			COALESCE((SELECT r.feedback FROM workspace_review r JOIN workspace_checkpoint c ON c.run_id=r.run_id
				WHERE c.project_id=p.id AND c.step=? AND c.step>=COALESCE(d.developer_floor,6) AND r.decision='changes_requested'),'')
		FROM project p
		JOIN workflow_design_approval a ON a.project_id=p.id
		JOIN runtime_task design ON design.run_id=a.design_run_id
		JOIN design_mockup_version mockup ON mockup.version=a.mockup_run_id AND mockup.project_id=p.id
		LEFT JOIN design_selection d ON d.project_id=p.id
		JOIN runtime_task prd ON prd.project_id=p.id AND prd.workflow_step=?
		JOIN workflow_plan_review plan ON plan.task_id=prd.id AND plan.run_id=prd.run_id AND plan.decision='approved'
		WHERE p.id=?
	`, task.workflowStep-1, task.workflowStep-1, planStep, task.ProjectID).
		Scan(&requirements, &plan, &design, &mockup, &floor, &previous, &feedback)
	if err != nil {
		return "", err
	}
	objective := "Triển khai bản đầu."
	if task.workflowStep == floor+1 {
		objective = "Rà soát bản trước và hoàn thiện hiển thị responsive, nội dung và accessibility."
	} else if task.workflowStep > floor+1 {
		objective = "Sửa theo phản hồi Owner, giữ nguyên thiết kế đã duyệt."
	}
	prompt := "Tạo website tĩnh. " + objective +
		" Ưu tiên mockup đã duyệt khi có khác biệt với đề xuất ban đầu. Giữ nguyên cấu trúc, palette, typography và các tiêu chí đã duyệt. Không bịa giá, URL hoặc dữ liệu. " +
		"Trả đúng một đối tượng JSON tên file → nội dung đầy đủ, tối đa 28 KiB, gồm index.html và tùy chọn styles.css, script.js. " +
		"Dùng HTML semantic và CSS responsive. Liên kết asset bằng tên file tương đối. Không thêm CDN, dependency, mẫu dữ liệu đã xác thực giả hoặc lệnh.\n\n" +
		"Yêu cầu Owner:\n" + requirements + "\n\nPRD đã duyệt:\n" + plan + "\n\nThiết kế và chỉ dẫn design system đã duyệt:\n" + design +
		"\n\nMockup đã duyệt:\n" + mockup + "\n\nSource bản trước:\n" + previous + "\n\nPhản hồi Owner:\n" + feedback
	if !workerrpc.ValidText(prompt, workerrpc.MaxDeveloperPrompt) {
		return "", errInvalid
	}
	return prompt, nil
}

func (s *Service) saveCheckpoint(ctx context.Context, tx *sql.Tx, task Task, raw string, now int64) error {
	var parent string
	if err := tx.QueryRowContext(ctx, "SELECT COALESCE((SELECT git_commit FROM workspace_checkpoint WHERE project_id=? ORDER BY step DESC LIMIT 1),'')",
		task.ProjectID).Scan(&parent); err != nil {
		return err
	}
	built, err := workspace.Save(ctx, s.WorkspaceRoot, task.ProjectID, task.runID, parent, task.Prompt, raw, task.CreatedAt)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO workspace_checkpoint (run_id,project_id,task_id,step,git_commit,diff,bundle,created_at)
		VALUES (?,?,?,?,?,?,?,?)
	`, task.runID, task.ProjectID, task.ID, task.workflowStep, built.Commit, built.Diff, raw, now); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE project SET status='build_ready' WHERE id=?
		AND ?>COALESCE((SELECT developer_floor FROM design_selection WHERE project_id=project.id),6)`, task.ProjectID, task.workflowStep)
	return err
}

func (s *Service) reviewDeveloper(ctx context.Context, id, version, decision, feedback string) error {
	feedback = strings.TrimSpace(feedback)
	if decision != "approved" && decision != "changes_requested" ||
		decision == "changes_requested" && !workerrpc.ValidText(feedback, 2000) ||
		decision == "approved" && feedback != "" {
		return errInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := requireProject(ctx, tx, id); err != nil {
		return err
	}
	var step int
	var current string
	err = tx.QueryRowContext(ctx, `
		SELECT t.workflow_step, COALESCE(c.run_id,'') FROM runtime_task t
		LEFT JOIN workspace_checkpoint c ON c.run_id=t.run_id
		WHERE t.project_id=? AND t.workflow_step>COALESCE((SELECT developer_floor FROM design_selection WHERE project_id=t.project_id),6)
		AND EXISTS(SELECT 1 FROM workflow_design_approval WHERE project_id=t.project_id)
		ORDER BY t.workflow_step DESC LIMIT 1
	`, id).Scan(&step, &current)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (current == "" || current != version) {
		return errState
	}
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO workspace_review VALUES (?,?,?,?) ON CONFLICT(run_id) DO NOTHING`,
		version, decision, feedback, time.Now().Unix())
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		if err != nil {
			return err
		}
		return errState
	}
	status := "qa_ready"
	if decision == "changes_requested" {
		if err := requireQueueSpace(ctx, tx, 1); err != nil {
			return err
		}
		if _, err := insertTask(ctx, tx, "developer", "Chỉnh sửa bản build", feedback, id, step+1); err != nil {
			return err
		}
		status = "developing"
	}
	if _, err := tx.ExecContext(ctx, "UPDATE project SET status=? WHERE id=?", status, id); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.notify()
	return nil
}
