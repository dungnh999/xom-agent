package workspace

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var idPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)
var commitPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)

type Checkpoint struct {
	Commit string
	Diff   string
}

// Save stores a build in its own immutable directory and creates a local Git object.
// SQLite owns the visible history even if a filesystem write precedes a failed transaction.
func Save(ctx context.Context, root, project, runID, parent, brief, raw string, createdAt int64, log string) (Checkpoint, error) {
	if root == "" || !idPattern.MatchString(project) || !idPattern.MatchString(runID) ||
		(parent != "" && !commitPattern.MatchString(parent)) {
		return Checkpoint{}, fmt.Errorf("invalid checkpoint scope")
	}
	bundle, err := Parse(raw)
	if err != nil {
		return Checkpoint{}, err
	}
	base := filepath.Join(root, project)
	for _, folder := range []string{"source", "docs", "artifacts", "logs", "previews"} {
		if err := os.MkdirAll(filepath.Join(base, folder), 0700); err != nil {
			return Checkpoint{}, err
		}
	}
	tmp, err := os.MkdirTemp(filepath.Join(base, "source"), ".build-")
	if err != nil {
		return Checkpoint{}, err
	}
	defer os.RemoveAll(tmp)
	files, err := os.OpenRoot(tmp)
	if err != nil {
		return Checkpoint{}, err
	}
	err = bundle.WriteNew(files)
	files.Close()
	if err != nil {
		return Checkpoint{}, err
	}

	ctx, stop := context.WithTimeout(ctx, 8*time.Second)
	defer stop()
	repo := filepath.Join(base, "repository.git")
	indexDir, err := os.MkdirTemp(base, ".index-")
	if err != nil {
		return Checkpoint{}, err
	}
	defer os.RemoveAll(indexDir)
	index := filepath.Join(indexDir, "index")
	date := strconv.FormatInt(createdAt, 10) + " +0000"
	run := func(args ...string) (string, error) {
		gitArgs := []string{"--no-pager", "--git-dir=" + repo}
		if args[0] != "init" {
			gitArgs = append(gitArgs, "--work-tree="+tmp)
		}
		cmd := exec.CommandContext(ctx, "/usr/bin/git", append(gitArgs, args...)...)
		cmd.Dir = base
		if args[0] == "add" {
			cmd.Dir = tmp
		}
		cmd.Env = []string{"PATH=/usr/bin:/bin", "LANG=C.UTF-8", "HOME=" + base, "GIT_INDEX_FILE=" + index,
			"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
			"GIT_AUTHOR_NAME=xom Agent", "GIT_AUTHOR_EMAIL=workspace@xom.invalid",
			"GIT_COMMITTER_NAME=xom Agent", "GIT_COMMITTER_EMAIL=workspace@xom.invalid",
			"GIT_AUTHOR_DATE=" + date, "GIT_COMMITTER_DATE=" + date}
		data, err := cmd.Output()
		return string(data), err
	}
	if _, err := run("init", "--bare", "--quiet", "--template="); err != nil {
		return Checkpoint{}, err
	}
	if _, err := run("read-tree", "--empty"); err != nil {
		return Checkpoint{}, err
	}
	if _, err := run("add", "-f", "--", "."); err != nil {
		return Checkpoint{}, err
	}
	tree, err := run("write-tree")
	if err != nil {
		return Checkpoint{}, err
	}
	args := []string{"commit-tree", strings.TrimSpace(tree), "-m", "Project checkpoint " + runID}
	if parent != "" {
		args = append(args, "-p", parent)
	}
	commit, err := run(args...)
	if err != nil {
		return Checkpoint{}, err
	}
	commit = strings.TrimSpace(commit)
	diff, err := run("diff-tree", "--root", "--no-commit-id", "--no-ext-diff", "--no-textconv", "-r", "-p", commit)
	if err != nil {
		return Checkpoint{}, err
	}

	if len(diff) > 256<<10 {
		diff = string([]rune(diff[:256<<10])) + "\n… diff giới hạn 256 KiB"
	}
	if _, err := os.Stat(filepath.Join(base, "source", runID)); os.IsNotExist(err) {
		if err := os.Rename(tmp, filepath.Join(base, "source", runID)); err != nil {
			return Checkpoint{}, err
		}
	} else if err != nil {
		return Checkpoint{}, err
	}
	for _, item := range []struct{ folder, suffix, data string }{
		{"docs", ".md", brief}, {"artifacts", ".json", raw}, {"logs", ".txt", log},
		{"previews", ".html", Preview(bundle)},
	} {
		if err := os.WriteFile(filepath.Join(base, item.folder, runID+item.suffix), []byte(item.data), 0600); err != nil {
			return Checkpoint{}, err
		}
	}
	if _, err := run("update-ref", "refs/heads/workspace/"+runID, commit); err != nil {
		return Checkpoint{}, err
	}
	return Checkpoint{Commit: commit, Diff: diff}, nil
}

const BuildReport = "Kiểm tra dữ liệu source tĩnh và tạo artifact thành công. Không chạy JavaScript, lệnh dự án hoặc cài dependency."
