package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"xom-agent/internal/phase00"
	"xom-agent/internal/workerrpc"
)

type worker struct {
	account string
	state   string
	cgroup  string

	mu           sync.Mutex
	current      phase00.Result
	cancel       context.CancelFunc
	done         chan struct{}
	sandboxOK    bool
	quarantined  *os.File
	stopping     bool
	accountAuth  string
	checkedAt    int64
	quota        *workerrpc.QuotaSnapshot
	quotaNext    time.Time
	quotaBackoff time.Duration
	quotaRunning bool
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "write-static-workspace" && os.Getuid() != 0 && os.Geteuid() != 0 {
		if err := writeStaticWorkspace(); err != nil {
			os.Exit(1)
		}
		return
	}
	if err := serve(); err != nil {
		slog.Error("phase00 worker startup failed", "error", err)
		os.Exit(1)
	}
}

func serve() error {
	if len(os.Args) != 2 || os.Getuid() == 0 || os.Geteuid() == 0 {
		return errors.New("expected one account and a non-root UID")
	}
	account := os.Args[1]
	socket, err := phase00.SocketPath(account)
	if err != nil {
		return err
	}
	listener, err := activatedListener(socket)
	if err != nil {
		return err
	}
	defer listener.Close()
	cgroup, err := delegatedCgroup(account)
	if err != nil {
		return err
	}
	w := &worker{
		account: account,
		state:   "/var/lib/xom-agent-" + account,
		cgroup:  cgroup,
		current: phase00.Result{State: "idle"},
	}
	server := &http.Server{
		Handler:           http.HandlerFunc(w.handle),
		ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      5 * time.Second,
		IdleTimeout:       5 * time.Second,
		MaxHeaderBytes:    4096,
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	closed := make(chan error, 1)
	go func() { closed <- server.Serve(listener) }()
	slog.Info("phase00 worker ready", "account", account, "uid", os.Getuid())
	select {
	case err := <-closed:
		return err
	case <-ctx.Done():
		w.mu.Lock()
		w.stopping = true
		if w.cancel != nil {
			w.cancel()
		}
		done := w.done
		w.mu.Unlock()
		_ = server.Close()
		if done != nil {
			select {
			case <-done:
			case <-time.After(8 * time.Second):
				return errors.New("worker shutdown timed out")
			}
		}
		return nil
	}
}

func activatedListener(path string) (net.Listener, error) {
	if os.Getenv("LISTEN_PID") != strconv.Itoa(os.Getpid()) || os.Getenv("LISTEN_FDS") != "1" {
		return nil, errors.New("expected one systemd socket")
	}
	fd := os.NewFile(3, "worker-listener")
	if fd == nil {
		return nil, errors.New("missing systemd listener")
	}
	defer fd.Close()
	listener, err := net.FileListener(fd)
	if err != nil {
		return nil, err
	}
	if listener.Addr().Network() != "unix" || listener.Addr().String() != path {
		listener.Close()
		return nil, errors.New("unexpected systemd socket")
	}
	return listener, nil
}

func (w *worker) handle(resp http.ResponseWriter, req *http.Request) {
	if req.URL.Path == workerrpc.Endpoint {
		w.handleRuntime(resp, req)
		return
	}
	fail := func(status int, code string) { writeResult(resp, status, phase00.Result{Code: code}) }
	if req.Method != http.MethodPost || req.URL.Path != phase00.Endpoint || req.URL.RawQuery != "" {
		fail(http.StatusNotFound, "unknown_route")
		return
	}
	if req.Header.Get("Content-Type") != "application/json" {
		fail(http.StatusUnsupportedMediaType, "expected_json")
		return
	}
	decoder := json.NewDecoder(http.MaxBytesReader(resp, req.Body, 1024))
	decoder.DisallowUnknownFields()
	var input phase00.Request
	if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF || !input.Valid() {
		fail(http.StatusBadRequest, "invalid_request")
		return
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	switch input.Action {
	case "status":
		if input.ID != "" && input.ID != w.current.ID {
			fail(http.StatusNotFound, "job_not_found")
			return
		}
		writeResult(resp, http.StatusOK, w.current)
	case "cancel":
		if input.ID != w.current.ID {
			fail(http.StatusNotFound, "job_not_found")
			return
		}
		if w.cancel != nil && w.current.State == "running" {
			w.current.State = "cancelling"
			w.cancel()
			w.audit("cancel_requested", w.current)
		}
		writeResult(resp, http.StatusOK, w.current)
	default:
		result, status := w.start(input.Action)
		writeResult(resp, status, result)
	}
}

func (w *worker) start(action string) (phase00.Result, int) {
	if w.stopping || w.quarantined != nil {
		return phase00.Result{Code: "worker_unavailable"}, http.StatusServiceUnavailable
	}
	if w.current.Active() || w.quotaRunning {
		return phase00.Result{Code: "busy"}, http.StatusConflict
	}
	if action != "check" && action != "sandbox" && !w.sandboxOK {
		return phase00.Result{Code: "sandbox_required"}, http.StatusConflict
	}
	lock, failure, status := w.reserve()
	if lock == nil {
		return failure, status
	}
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		lock.Close()
		return phase00.Result{Code: "id_unavailable"}, http.StatusServiceUnavailable
	}
	job := phase00.Result{ID: hex.EncodeToString(id), Action: action, State: "running"}
	ctx := w.activate(job)
	if action == "sandbox" {
		w.sandboxOK = false
	}
	go w.runPhase00(ctx, lock, job)
	return job, http.StatusAccepted
}

func (w *worker) reserve() (*os.File, phase00.Result, int) {
	lock, err := claimSlot("/run/xom-agent/jobs.lock")
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return nil, phase00.Result{Code: "busy"}, http.StatusConflict
	}
	if err != nil {
		return nil, phase00.Result{Code: "lock_unavailable"}, http.StatusServiceUnavailable
	}
	peerBusy, err := w.peerJobExists()
	if err != nil || peerBusy {
		lock.Close()
		if err != nil {
			return nil, phase00.Result{Code: "cgroup_unavailable"}, http.StatusServiceUnavailable
		}
		return nil, phase00.Result{Code: "busy"}, http.StatusConflict
	}
	return lock, phase00.Result{}, http.StatusAccepted
}

func (w *worker) activate(job phase00.Result) context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	w.cancel = cancel
	w.done = make(chan struct{})
	w.current = job
	w.audit("started", job)
	return ctx
}

func claimSlot(path string) (*os.File, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

func (w *worker) peerJobExists() (bool, error) {
	peer := "01"
	if w.account == peer {
		peer = "02"
	}
	// A dead supervisor releases its flock before systemd finishes reaping the service.
	entries, err := os.ReadDir(filepath.Join(filepath.Dir(w.cgroup), "xom-agent-worker@"+peer+".service"))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), "job-") {
			return true, nil
		}
	}
	return false, nil
}

// Phase 00 diagnostics only. Pipeline jobs use runTask and the scheduler budget.
func (w *worker) runPhase00(ctx context.Context, lock *os.File, job phase00.Result) {
	start := time.Now()
	limit := 120 * time.Second
	if job.Action == "probe-timeout" {
		limit = 3 * time.Second
	}
	ctx, timeout := context.WithTimeout(ctx, limit)
	defer timeout()

	code, contained := w.execute(ctx, job)
	job.DurationMS = time.Since(start).Milliseconds()
	job.Code = code
	job.State, job.Code = jobOutcome(ctx, code, contained)

	w.mu.Lock()
	defer w.mu.Unlock()
	if job.Action == "sandbox" {
		w.sandboxOK = job.State == "passed"
	}
	if job.Action == "check" {
		w.updateAccount(job.Code)
	}
	w.finish(lock, job, contained)
}

func jobOutcome(ctx context.Context, code string, contained bool) (string, string) {
	switch {
	case !contained:
		return "failed", "containment_failed"
	case code == "probe_not_started":
		return "failed", code
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return "timed_out", "deadline"
	case errors.Is(ctx.Err(), context.Canceled):
		return "cancelled", "cancel_requested"
	case code == "ok":
		return "passed", code
	default:
		return "failed", code
	}
}

func (w *worker) finish(lock *os.File, job phase00.Result, contained bool) {
	if contained {
		lock.Close()
	} else {
		// Keep the global slot until an operator stops the service and systemd reaps its cgroup.
		w.quarantined = lock
	}
	w.cancel()
	w.cancel = nil
	w.current = job
	w.audit("finished", job)
	close(w.done)
	w.done = nil
}

func writeResult(w http.ResponseWriter, status int, result phase00.Result) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(result)
}

func (w *worker) audit(event string, job phase00.Result) {
	slog.Info("worker audit", "event", event, "account", w.account, "job", job.ID, "action", job.Action,
		"state", job.State, "code", job.Code, "duration_ms", job.DurationMS, "timeout_seconds", job.TimeoutSeconds)
}

func delegatedCgroup(account string) (string, error) {
	membership, err := os.ReadFile("/proc/self/cgroup")
	if err != nil {
		return "", err
	}
	line, ok := strings.CutPrefix(strings.TrimSpace(string(membership)), "0::")
	if !ok || !strings.HasPrefix(line, "/") || strings.Contains(line, "\n") {
		return "", errors.New("worker requires cgroup v2")
	}
	path := filepath.Clean(line)
	parent := filepath.Dir(path)
	if filepath.Base(path) != "supervisor" || filepath.Base(parent) != "xom-agent-worker@"+account+".service" ||
		filepath.Base(filepath.Dir(parent)) != "xom-agent-workers.slice" {
		return "", errors.New("worker is outside its delegated systemd subgroup")
	}
	return filepath.Join("/sys/fs/cgroup", parent), nil
}
