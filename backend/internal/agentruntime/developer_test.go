package agentruntime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"xom-agent/internal/workerrpc"
)

func TestStaticDeveloperWorkflow(t *testing.T) {
	if _, err := os.Stat("/usr/bin/git"); err != nil {
		t.Skip("integration uses native /usr/bin/git")
	}
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "developer.sqlite")
	root := t.TempDir()
	worker := &fakeNative{results: make(map[string]workerrpc.Result)}
	s, closeDB := openRuntime(t, path, worker)
	defer func() { closeDB() }()
	s.WorkspaceRoot = root
	const project = "a0000000000000000000000000000001"
	const peer = "a0000000000000000000000000000002"
	_, err := s.db.Exec(`
		INSERT INTO project (id,name,kind,requirements,mode,created_at)
		VALUES (?, 'VPS', 'idea', 'Owner requirements', 'semi_auto', 1),
		       (?, 'Peer', 'idea', 'Separate project', 'semi_auto', 1);
	`, project, peer)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.startDeveloper(ctx, project, "mock"); !errors.Is(err, errState) {
		t.Fatalf("started before approval: %v", err)
	}
	_, err = s.db.Exec(`
		INSERT INTO runtime_task (id,run_id,agent_id,title,prompt,instruction,timeout,state,output,created_at,updated_at,project_id,workflow_step)
		VALUES ('prd','prd','leader','PRD','Prompt','Instruction',120,'passed','Approved plan',1,1,?,3),
		('design','design','designer','Design','Prompt','Instruction',120,'passed','Approved design system',1,1,?,4),
		('mock','mock','designer','Mockup','Prompt','Instruction',120,'passed','Approved mockup',1,1,?,5);
		INSERT INTO workflow_plan_review VALUES ('prd','prd','approved','','Approved plan',1);
		INSERT INTO workflow_design_approval VALUES (?,'design','mock',1);
	`, project, project, project, project)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := s.startDeveloper(ctx, project, "mock"); err != nil {
			t.Fatal(err)
		}
	}
	finish := func(step int, raw string) Task {
		t.Helper()
		task, err := scanTask(s.db.QueryRow(taskQuery+"WHERE project_id=? AND workflow_step=?", project, step))
		if err != nil {
			t.Fatal(err)
		}
		task = stepTest(t, s, task, "running")
		if worker.lastStart.Action != "develop" || !worker.lastStart.Valid() {
			t.Fatal("invalid developer RPC")
		}
		worker.results[task.runID] = workerrpc.Result{ID: task.runID, State: "passed", Code: "ok", Output: raw}
		return stepTest(t, s, task, "passed")
	}
	first := finish(developerStep, `{"index.html":"<!doctype html><html><body><h1>First version</h1></body></html>"}`)
	if !strings.Contains(first.Prompt, "Approved design system") || !strings.Contains(first.Prompt, "Approved plan") ||
		!strings.Contains(first.Prompt, "Approved mockup") || !strings.Contains(first.Prompt, "Owner requirements") {
		t.Fatal("missing approved material")
	}
	if err := s.reviewDeveloper(ctx, project, first.runID, "approved", ""); !errors.Is(err, errState) {
		t.Fatalf("approved the draft before final build: %v", err)
	}
	closeDB()
	s, closeDB = openRuntime(t, path, worker)
	s.WorkspaceRoot = root
	second := finish(developerStep+1, `{"index.html":"<!doctype html><html><body><h1>Final version</h1><script>bad()</script><a href='https://example.test'>CTA</a></body></html>","styles.css":"h1{color:navy}"}`)
	if !strings.Contains(second.Prompt, "First version") {
		t.Fatal("dependent task lost previous source")
	}
	view, err := s.developerView(ctx, project, "")
	if err != nil || len(view.History) != 2 || view.Review != "pending" || view.Artifact == nil ||
		!strings.Contains(view.Artifact.Diff, "Final version") || !strings.Contains(view.Artifact.Preview, "Final version") ||
		strings.Contains(view.Artifact.Preview, "bad()") || strings.Contains(view.Artifact.Preview, "https://example.test") {
		t.Fatalf("bad artifact or preview: %+v, %v", view, err)
	}
	if _, err := s.developerView(ctx, peer, second.runID); !errors.Is(err, errMissing) {
		t.Fatalf("peer project recovered another project's artifact: %v", err)
	}
	if err := s.reviewDeveloper(ctx, project, second.runID, "changes_requested", "Thêm FAQ"); err != nil {
		t.Fatal(err)
	}
	third := finish(developerStep+2, `{"index.html":"<html><body><h1>Final version</h1><h2>FAQ</h2></body></html>"}`)
	if !strings.Contains(third.Prompt, "Thêm FAQ") || !strings.Contains(third.Prompt, "Final version") {
		t.Fatal("revision lost feedback or source")
	}
	if err := s.reviewDeveloper(ctx, project, second.runID, "approved", ""); !errors.Is(err, errState) {
		t.Fatalf("approved a superseded build: %v", err)
	}
	if err := s.reviewDeveloper(ctx, project, third.runID, "approved", ""); err != nil {
		t.Fatal(err)
	}
	view, err = s.developerView(ctx, project, third.runID)
	if err != nil || view.Review != "approved" || len(view.History) != 3 || worker.starts != 3 {
		t.Fatalf("approval/queue mismatch: %+v, starts=%d, %v", view, worker.starts, err)
	}
}
