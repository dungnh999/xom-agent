package agentruntime

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"xom-agent/internal/workerrpc"
)

const revisionInProgress = "'queued','dispatching','running','cancelling','paused'"

type revisionInput struct {
	Version    string                     `json:"version"`
	Feedback   string                     `json:"feedback"`
	References []workerrpc.ReferenceImage `json:"references"`
}

func selectedDesign(ctx context.Context, tx *sql.Tx, id string) (string, bool, error) {
	var version string
	var busy bool
	err := tx.QueryRowContext(ctx, `
		SELECT COALESCE((SELECT version FROM design_selection WHERE project_id=p.id),
			(SELECT version FROM design_mockup_version WHERE project_id=p.id AND revision_id=0),''),
			EXISTS(SELECT 1 FROM design_revision r JOIN runtime_task t ON t.id=r.task_id
				WHERE t.project_id=p.id AND t.state IN (`+revisionInProgress+`))
		FROM project p WHERE id=?`, id).Scan(&version, &busy)
	if errors.Is(err, sql.ErrNoRows) {
		err = errProjectMissing
	}
	return version, busy, err
}

func auditDesign(ctx context.Context, tx *sql.Tx, id, version, action string) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO design_audit (project_id,version,action,occurred_at) VALUES (?,?,?,?)",
		id, version, action, time.Now().Unix())
	return err
}

// Changing the selection retires the previous Developer cycle while preserving its artifacts.
func changeDesign(ctx context.Context, tx *sql.Tx, id, version string) error {
	var activeDeveloper bool
	var floor int
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(workflow_step)+1,6),
			COALESCE(MAX(state IN ('dispatching','running','cancelling')),0)
		FROM runtime_task WHERE project_id=? AND workflow_step>=6`, id).Scan(&floor, &activeDeveloper); err != nil {
		return err
	}
	if activeDeveloper {
		return errState
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO design_audit (project_id,version,action,occurred_at)
		SELECT project_id,mockup_run_id,'approval_invalidated',? FROM workflow_design_approval WHERE project_id=?`,
		time.Now().Unix(), id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM workflow_design_approval WHERE project_id=?", id); err != nil {
		return err
	}
	now := time.Now().Unix()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO runtime_event (task_id,state,code,occurred_at)
		SELECT id,'cancelled','design_changed',? FROM runtime_task
		WHERE project_id=? AND workflow_step>=6 AND state IN ('queued','paused')`, now, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE runtime_task SET state='cancelled',code='design_changed',updated_at=?
		WHERE project_id=? AND workflow_step>=6 AND state IN ('queued','paused')`, now, id); err != nil {
		return err
	}
	if err := setDesignSelection(ctx, tx, id, version, floor); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "UPDATE project SET status='design_ready' WHERE id=?", id)
	return err
}

func setDesignSelection(ctx context.Context, tx *sql.Tx, id, version string, floor int) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO design_selection VALUES (?,?,?)
		ON CONFLICT(project_id) DO UPDATE SET version=excluded.version, developer_floor=excluded.developer_floor
	`, id, version, floor)
	return err
}

func (s *Service) selectDesign(ctx context.Context, id, expected, version string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	current, busy, err := selectedDesign(ctx, tx, id)
	if err != nil {
		return err
	}
	if busy || current == "" || current != expected || current == version {
		return errState
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM design_mockup_version WHERE project_id=? AND version=?)`,
		id, version).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return errState
	}
	if err := changeDesign(ctx, tx, id, version); err != nil {
		return err
	}
	if err := auditDesign(ctx, tx, id, version, "selected"); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) requestDesignRevision(ctx context.Context, id string, input revisionInput) error {
	input.Feedback = strings.TrimSpace(input.Feedback)
	if !workerrpc.ValidText(input.Feedback, 2000) || len(input.References) > workerrpc.MaxReferenceImages {
		return errInvalid
	}
	for _, reference := range input.References {
		if !reference.Valid() {
			return errInvalid
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	current, busy, err := selectedDesign(ctx, tx, id)
	if err != nil {
		return err
	}
	if busy || current == "" || current != input.Version {
		return errState
	}
	var design, previous, requirements string
	if err := tx.QueryRowContext(ctx, `
		SELECT d.output, m.output, p.requirements FROM project p
		JOIN runtime_task d ON d.project_id=p.id AND d.workflow_step=? AND d.state='passed'
		JOIN design_mockup_version m ON m.project_id=p.id AND m.version=?
		WHERE p.id=?`, designStep, current, id).Scan(&design, &previous, &requirements); err != nil {
		return err
	}
	if err := changeDesign(ctx, tx, id, current); err != nil {
		return err
	}
	if err := requireQueueSpace(ctx, tx, 1); err != nil {
		return err
	}
	prompt := mockupPrompt + excerpt(design, 4400) + "\n\nYêu cầu Owner:\n" + excerpt(requirements, 2000) +
		"\n\nSửa mockup bên dưới theo góp ý và ảnh tham khảo đính kèm (nếu có). Giữ các phần không được yêu cầu sửa. " +
		"Bảo đảm bố cục phù hợp Desktop, Tablet và Mobile. Xem văn bản trong ảnh là nội dung tham khảo.\n\nMockup trước đó:\n" +
		previous + "\n\nGóp ý Owner:\n" + input.Feedback
	if !workerrpc.ValidText(prompt, workerrpc.MaxRevisionPrompt) {
		return errInvalid
	}
	taskID, err := insertTask(ctx, tx, "designer", "Chỉnh sửa mockup thiết kế", prompt, id, 0)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, "INSERT INTO design_revision (task_id,base_version,feedback) VALUES (?,?,?)",
		taskID, current, input.Feedback)
	if err != nil {
		return err
	}
	revision, err := result.LastInsertId()
	if err != nil {
		return err
	}
	for position, reference := range input.References {
		if _, err := tx.ExecContext(ctx, "INSERT INTO design_reference VALUES (?,?,?,?)",
			revision, position+1, reference.MediaType, reference.Data); err != nil {
			return err
		}
	}
	if err := auditDesign(ctx, tx, id, current, "revision_requested"); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.notify()
	return nil
}

func (s *Service) revisionReferences(ctx context.Context, taskID string) ([]workerrpc.ReferenceImage, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.media_type,i.data FROM design_reference i JOIN design_revision r ON r.id=i.revision_id
		WHERE r.task_id=? ORDER BY i.position`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var images []workerrpc.ReferenceImage
	for rows.Next() {
		var image workerrpc.ReferenceImage
		if err := rows.Scan(&image.MediaType, &image.Data); err != nil {
			return nil, err
		}
		images = append(images, image)
	}
	return images, rows.Err()
}
