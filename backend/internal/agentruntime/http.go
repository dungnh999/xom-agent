package agentruntime

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"xom-agent/internal/auth"
	"xom-agent/internal/workerrpc"
)

func (s *Service) Register(mux *http.ServeMux, owner *auth.Service) {
	read := func(path string, handler http.HandlerFunc) {
		mux.HandleFunc("GET /api/runtime/"+path, owner.RequireOwner(handler))
	}
	write := func(method, path string, handler http.HandlerFunc) {
		mux.Handle(method+" /api/runtime/"+path, auth.Protect(owner.RequireOwner(handler)))
	}

	read("agents", func(w http.ResponseWriter, r *http.Request) {
		items, err := s.agents(r.Context())
		respond(w, http.StatusOK, items, err)
	})
	write("PUT", "agents/{id}", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Instruction   string `json:"instruction"`
			Enabled       *bool  `json:"enabled"`
			Timeout       int    `json:"timeout"`
			MockupTimeout *int   `json:"mockupTimeout"`
		}
		if decode(w, r, &input) {
			if input.Enabled == nil {
				respond(w, http.StatusBadRequest, nil, errInvalid)
				return
			}
			err := s.changeAgent(r.Context(), r.PathValue("id"), input.Instruction, *input.Enabled, input.Timeout, input.MockupTimeout)
			respond(w, http.StatusNoContent, nil, err)
		}
	})
	read("tasks", func(w http.ResponseWriter, r *http.Request) {
		items, err := s.list(r.Context(), r.URL.Query().Get("projectId"))
		respond(w, http.StatusOK, items, err)
	})
	const workflowPath = "/api/projects/{projectID}/workflow"
	const developerPath = "/api/projects/{projectID}/developer"
	mux.HandleFunc("GET "+developerPath, owner.RequireOwner(func(w http.ResponseWriter, r *http.Request) {
		view, err := s.developerView(r.Context(), r.PathValue("projectID"), r.URL.Query().Get("version"))
		respond(w, http.StatusOK, view, err)
	}))
	mux.Handle("POST "+developerPath+"/start", auth.Protect(owner.RequireOwner(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Version string `json:"version"`
		}
		if decode(w, r, &input) {
			respond(w, http.StatusNoContent, nil, s.startDeveloper(r.Context(), r.PathValue("projectID"), input.Version))
		}
	})))
	mux.Handle("POST "+developerPath+"/import", auth.Protect(owner.RequireOwner(func(w http.ResponseWriter, r *http.Request) {
		var input importRequest
		if decode(w, r, &input) {
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(30 * time.Second))
			respond(w, http.StatusNoContent, nil, s.importGitHub(r.Context(), r.PathValue("projectID"), input))
		}
	})))
	mux.Handle("POST "+developerPath+"/rollback", auth.Protect(owner.RequireOwner(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Current string `json:"current"`
			Version string `json:"version"`
		}
		if decode(w, r, &input) {
			respond(w, http.StatusNoContent, nil, s.rollback(r.Context(), r.PathValue("projectID"), input.Current, input.Version))
		}
	})))
	mux.Handle("POST "+developerPath+"/preview", auth.Protect(owner.RequireOwner(func(w http.ResponseWriter, r *http.Request) {
		var input previewEvent
		if decodeLimited(w, r, &input, workerrpc.MaxReferenceRequestBytes) {
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(120 * time.Second))
			result, err := s.preview(r.Context(), r.PathValue("projectID"), input)
			respond(w, http.StatusOK, result, err)
		}
	})))
	mux.Handle("POST "+developerPath+"/review", auth.Protect(owner.RequireOwner(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Version    string                     `json:"version"`
			Decision   string                     `json:"decision"`
			Feedback   string                     `json:"feedback"`
			References []workerrpc.ReferenceImage `json:"references"`
		}
		if decodeLimited(w, r, &input, workerrpc.MaxReferenceRequestBytes) {
			respond(w, http.StatusNoContent, nil, s.reviewDeveloper(r.Context(), r.PathValue("projectID"), input.Version, input.Decision, input.Feedback, input.References...))
		}
	})))
	mux.HandleFunc("GET "+workflowPath, owner.RequireOwner(func(w http.ResponseWriter, r *http.Request) {
		view, err := s.workflow(r.Context(), r.PathValue("projectID"))
		respond(w, http.StatusOK, view, err)
	}))
	mux.Handle("POST "+workflowPath+"/start", auth.Protect(owner.RequireOwner(func(w http.ResponseWriter, r *http.Request) {
		if decode(w, r, new(struct{})) {
			respond(w, http.StatusNoContent, nil, s.startWorkflow(r.Context(), r.PathValue("projectID")))
		}
	})))
	mux.Handle("POST "+workflowPath+"/plan-review", auth.Protect(owner.RequireOwner(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Version  string `json:"version"`
			Decision string `json:"decision"`
			Feedback string `json:"feedback"`
		}
		if decode(w, r, &input) {
			err := s.reviewPlan(r.Context(), r.PathValue("projectID"), input.Version, input.Decision, input.Feedback)
			respond(w, http.StatusNoContent, nil, err)
		}
	})))
	mux.HandleFunc("GET "+workflowPath+"/mockup", owner.RequireOwner(func(w http.ResponseWriter, r *http.Request) {
		view, err := s.mockup(r.Context(), r.PathValue("projectID"))
		respond(w, http.StatusOK, view, err)
	}))
	mux.Handle("POST "+workflowPath+"/mockup", auth.Protect(owner.RequireOwner(func(w http.ResponseWriter, r *http.Request) {
		if decode(w, r, new(struct{})) {
			respond(w, http.StatusNoContent, nil, s.startMockup(r.Context(), r.PathValue("projectID")))
		}
	})))
	mux.Handle("POST "+workflowPath+"/design-approval", auth.Protect(owner.RequireOwner(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Version string `json:"version"`
		}
		if decode(w, r, &input) {
			respond(w, http.StatusNoContent, nil, s.approveDesign(r.Context(), r.PathValue("projectID"), input.Version))
		}
	})))
	mux.Handle("POST "+workflowPath+"/design-selection", auth.Protect(owner.RequireOwner(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Current string `json:"current"`
			Version string `json:"version"`
		}
		if decode(w, r, &input) {
			respond(w, http.StatusNoContent, nil, s.selectDesign(r.Context(), r.PathValue("projectID"), input.Current, input.Version))
		}
	})))
	mux.Handle("POST "+workflowPath+"/design-revision", auth.Protect(owner.RequireOwner(func(w http.ResponseWriter, r *http.Request) {
		var input revisionInput
		if decodeLimited(w, r, &input, workerrpc.MaxReferenceRequestBytes) {
			respond(w, http.StatusNoContent, nil, s.requestDesignRevision(r.Context(), r.PathValue("projectID"), input))
		}
	})))
	mux.HandleFunc("GET "+workflowPath+"/design-revision/{revision}/{position}", owner.RequireOwner(func(w http.ResponseWriter, r *http.Request) {
		var image workerrpc.ReferenceImage
		err := s.db.QueryRowContext(r.Context(), `
			SELECT i.media_type,i.data FROM design_reference i
			JOIN design_revision d ON d.id=i.revision_id JOIN runtime_task t ON t.id=d.task_id
			WHERE t.project_id=? AND d.id=? AND i.position=?`,
			r.PathValue("projectID"), r.PathValue("revision"), r.PathValue("position")).Scan(&image.MediaType, &image.Data)
		if errors.Is(err, sql.ErrNoRows) {
			err = errMissing
		}
		if err != nil {
			respond(w, 0, nil, err)
			return
		}
		w.Header().Set("Content-Type", image.MediaType)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(image.Data)
	}))
	read("tasks/{id}", func(w http.ResponseWriter, r *http.Request) {
		task, err := s.task(r.Context(), r.PathValue("id"))
		respond(w, http.StatusOK, task, err)
	})
	write("POST", "tasks", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			AgentID   string `json:"agentId"`
			Title     string `json:"title"`
			Prompt    string `json:"prompt"`
			ProjectID string `json:"projectId"`
		}
		if decode(w, r, &input) {
			task, err := s.enqueue(r.Context(), input.AgentID, input.Title, input.Prompt, input.ProjectID)
			respond(w, http.StatusCreated, task, err)
		}
	})
	for _, action := range []string{"cancel", "retry"} {
		write("POST", "tasks/{id}/"+action, func(w http.ResponseWriter, r *http.Request) {
			if decode(w, r, new(struct{})) {
				respond(w, http.StatusNoContent, nil, s.changeTask(r.Context(), r.PathValue("id"), action == "retry"))
			}
		})
	}
	write("POST", "tasks/{id}/failover", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			AccountID string `json:"accountId"`
		}
		if !decode(w, r, &input) {
			return
		}
		if !validAccount(input.AccountID) {
			respond(w, 0, nil, errInvalid)
			return
		}
		respond(w, http.StatusNoContent, nil, s.changeTaskAccount(r.Context(), r.PathValue("id"), true, input.AccountID))
	})
	read("accounts/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !validAccount(id) {
			respond(w, 0, nil, errMissing)
			return
		}
		view, err := s.account(r.Context(), id)
		respond(w, http.StatusOK, view, err)
	})
	write("POST", "accounts/{id}/check", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !validAccount(id) {
			respond(w, 0, nil, errMissing)
			return
		}
		if !decode(w, r, new(struct{})) {
			return
		}
		ctx := r.Context()
		var enabled bool
		if err := s.db.QueryRowContext(ctx, "SELECT enabled FROM runtime_account WHERE id=?", id).Scan(&enabled); err != nil || !enabled {
			if err == nil {
				err = errState
			}
			respond(w, 0, nil, err)
			return
		}
		info, err := s.callWorker(ctx, id, workerrpc.Request{Action: "check"})
		if err != nil && info.Code == "busy" {
			err = errState
		}
		if err == nil {
			_, err = s.db.ExecContext(ctx, `INSERT INTO runtime_activity (account_id,state,code,occurred_at)
				VALUES (?, 'account_check_requested', '', ?)`, id, time.Now().Unix())
		}
		respond(w, http.StatusAccepted, info, err)
	})
	write("PUT", "accounts/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !validAccount(id) {
			respond(w, 0, nil, errMissing)
			return
		}
		var input struct {
			Enabled *bool `json:"enabled"`
		}
		if !decode(w, r, &input) {
			return
		}
		if input.Enabled == nil {
			respond(w, 0, nil, errInvalid)
			return
		}
		respond(w, http.StatusNoContent, nil, s.setAccountEnabled(r.Context(), id, *input.Enabled))
	})
	write("POST", "accounts/{id}/resume", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !validAccount(id) {
			respond(w, 0, nil, errMissing)
			return
		}
		var input struct {
			Confirmed   bool  `json:"confirmed"`
			HoldVersion int64 `json:"holdVersion"`
		}
		if decode(w, r, &input) {
			respond(w, http.StatusNoContent, nil, s.resumeAccount(r.Context(), id, input.Confirmed, input.HoldVersion))
		}
	})
	for _, subject := range []string{"agent", "project"} {
		write("PUT", subject+"s/{id}/account", func(w http.ResponseWriter, r *http.Request) {
			var input struct {
				AccountID *string `json:"accountId"`
			}
			if !decode(w, r, &input) {
				return
			}
			if input.AccountID == nil {
				respond(w, 0, nil, errInvalid)
				return
			}
			respond(w, http.StatusNoContent, nil, s.assignAccount(r.Context(), subject, r.PathValue("id"), *input.AccountID))
		})
	}
	read("events", func(w http.ResponseWriter, r *http.Request) { s.stream(w, r, owner) })
}

func decode(w http.ResponseWriter, r *http.Request, destination any) bool {
	return decodeLimited(w, r, destination, 64<<10)
}

func decodeLimited(w http.ResponseWriter, r *http.Request, destination any, limit int64) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()
	if decoder.Decode(destination) != nil || decoder.Decode(new(any)) != io.EOF {
		respond(w, http.StatusBadRequest, nil, errInvalid)
		return false
	}
	return true
}

func respond(w http.ResponseWriter, status int, data any, err error) {
	if err != nil {
		code := "runtime_unavailable"
		status = http.StatusServiceUnavailable
		switch {
		case errors.Is(err, errInvalid):
			code, status = errInvalid.Error(), http.StatusBadRequest
		case errors.Is(err, errMissing), errors.Is(err, errProjectMissing):
			code, status = err.Error(), http.StatusNotFound
		case errors.Is(err, errState):
			code, status = errState.Error(), http.StatusConflict
		case errors.Is(err, errFull):
			code, status = errFull.Error(), http.StatusTooManyRequests
		}
		data = map[string]string{"code": code}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if status != http.StatusNoContent {
		_ = json.NewEncoder(w).Encode(data)
	}
}

func (s *Service) stream(w http.ResponseWriter, r *http.Request, owner *auth.Service) {
	ctx := r.Context()
	var after int64
	cursor := r.Header.Get("Last-Event-ID")
	if cursor != "" {
		var err error
		after, err = strconv.ParseInt(cursor, 10, 64)
		if err != nil || after < 0 {
			respond(w, http.StatusBadRequest, nil, errInvalid)
			return
		}
	} else if err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE((SELECT id-1 FROM runtime_activity ORDER BY id DESC LIMIT 1 OFFSET 49), 0)
	`).Scan(&after); err != nil {
		respond(w, http.StatusServiceUnavailable, nil, err)
		return
	}
	controller := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	var lastWrite time.Time
	for {
		authorized, err := owner.OwnerSessionActive(r)
		if err != nil || !authorized {
			return
		}
		events, err := s.eventsAfter(ctx, after)
		if err != nil {
			return
		}
		if len(events) > 0 || time.Since(lastWrite) >= 8*time.Second {
			if err := controller.SetWriteDeadline(time.Now().Add(12 * time.Second)); err != nil {
				return
			}
			if len(events) == 0 {
				if _, err := io.WriteString(w, ": heartbeat\n\n"); err != nil {
					return
				}
			}
			for _, event := range events {
				data, _ := json.Marshal(event)
				if _, err := fmt.Fprintf(w, "id: %d\ndata: %s\n\n", event.ID, data); err != nil {
					return
				}
				after = event.ID
			}
			if controller.Flush() != nil {
				return
			}
			lastWrite = time.Now()
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (s *Service) eventsAfter(ctx context.Context, after int64) ([]Event, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id,COALESCE(task_id,''),state,code,occurred_at,account_id,subject FROM runtime_activity WHERE id>? ORDER BY id LIMIT 100", after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []Event
	for rows.Next() {
		var event Event
		if err := rows.Scan(&event.ID, &event.TaskID, &event.State, &event.Code, &event.OccurredAt, &event.AccountID, &event.Subject); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}
