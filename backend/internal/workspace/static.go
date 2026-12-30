package workspace

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
	"unicode/utf8"
)

const MaxBundle = 4 << 20
const MaxFiles = 512
const MaxFile = 1 << 20
const BinaryPrefix = "base64:"

var component = regexp.MustCompile(`^[a-zA-Z0-9_@][a-zA-Z0-9_@.+ -]*$`)

type Bundle map[string]string

func ValidPath(name string) bool {
	if !fs.ValidPath(name) || len(name) > 240 || strings.Count(name, "/") > 12 {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		switch strings.ToLower(part) {
		case "node_modules", "vendor", "dist", "id_rsa", "id_ed25519":
			return false
		case ".gitignore", ".editorconfig", ".env.example", ".github", ".prettierrc":
			continue
		}
		if !component.MatchString(part) || strings.HasSuffix(part, " ") || strings.HasSuffix(part, ".") {
			return false
		}
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".pem", ".key", ".sqlite", ".db", ".p12":
		return false
	}
	return true
}

func FileBytes(name, source string) ([]byte, error) {
	if !ValidPath(name) || !utf8.ValidString(source) || strings.ContainsRune(source, 0) || len(source) > MaxFile {
		return nil, errors.New("invalid workspace file")
	}
	if IsBinary(name) {
		if !strings.HasPrefix(source, BinaryPrefix) {
			return nil, errors.New("expected encoded asset")
		}
		return base64.StdEncoding.DecodeString(strings.TrimPrefix(source, BinaryPrefix))
	}
	return []byte(source), nil
}

func IsBinary(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".ico", ".webp", ".woff", ".woff2", ".ttf":
		return true
	}
	return false
}

func Parse(raw string) (Bundle, error) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "```") && strings.HasSuffix(raw, "```") {
		_, raw, _ = strings.Cut(raw, "\n")
		raw = strings.TrimSpace(strings.TrimSuffix(raw, "```"))
	}
	if len(raw) > MaxBundle || !utf8.ValidString(raw) {
		return nil, errors.New("invalid project size or encoding")
	}
	var bundle Bundle
	if json.Unmarshal([]byte(raw), &bundle) != nil || len(bundle) == 0 || len(bundle) > MaxFiles {
		return nil, errors.New("invalid project")
	}
	for name, source := range bundle {
		if _, err := FileBytes(name, source); err != nil {
			return nil, err
		}
		for parent := path.Dir(name); parent != "."; parent = path.Dir(parent) {
			if _, exists := bundle[parent]; exists {
				return nil, errors.New("file and directory conflict")
			}
		}
	}
	return bundle, nil
}

// Each build starts in an empty directory with no other writers.
func (b Bundle) WriteNew(dir *os.Root) error {
	for name, source := range b {
		data, err := FileBytes(name, source)
		if err != nil {
			return err
		}
		if err = dir.MkdirAll(path.Dir(name), 0700); err != nil {
			return err
		}
		f, err := dir.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		n, err := f.Write(data)
		if closeErr := f.Close(); err != nil || closeErr != nil {
			return errors.Join(err, closeErr)
		}
		if n != len(data) {
			return io.ErrShortWrite
		}
	}
	return nil
}
