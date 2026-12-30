package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"time"

	"xom-agent/internal/phase00"
	"xom-agent/internal/workerrpc"
)

const quotaPollInterval = 90 * time.Second

// Called with w.mu held. A bounded read uses the same lock and cleanup path as other Codex subprocesses.
func (w *worker) scheduleQuota() {
	if w.stopping || w.quarantined != nil || w.current.Active() || w.quotaRunning || !w.sandboxOK ||
		w.accountAuth != "authenticated" || time.Now().Before(w.quotaNext) {
		return
	}
	lock, _, _ := w.reserve()
	if lock == nil {
		w.quotaNext = time.Now().Add(15 * time.Second)
		return
	}
	var id [16]byte
	rand.Read(id[:])
	job := phase00.Result{ID: hex.EncodeToString(id[:]), Action: "quota", State: "running"}
	ctx, cancel := context.WithCancel(context.Background())
	w.quotaRunning = true
	w.cancel, w.done = cancel, make(chan struct{})
	w.audit("started", job)
	go w.runQuota(ctx, lock, job)
}

func (w *worker) runQuota(ctx context.Context, lock *os.File, job phase00.Result) {
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	quota, code, contained := w.readQuota(ctx, job.ID, start.UnixMilli())
	job.DurationMS = time.Since(start).Milliseconds()
	job.State, job.Code = jobOutcome(ctx, code, contained)
	w.mu.Lock()
	defer w.mu.Unlock()
	if job.State == "passed" && quota != nil {
		w.quota = quota
		w.quotaNext = time.Now().Add(quotaPollInterval)
		w.quotaBackoff = 0
	} else {
		w.quota = nil
		w.quotaBackoff = min(10*time.Minute, max(30*time.Second, 2*w.quotaBackoff))
		w.quotaNext = time.Now().Add(w.quotaBackoff)
	}
	previous := w.current
	w.finish(lock, job, contained)
	w.current, w.quotaRunning = previous, false
}

func (w *worker) readQuota(ctx context.Context, id string, started int64) (*workerrpc.QuotaSnapshot, string, bool) {
	stdin, send, err := os.Pipe()
	if err != nil {
		return nil, "quota_unavailable", true
	}
	defer stdin.Close()
	defer send.Close()
	receive, stdout, err := os.Pipe()
	if err != nil {
		return nil, "quota_unavailable", true
	}
	defer receive.Close()
	defer stdout.Close()
	path := filepath.Join(w.cgroup, "job-"+id)
	if err := os.Mkdir(path, 0700); err != nil {
		return nil, "cgroup_unavailable", true
	}

	cmd := exec.Command(codexPath, "app-server", "--listen", "stdio://", "--forced-login-method", "chatgpt",
		"-c", `model_provider="openai"`, "-c", `approval_policy="never"`, "-c", `sandbox_mode="read-only"`)
	cmd.Dir = filepath.Join(w.state, "workspace")
	cmd.Env = []string{"HOME=" + w.state, "CODEX_HOME=" + filepath.Join(w.state, "codex"), "PATH=/usr/bin:/bin", "LANG=C.UTF-8", "TERM=dumb"}
	cmd.Stdin, cmd.Stdout = stdin, stdout
	probeCtx, stop := context.WithCancel(ctx)
	defer stop()
	result := make(chan *workerrpc.QuotaSnapshot, 1)
	go func() {
		snapshot, _ := quotaExchange(receive, send, started)
		result <- snapshot
		stop()
	}()
	proc := runInCgroup(probeCtx, path, cmd)
	stdout.Close() // Unblock the protocol reader if the process exited before replying.
	receive.Close()
	snapshot := <-result
	if !proc.contained {
		return nil, "containment_failed", false
	}
	if snapshot == nil {
		return nil, "quota_unavailable", true
	}
	return snapshot, "ok", true
}

type appServerLimitWindow struct {
	UsedPercent *int   `json:"usedPercent"`
	Duration    *int64 `json:"windowDurationMins"`
	ResetsAt    *int64 `json:"resetsAt"`
}

type appServerLimit struct {
	ID                  string                `json:"limitId"`
	PlanType            string                `json:"planType"`
	Primary             *appServerLimitWindow `json:"primary"`
	Secondary           *appServerLimitWindow `json:"secondary"`
	ReachedType         json.RawMessage       `json:"rateLimitReachedType"`
	SpendControlReached bool                  `json:"spendControlReached"`
}

type appServerQuotaResponse struct {
	Allowed *bool                     `json:"ordinaryUsageAllowed"`
	Limit   *appServerLimit           `json:"rateLimits"`
	Buckets map[string]appServerLimit `json:"rateLimitsByLimitId"`
}

func quotaExchange(stdout io.Reader, stdin io.Writer, started int64) (*workerrpc.QuotaSnapshot, error) {
	send := json.NewEncoder(stdin)
	if err := send.Encode(map[string]any{"id": 1, "method": "initialize", "params": map[string]any{
		"clientInfo": map[string]string{"name": "xom_agent", "title": "Xom Agent", "version": "1"},
	}}); err != nil {
		return nil, err
	}
	scan := bufio.NewScanner(stdout)
	scan.Buffer(make([]byte, 4096), 1<<20)
	var notice *appServerLimit
	initialized := false
	for scan.Scan() {
		var msg struct {
			ID     int             `json:"id"`
			Method string          `json:"method"`
			Result json.RawMessage `json:"result"`
			Params json.RawMessage `json:"params"`
		}
		if json.Unmarshal(scan.Bytes(), &msg) != nil {
			continue
		}
		if msg.Method == "account/rateLimits/updated" && msg.ID == 0 {
			var event appServerQuotaResponse
			if json.Unmarshal(msg.Params, &event) == nil && event.Limit != nil {
				notice = event.Limit
			}
			continue
		}
		if msg.Method != "" {
			continue
		}
		switch msg.ID {
		case 1:
			if initialized || len(msg.Result) == 0 ||
				send.Encode(map[string]any{"method": "initialized", "params": struct{}{}}) != nil ||
				send.Encode(map[string]any{"id": 2, "method": "account/rateLimits/read"}) != nil {
				return nil, errors.New("quota handshake failed")
			}
			initialized = true
		case 2:
			var response appServerQuotaResponse
			if !initialized || len(msg.Result) == 0 || string(msg.Result) == "null" || json.Unmarshal(msg.Result, &response) != nil {
				return nil, errors.New("quota read failed")
			}
			return response.snapshot(notice, started), nil
		}
	}
	return nil, errors.New("quota read ended before reply")
}

func (r appServerQuotaResponse) snapshot(notice *appServerLimit, started int64) *workerrpc.QuotaSnapshot {
	buckets := r.Buckets
	if len(buckets) > 32 {
		return nil
	}
	if len(buckets) == 0 {
		buckets = make(map[string]appServerLimit)
	}
	if r.Limit != nil {
		id := r.Limit.ID
		if id == "" {
			id = "default"
		}
		if _, exists := buckets[id]; !exists {
			buckets[id] = *r.Limit
		}
	}
	// Notifications can fill a missing display bucket. Only the correlated read provides permission.
	if notice != nil && notice.ID != "" {
		if _, exists := buckets[notice.ID]; !exists {
			buckets[notice.ID] = *notice
		}
	}
	result := &workerrpc.QuotaSnapshot{ReadAtMillis: started, UsageAllowed: r.Allowed}
	for id, bucket := range buckets {
		if bucket.SpendControlReached || (len(bucket.ReachedType) != 0 && string(bucket.ReachedType) != "null") {
			denied := false
			result.UsageAllowed = &denied
		}
		if !workerrpc.ValidText(id, 120) {
			continue
		}
		planType := ""
		if workerrpc.ValidText(bucket.PlanType, 40) {
			planType = bucket.PlanType
		}
		for _, entry := range []struct {
			name string
			data *appServerLimitWindow
		}{{"primary", bucket.Primary}, {"secondary", bucket.Secondary}} {
			window := entry.data
			if window == nil || window.UsedPercent == nil || *window.UsedPercent < 0 || *window.UsedPercent > 100 {
				continue
			}
			if window.Duration != nil && *window.Duration <= 0 {
				window.Duration = nil
			}
			if window.ResetsAt != nil && (*window.ResetsAt <= 0 || *window.ResetsAt > 253402300799) {
				window.ResetsAt = nil
			}
			result.Windows = append(result.Windows, workerrpc.QuotaWindow{Bucket: id, Window: entry.name, PlanType: planType,
				UsedPercent: *window.UsedPercent, RemainingPercent: 100 - *window.UsedPercent,
				WindowDurationMins: window.Duration, ResetsAt: window.ResetsAt})
		}
	}
	sort.Slice(result.Windows, func(i, j int) bool {
		a, b := result.Windows[i], result.Windows[j]
		if a.Bucket != b.Bucket {
			return a.Bucket < b.Bucket
		}
		return a.Window < b.Window
	})
	if len(result.Windows) == 0 && result.UsageAllowed == nil {
		return nil
	}
	return result
}
