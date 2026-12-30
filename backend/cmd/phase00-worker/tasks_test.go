package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"xom-agent/internal/workerrpc"
)

const durableTestID = "ab000000000000000000000000000001"

func TestRuntimeRejectsArbitraryInvocation(t *testing.T) {
	w := worker{account: "01", state: t.TempDir()}
	for _, data := range []string{
		`{"action":"shell","id":"` + durableTestID + `"}`,
		`{"action":"start","id":"` + durableTestID + `","instruction":"role","prompt":"plan","timeout":30,"cwd":"/"}`,
		`{"action":"start","id":"` + durableTestID + `","instruction":"role","prompt":"plan","timeout":1801}`,
		`{"action":"status","id":"../other"}`,
	} {
		req := httptest.NewRequest(http.MethodPost, workerrpc.Endpoint, strings.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		resp := httptest.NewRecorder()
		w.handle(resp, req)
		if resp.Code != http.StatusBadRequest {
			t.Fatalf("unexpected response to invalid runtime invocation: %d", resp.Code)
		}
	}
	req := httptest.NewRequest(http.MethodPost, workerrpc.Endpoint, strings.NewReader(
		`{"action":"start","id":"`+durableTestID+`","instruction":"role","prompt":"plan","timeout":1800}`))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	w.handle(resp, req)
	if resp.Code != http.StatusConflict || !strings.Contains(resp.Body.String(), "sandbox_required") {
		t.Fatalf("long task must pass validation and still require sandbox: %d %s", resp.Code, resp.Body.String())
	}
}

func TestCancellationRecordPreventsLateDispatch(t *testing.T) {
	w := worker{account: "01", state: t.TempDir()}
	result, status := w.taskRequest(workerrpc.Request{Action: "cancel", ID: durableTestID})
	if status != http.StatusOK || result.State != "cancelled" {
		t.Fatal("expected a durable cancellation")
	}
	restarted := worker{account: "01", state: w.state}
	result, status = restarted.taskRequest(workerrpc.Request{Action: "start", ID: durableTestID})
	if status != http.StatusOK || result.State != "cancelled" {
		t.Fatal("late start bypassed the cancellation record")
	}
}

func TestWorkerRestartReconcilesInterruptedJob(t *testing.T) {
	w := worker{account: "01", state: t.TempDir(), cgroup: t.TempDir()}
	if err := w.writeTask(workerrpc.Result{ID: durableTestID, State: "running"}); err != nil {
		t.Fatal(err)
	}
	result, status := w.taskRequest(workerrpc.Request{Action: "status", ID: durableTestID})
	if status != http.StatusOK || result.State != "failed" || result.Code != "worker_interrupted" {
		t.Fatal("worker did not reconcile a previous interrupted job")
	}
}

func TestQuotaDetectionUsesErrorEvents(t *testing.T) {
	if limitedUsage([]byte(`{"type":"item.completed","item":{"type":"agent_message","text":"rate_limit_exceeded"}}`), nil) {
		t.Fatal("deliverable text must not change quota state")
	}
	if !limitedUsage([]byte(`{"type":"turn.failed","error":{"message":"You've hit your usage limit"}}`), nil) {
		t.Fatal("quota failure was missed")
	}
}

func TestDeadlineRequiresCleanup(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 0)
	defer cancel()
	if state, code := jobOutcome(ctx, "ok", true); state != "timed_out" || code != "deadline" {
		t.Fatal(state, code)
	}
	if state, code := jobOutcome(ctx, "ok", false); state != "failed" || code != "containment_failed" {
		t.Fatal(state, code)
	}
	ctx, cancel = context.WithCancel(context.Background())
	cancel()
	if state, code := jobOutcome(ctx, "ok", true); state != "cancelled" || code != "cancel_requested" {
		t.Fatal(state, code)
	}
}

func TestRuntimeDeadlineSurvivesOldLimit(t *testing.T) {
	start := time.Now().Add(-121 * time.Second)
	for _, seconds := range []int{300, 600, 900, 1800} {
		input := workerrpc.Request{ID: durableTestID, Action: "start", Instruction: "role", Prompt: "task", Timeout: seconds}
		if !input.Valid() {
			t.Fatal("RPC rejected", seconds)
		}
		ctx, cancel := taskContext(context.Background(), start, input)
		deadline, ok := ctx.Deadline()
		if !ok || ctx.Err() != nil || deadline.Sub(start) != time.Duration(seconds)*time.Second {
			t.Fatal("early deadline", seconds)
		}
		cancel()
		if ctx.Err() != context.Canceled {
			t.Fatal("lost cancellation")
		}
	}
}
