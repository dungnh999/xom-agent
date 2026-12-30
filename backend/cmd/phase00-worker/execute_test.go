package main

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"xom-agent/internal/phase00"
)

func TestPhase00Events(t *testing.T) {
	const id = "12345678-1234-4234-8234-123456789abc"
	const transcript = `{"type":"thread.started","thread_id":"` + id + `"}
{"type":"item.completed","item":{"type":"agent_message","text":"XOM_AGENT_PHASE_00_OK"}}
{"type":"turn.completed"}
`
	thread, ok := verifyEvents([]byte(transcript), "XOM_AGENT_PHASE_00_OK")
	if !ok || thread != id {
		t.Fatal("valid smoke events were rejected")
	}
	for name, events := range map[string]string{
		"missing completion": strings.ReplaceAll(transcript, `{"type":"turn.completed"}`+"\n", ""),
		"wrong answer":       strings.ReplaceAll(transcript, "XOM_AGENT_PHASE_00_OK", "wrong"),
		"malformed event":    transcript + "{\n",
		"tool event":         transcript + `{"type":"item.completed","item":{"type":"command_execution"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, ok := verifyEvents([]byte(events), "XOM_AGENT_PHASE_00_OK"); ok {
				t.Fatal("invalid smoke events were accepted")
			}
		})
	}
}

func TestSlotIsExclusiveAcrossWorkerDescriptors(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "jobs.lock")
	if err := os.WriteFile(lockPath, nil, 0600); err != nil {
		t.Fatal(err)
	}
	first, err := claimSlot(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = first.Close() })
	if _, err := claimSlot(lockPath); !errors.Is(err, syscall.EWOULDBLOCK) {
		t.Fatalf("second descriptor should be blocked, got %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	next, err := claimSlot(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	next.Close()
}

func TestRPCRejectsArbitraryExecution(t *testing.T) {
	w := worker{}
	tests := []struct {
		body string
		code int
	}{
		{`{"action":"shell"}`, http.StatusBadRequest},
		{`{"action":"smoke","args":["id"]}`, http.StatusBadRequest},
		{`{"action":"smoke","cwd":"/tmp"}`, http.StatusBadRequest},
		{`{"action":"resume","id":"other-session"}`, http.StatusBadRequest},
		{`{"action":"smoke"} {}`, http.StatusBadRequest},
		{`{"action":"cancel"}`, http.StatusBadRequest},
		{`{"action":"smoke"}`, http.StatusConflict},
	}
	for _, test := range tests {
		req := httptest.NewRequest(http.MethodPost, phase00.Endpoint, strings.NewReader(test.body))
		req.Header.Set("Content-Type", "application/json")
		resp := httptest.NewRecorder()
		w.handle(resp, req)
		if resp.Code != test.code {
			t.Errorf("got status %d, want %d for %s", resp.Code, test.code, test.body)
		}
	}
}

func TestPeerJobBlocksAfterSupervisorExit(t *testing.T) {
	parent := t.TempDir()
	w := worker{account: "01", cgroup: filepath.Join(parent, "xom-agent-worker@01.service")}
	peer := filepath.Join(parent, "xom-agent-worker@02.service")
	if err := os.MkdirAll(filepath.Join(peer, "supervisor"), 0700); err != nil {
		t.Fatal(err)
	}
	if occupied, err := w.peerJobExists(); err != nil || occupied {
		t.Fatalf("an idle peer should not block startup: %v", err)
	}
	if err := os.Mkdir(filepath.Join(peer, "job-fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	if occupied, err := w.peerJobExists(); err != nil || !occupied {
		t.Fatalf("a residual peer job must block startup: %v", err)
	}
}

func TestOutputLimitAlsoAppliesToIOCopy(t *testing.T) {
	output := limitedBuffer{limit: 4}
	if _, err := bytes.NewBufferString("sixsix").WriteTo(&output); err != nil {
		t.Fatal(err)
	}
	if output.buffer.String() != "sixs" || !output.full {
		t.Fatal("output exceeded the bound")
	}
}
