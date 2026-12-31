package agentruntime

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"regexp"
	"strings"
	"sync"
	"time"

	"xom-agent/internal/workerrpc"
	"xom-agent/internal/workspace"
)

const ProjectSocket = "/run/xom-agent/rpc/project.sock"
const previewIdle = 120 * time.Second
const previewLifetime = 15 * time.Minute

var previewFileName = regexp.MustCompile(`^[^/\\:\x00-\x1f\x7f]{1,160}$`)
var previewMediaType = regexp.MustCompile(`^[a-zA-Z0-9.+-]+/[a-zA-Z0-9.+-]+$`)

type previewFile struct {
	Name      string `json:"name"`
	MediaType string `json:"mediaType"`
	Data      string `json:"data"`
}

func (f *previewFile) valid() bool {
	if f == nil || !previewFileName.MatchString(f.Name) || f.Name == "." || f.Name == ".." ||
		len(f.MediaType) > 96 || !previewMediaType.MatchString(f.MediaType) ||
		len(f.Data) > base64.StdEncoding.EncodedLen(320<<10) {
		return false
	}
	data, err := base64.StdEncoding.Strict().DecodeString(f.Data)
	return err == nil && len(data) > 0 && len(data) <= 320<<10
}

type previewEvent struct {
	Action  string                    `json:"action"`
	Version string                    `json:"version"`
	Session string                    `json:"session"`
	Width   int                       `json:"width"`
	X       int                       `json:"x"`
	Y       int                       `json:"y"`
	ToX     int                       `json:"toX,omitempty"`
	ToY     int                       `json:"toY,omitempty"`
	DeltaX  int                       `json:"deltaX,omitempty"`
	DeltaY  int                       `json:"deltaY,omitempty"`
	Text    string                    `json:"text"`
	Key     string                    `json:"key"`
	Image   *workerrpc.ReferenceImage `json:"image,omitempty"`
	File    *previewFile              `json:"file,omitempty"`
}

type runnerRequest struct {
	previewEvent
	Files workspace.Bundle `json:"files,omitempty"`
	Web   json.RawMessage  `json:"web,omitempty"`
}

type runnerResult struct {
	OK         bool            `json:"ok"`
	Log        string          `json:"log"`
	Frame      string          `json:"frame,omitempty"`
	Exported   string          `json:"exported,omitempty"`
	ExportName string          `json:"exportName,omitempty"`
	ExpiresAt  int64           `json:"expiresAt,omitempty"`
	IdleAt     int64           `json:"idleAt,omitempty"`
	Session    string          `json:"session,omitempty"`
	Web        json.RawMessage `json:"web,omitempty"`
}

type previewSession struct {
	sync.Mutex
	conn                    net.Conn
	reader                  *bufio.Reader
	project, version, token string
	expires                 time.Time
	idle                    time.Time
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
		p.expires = time.Now().Add(previewLifetime)
		return p.send(ctx, runnerRequest{previewEvent: event, Files: files, Web: json.RawMessage(web)})
	}
	if p.conn == nil || p.project != project || p.version != event.Version || p.token != event.Session {
		return empty, errState
	}
	if now := time.Now(); !now.Before(p.expires) || !now.Before(p.idle) {
		p.close()
		return empty, errState
	}
	switch event.Action {
	case "close":
		p.close()
		return runnerResult{OK: true}, nil
	case "upload":
		if event.File != nil && event.Image != nil || !event.File.valid() && (event.Image == nil || !event.Image.Valid()) {
			return empty, errInvalid
		}
	case "click", "drag", "scroll":
		if event.X < 0 || event.X >= 1440 || event.Y < 0 || event.Y >= 1112 ||
			event.ToX < 0 || event.ToX >= 1440 || event.ToY < 0 || event.ToY >= 1112 ||
			event.DeltaX < -1600 || event.DeltaX > 1600 || event.DeltaY < -1600 || event.DeltaY > 1600 {
			return empty, errInvalid
		}
	case "text":
		if len(event.Text) == 0 || len(event.Text) > 2048 || strings.ContainsRune(event.Text, 0) {
			return empty, errInvalid
		}
	case "key":
		switch event.Key {
		case "Enter", "Space", "Escape", "Backspace", "Delete", "Home", "End", "PageUp", "PageDown",
			"ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Tab", "Shift+Tab", "Control+a", "Control+z":
		default:
			return empty, errInvalid
		}
	case "resize", "refresh":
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
	result, err := exchange(ctx, p.conn, p.reader, request, min(timeout, time.Until(p.expires)))
	if err != nil || !result.OK {
		p.close()
		return result, err
	}
	result.Session = p.token
	p.idle = minTime(p.expires, time.Now().Add(previewIdle))
	result.ExpiresAt, result.IdleAt = p.expires.UnixMilli(), p.idle.UnixMilli()
	if p.timer != nil {
		p.timer.Stop()
	}
	token := p.token
	var expiry *time.Timer
	expiry = time.AfterFunc(time.Until(p.idle), func() {
		p.Lock()
		defer p.Unlock()
		if token == p.token && p.timer == expiry {
			p.close()
		}
	})
	p.timer = expiry
	return result, nil
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
