package agentruntime

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"xom-agent/internal/workspace"
)

var repoPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9-]{0,38}/[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,99}$`)
var revisionPattern = regexp.MustCompile(`^[a-f0-9]{40}$`)

type importRequest struct {
	Repository string `json:"repository"`
	Revision   string `json:"revision"`
	Confirmed  bool   `json:"confirmed"`
}

func archiveBundle(data []byte) (string, error) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(archive.File) > 1024 {
		return "", errInvalid
	}
	files := workspace.Bundle{}
	prefix := ""
	remaining := workspace.MaxBundle
	for _, item := range archive.File {
		folder, name, ok := strings.Cut(item.Name, "/")
		if !ok || folder == "" || folder == "." || folder == ".." || prefix != "" && folder != prefix {
			return "", errInvalid
		}
		prefix = folder
		if item.FileInfo().IsDir() {
			continue
		}
		if !item.Mode().IsRegular() || !workspace.ValidPath(name) || item.UncompressedSize64 > workspace.MaxFile {
			return "", errInvalid
		}
		if _, exists := files[name]; exists {
			return "", errInvalid
		}
		f, err := item.Open()
		if err != nil {
			return "", errInvalid
		}
		body, err := io.ReadAll(io.LimitReader(f, workspace.MaxFile+1))
		f.Close()
		remaining -= len(body)
		if err != nil || remaining < 0 || len(body) > workspace.MaxFile {
			return "", errInvalid
		}
		if workspace.IsBinary(name) {
			files[name] = workspace.BinaryPrefix + base64.StdEncoding.EncodeToString(body)
		} else if utf8.Valid(body) {
			files[name] = string(body)
		} else {
			return "", errInvalid
		}
	}
	raw, err := json.Marshal(files)
	if err != nil {
		return "", err
	}
	if _, err := workspace.Parse(string(raw)); err != nil {
		return "", errInvalid
	}
	return string(raw), nil
}

func (s *Service) importGitHub(ctx context.Context, id string, input importRequest) error {
	if !input.Confirmed || !repoPattern.MatchString(input.Repository) || !revisionPattern.MatchString(input.Revision) {
		return errInvalid
	}
	if err := requireProject(ctx, s.db, id); err != nil {
		return err
	}
	// The Owner authorizes one immutable public snapshot. No git credential, redirect or submodule fetch.
	url := "https://codeload.github.com/" + input.Repository + "/zip/" + input.Revision
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	client := http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return errInvalid
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, workspace.MaxBundle+1))
	if err != nil || len(data) > workspace.MaxBundle {
		return errInvalid
	}
	raw, err := archiveBundle(data)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var busy bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_task WHERE project_id=? AND workflow_step>=6)
 OR EXISTS(SELECT 1 FROM workspace_import WHERE project_id=?)`, id, id).Scan(&busy); err != nil {
		return err
	}
	if busy {
		return errState
	}
	now := time.Now().Unix()
	checkpoint, err := workspace.Save(ctx, s.WorkspaceRoot, id, randomID(), "", input.Repository+"@"+input.Revision, raw, now, "GitHub import")
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO workspace_import VALUES (?,?,?,?,?,?)", id, input.Repository, input.Revision, raw, checkpoint.Commit, now); err != nil {
		return err
	}
	return tx.Commit()
}
