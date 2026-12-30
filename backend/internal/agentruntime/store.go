package agentruntime

import (
	"context"
	"crypto/rand"
	"database/sql"
	"embed"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode"

	"xom-agent/internal/workerrpc"
)

//go:embed agents/*.md
var templates embed.FS

var roles = []struct {
	id, name string
	seconds  int
}{
	{"leader", "Leader", 300}, {"research", "Research", 300}, {"designer", "Designer", 600},
	{"developer", "Developer", 900}, {"qa", "QA & Security", 600}, {"growth", "Growth", 300},
}

var (
	errInvalid        = errors.New("invalid_input")
	errMissing        = errors.New("not_found")
	errProjectMissing = errors.New("project_not_found")
	errState          = errors.New("state_conflict")
	errFull           = errors.New("queue_full")
)

type caller interface {
	Call(context.Context, workerrpc.Request) (workerrpc.Result, error)
}

type Service struct {
	WorkspaceRoot string
	ProjectSocket string
	player        previewSession
	db            *sql.DB
	workers       map[string]caller
	wake          chan struct{}
}

type Agent struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Instruction   string `json:"instruction"`
	Enabled       bool   `json:"enabled"`
	Timeout       int    `json:"timeout"`
	MockupTimeout int    `json:"mockupTimeout"`
	AccountID     string `json:"accountId"`
}

type Summary struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId,omitempty"`
	AccountID string `json:"accountId"`
	AgentID   string `json:"agentId"`
	Title     string `json:"title"`
	State     string `json:"state"`
	Code      string `json:"code"`
	Attempt   int    `json:"attempt"`
	CreatedAt int64  `json:"createdAt"`
	UpdatedAt int64  `json:"updatedAt"`
}

type Task struct {
	RecoveryRetry bool   `json:"recoveryRetry,omitempty"`
	WorkerJob     string `json:"workerJob"`
	Summary
	Prompt       string `json:"prompt"`
	Output       string `json:"output"`
	runID        string
	instruction  string
	Timeout      int   `json:"timeout"`
	StartedMS    int64 `json:"startedMs"`
	DurationMS   int64 `json:"durationMs"`
	ServerMS     int64 `json:"serverMs"`
	workflowStep int
	revision     bool
}

type Event struct {
	ID         int64  `json:"id"`
	TaskID     string `json:"taskId"`
	State      string `json:"state"`
	Code       string `json:"code"`
	OccurredAt int64  `json:"occurredAt"`
	AccountID  string `json:"accountId"`
	Subject    string `json:"subject,omitempty"`
}

func New(ctx context.Context, db *sql.DB, first caller, second ...caller) (*Service, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	for _, role := range roles {
		instruction, err := templates.ReadFile("agents/" + role.id + ".md")
		if err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO runtime_agent (id,name,instruction,enabled,timeout) VALUES (?, ?, ?, 1, ?) ON CONFLICT(id) DO NOTHING`,
			role.id, role.name, strings.TrimSpace(string(instruction)), role.seconds); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	workers := map[string]caller{"01": first}
	if len(second) > 0 {
		workers["02"] = second[0]
	}
	return &Service{ProjectSocket: ProjectSocket, db: db, workers: workers, wake: make(chan struct{}, 1)}, nil
}

func (s *Service) agents(ctx context.Context) ([]Agent, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, name, instruction, enabled, timeout, mockup_timeout, account_id FROM runtime_agent ORDER BY rowid")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]Agent, 0, len(roles))
	for rows.Next() {
		var a Agent
		if err := rows.Scan(&a.ID, &a.Name, &a.Instruction, &a.Enabled, &a.Timeout, &a.MockupTimeout, &a.AccountID); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

func (s *Service) changeAgent(ctx context.Context, id, instruction string, enabled bool, timeout int, mockup *int) error {
	instruction = strings.TrimSpace(instruction)
	if !workerrpc.ValidText(instruction, 4096) || timeout < 15 || timeout > workerrpc.MaxTaskTimeoutSeconds || (mockup != nil && (id != "designer" || *mockup < 15 || *mockup > workerrpc.MaxTaskTimeoutSeconds)) {
		return errInvalid
	}
	result, err := s.db.ExecContext(ctx, "UPDATE runtime_agent SET instruction=?, enabled=?, timeout=?,mockup_timeout=COALESCE(?,mockup_timeout) WHERE id=?",
		instruction, enabled, timeout, mockup, id)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		if err != nil {
			return err
		}
		return errMissing
	}
	return nil
}

func randomID() string {
	id := make([]byte, 16)
	rand.Read(id)
	return hex.EncodeToString(id)
}

const summaryColumns = "id, agent_id, title, state, code, attempt, created_at, updated_at, COALESCE(project_id, ''), account_id"

type rowReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func requireProject(ctx context.Context, db rowReader, id string) error {
	var exists int
	err := db.QueryRowContext(ctx, "SELECT 1 FROM project WHERE id=?", id).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return errProjectMissing
	}
	return err
}

func (s *Service) list(ctx context.Context, projectID string) ([]Summary, error) {
	query := "SELECT " + summaryColumns + " FROM runtime_task"
	var args []any
	if projectID != "" {
		if err := requireProject(ctx, s.db, projectID); err != nil {
			return nil, err
		}
		query += " WHERE project_id=?"
		args = append(args, projectID)
	}
	rows, err := s.db.QueryContext(ctx, query+" ORDER BY rowid DESC LIMIT 100", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Summary{}
	for rows.Next() {
		var item Summary
		if err := rows.Scan(summaryFields(&item)...); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func summaryFields(t *Summary) []any {
	return []any{&t.ID, &t.AgentID, &t.Title, &t.State, &t.Code, &t.Attempt, &t.CreatedAt, &t.UpdatedAt, &t.ProjectID, &t.AccountID}
}

// Resolve queued tasks (including retries) against current settings. Claim freezes the value.
const taskBudget = `CASE WHEN state='queued' THEN (
 SELECT CASE WHEN runtime_task.workflow_step=5 OR EXISTS(SELECT 1 FROM design_revision WHERE task_id=runtime_task.id)
 THEN a.mockup_timeout ELSE a.timeout END FROM runtime_agent a WHERE a.id=runtime_task.agent_id
) ELSE timeout END`
const taskQuery = "SELECT " + summaryColumns + ", prompt, output, run_id, instruction, " + taskBudget + `,
 started_ms, duration_ms,
 expired_research_run IS run_id AND attempt=4 AND state='timed_out' AND code='deadline',
 COALESCE(workflow_step, 0), EXISTS(SELECT 1 FROM design_revision WHERE task_id=runtime_task.id)
 FROM runtime_task `

func scanTask(row *sql.Row) (Task, error) {
	var t Task
	t.ServerMS = time.Now().UnixMilli()
	args := append(summaryFields(&t.Summary), &t.Prompt, &t.Output, &t.runID, &t.instruction, &t.Timeout, &t.StartedMS, &t.DurationMS, &t.RecoveryRetry, &t.workflowStep, &t.revision)
	err := row.Scan(args...)
	t.WorkerJob = t.runID
	if errors.Is(err, sql.ErrNoRows) {
		err = errMissing
	}
	return t, err
}

func (s *Service) task(ctx context.Context, id string) (Task, error) {
	return scanTask(s.db.QueryRowContext(ctx, taskQuery+"WHERE id = ?", id))
}

func (s *Service) enqueue(ctx context.Context, agentID, title, prompt, projectID string) (Task, error) {
	title, prompt = strings.TrimSpace(title), strings.TrimSpace(prompt)
	if !workerrpc.ValidText(title, 240) || strings.IndexFunc(title, unicode.IsControl) != -1 || !workerrpc.ValidText(prompt, 8192) {
		return Task{}, errInvalid
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Task{}, err
	}
	defer tx.Rollback()
	if projectID != "" {
		if err := requireProject(ctx, tx, projectID); err != nil {
			return Task{}, err
		}
	}
	if err := requireQueueSpace(ctx, tx, 1); err != nil {
		return Task{}, err
	}
	id, err := insertTask(ctx, tx, agentID, title, prompt, projectID, 0)
	if err != nil {
		return Task{}, err
	}
	if err := tx.Commit(); err != nil {
		return Task{}, err
	}
	s.notify()
	return s.task(ctx, id)
}

func requireQueueSpace(ctx context.Context, tx *sql.Tx, additional int) error {
	var count int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM runtime_task WHERE state IN ('queued','paused')").Scan(&count); err != nil {
		return err
	}
	if count+additional > 100 {
		return errFull
	}
	return nil
}

func insertTask(ctx context.Context, tx *sql.Tx, agentID, title, prompt, projectID string, step int) (string, error) {
	id, now := randomID(), time.Now().Unix()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO runtime_task (id, run_id, agent_id, title, prompt, instruction, timeout, state, created_at, updated_at, project_id, workflow_step, account_id)
		SELECT ?, ?, id, ?, ?, instruction, timeout, 'queued', ?, ?, NULLIF(?, ''), NULLIF(?, 0),
			COALESCE((SELECT account_id FROM project WHERE id=?), account_id)
		FROM runtime_agent WHERE id=? AND enabled=1
	`, id, id, title, prompt, now, now, projectID, step, projectID, agentID)
	if err != nil {
		return "", err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "", errState
	}
	return id, record(ctx, tx, id, "queued", "", now)
}

func record(ctx context.Context, tx *sql.Tx, id, state, code string, now int64) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO runtime_event (task_id, state, code, occurred_at) VALUES (?,?,?,?)", id, state, code, now)
	return err
}

func (s *Service) notify() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}
