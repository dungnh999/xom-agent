package agentruntime

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"xom-agent/internal/auth"
	"xom-agent/internal/workerrpc"
)

func TestOwnerRuntimeSSEReplaysOnlyMetadata(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	worker := &fakeNative{results: make(map[string]workerrpc.Result)}
	runtime, closeDB := openRuntime(t, filepath.Join(t.TempDir(), "runtime.sqlite"), worker)
	defer closeDB()
	owner := auth.New(runtime.db)
	router := http.NewServeMux()
	runtime.Register(router, owner)
	owner.Register(router)
	server := httptest.NewServer(router)
	defer server.Close()

	anonymous, err := http.Get(server.URL + "/api/runtime/tasks")
	if err != nil {
		t.Fatal(err)
	}
	anonymous.Body.Close()
	if anonymous.StatusCode != http.StatusUnauthorized {
		t.Fatal("an anonymous caller could read the task queue")
	}

	code, err := owner.IssueSetupCode(ctx)
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]string{
		"setupCode": code, "email": "owner@example.test", "name": "Owner", "workspace": "Test", "password": "example passphrase",
	})
	setup := httptest.NewRequest(http.MethodPost, "/api/auth/setup", strings.NewReader(string(payload)))
	setup.Header.Set("Content-Type", "application/json")
	setup.Header.Set("X-Xom-Request", "1")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, setup)
	cookies := recorder.Result().Cookies()
	if recorder.Code != http.StatusOK || len(cookies) != 1 {
		t.Fatal("could not set up test Owner")
	}
	blocked := httptest.NewRequest(http.MethodPost, "/api/runtime/tasks", strings.NewReader("{}"))
	blocked.Header.Set("Content-Type", "application/json")
	blocked.Header.Set("X-Xom-Request", "1")
	blocked.Header.Set("Sec-Fetch-Site", "cross-site")
	blocked.AddCookie(cookies[0])
	denied := httptest.NewRecorder()
	router.ServeHTTP(denied, blocked)
	if denied.Code != http.StatusForbidden {
		t.Fatal("cross-origin enqueue was not rejected")
	}

	enqueueTest(t, runtime, "First")
	second := enqueueTest(t, runtime, "Second")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/runtime/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(cookies[0])
	req.Header.Set("Last-Event-ID", "1")
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	stream := bufio.NewReader(response.Body)
	id, _ := stream.ReadString('\n')
	data, _ := stream.ReadString('\n')
	if response.StatusCode != http.StatusOK || !strings.Contains(response.Header.Get("Content-Type"), "text/event-stream") ||
		id != "id: 2\n" || !strings.Contains(data, second.ID) || strings.Contains(data, "sample planning task") {
		t.Fatalf("unexpected SSE replay: %s %s", id, data)
	}
}
