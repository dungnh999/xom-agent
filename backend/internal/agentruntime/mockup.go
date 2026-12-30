package agentruntime

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"xom-agent/internal/workerrpc"
)

const mockupStep = 5

const mockupPrompt = `Chuyển đề xuất thiết kế thành JSON cho mockup trang web, tối đa 3 mục nổi bật, 4 cột và 4 hàng so sánh, 4 FAQ. Viết bằng ngôn ngữ của Owner. Trả đúng một đối tượng JSON theo mẫu dưới đây. Các trường là văn bản thuần. Không thêm HTML, liên kết, mã lệnh hoặc dữ liệu chưa được xác nhận. Nếu giá hoặc thông số chưa biết, dùng "Cần xác nhận". Bỏ bảng hoặc FAQ bằng cách dùng mảng rỗng khi không phù hợp. Dùng disclosure cho thông báo affiliate nếu đề xuất có yêu cầu.
{"headline":"...","intro":"...","cta":"...","accent":"indigo","highlights":[{"title":"...","detail":"..."}],"columns":["..."],"rows":[["..."]],"faq":[{"title":"...","detail":"..."}],"disclosure":"..."}
Accent phải là indigo, teal, blue hoặc amber.

Đề xuất thiết kế:
`

type mockupItem struct {
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

type landingMockup struct {
	Headline   string       `json:"headline"`
	Intro      string       `json:"intro"`
	CTA        string       `json:"cta"`
	Accent     string       `json:"accent"`
	Highlights []mockupItem `json:"highlights"`
	Columns    []string     `json:"columns"`
	Rows       [][]string   `json:"rows"`
	FAQ        []mockupItem `json:"faq"`
	Disclosure string       `json:"disclosure"`
}

type mockupVersion struct {
	Version string          `json:"version"`
	Mockup  json.RawMessage `json:"mockup"`
}

type revisionView struct {
	ID         int    `json:"id"`
	TaskID     string `json:"taskId"`
	Base       string `json:"base"`
	Feedback   string `json:"feedback"`
	State      string `json:"state"`
	Version    string `json:"version,omitempty"`
	References int    `json:"references"`
}

type designDecision struct {
	Version string `json:"version"`
	Action  string `json:"action"`
	At      int64  `json:"at"`
}

type mockupView struct {
	DesignID      string           `json:"designId,omitempty"`
	DesignReady   bool             `json:"designReady"`
	TaskID        string           `json:"taskId,omitempty"`
	State         string           `json:"state,omitempty"`
	Version       string           `json:"version,omitempty"`
	Approved      bool             `json:"approved"`
	Busy          bool             `json:"busy"`
	DeveloperBusy bool             `json:"developerBusy"`
	Mockup        json.RawMessage  `json:"mockup,omitempty"`
	Versions      []mockupVersion  `json:"versions"`
	Revisions     []revisionView   `json:"revisions"`
	Decisions     []designDecision `json:"decisions"`
}

func normalizeMockup(output string) (string, error) {
	output = strings.TrimSpace(output)
	if strings.HasPrefix(output, "```") {
		_, output, _ = strings.Cut(output, "\n")
		if !strings.HasSuffix(output, "```") {
			return "", errInvalid
		}
		output = strings.TrimSpace(strings.TrimSuffix(output, "```"))
	}
	var spec landingMockup
	decoder := json.NewDecoder(strings.NewReader(output))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&spec) != nil || decoder.Decode(new(any)) != io.EOF ||
		!workerrpc.ValidText(spec.Headline, 240) || !workerrpc.ValidText(spec.Intro, 750) ||
		!workerrpc.ValidText(spec.CTA, 120) ||
		(spec.Disclosure != "" && !workerrpc.ValidText(spec.Disclosure, 600)) {
		return "", errInvalid
	}
	switch spec.Accent {
	case "indigo", "teal", "blue", "amber":
	default:
		return "", errInvalid
	}
	if len(spec.Highlights) > 3 || len(spec.FAQ) > 4 || len(spec.Columns) > 4 || len(spec.Rows) > 4 ||
		(len(spec.Columns) == 0) != (len(spec.Rows) == 0) {
		return "", errInvalid
	}
	for _, item := range append(append([]mockupItem{}, spec.Highlights...), spec.FAQ...) {
		if !workerrpc.ValidText(item.Title, 180) || !workerrpc.ValidText(item.Detail, 750) {
			return "", errInvalid
		}
	}
	for _, column := range spec.Columns {
		if !workerrpc.ValidText(column, 120) {
			return "", errInvalid
		}
	}
	for _, row := range spec.Rows {
		if len(row) != len(spec.Columns) {
			return "", errInvalid
		}
		for _, cell := range row {
			if !workerrpc.ValidText(cell, 320) {
				return "", errInvalid
			}
		}
	}
	data, err := json.Marshal(spec)
	return string(data), err
}

func (s *Service) mockup(ctx context.Context, projectID string) (mockupView, error) {
	view := mockupView{Versions: []mockupVersion{}, Revisions: []revisionView{}, Decisions: []designDecision{}}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return view, err
	}
	defer tx.Rollback()
	view.Version, view.Busy, err = selectedDesign(ctx, tx, projectID)
	if err != nil {
		return view, err
	}
	err = tx.QueryRowContext(ctx, `
		SELECT COALESCE(d.id,''), COALESCE(d.state='passed' AND trim(d.output)<>'',0),
			COALESCE(m.id,''), COALESCE(m.state,''),
			EXISTS(SELECT 1 FROM workflow_design_approval WHERE project_id=p.id AND mockup_run_id=? AND design_run_id=d.run_id),
			EXISTS(SELECT 1 FROM runtime_task WHERE project_id=p.id AND workflow_step>=6 AND state IN ('dispatching','running','cancelling'))
		FROM project p
		LEFT JOIN runtime_task d ON d.project_id=p.id AND d.workflow_step=?
		LEFT JOIN runtime_task m ON m.project_id=p.id AND m.workflow_step=?
		WHERE p.id=?
	`, view.Version, designStep, mockupStep, projectID).Scan(&view.DesignID, &view.DesignReady, &view.TaskID, &view.State, &view.Approved, &view.DeveloperBusy)
	if err != nil {
		return view, err
	}
	rows, err := tx.QueryContext(ctx, "SELECT version,output FROM design_mockup_version WHERE project_id=? ORDER BY revision_id", projectID)
	if err != nil {
		return view, err
	}
	for rows.Next() {
		var item mockupVersion
		var output string
		if err := rows.Scan(&item.Version, &output); err != nil {
			rows.Close()
			return view, err
		}
		item.Mockup = json.RawMessage(output)
		view.Versions = append(view.Versions, item)
		if item.Version == view.Version {
			view.Mockup = item.Mockup
		}
	}
	if err := rows.Close(); err != nil {
		return view, err
	}
	if err := rows.Err(); err != nil {
		return view, err
	}
	rows, err = tx.QueryContext(ctx, `
		SELECT r.id, t.id, r.base_version, r.feedback, t.state, CASE WHEN t.state='passed' THEN t.run_id ELSE '' END,
			(SELECT count(*) FROM design_reference WHERE revision_id=r.id)
		FROM design_revision r JOIN runtime_task t ON t.id=r.task_id WHERE t.project_id=? ORDER BY r.id DESC`, projectID)
	if err != nil {
		return view, err
	}
	for rows.Next() {
		var item revisionView
		if err := rows.Scan(&item.ID, &item.TaskID, &item.Base, &item.Feedback, &item.State, &item.Version, &item.References); err != nil {
			rows.Close()
			return view, err
		}
		view.Revisions = append(view.Revisions, item)
	}
	if err := rows.Close(); err != nil {
		return view, err
	}
	if err := rows.Err(); err != nil {
		return view, err
	}
	rows, err = tx.QueryContext(ctx, `SELECT version,action,occurred_at FROM design_audit WHERE project_id=? ORDER BY id DESC`, projectID)
	if err != nil {
		return view, err
	}
	defer rows.Close()
	for rows.Next() {
		var item designDecision
		if err := rows.Scan(&item.Version, &item.Action, &item.At); err != nil {
			return view, err
		}
		view.Decisions = append(view.Decisions, item)
	}
	return view, rows.Err()
}

func (s *Service) startMockup(ctx context.Context, projectID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := requireProject(ctx, tx, projectID); err != nil {
		return err
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM runtime_task WHERE project_id=? AND workflow_step=?)",
		projectID, mockupStep).Scan(&exists); err != nil || exists {
		return err
	}
	design, err := scanTask(tx.QueryRowContext(ctx, taskQuery+"WHERE project_id=? AND workflow_step=?", projectID, designStep))
	if errors.Is(err, errMissing) {
		return errState
	}
	if err != nil {
		return err
	}
	if design.State != "passed" || strings.TrimSpace(design.Output) == "" {
		return errState
	}
	var requirements string
	if err := tx.QueryRowContext(ctx, "SELECT requirements FROM project WHERE id=?", projectID).Scan(&requirements); err != nil {
		return err
	}
	if err := requireQueueSpace(ctx, tx, 1); err != nil {
		return err
	}
	prompt := mockupPrompt + excerpt(design.Output, 4400) + "\n\nYêu cầu Owner:\n" + excerpt(requirements, 2000)
	if _, err := insertTask(ctx, tx, "designer", "Tạo mockup thiết kế", prompt, projectID, mockupStep); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.notify()
	return nil
}

func (s *Service) approveDesign(ctx context.Context, projectID, version string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	current, busy, err := selectedDesign(ctx, tx, projectID)
	if err != nil {
		return err
	}
	if busy || current == "" || version != current {
		return errState
	}
	result, err := tx.ExecContext(ctx, `
		INSERT INTO workflow_design_approval (project_id, design_run_id, mockup_run_id, approved_at)
		SELECT d.project_id, d.run_id, m.version, ? FROM runtime_task d
		JOIN design_mockup_version m ON m.project_id=d.project_id AND m.version=?
		WHERE d.project_id=? AND d.workflow_step=? AND d.state='passed'
		ON CONFLICT(project_id) DO NOTHING
	`, time.Now().Unix(), version, projectID, designStep)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errState
	}
	if _, err := tx.ExecContext(ctx, "UPDATE project SET status='design_approved' WHERE id=?", projectID); err != nil {
		return err
	}
	if err := auditDesign(ctx, tx, projectID, version, "approved"); err != nil {
		return err
	}
	return tx.Commit()
}
