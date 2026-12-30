package agentruntime

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"xom-agent/internal/workerrpc"
	"xom-agent/internal/workspace"
)

func developerSource(ctx context.Context, db rowReader, task Task) (string, error) {
	var raw string
	err := db.QueryRowContext(ctx, `SELECT COALESCE(
 (SELECT bundle FROM workspace_attempt WHERE task_id=? ORDER BY rowid DESC LIMIT 1),
 (SELECT bundle FROM workspace_checkpoint WHERE project_id=? AND step<? ORDER BY step DESC LIMIT 1),
 (SELECT bundle FROM workspace_import WHERE project_id=?),'')`, task.ID, task.ProjectID, task.workflowStep, task.ProjectID).Scan(&raw)
	return raw, err
}

func sourceContext(raw string) string {
	if len(raw) < 100<<10 {
		return raw
	}
	files, err := workspace.Parse(raw)
	if err != nil {
		return ""
	}
	var out strings.Builder
	for _, name := range slices.Sorted(maps.Keys(files)) {
		fmt.Fprintf(&out, "%s (%d bytes)\n", name, len(files[name]))
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if workspace.IsBinary(name) || out.Len()+len(files[name]) > 100<<10 {
			continue
		}
		fmt.Fprintf(&out, "\n%s\n%s\n", name, files[name])
	}
	return out.String()
}

func (s *Service) developerReferences(ctx context.Context, id string) ([]workerrpc.ReferenceImage, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT media_type,data FROM developer_reference WHERE task_id=? ORDER BY position", id)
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

// Rollback appends a new checkpoint. The old review remains attached to its exact run.
func (s *Service) rollback(ctx context.Context, id, current, target string) error {
	if current == target || current == "" || target == "" {
		return errInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var raw, web, log string
	var step int
	err = tx.QueryRowContext(ctx, `
 SELECT old.bundle,old.web,old.build_log,latest.workflow_step
 FROM runtime_task latest JOIN workspace_checkpoint old ON old.project_id=latest.project_id
 JOIN workflow_design_approval a ON a.project_id=latest.project_id
 LEFT JOIN design_selection d ON d.project_id=a.project_id
 WHERE latest.project_id=? AND latest.state='passed' AND latest.run_id=? AND old.run_id=?
 AND old.step>=COALESCE(d.developer_floor,6) AND old.step<latest.workflow_step
 AND latest.workflow_step=(SELECT MAX(workflow_step) FROM runtime_task WHERE project_id=latest.project_id)
 `, id, current, target).Scan(&raw, &web, &log, &step)
	if errors.Is(err, sql.ErrNoRows) {
		return errState
	}
	if err != nil {
		return err
	}
	taskID, err := insertTask(ctx, tx, "developer", "Khôi phục checkpoint", "Khôi phục "+target, id, step+1)
	if err != nil {
		return err
	}
	task, err := scanTask(tx.QueryRowContext(ctx, taskQuery+"WHERE id=?", taskID))
	if err != nil {
		return err
	}
	now := time.Now().Unix()
	if err := s.saveCheckpoint(ctx, tx, task, raw, now, runnerResult{Web: json.RawMessage(web), Log: log}, target); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE runtime_task SET state='passed',code='rollback',output=? WHERE id=?", task.Prompt, taskID); err != nil {
		return err
	}
	if err := record(ctx, tx, taskID, "passed", "rollback", now); err != nil {
		return err
	}
	return tx.Commit()
}
