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
