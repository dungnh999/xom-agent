package workspace

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"unicode/utf8"
)

const MaxBundle = 28 << 10

var Names = [...]string{"index.html", "styles.css", "script.js"}

type Bundle map[string]string

func Parse(raw string) (Bundle, error) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "```") && strings.HasSuffix(raw, "```") {
		_, raw, _ = strings.Cut(raw, "\n")
		raw = strings.TrimSpace(strings.TrimSuffix(raw, "```"))
	}
	if len(raw) > MaxBundle {
		return nil, errors.New("bundle exceeds static build budget")
	}
	var bundle Bundle
	dec := json.NewDecoder(strings.NewReader(raw))
	if dec.Decode(&bundle) != nil || dec.Decode(new(any)) != io.EOF ||
		len(bundle) == 0 || !strings.Contains(strings.ToLower(bundle["index.html"]), "<html") {
		return nil, errors.New("expected static bundle with index.html")
	}
	for name, source := range bundle {
		switch name {
		case "index.html", "styles.css", "script.js":
		default:
			return nil, errors.New("unsupported static file")
		}
		if !utf8.ValidString(source) || strings.ContainsRune(source, 0) {
			return nil, errors.New("invalid source text")
		}
	}
	return bundle, nil
}

// WriteNew creates only the three allowed files in an empty directory.
// Exclusive creation rejects an existing file or symlink.
func (b Bundle) WriteNew(dir *os.Root) error {
	for _, name := range Names {
		source, exists := b[name]
		if !exists {
			continue
		}
		f, err := dir.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		_, err = io.WriteString(f, source)
		closeErr := f.Close()
		if err != nil || closeErr != nil {
			return errors.Join(err, closeErr)
		}
	}
	return nil
}
