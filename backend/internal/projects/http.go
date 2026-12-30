package projects

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"xom-agent/internal/auth"
)

const pageSize = 24

var validID = regexp.MustCompile(`^[a-f0-9]{32}$`)

type fields struct {
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	ReferenceURL string `json:"referenceUrl"`
	Requirements string `json:"requirements"`
	Mode         string `json:"mode"`
}

type project struct {
	ID string `json:"id"`
	fields
	Status    string `json:"status"`
	CreatedAt int64  `json:"createdAt"`
	AccountID string `json:"accountId,omitempty"`
}

type summary struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Status    string `json:"status"`
	CreatedAt int64  `json:"createdAt"`
}

type page struct {
	Items []summary `json:"items"`
	Next  string    `json:"next,omitempty"`
}

func Register(mux *http.ServeMux, db *sql.DB, owner *auth.Service) {
	s := service{db}
	mux.HandleFunc("GET /api/projects", owner.RequireOwner(s.list))
	mux.HandleFunc("GET /api/projects/{id}", owner.RequireOwner(s.detail))
	mux.Handle("POST /api/projects", auth.Protect(owner.RequireOwner(s.create)))
}

type service struct{ db *sql.DB }

func (f *fields) normalize() bool {
	f.Name = strings.TrimSpace(f.Name)
	f.Requirements = strings.TrimSpace(f.Requirements)
	f.ReferenceURL = strings.TrimSpace(f.ReferenceURL)
	if f.Name == "" || utf8.RuneCountInString(f.Name) > 120 || strings.ContainsFunc(f.Name, unicode.IsControl) ||
		f.Requirements == "" || utf8.RuneCountInString(f.Requirements) > 4000 || strings.ContainsRune(f.Requirements, 0) {
		return false
	}
	if f.Kind != "clone_improve" && f.Kind != "idea" && f.Kind != "existing" {
		return false
	}
	if f.Mode != "semi_auto" && f.Mode != "manual" && f.Mode != "auto_build" {
		return false
	}
	if f.ReferenceURL == "" {
		return true
	}
	ref, err := url.Parse(f.ReferenceURL)
	return err == nil && len(f.ReferenceURL) <= 2048 && ref.Hostname() != "" && ref.User == nil &&
		(ref.Scheme == "https" || ref.Scheme == "http")
}

func (s service) create(w http.ResponseWriter, r *http.Request) {
	var input fields
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF || !input.normalize() {
		fail(w, http.StatusBadRequest, "invalid_project")
		return
	}
	var id [16]byte
	rand.Read(id[:])
	p := project{ID: hex.EncodeToString(id[:]), fields: input, Status: "planning", CreatedAt: time.Now().Unix()}
	_, err := s.db.ExecContext(r.Context(), `
		INSERT INTO project (id,name,kind,reference_url,requirements,mode,created_at)
		VALUES (?,?,?,?,?,?,?)`, p.ID, p.Name, p.Kind, p.ReferenceURL, p.Requirements, p.Mode, p.CreatedAt)
	if err != nil {
		fail(w, http.StatusServiceUnavailable, "projects_unavailable")
		return
	}
	w.Header().Set("Location", "/api/projects/"+p.ID)
	reply(w, http.StatusCreated, p)
}

func (s service) detail(w http.ResponseWriter, r *http.Request) {
	p := project{ID: r.PathValue("id")}
	if !validID.MatchString(p.ID) {
		fail(w, http.StatusNotFound, "project_not_found")
		return
	}
	err := s.db.QueryRowContext(r.Context(), `
		SELECT name,kind,reference_url,requirements,mode,status,created_at,COALESCE(account_id,'') FROM project WHERE id=?
	`, p.ID).Scan(&p.Name, &p.Kind, &p.ReferenceURL, &p.Requirements, &p.Mode, &p.Status, &p.CreatedAt, &p.AccountID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		fail(w, http.StatusNotFound, "project_not_found")
	case err != nil:
		fail(w, http.StatusServiceUnavailable, "projects_unavailable")
	default:
		reply(w, http.StatusOK, p)
	}
}

func (s service) list(w http.ResponseWriter, r *http.Request) {
	cursor := r.URL.Query().Get("after")
	if cursor != "" && !validID.MatchString(cursor) {
		fail(w, http.StatusBadRequest, "invalid_cursor")
		return
	}
	result, err := s.listPage(r.Context(), cursor)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, http.StatusBadRequest, "invalid_cursor")
	} else if err != nil {
		fail(w, http.StatusServiceUnavailable, "projects_unavailable")
	} else {
		reply(w, http.StatusOK, result)
	}
}

func (s service) listPage(ctx context.Context, cursor string) (page, error) {
	query := "SELECT id,name,kind,status,created_at FROM project"
	var args []any
	if cursor != "" {
		var createdAt int64
		if err := s.db.QueryRowContext(ctx, "SELECT created_at FROM project WHERE id=?", cursor).Scan(&createdAt); err != nil {
			return page{}, err
		}
		query += " WHERE (created_at,id) < (?,?)"
		args = append(args, createdAt, cursor)
	}
	rows, err := s.db.QueryContext(ctx, query+" ORDER BY created_at DESC,id DESC LIMIT ?", append(args, pageSize+1)...)
	if err != nil {
		return page{}, err
	}
	defer rows.Close()
	result := page{Items: make([]summary, 0, pageSize)}
	for rows.Next() {
		var item summary
		if err := rows.Scan(&item.ID, &item.Name, &item.Kind, &item.Status, &item.CreatedAt); err != nil {
			return page{}, err
		}
		if len(result.Items) == pageSize {
			result.Next = result.Items[pageSize-1].ID
			break
		}
		result.Items = append(result.Items, item)
	}
	return result, rows.Err()
}

func fail(w http.ResponseWriter, status int, code string) {
	reply(w, status, map[string]string{"code": code})
}

func reply(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
