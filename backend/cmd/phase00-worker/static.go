package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"

	"xom-agent/internal/workspace"
)

func writeStaticWorkspace() error {
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, workspace.MaxBundle+1))
	if err != nil {
		return err
	}
	bundle, err := workspace.Parse(string(raw))
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(".")
	if err != nil {
		return err
	}
	defer root.Close()
	return bundle.WriteNew(root)
}

func (w *worker) buildStatic(ctx context.Context, id, dir, message string) (string, bool, string) {
	bundle, err := workspace.Parse(message)
	if err != nil {
		return "invalid_static_source", true, ""
	}
	source := filepath.Join(dir, "source")
	if os.Mkdir(source, 0700) != nil {
		return "workspace_unavailable", true, ""
	}
	// This command receives data only. It never evaluates the submitted HTML, CSS or JS.
	proc := w.codexInput(ctx, id, source, message, []string{
		"sandbox", "-c", `sandbox_mode="workspace-write"`,
		"-c", `sandbox_workspace_write.network_access=false`, "--",
		"/usr/local/libexec/xom-agent/xom-agent-worker", "write-static-workspace",
	})
	if proc.code != "ok" {
		return proc.code, proc.contained, ""
	}
	for name := range bundle {
		data, err := os.ReadFile(filepath.Join(source, name))
		expected, decodeErr := workspace.FileBytes(name, bundle[name])
		if err != nil || decodeErr != nil || string(data) != string(expected) {
			return "static_build_failed", true, ""
		}
	}
	data, err := json.Marshal(bundle)
	if err != nil || len(data) > workspace.MaxBundle {
		return "invalid_static_source", true, ""
	}
	return "ok", true, string(data)
}
