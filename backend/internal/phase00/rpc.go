package phase00

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/signal"
	"regexp"
	"strings"
	"syscall"
	"time"
)

const SocketDir = "/run/xom-agent/rpc/"
const Endpoint = "/v1/job"

var jobID = regexp.MustCompile(`^[0-9a-f]{32}$`)

type Request struct {
	Action string `json:"action"`
	ID     string `json:"id,omitempty"`
}

type Result struct {
	ID             string `json:"id,omitempty"`
	Action         string `json:"action,omitempty"`
	State          string `json:"state,omitempty"`
	Code           string `json:"code,omitempty"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty"`
	DurationMS     int64  `json:"duration_ms,omitempty"`
}

func (r Request) Valid() bool {
	switch r.Action {
	case "sandbox", "check", "smoke", "resume", "probe-timeout", "probe-cancel":
		return r.ID == ""
	case "status":
		return r.ID == "" || jobID.MatchString(r.ID)
	case "cancel":
		return jobID.MatchString(r.ID)
	default:
		return false
	}
}

func (r Result) Active() bool {
	return r.State == "running" || r.State == "cancelling"
}

func SocketPath(account string) (string, error) {
	switch account {
	case "01", "02":
		return SocketDir + account + ".sock", nil
	default:
		return "", errors.New("account must be 01 or 02")
	}
}

func call(ctx context.Context, path string, request Request) (Result, error) {
	dialer := net.Dialer{Timeout: 3 * time.Second}
	transport := &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", path)
		},
	}
	defer transport.CloseIdleConnections()
	client := http.Client{Transport: transport, Timeout: 6 * time.Second}
	payload, err := json.Marshal(request)
	if err != nil {
		return Result{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://worker"+Endpoint, strings.NewReader(string(payload)))
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return Result{}, err
	}
	defer resp.Body.Close()
	var result Result
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&result); err != nil {
		return Result{}, err
	}
	if resp.StatusCode >= 400 {
		return result, fmt.Errorf("worker request failed (HTTP %d)", resp.StatusCode)
	}
	return result, nil
}

func CLI(args []string, stdout, stderr io.Writer) int {
	if len(args) < 3 || len(args) > 4 || args[0] != "phase00" {
		fmt.Fprintln(stderr, "usage: xom-agent phase00 ACCOUNT ACTION [JOB_ID]")
		return 2
	}
	path, err := SocketPath(args[1])
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	action := args[2]
	request := Request{Action: action}
	if len(args) == 4 {
		request.ID = args[3]
	}
	if action == "wait" {
		request.Action = "status"
	}
	if !request.Valid() || action == "wait" && request.ID == "" {
		fmt.Fprintln(stderr, "invalid phase00 action or job ID")
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 150*time.Second)
	defer cancel()
	for {
		result, err := call(ctx, path, request)
		if err != nil {
			if result.Code != "" {
				_ = json.NewEncoder(stdout).Encode(result)
			}
			fmt.Fprintln(stderr, err)
			return 1
		}
		if action != "wait" || !result.Active() {
			_ = json.NewEncoder(stdout).Encode(result)
			if action == "wait" && result.State != "passed" {
				return 1
			}
			return 0
		}
		select {
		case <-ctx.Done():
			fmt.Fprintln(stderr, "wait ended; use cancel with the job ID to stop the worker job")
			return 1
		case <-time.After(500 * time.Millisecond):
		}
	}
}
