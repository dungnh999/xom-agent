package workerrpc

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"xom-agent/internal/phase00"
	"xom-agent/internal/workspace"
)

const Endpoint = "/v1/runtime"
const ResultLimit = 32 << 10
const MaxTaskTimeoutSeconds = 1800
const MaxRevisionPrompt = 64 << 10
const MaxDeveloperPrompt = 240 << 10

var idPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

type Request struct {
	Action      string           `json:"action"`
	ID          string           `json:"id,omitempty"`
	Instruction string           `json:"instruction,omitempty"`
	Prompt      string           `json:"prompt,omitempty"`
	Timeout     int              `json:"timeout,omitempty"`
	Source      string           `json:"source,omitempty"`
	References  []ReferenceImage `json:"references,omitempty"`
}

func ValidText(value string, limit int) bool {
	return utf8.ValidString(value) && len(value) <= limit && strings.TrimSpace(value) != "" &&
		!strings.ContainsRune(value, 0)
}

func (r Request) Valid() bool {
	if r.Source != "" {
		if r.Action != "develop" {
			return false
		}
		if _, err := workspace.Parse(r.Source); err != nil {
			return false
		}
	}
	if len(r.References) > MaxReferenceImages || (r.Action != "develop" && r.Action != "revise" && len(r.References) != 0) {
		return false
	}
	for _, reference := range r.References {
		if !reference.Valid() {
			return false
		}
	}
	if r.Action == "start" || r.Action == "develop" || r.Action == "revise" {
		limit := 8192
		if r.Action == "develop" {
			limit = MaxDeveloperPrompt
		} else if r.Action == "revise" {
			limit = MaxRevisionPrompt
		}
		return idPattern.MatchString(r.ID) && ValidText(r.Instruction, 4096) && ValidText(r.Prompt, limit) &&
			r.Timeout >= 15 && r.Timeout <= MaxTaskTimeoutSeconds
	}
	if r.Instruction != "" || r.Prompt != "" || r.Timeout != 0 {
		return false
	}
	switch r.Action {
	case "status", "cancel":
		return idPattern.MatchString(r.ID)
	case "account", "check":
		return r.ID == ""
	default:
		return false
	}
}

type Result struct {
	StartedMS       int64          `json:"startedMs,omitempty"`
	DurationMS      int64          `json:"durationMs,omitempty"`
	ID              string         `json:"id,omitempty"`
	State           string         `json:"state,omitempty"`
	Code            string         `json:"code,omitempty"`
	Output          string         `json:"output,omitempty"`
	Auth            string         `json:"auth,omitempty"`
	CheckedAt       int64          `json:"checkedAt,omitempty"`
	SandboxReady    bool           `json:"sandboxReady,omitempty"`
	Busy            bool           `json:"busy,omitempty"`
	QuotaRefreshing bool           `json:"quotaRefreshing,omitempty"`
	Quota           *QuotaSnapshot `json:"quota,omitempty"`
}

type QuotaSnapshot struct {
	ReadAtMillis int64         `json:"readAtMillis"`
	UsageAllowed *bool         `json:"usageAllowed,omitempty"`
	Windows      []QuotaWindow `json:"windows,omitempty"`
}

type QuotaWindow struct {
	Bucket             string `json:"bucket"`
	PlanType           string `json:"planType,omitempty"`
	Window             string `json:"window"`
	UsedPercent        int    `json:"usedPercent"`
	RemainingPercent   int    `json:"remainingPercent"`
	WindowDurationMins *int64 `json:"windowDurationMins"`
	ResetsAt           *int64 `json:"resetsAt"`
}

const QuotaFreshFor = 2 * time.Minute

func (q *QuotaSnapshot) Fresh(now time.Time) bool {
	return q != nil && q.ReadAtMillis > 0 && q.ReadAtMillis <= now.UnixMilli() &&
		now.UnixMilli()-q.ReadAtMillis < QuotaFreshFor.Milliseconds()
}

type Client struct {
	http *http.Client
}

func NewClient(account string) *Client {
	path, err := phase00.SocketPath(account)
	if err != nil {
		panic(err) // Only compile-time account identifiers are used by the server.
	}
	dialer := net.Dialer{Timeout: 2 * time.Second}
	return &Client{http: &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return dialer.DialContext(ctx, "unix", path)
			},
			DisableKeepAlives: true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (c *Client) Call(ctx context.Context, input Request) (Result, error) {
	data, err := json.Marshal(input)
	if err != nil {
		return Result{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://worker"+Endpoint, bytes.NewReader(data))
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return Result{}, err
	}
	defer res.Body.Close()
	var result Result
	if err := json.NewDecoder(io.LimitReader(res.Body, 3*workspace.MaxBundle)).Decode(&result); err != nil {
		return Result{}, err
	}
	if res.StatusCode >= 400 {
		return result, fmt.Errorf("worker HTTP %d", res.StatusCode)
	}
	return result, nil
}
