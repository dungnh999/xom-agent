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
	"xom-agent/internal/projects"
	"xom-agent/internal/workerrpc"
)

func setupRuntimeOwner(t *testing.T, ctx context.Context, owner *auth.Service, router *http.ServeMux) *http.Cookie {
	t.Helper()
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
	return cookies[0]
}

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

	cookie := setupRuntimeOwner(t, ctx, owner, router)
	blocked := httptest.NewRequest(http.MethodPost, "/api/runtime/tasks", strings.NewReader("{}"))
	blocked.Header.Set("Content-Type", "application/json")
	blocked.Header.Set("X-Xom-Request", "1")
	blocked.Header.Set("Sec-Fetch-Site", "cross-site")
	blocked.AddCookie(cookie)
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
	req.AddCookie(cookie)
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

func TestProjectTaskBoard(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "project-tasks.sqlite")
	runtime, closeDB := openRuntime(t, path, nil)
	defer func() { closeDB() }()
	router := http.NewServeMux()
	owner := auth.New(runtime.db)
	owner.Register(router)
	runtime.Register(router, owner)
	projects.Register(router, runtime.db, owner)
	cookie := setupRuntimeOwner(t, ctx, owner, router)

	request := func(method, path, body string, status int, destination any) {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.AddCookie(cookie)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Xom-Request", "1")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, status, w.Body.String())
		}
		if destination != nil {
			if err := json.Unmarshal(w.Body.Bytes(), destination); err != nil {
				t.Fatal(err)
			}
		}
	}
	createProject := func() string {
		t.Helper()
		var p struct{ ID string }
		request("POST", "/api/projects", `{"name":"VPS","kind":"idea","requirements":"Compare VPS plans","mode":"semi_auto"}`, 201, &p)
		return p.ID
	}
	first, second := createProject(), createProject()
	const tasks = "/api/runtime/tasks"
	const taskBody = `{"agentId":"leader","title":"Compare plans","prompt":"Draft the comparison."`
	var task Task
	request("POST", tasks, taskBody+`,"projectId":"`+first+`"}`, 201, &task)
	if task.ProjectID != first {
		t.Fatalf("project ID in created task: %q", task.ProjectID)
	}
	request("POST", tasks, taskBody+"}", 201, nil)
	request("POST", tasks, taskBody+`,"projectId":"missing"}`, 404, nil)
	request("GET", tasks+"?projectId=missing", "", 404, nil)
	var items []Summary
	request("GET", tasks+"?projectId="+second, "", 200, &items)
	if len(items) != 0 {
		t.Fatal("another project can see the task")
	}
	request("GET", tasks, "", 200, &items)
	if len(items) != 2 || items[0].ProjectID != "" {
		t.Fatalf("global board should display both tasks: %+v", items)
	}

	closeDB()
	runtime, closeDB = openRuntime(t, path, nil)
	router = http.NewServeMux()
	runtime.Register(router, auth.New(runtime.db))
	request("GET", tasks+"?projectId="+first, "", 200, &items)
	if len(items) != 1 || items[0].ID != task.ID || items[0].ProjectID != first {
		t.Fatalf("project task was lost after reopen: %+v", items)
	}
	var detail Task
	request("GET", tasks+"/"+task.ID, "", 200, &detail)
	if detail.ProjectID != first || detail.State != "queued" {
		t.Fatalf("unexpected persisted task detail: %+v", detail)
	}
}
