package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"xom-agent/internal/storage"
)

const testPassword = "owner test passphrase"

func newTestService(t *testing.T) (*Service, *http.ServeMux, *time.Time) {
	t.Helper()
	db, err := storage.Open(context.Background(), filepath.Join(t.TempDir(), "owner.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	now := time.Unix(1_800_000_000, 0)
	service := New(db)
	service.now = func() time.Time { return now }
	mux := http.NewServeMux()
	service.Register(mux)
	return service, mux, &now
}

func request(t *testing.T, mux http.Handler, method, path string, body any, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, "https://xom.example"+path, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Xom-Request", "1")
	req.Header.Set("Origin", "https://xom.example")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)
	return res
}

func status(t *testing.T, response *httptest.ResponseRecorder, want int) {
	t.Helper()
	if response.Code != want {
		t.Fatalf("status %d, want %d; response %s", response.Code, want, response.Body.String())
	}
}

func inputFor(code string) setupInput {
	return setupInput{Owner: Owner{Name: "Owner", Email: "owner@example.com", Workspace: "xóm Agent"},
		Password: testPassword, SetupCode: code}
}

func issue(t *testing.T, service *Service) string {
	t.Helper()
	code, err := service.IssueSetupCode(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return code
}

func sessionCookie(t *testing.T, response *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	cookies := response.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != cookieName || !cookies[0].Secure ||
		!cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode ||
		cookies[0].Path != "/" || cookies[0].Domain != "" {
		t.Fatal("expected one hardened Owner cookie")
	}
	return cookies[0]
}

func TestOwnerLifecycle(t *testing.T) {
	service, mux, now := newTestService(t)
	ctx := context.Background()
	status(t, request(t, mux, "GET", "/api/system/audit", nil, nil), http.StatusUnauthorized)
	initial := request(t, mux, "GET", "/api/auth/session", nil, nil)
	status(t, initial, http.StatusOK)
	if !bytes.Contains(initial.Body.Bytes(), []byte(`"setupRequired":true`)) {
		t.Fatal("setup was not required on the initial database")
	}

	expiring := issue(t, service)
	*now = now.Add(setupLifetime)
	status(t, request(t, mux, "POST", "/api/auth/setup", inputFor(expiring), nil), http.StatusForbidden)
	replaced := issue(t, service)
	valid := issue(t, service)
	status(t, request(t, mux, "POST", "/api/auth/setup", inputFor(replaced), nil), http.StatusForbidden)

	setup := request(t, mux, "POST", "/api/auth/setup", inputFor(valid), nil)
	status(t, setup, http.StatusOK)
	cookie := sessionCookie(t, setup)
	status(t, request(t, mux, "POST", "/api/auth/setup", inputFor(valid), nil), http.StatusConflict)
	if _, err := service.IssueSetupCode(ctx); !errors.Is(err, errConfigured) {
		t.Fatalf("setup code after provisioning: %v", err)
	}
	var stored []byte
	if err := service.db.QueryRow("SELECT token_hash FROM owner_session").Scan(&stored); err != nil || !bytes.Equal(stored, digest(cookie.Value)) {
		t.Fatal("session token was not stored as a hash")
	}

	logout := request(t, mux, "POST", "/api/auth/logout", struct{}{}, cookie)
	status(t, logout, http.StatusNoContent)
	if sessionCookie(t, logout).MaxAge >= 0 {
		t.Fatal("logout did not expire the cookie")
	}
	status(t, request(t, mux, "GET", "/api/system/audit", nil, cookie), http.StatusUnauthorized)
	login := request(t, mux, "POST", "/api/auth/login", loginInput{Email: "OWNER@example.com", Password: testPassword}, nil)
	status(t, login, http.StatusOK)
	active := sessionCookie(t, login)
	audit := request(t, mux, "GET", "/api/system/audit", nil, active)
	status(t, audit, http.StatusOK)
	if !bytes.Contains(audit.Body.Bytes(), []byte("owner.logout")) || bytes.Contains(audit.Body.Bytes(), []byte(cookie.Value)) {
		t.Fatal("expected audit metadata without session secrets")
	}
	*now = now.Add(sessionLifetime)
	status(t, request(t, mux, "GET", "/api/system/audit", nil, active), http.StatusUnauthorized)
}

func TestConcurrentSetupCreatesOneOwner(t *testing.T) {
	service, _, _ := newTestService(t)
	input := inputFor(issue(t, service))
	results := make(chan error, 2)
	var work sync.WaitGroup
	for range 2 {
		work.Add(1)
		go func() {
			defer work.Done()
			_, err := service.setup(context.Background(), input)
			results <- err
		}()
	}
	work.Wait()
	first, second := <-results, <-results
	if !(first == nil && errors.Is(second, errConfigured) || second == nil && errors.Is(first, errConfigured)) {
		t.Fatalf("expected one setup success and one conflict, got %v and %v", first, second)
	}
}

func TestLoginThrottleAndCSRF(t *testing.T) {
	service, mux, now := newTestService(t)
	setup := request(t, mux, "POST", "/api/auth/setup", inputFor(issue(t, service)), nil)
	status(t, setup, http.StatusOK)
	cookie := sessionCookie(t, setup)
	for _, tc := range []struct {
		site, origin, header string
	}{
		{"cross-site", "https://other.example", "1"},
		{"same-site", "https://other.xom.example", "1"},
		{"", "https://other.example", "1"},
		{"same-origin", "https://xom.example", ""},
	} {
		req := httptest.NewRequest("POST", "https://xom.example/api/auth/logout", bytes.NewBufferString("{}"))
		req.AddCookie(cookie)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Sec-Fetch-Site", tc.site)
		req.Header.Set("Origin", tc.origin)
		req.Header.Set("X-Xom-Request", tc.header)
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		status(t, res, http.StatusForbidden)
	}
	status(t, request(t, mux, "GET", "/api/system/audit", nil, cookie), http.StatusOK)

	for range 5 {
		login := request(t, mux, "POST", "/api/auth/login", loginInput{Email: "owner@example.com", Password: "wrong"}, nil)
		status(t, login, http.StatusUnauthorized)
	}
	correct := loginInput{Email: "owner@example.com", Password: testPassword}
	status(t, request(t, mux, "POST", "/api/auth/login", correct, nil), http.StatusTooManyRequests)
	*now = now.Add(loginCooldown)
	status(t, request(t, mux, "POST", "/api/auth/login", correct, nil), http.StatusOK)
}
