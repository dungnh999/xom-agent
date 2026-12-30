package agentruntime

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"xom-agent/internal/workerrpc"
)

func TestAccountQuotaRecoveryPreservesQueueAndIsolation(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "accounts.sqlite")
	first := &fakeNative{results: make(map[string]workerrpc.Result)}
	second := &fakeNative{results: make(map[string]workerrpc.Result)}
	s, closeDB := openRuntime(t, path, first, second)
	defer func() { closeDB() }()
	if err := s.assignAccount(ctx, "agent", "research", "02"); !errors.Is(err, errState) {
		t.Fatalf("assigned disabled account: %v", err)
	}
	if err := s.setAccountEnabled(ctx, "02", true); err != nil {
		t.Fatal(err)
	}
	_, err := s.db.Exec(`INSERT INTO project (id,name,kind,requirements,mode,created_at)
		VALUES ('p','VPS','idea','compare plans','semi_auto',1)`)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.assignAccount(ctx, "project", "p", "02"); err != nil {
		t.Fatal(err)
	}
	limited, waiting := enqueueTest(t, s, "Limited"), enqueueTest(t, s, "Same account")
	allowed, err := s.enqueue(ctx, "leader", "Authorized project", "Brief", "p")
	if err != nil || allowed.AccountID != "02" {
		t.Fatalf("project routing: %+v, %v", allowed.Summary, err)
	}
	limited = stepTest(t, s, limited, "running")
	stepTest(t, s, allowed, "queued")
	first.results[limited.runID] = workerrpc.Result{ID: limited.runID, State: "failed", Code: "usage_limited"}
	stepTest(t, s, limited, "paused")
	closeDB()
	s, closeDB = openRuntime(t, path, first, second)
	view, err := s.account(ctx, "01")
	if err != nil || view.Status != "quota_limited" || view.ResetAt != nil {
		t.Fatalf("quota state did not survive restart: %+v %v", view, err)
	}
	if err := s.changeTaskAccount(ctx, limited.ID, true, "02"); !errors.Is(err, errState) {
		t.Fatalf("quota failover accepted: %v", err)
	}
	if err := s.resumeAccount(ctx, "01", false, view.HoldVersion); !errors.Is(err, errInvalid) {
		t.Fatalf("unconfirmed resume accepted: %v", err)
	}
	allowed = stepTest(t, s, allowed, "running")
	second.offline = true
	stepTest(t, s, allowed, "running")
	stepTest(t, s, waiting, "queued")
	if first.starts != 1 || second.starts != 1 {
		t.Fatal("ambiguous RPC or quota caused a duplicate job")
	}
	second.offline = false
	second.results[allowed.runID] = workerrpc.Result{ID: allowed.runID, State: "passed", Code: "ok", Output: "deliverable"}
	stepTest(t, s, allowed, "passed")
	if err := s.resumeAccount(ctx, "01", true, view.HoldVersion); err != nil {
		t.Fatal(err)
	}
	if err := s.resumeAccount(ctx, "01", true, view.HoldVersion); !errors.Is(err, errState) {
		t.Fatalf("duplicate resume accepted: %v", err)
	}
	retry := stepTest(t, s, limited, "running")
	if retry.runID == limited.runID || retry.AccountID != "01" || retry.Attempt != 2 {
		t.Fatal("resume failed to create exactly one new run on the original account")
	}
	events, err := s.eventsAfter(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range events {
		if event.AccountID == "01" && event.State == "account_paused" && event.Code == "usage_limited" {
			return
		}
	}
	t.Fatal("missing account pause event")
}

func TestInfrastructureFailoverRequiresConfirmedInterruptionAndAssignment(t *testing.T) {
	ctx := context.Background()
	first := &fakeNative{results: make(map[string]workerrpc.Result)}
	second := &fakeNative{results: make(map[string]workerrpc.Result)}
	s, closeDB := openRuntime(t, filepath.Join(t.TempDir(), "infra.sqlite"), first, second)
	defer closeDB()
	if err := s.setAccountEnabled(ctx, "02", true); err != nil {
		t.Fatal(err)
	}
	task := stepTest(t, s, enqueueTest(t, s, "Job"), "running")
	first.offline = true
	stepTest(t, s, task, "running")
	if err := s.changeTaskAccount(ctx, task.ID, true, "02"); !errors.Is(err, errState) {
		t.Fatalf("ambiguous run was eligible for failover: %v", err)
	}
	first.offline = false
	first.results[task.runID] = workerrpc.Result{ID: task.runID, State: "failed", Code: "worker_interrupted"}
	stepTest(t, s, task, "failed")
	if err := s.changeTaskAccount(ctx, task.ID, true, "02"); !errors.Is(err, errState) {
		t.Fatalf("unassigned failover accepted: %v", err)
	}
	if err := s.assignAccount(ctx, "agent", "leader", "02"); err != nil {
		t.Fatal(err)
	}
	if err := s.changeTaskAccount(ctx, task.ID, true, "02"); err != nil {
		t.Fatal(err)
	}
	retry := stepTest(t, s, task, "running")
	if retry.AccountID != "02" || retry.runID == task.runID || first.starts != 1 || second.starts != 1 {
		t.Fatal("wrong worker or run identity after infrastructure failover")
	}
}
