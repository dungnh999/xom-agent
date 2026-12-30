package agentruntime

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"xom-agent/internal/storage"
	"xom-agent/internal/workerrpc"
)

type fakeNative struct {
	results         map[string]workerrpc.Result
	starts          int
	dropStart       bool
	lastStart       workerrpc.Request
	offline         bool
	quotaRefreshing bool
}

func (w *fakeNative) Call(_ context.Context, input workerrpc.Request) (workerrpc.Result, error) {
	if w.offline {
		return workerrpc.Result{}, errors.New("worker disconnected")
	}
	result, exists := w.results[input.ID]
	switch input.Action {
	case "account":
		return workerrpc.Result{Auth: "authenticated", SandboxReady: true, Busy: w.quotaRefreshing, QuotaRefreshing: w.quotaRefreshing}, nil
	case "start", "develop", "revise":
		w.lastStart = input
		if !exists {
			w.starts++
			result = workerrpc.Result{ID: input.ID, State: "running"}
			w.results[input.ID] = result
			if w.dropStart {
				w.dropStart = false
				return workerrpc.Result{}, errors.New("response dropped")
			}
		}
	case "status":
		if !exists {
			return workerrpc.Result{Code: "job_not_found"}, errors.New("not found")
		}
	case "cancel":
		if result.State == "running" {
			return workerrpc.Result{ID: input.ID, State: "cancelling"}, nil
		}
	}
	return result, nil
}

func openRuntime(t *testing.T, path string, worker caller, second ...caller) (*Service, func()) {
	t.Helper()
	ctx := context.Background()
	db, err := storage.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(ctx, db, worker, second...)
	if err != nil {
		db.Close()
		t.Fatal(err)
	}
	return s, func() { db.Close() }
}

func enqueueTest(t *testing.T, s *Service, name string) Task {
	t.Helper()
	item, err := s.enqueue(context.Background(), "leader", name, "A sample planning task.", "")
	if err != nil {
		t.Fatal(err)
	}
	return item
}

func stepTest(t *testing.T, s *Service, task Task, want string) Task {
	t.Helper()
	ctx := context.Background()
	if err := s.step(ctx); err != nil {
		t.Fatal(err)
	}
	actual, err := s.task(ctx, task.ID)
	if err != nil || actual.State != want {
		t.Fatalf("task state %q, want %q, error %v", actual.State, want, err)
	}
	return actual
}

func TestQueueRecoversAfterBootstrapResponseLost(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runtime.sqlite")
	worker := &fakeNative{results: make(map[string]workerrpc.Result), dropStart: true}
	s, closeDB := openRuntime(t, path, worker)
	first, second := enqueueTest(t, s, "First"), enqueueTest(t, s, "Second")
	stepTest(t, s, first, "dispatching")
	closeDB()
	s, closeDB = openRuntime(t, path, worker)
	defer closeDB()

	stepTest(t, s, first, "running")
	stepTest(t, s, second, "queued")
	if worker.starts != 1 {
		t.Fatalf("started %d worker runs, expected one", worker.starts)
	}
	worker.results[first.runID] = workerrpc.Result{ID: first.runID, State: "passed", Code: "ok", Output: "deliverable"}
	if done := stepTest(t, s, first, "passed"); done.Output != "deliverable" {
		t.Fatal("output did not survive the queue bridge")
	}
	stepTest(t, s, second, "running")
}

func TestCancelKeepsSlotUntilNativeCompletion(t *testing.T) {
	worker := &fakeNative{results: make(map[string]workerrpc.Result)}
	s, closeDB := openRuntime(t, filepath.Join(t.TempDir(), "runtime.sqlite"), worker)
	defer closeDB()
	ctx := context.Background()
	first, second := enqueueTest(t, s, "First"), enqueueTest(t, s, "Second")
	stepTest(t, s, first, "running")
	if err := s.changeTask(ctx, first.ID, false); err != nil {
		t.Fatal(err)
	}
	stepTest(t, s, first, "cancelling")
	stepTest(t, s, second, "queued")
	worker.results[first.runID] = workerrpc.Result{ID: first.runID, State: "cancelled", Code: "cancel_requested"}
	stepTest(t, s, first, "cancelled")
	stepTest(t, s, second, "running")
}

func TestQuotaPausesQueueUntilOwnerRetry(t *testing.T) {
	ctx := context.Background()
	worker := &fakeNative{results: make(map[string]workerrpc.Result)}
	s, closeDB := openRuntime(t, filepath.Join(t.TempDir(), "runtime.sqlite"), worker)
	defer closeDB()
	list, err := s.agents(ctx)
	if err != nil || len(list) != 6 {
		t.Fatalf("expected six default agent roles, got %d (%v)", len(list), err)
	}
	first, second := enqueueTest(t, s, "First"), enqueueTest(t, s, "Second")
	stepTest(t, s, first, "running")
	worker.results[first.runID] = workerrpc.Result{ID: first.runID, State: "failed", Code: "usage_limited"}
	stepTest(t, s, first, "paused")
	stepTest(t, s, second, "queued")
	if err := s.changeTask(ctx, first.ID, true); !errors.Is(err, errState) {
		t.Fatalf("quota retry should require account recovery: %v", err)
	}
	view, err := s.account(ctx, "01")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.resumeAccount(ctx, "01", true, view.HoldVersion); err != nil {
		t.Fatal(err)
	}
	retried := stepTest(t, s, first, "running")
	if retried.runID == first.runID || retried.Attempt != 2 {
		t.Fatal("manual retry did not allocate a new run")
	}
	if err := s.changeAgent(ctx, "leader", "Updated instruction", false, 60, nil); err != nil {
		t.Fatal(err)
	}
	worker.results[retried.runID] = workerrpc.Result{ID: retried.runID, State: "passed", Code: "ok"}
	stepTest(t, s, first, "passed")
	stepTest(t, s, second, "queued")
}

func TestResearchDeadlineFrozenPerRun(t *testing.T) {
	ctx := context.Background()
	w := &fakeNative{results: make(map[string]workerrpc.Result)}
	path := filepath.Join(t.TempDir(), "timeout.sqlite")
	s, closeDB := openRuntime(t, path, w)
	defer func() { closeDB() }()
	agents, err := s.agents(ctx)
	if err != nil || len(agents) != 6 {
		t.Fatal(err)
	}
	defaults := map[string]int{"leader": 300, "research": 300, "designer": 600, "developer": 900, "qa": 600, "growth": 300}
	for _, a := range agents {
		if a.Timeout != defaults[a.ID] || (a.ID == "designer" && a.MockupTimeout != 600) {
			t.Fatal(a.ID, a.Timeout)
		}
	}
	for _, v := range []int{14, 1801} {
		if !errors.Is(s.changeAgent(ctx, "research", "research", true, v, nil), errInvalid) {
			t.Fatal("invalid timeout accepted", v)
		}
	}
	task, err := s.enqueue(ctx, "research", "Photos", "Evaluate editor", "")
	if err != nil {
		t.Fatal(err)
	}
	const start = 1700000000000
	w.results[task.runID] = workerrpc.Result{ID: task.runID, State: "running", StartedMS: start}
	task = stepTest(t, s, task, "running")
	if task.Timeout != 300 || task.StartedMS != start || w.lastStart.Timeout != 300 {
		t.Fatal("missing research deadline")
	}
	if err := s.changeAgent(ctx, "research", "Research", true, 720, nil); err != nil {
		t.Fatal(err)
	}
	closeDB()
	s, closeDB = openRuntime(t, path, w)
	w.results[task.runID] = workerrpc.Result{ID: task.runID, State: "timed_out", Code: "deadline", StartedMS: start, DurationMS: 300031}
	for i := 0; i < 5; i++ {
		task = stepTest(t, s, task, "timed_out")
	}
	if task.DurationMS != 300031 || task.Timeout != 300 || task.Attempt != 1 || w.starts != 0 {
		t.Fatal("lost timing or auto retry")
	}
	for attempt := 2; attempt <= 4; attempt++ {
		if err := s.changeTask(ctx, task.ID, true); err != nil {
			t.Fatal(err)
		}
		task = stepTest(t, s, task, "running")
		if task.Attempt != attempt || task.StartedMS != 0 || task.DurationMS != 0 || w.lastStart.Timeout != 720 || w.starts != attempt-1 {
			t.Fatal("retry used stale timing")
		}
		w.results[task.runID] = workerrpc.Result{ID: task.runID, State: "timed_out", Code: "deadline"}
		task = stepTest(t, s, task, "timed_out")
	}
	if !errors.Is(s.changeTask(ctx, task.ID, true), errState) {
		t.Fatal("retry beyond cap")
	}
}

func TestExistingResearchPipelineManualRecovery(t *testing.T) {
	ctx := context.Background()
	w := &fakeNative{results: make(map[string]workerrpc.Result)}
	s, closeDB := openRuntime(t, filepath.Join(t.TempDir(), "pipeline.sqlite"), w)
	defer closeDB()
	_, err := s.db.Exec(`INSERT INTO project (id,name,kind,requirements,mode,created_at) VALUES ('photos','Editor','idea','contrast','semi_auto',1)`)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.startWorkflow(ctx, "photos"); err != nil {
		t.Fatal(err)
	}
	_, err = s.db.Exec(`UPDATE runtime_task SET state='passed',output='leader result' WHERE workflow_step=1;
 UPDATE runtime_task SET state='timed_out',code='deadline',timeout=120,attempt=4,expired_research_run=run_id WHERE workflow_step=2`)
	if err != nil {
		t.Fatal(err)
	}
	view, err := s.workflow(ctx, "photos")
	if err != nil {
		t.Fatal(err)
	}
	id := view.Stages[1].ID
	old := stepTest(t, s, Task{Summary: Summary{ID: id}}, "timed_out")
	if !old.RecoveryRetry || old.Timeout != 120 || w.starts != 0 {
		t.Fatal("expected manual recovery")
	}
	if err = s.changeTask(ctx, id, true); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(s.changeTask(ctx, id, true), errState) {
		t.Fatal("duplicate retry")
	}
	run := stepTest(t, s, old, "running")
	if run.ProjectID != "photos" || run.Attempt != 5 || run.RecoveryRetry || run.runID == old.runID || w.lastStart.Timeout != 300 || w.starts != 1 {
		t.Fatal("invalid recovery")
	}
	w.results[run.runID] = workerrpc.Result{ID: run.runID, State: "timed_out", Code: "deadline"}
	stepTest(t, s, run, "timed_out")
	if !errors.Is(s.changeTask(ctx, id, true), errState) {
		t.Fatal("repeated recovery")
	}
}
