package projects

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"xom-agent/internal/auth"
	"xom-agent/internal/storage"
)

func TestProjectLifecycleWithOwner(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "app.sqlite")
	db, err := storage.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	router := func() *http.ServeMux {
		owner := auth.New(db)
		mux := http.NewServeMux()
		owner.Register(mux)
		Register(mux, db, owner)
		return mux
	}
	mux := router()
	var cookie *http.Cookie
	call := func(method, path, body, site string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Xom-Request", "1")
		req.Header.Set("Sec-Fetch-Site", site)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s: status=%d want=%d body=%s", method, path, res.Code, want, res.Body)
		}
		return res
	}
	const input = `{"name":" Landing page ","kind":"idea","referenceUrl":"https://example.com/brief","requirements":" Giới thiệu sản phẩm ","mode":"manual"}`
	call("GET", "/api/projects", "", "", http.StatusUnauthorized)
	call("POST", "/api/projects", input, "same-origin", http.StatusUnauthorized)
	code, err := auth.New(db).IssueSetupCode(ctx)
	if err != nil {
		t.Fatal(err)
	}
	setup := call("POST", "/api/auth/setup", fmt.Sprintf(`{"setupCode":%q,"email":"owner@example.test","name":"Owner","workspace":"Projects","password":"example passphrase"}`, code), "same-origin", http.StatusOK)
	cookie = setup.Result().Cookies()[0]

	call("POST", "/api/projects", input, "cross-site", http.StatusForbidden)
	call("POST", "/api/projects", strings.Replace(input, "https://example.com/brief", "https://user:password@example.com", 1), "same-origin", http.StatusBadRequest)
	call("POST", "/api/projects", strings.Replace(input, "https://example.com/brief", "javascript:alert(1)", 1), "same-origin", http.StatusBadRequest)
	call("POST", "/api/projects", input+" {}", "same-origin", http.StatusBadRequest)
	res := call("POST", "/api/projects", input, "same-origin", http.StatusCreated)
	var saved project
	if err := json.Unmarshal(res.Body.Bytes(), &saved); err != nil {
		t.Fatal(err)
	}
	if !validID.MatchString(saved.ID) || saved.Name != "Landing page" || saved.Requirements != "Giới thiệu sản phẩm" ||
		saved.Status != "planning" || saved.Mode != "manual" || saved.ReferenceURL != "https://example.com/brief" {
		t.Fatalf("unexpected project: %+v", saved)
	}

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = storage.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	mux = router()
	detail := call("GET", "/api/projects/"+saved.ID, "", "", http.StatusOK)
	if !strings.Contains(detail.Body.String(), saved.Requirements) {
		t.Fatal("detail lost persisted requirements")
	}
	list := call("GET", "/api/projects", "", "", http.StatusOK)
	if !strings.Contains(list.Body.String(), saved.ID) || strings.Contains(list.Body.String(), saved.Requirements) {
		t.Fatal("unexpected project summary")
	}
	call("GET", "/api/projects/"+strings.Repeat("a", 32), "", "", http.StatusNotFound)
	call("GET", "/api/projects?after=bad", "", "", http.StatusBadRequest)
}

func TestProjectsCursorIncludesTiedTimestamps(t *testing.T) {
	ctx := context.Background()
	db, err := storage.Open(ctx, filepath.Join(t.TempDir(), "app.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for i := range pageSize + 1 {
		_, err := db.Exec(`INSERT INTO project (id,name,kind,requirements,mode,created_at)
			VALUES (?,'Project','existing','Brief','semi_auto',100)`, fmt.Sprintf("%032x", i))
		if err != nil {
			t.Fatal(err)
		}
	}
	s := service{db}
	first, err := s.listPage(ctx, "")
	if err != nil || len(first.Items) != pageSize || first.Next != fmt.Sprintf("%032x", 1) {
		t.Fatalf("unexpected first page: %+v, %v", first, err)
	}
	last, err := s.listPage(ctx, first.Next)
	if err != nil || len(last.Items) != 1 || last.Items[0].ID != fmt.Sprintf("%032x", 0) || last.Next != "" {
		t.Fatalf("unexpected last page: %+v, %v", last, err)
	}
}
