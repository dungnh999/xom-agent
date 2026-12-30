package agentruntime

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"sync"
	"time"

	"xom-agent/internal/workerrpc"
	"xom-agent/internal/workspace"
)

const ProjectSocket = "/run/xom-agent/rpc/project.sock"

type previewEvent struct {
	Action  string                    `json:"action"`
	Version string                    `json:"version"`
	Session string                    `json:"session"`
	Width   int                       `json:"width"`
	X       int                       `json:"x"`
	Y       int                       `json:"y"`
	Text    string                    `json:"text"`
	Key     string                    `json:"key"`
	Image   *workerrpc.ReferenceImage `json:"image,omitempty"`
}

type runnerRequest struct {
	previewEvent
	Files workspace.Bundle `json:"files,omitempty"`
	Web   json.RawMessage  `json:"web,omitempty"`
}

type runnerResult struct {
	OK       bool            `json:"ok"`
	Log      string          `json:"log"`
	Frame    string          `json:"frame,omitempty"`
	Exported string          `json:"exported,omitempty"`
	Session  string          `json:"session,omitempty"`
	Web      json.RawMessage `json:"web,omitempty"`
}

type previewSession struct {
	sync.Mutex
	conn                    net.Conn
	reader                  *bufio.Reader
	project, version, token string
	expires                 time.Time
	timer                   *time.Timer
}

func (p *previewSession) close() {
	if p.timer != nil {
		p.timer.Stop()
	}
	if p.conn != nil {
		p.conn.Close()
	}
	p.conn = nil
	p.reader = nil
	p.token = ""
}

func exchange(ctx context.Context, conn net.Conn, reader *bufio.Reader, input runnerRequest, timeout time.Duration) (runnerResult, error) {
	var result runnerResult
	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		return result, err
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	if err := json.NewEncoder(conn).Encode(input); err != nil {
		return result, err
	}
	var line []byte
	for {
		part, err := reader.ReadSlice('\n')
		if len(line)+len(part) > 13<<20 {
			return result, errFull
		}
		line = append(line, part...)
		if err == nil {
			break
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return result, err
		}
	}
	if err := json.Unmarshal(line, &result); err != nil {
		return result, err
	}
	if len(result.Log) > 32768 {
		return runnerResult{}, errFull
	}
	return result, nil
}

func (s *Service) buildProject(ctx context.Context, files workspace.Bundle) (runnerResult, error) {
	conn, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "unix", s.ProjectSocket)
	if err != nil {
		return runnerResult{}, err
	}
	defer conn.Close()
	result, err := exchange(ctx, conn, bufio.NewReader(conn), runnerRequest{previewEvent: previewEvent{Action: "build"}, Files: files}, 150*time.Second)
	if err == nil && result.OK && (len(result.Web) == 0 || result.Web[0] != '{') {
		return runnerResult{}, errInvalid
	}
	return result, err
}

func (s *Service) preview(ctx context.Context, project string, event previewEvent) (runnerResult, error) {
	var empty runnerResult
	p := &s.player
	if !p.TryLock() {
		return empty, errState
	}
	defer p.Unlock()
	if event.Action == "open" || event.Action == "resize" {
		if event.Width != 1440 && event.Width != 834 && event.Width != 390 {
			return empty, errInvalid
		}
	}
	if event.Action == "open" {
		var raw, web string
		err := s.db.QueryRowContext(ctx, `SELECT bundle,web FROM workspace_checkpoint WHERE project_id=? AND run_id=? AND web<>''`, project, event.Version).Scan(&raw, &web)
		if errors.Is(err, sql.ErrNoRows) {
			return empty, errMissing
		}
		if err != nil {
			return empty, err
		}
		var busy bool
		if err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM runtime_task WHERE "+active+")").Scan(&busy); err != nil {
			return empty, err
		}
		if busy || p.conn != nil {
			return empty, errState
		}
		files, err := workspace.Parse(raw)
		if err != nil {
			return empty, err
		}
		p.conn, err = (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "unix", s.ProjectSocket)
		if err != nil {
			return empty, err
		}
		p.reader = bufio.NewReader(p.conn)
		p.project, p.version, p.token = project, event.Version, randomID()
		p.expires = time.Now().Add(290 * time.Second)
		return p.send(ctx, runnerRequest{previewEvent: event, Files: files, Web: json.RawMessage(web)})
	}
	if p.conn == nil || p.project != project || p.version != event.Version || p.token != event.Session {
		return empty, errState
	}
	switch event.Action {
	case "close":
		p.close()
		return runnerResult{OK: true}, nil
	case "upload":
		if event.Image == nil || !event.Image.Valid() {
			return empty, errInvalid
		}
	case "click", "resize", "refresh", "scroll", "text", "key":
	default:
		return empty, errInvalid
	}
	event.Session = ""
	return p.send(ctx, runnerRequest{previewEvent: event})
}

func (p *previewSession) send(ctx context.Context, request runnerRequest) (runnerResult, error) {
	timeout := 8 * time.Second
	if request.Action == "open" {
		timeout = 110 * time.Second
	}
	result, err := exchange(ctx, p.conn, p.reader, request, timeout)
	if err != nil || !result.OK {
		p.close()
		return result, err
	}
	result.Session = p.token
	if p.timer != nil {
		p.timer.Stop()
	}
	token := p.token
	var expiry *time.Timer
	expiry = time.AfterFunc(min(45*time.Second, time.Until(p.expires)), func() {
		p.Lock()
		defer p.Unlock()
		if token == p.token && p.timer == expiry {
			p.close()
		}
	})
	p.timer = expiry
	return result, nil
}
