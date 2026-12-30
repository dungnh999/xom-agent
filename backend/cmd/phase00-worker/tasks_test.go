package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"xom-agent/internal/workerrpc"
)

const durableTestID = "ab000000000000000000000000000001"

func TestRuntimeRejectsArbitraryInvocation(t *testing.T) {
	w := worker{account: "01", state: t.TempDir()}
	for _, data := range []string{
		`{"action":"shell","id":"` + durableTestID + `"}`,
		`{"action":"start","id":"` + durableTestID + `","instruction":"role","prompt":"plan","timeout":30,"cwd":"/"}`,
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
	result, status := w.taskRequest(workerrpc.Request{Action: "start", ID: durableTestID})
	if status != http.StatusConflict || result.Code != "sandbox_required" {
		t.Fatal("task start was not gated by sandbox readiness")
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
