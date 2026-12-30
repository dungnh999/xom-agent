package agentruntime

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"xom-agent/internal/workspace"
)

func fixtureRunner(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "project-")
	if err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(dir, "test.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close(); os.RemoveAll(dir) })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			conn.SetDeadline(time.Now().Add(3 * time.Second))
			var request runnerRequest
			if json.NewDecoder(conn).Decode(&request) == nil && request.Action == "build" && request.Files["index.html"] != "" {
				json.NewEncoder(conn).Encode(runnerResult{OK: true, Log: "test build", Web: json.RawMessage(`{"index.html":"aGk="}`)})
			}
			conn.Close()
		}
	}()
	return socket
}

func TestArchiveScope(t *testing.T) {
	for _, name := range []string{"repo/../x", "repo/.git/config", "repo/.env", "repo/src/../../outside", "repo/src/main.tsx", "repo/assets/image.png"} {
		var buf bytes.Buffer
		writer := zip.NewWriter(&buf)
		file, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		file.Write([]byte(strings.Repeat("a", 40000)))
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		raw, err := archiveBundle(buf.Bytes())
		if name == "repo/src/main.tsx" || name == "repo/assets/image.png" {
			if err != nil {
				t.Fatal(err)
			}
			if _, err := workspace.Parse(raw); err != nil {
				t.Fatal(err)
			}
		} else if err == nil {
			t.Fatalf("accepted %s", name)
		}
	}
}
func TestOfflineRunnerFailsClosed(t *testing.T) {
	s := &Service{ProjectSocket: filepath.Join(t.TempDir(), "missing.sock")}
	if result, err := s.buildProject(context.Background(), workspace.Bundle{"index.html": "<html></html>"}); err == nil || result.OK {
		t.Fatal("unavailable runner accepted build")
	}
}
