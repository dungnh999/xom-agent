package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"xom-agent/internal/phase00"
)

const codexPath = "/usr/local/libexec/xom-agent/codex"
const codexVersion = "codex-cli 0.180.0"

var threadID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

const sandboxProbe = `
import errno
from pathlib import Path
import sys

def deny(path):
    try:
        Path(path).write_text("invalid")
    except OSError as error:
        if error.errno in (errno.EACCES, errno.EPERM, errno.EROFS):
            return
        raise
    raise RuntimeError("sandbox unexpectedly allowed a write")

if Path("input").read_text() != "phase00":
    raise RuntimeError("workspace read failed")
if sys.argv[1] == "read-only":
    deny("read-only-denied")
else:
    Path("output").write_text("phase00")
    deny("../other/denied")
`

func (w *worker) execute(ctx context.Context, job phase00.Result) (string, bool) {
	run := func(dir string, args ...string) commandResult {
		return w.codex(ctx, job.ID, dir, args)
	}
	workspace := filepath.Join(w.state, "workspace")
	switch job.Action {
	case "sandbox":
		version := run(workspace, "--version")
		if version.code != "ok" {
			return version.code, version.contained
		}
		if strings.TrimSpace(string(version.stdout)) != codexVersion {
			return "unexpected_codex_version", true
		}
		if !w.isolated() {
			return "account_isolation_failed", true
		}
		fixture, err := os.MkdirTemp(workspace, ".phase00-")
		if err != nil {
			return "workspace_unavailable", true
		}
		defer os.RemoveAll(fixture)
		allowed := filepath.Join(fixture, "allowed")
		other := filepath.Join(fixture, "other")
		if os.Mkdir(allowed, 0700) != nil || os.Mkdir(other, 0700) != nil ||
			os.WriteFile(filepath.Join(allowed, "input"), []byte("phase00"), 0600) != nil {
			return "workspace_unavailable", true
		}
		for _, mode := range []string{"read-only", "workspace-write"} {
			probe := run(allowed, "sandbox", "-c", `sandbox_mode="`+mode+`"`, "--",
				"/usr/bin/python3", "-I", "-c", sandboxProbe, mode)
			if probe.code != "ok" {
				return probe.code, probe.contained
			}
			if _, err := os.Stat(filepath.Join(allowed, "read-only-denied")); !errors.Is(err, os.ErrNotExist) {
				return "workspace_isolation_failed", true
			}
		}
		output, err := os.ReadFile(filepath.Join(allowed, "output"))
		_, otherErr := os.Stat(filepath.Join(other, "denied"))
		if err != nil || string(output) != "phase00" || !errors.Is(otherErr, os.ErrNotExist) {
			return "workspace_isolation_failed", true
		}
		staticCode, contained, _ := w.buildStatic(ctx, job.ID, fixture,
			`{"index.html":"<!doctype html><html><body><h1>Sandbox fixture</h1></body></html>"}`)
		if staticCode != "ok" {
			return staticCode, contained
		}
		return "ok", true
	case "probe-timeout", "probe-cancel":
		probe := run(workspace, "sandbox", "-c", `sandbox_mode="read-only"`, "--",
			"/usr/bin/python3", "-I", "-c", `import time; print("phase00-probe-started", flush=True); time.sleep(30)`)
		if probe.code == "interrupted" && !bytes.Contains(probe.stdout, []byte("phase00-probe-started\n")) {
			return "probe_not_started", probe.contained
		}
		if probe.code == "ok" {
			return "probe_finished_without_interrupt", probe.contained
		}
		return probe.code, probe.contained
	}

	login := run(workspace, "login", "status")
	if login.code != "ok" || !strings.Contains(strings.ToLower(string(login.stdout)+"\n"+string(login.stderr)), "logged in using chatgpt") {
		if !login.contained || login.code == "process_start_failed" || login.code == "cgroup_unavailable" {
			return login.code, login.contained
		}
		return "chatgpt_login_required", true
	}
	if job.Action == "check" {
		return "ok", true
	}

	dir := filepath.Join(workspace, "smoke")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "workspace_unavailable", true
	}
	sessionPath := filepath.Join(w.state, "phase00-session")
	answer := "XOM_AGENT_PHASE_00_OK"
	args := []string{"exec"}
	var previous string
	if job.Action == "resume" {
		data, err := os.ReadFile(sessionPath)
		if err != nil || !threadID.Match(data) {
			return "smoke_session_required", true
		}
		previous = string(data)
		answer = "XOM_AGENT_PHASE_00_RESUMED"
		args = append(args, "resume")
	}
	args = append(args, "--json", "--skip-git-repo-check", "--ignore-user-config", "--ignore-rules",
		"--web-search", "disabled", "--disable", "shell_tool", "--disable", "multi_agent",
		"--disable", "multi_agent_v2", "--disable", "external_agent_memory_import",
		"-c", `sandbox_mode="read-only"`, "-c", `approval_policy="never"`)
	if previous == "" {
		args = append(args, "--sandbox", "read-only", "--no-subagents", "--no-read-memories")
	} else {
		args = append(args, previous)
	}
	args = append(args, "Reply with exactly "+answer+" and nothing else. Do not use tools or run commands.")
	result := run(dir, args...)
	if result.code != "ok" {
		return result.code, result.contained
	}
	thread, ok := verifyEvents(result.stdout, answer)
	if !ok || previous != "" && previous != thread {
		return "unexpected_jsonl_events", true
	}
	if previous == "" {
		temp, err := os.CreateTemp(w.state, ".session-")
		if err != nil {
			return "session_save_failed", true
		}
		defer os.Remove(temp.Name())
		_, err = temp.WriteString(thread)
		closeErr := temp.Close()
		if err != nil || closeErr != nil || os.Rename(temp.Name(), sessionPath) != nil {
			return "session_save_failed", true
		}
	}
	return "ok", true
}

func (w *worker) isolated() bool {
	peer := "01"
	if w.account == peer {
		peer = "02"
	}
	const marker = ".phase00-isolation"
	for _, dir := range []string{"workspace", "codex"} {
		markerPath := filepath.Join(dir, marker)
		own, err := os.ReadFile(filepath.Join(w.state, markerPath))
		if err != nil || strings.TrimSpace(string(own)) != w.account {
			return false
		}
		_, err = os.ReadFile(filepath.Join("/var/lib/xom-agent-"+peer, markerPath))
		if !errors.Is(err, os.ErrPermission) {
			return false
		}
	}
	return true
}

func verifyEvents(raw []byte, answer string) (string, bool) {
	thread, message, ok := parseEvents(raw)
	return thread, ok && message == answer
}

func parseEvents(raw []byte) (string, string, bool) {
	var thread, message string
	completed := false
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 4096), 2<<20)
	for scanner.Scan() {
		var event struct {
			Type     string `json:"type"`
			ThreadID string `json:"thread_id"`
			Item     struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"item"`
		}
		if json.Unmarshal(scanner.Bytes(), &event) != nil {
			return "", "", false
		}
		switch event.Type {
		case "thread.started":
			if thread != "" || !threadID.MatchString(event.ThreadID) {
				return "", "", false
			}
			thread = event.ThreadID
		case "item.started", "item.completed":
			switch event.Item.Type {
			case "agent_message":
				if event.Type != "item.completed" {
					continue
				}
				if completed {
					return "", "", false
				}
				message = strings.TrimSpace(event.Item.Text)
			case "command_execution", "mcp_tool_call", "web_search", "file_change", "dynamic_tool_call":
				return "", "", false
			}
		case "turn.failed", "error":
			return "", "", false
		case "turn.completed":
			completed = true
		}
	}
	return thread, message, scanner.Err() == nil && completed && thread != "" && message != ""
}

type commandResult struct {
	stdout, stderr []byte
	code           string
	contained      bool
}

func (w *worker) codex(ctx context.Context, id, cwd string, args []string) commandResult {
	return w.codexInput(ctx, id, cwd, "", args)
}

func (w *worker) codexInput(ctx context.Context, id, cwd, prompt string, args []string) commandResult {
	if ctx.Err() != nil {
		return commandResult{code: "interrupted", contained: true}
	}
	path := filepath.Join(w.cgroup, "job-"+id)
	if err := os.Mkdir(path, 0700); err != nil {
		return commandResult{code: "cgroup_unavailable", contained: true}
	}
	cmd := exec.Command(codexPath, args...)
	if prompt != "" {
		cmd.Stdin = strings.NewReader(prompt)
	}
	cmd.Dir = cwd
	cmd.Env = []string{"HOME=" + w.state, "CODEX_HOME=" + filepath.Join(w.state, "codex"), "PATH=/usr/bin:/bin", "LANG=C.UTF-8", "TERM=dumb"}
	stdout, stderr := limitedBuffer{limit: 2 << 20}, limitedBuffer{limit: 32 << 10}
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.WaitDelay = 2 * time.Second
	result := runInCgroup(ctx, path, cmd)
	if !result.contained {
		return result
	}
	result.stdout, result.stderr = stdout.buffer.Bytes(), stderr.buffer.Bytes()
	if result.code == "process_failed" {
		lower := strings.ToLower(string(result.stderr) + "\n" + string(result.stdout))
		switch {
		case strings.Contains(lower, "bwrap:") || strings.Contains(lower, "sandbox setup"):
			result.code = "sandbox_failed"
		case limitedUsage(result.stdout, result.stderr):
			result.code = "usage_limited"
		}
	}
	if result.code == "ok" && stdout.full {
		result.code = "output_limit"
	}
	return result
}

func runInCgroup(ctx context.Context, path string, cmd *exec.Cmd) commandResult {
	preflightFailure := func(code string) commandResult {
		return commandResult{code: code, contained: os.Remove(path) == nil}
	}
	group, err := os.Open(path)
	if err != nil {
		return preflightFailure("cgroup_unavailable")
	}
	defer group.Close()
	kill, err := os.OpenFile(filepath.Join(path, "cgroup.kill"), os.O_WRONLY, 0)
	if err != nil {
		return preflightFailure("cgroup_unavailable")
	}
	defer kill.Close()
	cmd.SysProcAttr = &syscall.SysProcAttr{UseCgroupFD: true, CgroupFD: int(group.Fd())}
	if err := cmd.Start(); err != nil {
		return preflightFailure("process_start_failed")
	}
	wait := make(chan error, 1)
	go func() { wait <- cmd.Wait() }()
	code := "ok"
	done := false
	select {
	case err := <-wait:
		done = true
		if err != nil {
			code = "process_failed"
		}
	case <-ctx.Done():
		code = "interrupted"
	}
	_, killErr := kill.WriteString("1")
	if !done {
		select {
		case <-wait:
		case <-time.After(4 * time.Second):
			return commandResult{code: "containment_failed"}
		}
	}
	if killErr != nil || !clearCgroup(path) {
		return commandResult{code: "containment_failed"}
	}
	return commandResult{code: code, contained: true}
}

func clearCgroup(path string) bool {
	deadline := time.Now().Add(2 * time.Second)
	for {
		events, err := os.ReadFile(filepath.Join(path, "cgroup.events"))
		if err == nil && strings.HasPrefix(string(events), "populated 0\n") && os.Remove(path) == nil {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(25 * time.Millisecond)
	}
}

type limitedBuffer struct {
	buffer bytes.Buffer
	limit  int
	full   bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	remaining := b.limit - b.buffer.Len()
	if len(p) > remaining {
		_, _ = b.buffer.Write(p[:remaining])
		b.full = true
	} else {
		_, _ = b.buffer.Write(p)
	}
	return len(p), nil
}
