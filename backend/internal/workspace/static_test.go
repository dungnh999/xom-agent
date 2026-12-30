package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStaticWriterAndPreviewBoundary(t *testing.T) {
	if _, err := Parse(`{"index.html":"<html></html>","../other/index.html":"overwrite"}`); err == nil {
		t.Fatal("path traversal accepted")
	}
	dir := t.TempDir()
	other := filepath.Join(t.TempDir(), "other.html")
	if err := os.Symlink(other, filepath.Join(dir, "index.html")); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := (Bundle{"index.html": "<html></html>"}).WriteNew(root); err == nil {
		t.Fatal("writer followed existing symlink")
	}
	view := Preview(Bundle{"index.html": `<html><head><meta http-equiv="refresh" content="0;url=https://example.test"></head>
		<body><h1 onclick="bad()">Example</h1><iframe src="https://example.test"></iframe>
		<form action="/api"><button>Submit</button></form><script>bad()</script></body></html>`})
	if !strings.Contains(view, "<h1>Example</h1>") || strings.Contains(view, "https://example.test") ||
		strings.Contains(view, "/api") || strings.Contains(view, "bad()") {
		t.Fatalf("preview retained executable or remote markup: %s", view)
	}
}

func TestProjectFilesAndBudgets(t *testing.T) {
	for _, name := range []string{"../escape", "src/../x", "/etc/hosts", ".git/config", ".env", "a/.git/hooks/commit", "C:\\file", "src//x", "dist/app.js", "node_modules/pkg/main.js"} {
		if ValidPath(name) {
			t.Fatalf("unsafe name accepted: %s", name)
		}
	}
	for _, raw := range []string{`{"file":"hello","file/x":"bad"}`, `{"icon.png":"not encoded"}`, `{"bad.txt":"\u0000"}`} {
		if _, err := Parse(raw); err == nil {
			t.Fatal("invalid source accepted")
		}
	}
	source := strings.Repeat("x", 45<<10)
	files, err := Parse(`{"frontend/src/main.tsx":"` + source + `","assets/sample.png":"base64:AQID","backend/migrations/01.sql":"select 1;"}`)
	if err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()
	root, err := os.OpenRoot(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := files.WriteNew(root); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dest, "assets", "sample.png"))
	if err != nil || string(data) != "\x01\x02\x03" {
		t.Fatal("asset corrupted")
	}
	if _, err := Parse(`{"src/a":"` + strings.Repeat("x", MaxFile+1) + `"}`); err == nil {
		t.Fatal("oversized file")
	}
}
