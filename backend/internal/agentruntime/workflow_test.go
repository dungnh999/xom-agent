package agentruntime

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"xom-agent/internal/auth"
	"xom-agent/internal/workerrpc"
)

func TestPlanningWorkflowRequiresReviewOfCurrentPlan(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "workflow.sqlite")
	worker := &fakeNative{results: make(map[string]workerrpc.Result)}
	s, closeDB := openRuntime(t, path, worker)
	defer func() { closeDB() }()
	_, err := s.db.Exec(`
		INSERT INTO project (id,name,kind,reference_url,requirements,mode,created_at)
		VALUES ('project','VPS','idea',?,'So sánh các gói VPS','semi_auto',1)
	`, "https://example.test/"+strings.Repeat("a", 500))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.startWorkflow(ctx, "project"); err != nil {
		t.Fatal(err)
	}
	if err := s.startWorkflow(ctx, "project"); err != nil {
		t.Fatal("repeat start should be idempotent:", err)
	}
	viewWorkflow := func() workflowView {
		t.Helper()
		view, err := s.workflow(ctx, "project")
		if err != nil || len(view.Stages) != 4 {
			t.Fatalf("unexpected workflow response: %+v, %v", view, err)
		}
		return view
	}
	taskAt := func(step int) Task {
		t.Helper()
		task, err := s.task(ctx, viewWorkflow().Stages[step-1].ID)
		if err != nil {
			t.Fatal(err)
		}
		return task
	}
	finish := func(step int, output string) Task {
		t.Helper()
		task := stepTest(t, s, taskAt(step), "running")
		rpc := worker.lastStart
		budget := defaultTaskTimeoutSeconds
		if step == planStep {
			budget = workerrpc.MaxTaskTimeoutSeconds
		}
		if !rpc.Valid() || rpc.ID != task.runID || rpc.Timeout != budget {
			t.Fatalf("invalid worker request or timeout %d at step %d", rpc.Timeout, step)
		}
		worker.results[task.runID] = workerrpc.Result{ID: task.runID, State: "passed", Code: "ok", Output: output}
		return stepTest(t, s, task, "passed")
	}

	initial := viewWorkflow()
	if initial.Plan.State != "waiting" {
		t.Fatalf("early plan review: %+v", initial.Plan)
	}
	if err := s.reviewPlan(ctx, "project", "", "approved", ""); !errors.Is(err, errState) {
		t.Fatalf("early approval accepted: %v", err)
	}
	analysis := finish(1, "Ưu tiên VPS cho người dùng mới")
	research := finish(2, "Cần kiểm chứng giá")
	if !strings.Contains(research.Prompt, analysis.Output) {
		t.Fatal("research did not receive the analysis")
	}
	expired := stepTest(t, s, taskAt(planStep), "running")
	worker.results[expired.runID] = workerrpc.Result{ID: expired.runID, State: "timed_out", Code: "deadline"}
	stepTest(t, s, expired, "timed_out")
	stepTest(t, s, taskAt(designStep), "queued")
	if err := s.changeTask(ctx, expired.ID, true); err != nil {
		t.Fatal(err)
	}
	plan := finish(planStep, "Kế hoạch đầu tiên")
	if plan.ID != expired.ID || plan.runID == expired.runID || plan.Attempt != 2 ||
		taskAt(1).Output != analysis.Output || taskAt(2).Output != research.Output {
		t.Fatal("retry must preserve task identity and completed upstream results")
	}
	if !strings.Contains(plan.Prompt, research.Output) || !strings.Contains(plan.Prompt, analysis.Output) {
		t.Fatal("PRD did not receive analysis and research")
	}
	stepTest(t, s, taskAt(designStep), "queued")
	if worker.starts != 4 {
		t.Fatal("design started before approval")
	}

	closeDB()
	s, closeDB = openRuntime(t, path, worker)
	stepTest(t, s, taskAt(designStep), "queued")
	review := viewWorkflow().Plan
	if review.State != "pending" || review.Version != plan.runID || review.Output != plan.Output {
		t.Fatalf("review did not persist: %+v", review)
	}

	router := http.NewServeMux()
	owner := auth.New(s.db)
	owner.Register(router)
	s.Register(router, owner)
	cookie := setupRuntimeOwner(t, ctx, owner, router)
	postReview := func(version, decision, feedback string, authenticated, csrf bool, status int) {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"version": version, "decision": decision, "feedback": feedback})
		req := httptest.NewRequest("POST", "/api/projects/project/workflow/plan-review", strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		if authenticated {
			req.AddCookie(cookie)
		}
		if csrf {
			req.Header.Set("X-Xom-Request", "1")
		}
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)
		if recorder.Code != status {
			t.Fatalf("plan review returned %d, want %d: %s", recorder.Code, status, recorder.Body.String())
		}
	}
	postReview(plan.runID, "approved", "", false, true, http.StatusUnauthorized)
	postReview(plan.runID, "approved", "", true, false, http.StatusForbidden)
	postReview(plan.runID, "changes_requested", "Thêm FAQ", true, true, http.StatusNoContent)
	revised := finish(3, "Kế hoạch chỉnh sửa có FAQ")
	if revised.runID == plan.runID || !strings.Contains(revised.Prompt, "Thêm FAQ") || !strings.Contains(revised.Prompt, plan.Output) {
		t.Fatal("plan revision lost the prior version or Owner feedback")
	}
	postReview(plan.runID, "approved", "", true, true, http.StatusConflict)
	stepTest(t, s, taskAt(designStep), "queued")
	postReview(revised.runID, "approved", "", true, true, http.StatusNoContent)
	postReview(revised.runID, "approved", "", true, true, http.StatusConflict)
	if review := viewWorkflow().Plan; review.State != "approved" || review.Output != revised.Output {
		t.Fatalf("review of revised plan was not stored: %+v", review)
	}
	design := finish(designStep, "Đề xuất thiết kế")
	if !strings.Contains(design.Prompt, revised.Output) || strings.Contains(design.Prompt, plan.Output) {
		t.Fatal("design did not receive the approved version")
	}
	var status string
	if err := s.db.QueryRow("SELECT status FROM project WHERE id='project'").Scan(&status); err != nil || status != "design_ready" {
		t.Fatalf("project status: %q, %v", status, err)
	}
	if err := s.startMockup(ctx, "project"); err != nil {
		t.Fatal(err)
	}
	if err := s.startMockup(ctx, "project"); err != nil {
		t.Fatal("repeat mockup request:", err)
	}
	view, err := s.mockup(ctx, "project")
	if err != nil || !view.DesignReady || view.DesignID != design.ID || view.State != "queued" {
		t.Fatalf("unexpected mockup view: %+v, %v", view, err)
	}
	if err := s.approveDesign(ctx, "project", view.Version); !errors.Is(err, errState) {
		t.Fatalf("approved an unfinished mockup: %v", err)
	}
	task, err := s.task(ctx, view.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	task = stepTest(t, s, task, "running")
	if !worker.lastStart.Valid() || !strings.Contains(worker.lastStart.Prompt, design.Output) {
		t.Fatal("mockup job did not receive the completed design")
	}
	worker.results[task.runID] = workerrpc.Result{ID: task.runID, State: "passed", Output: "incomplete JSON"}
	task = stepTest(t, s, task, "failed")
	if task.Code != "invalid_mockup" {
		t.Fatalf("invalid mockup result: %q", task.Code)
	}
	if err := s.changeTask(ctx, task.ID, true); err != nil {
		t.Fatal(err)
	}
	task = stepTest(t, s, task, "running")
	worker.results[task.runID] = workerrpc.Result{ID: task.runID, State: "passed", Code: "ok", Output: `{
		"headline":"So sánh VPS","intro":"Chọn cấu hình phù hợp.","cta":"Xem gói","accent":"teal",
		"columns":["Gói","Giá"],"rows":[["Gói A","Cần xác nhận"]],"disclosure":"Tiếp thị liên kết"
	}`}
	stepTest(t, s, task, "passed")
	if err := s.approveDesign(ctx, "project", view.Version); !errors.Is(err, errState) {
		t.Fatalf("approved a stale mockup version: %v", err)
	}
	if err := s.approveDesign(ctx, "project", task.runID); err != nil {
		t.Fatal(err)
	}
	closeDB()
	s, closeDB = openRuntime(t, path, worker)
	view, err = s.mockup(ctx, "project")
	if err != nil || !view.Approved || view.Version != task.runID || !json.Valid(view.Mockup) {
		t.Fatalf("mockup approval was not restored: %+v, %v", view, err)
	}
}
