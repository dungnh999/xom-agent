package agentruntime

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"path/filepath"
	"strings"
	"testing"

	"xom-agent/internal/workerrpc"
)

func TestDesignerRevisionQuotaAndDeveloperHandoff(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "revision.sqlite")
	worker := &fakeNative{results: make(map[string]workerrpc.Result)}
	s, closeDB := openRuntime(t, path, worker)
	defer func() { closeDB() }()
	const project = "project"
	const base = "original"
	const original = `{"headline":"Original","intro":"Intro","cta":"Action","accent":"teal"}`
	_, err := s.db.Exec(`
		INSERT INTO project (id,name,kind,requirements,mode,created_at) VALUES ('project','Example','idea','Requirements','semi_auto',1);
		INSERT INTO runtime_task (id,run_id,agent_id,title,prompt,instruction,timeout,state,output,created_at,updated_at,project_id,workflow_step)
		VALUES ('prd','prd','leader','PRD','Prompt','Instruction',120,'passed','Approved plan',1,1,'project',3),
		       ('design','design','designer','Design','Prompt','Instruction',120,'passed','Design proposal',1,1,'project',4),
		       ('original','original','designer','Mockup','Prompt','Instruction',120,'passed',?,1,1,'project',5);
		INSERT INTO workflow_plan_review VALUES ('prd','prd','approved','','Approved plan',1);
	`, original)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.approveDesign(ctx, project, base); err != nil {
		t.Fatal(err)
	}
	if err := s.startDeveloper(ctx, project, base); err != nil {
		t.Fatal(err)
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	input := revisionInput{Version: base, Feedback: "Change CTA", References: []workerrpc.ReferenceImage{
		{MediaType: "image/jpeg", Data: encoded.Bytes()},
	}}
	if err := s.requestDesignRevision(ctx, project, input); !errors.Is(err, errInvalid) {
		t.Fatalf("accepted mismatched image: %v", err)
	}
	input.References[0].MediaType = "image/png"
	if err := s.requestDesignRevision(ctx, project, input); err != nil {
		t.Fatal(err)
	}
	if err := s.requestDesignRevision(ctx, project, input); !errors.Is(err, errState) {
		t.Fatalf("accepted concurrent revision: %v", err)
	}
	if err := s.approveDesign(ctx, project, base); !errors.Is(err, errState) {
		t.Fatalf("approved during pending revision: %v", err)
	}
	if err := s.startDeveloper(ctx, project, base); !errors.Is(err, errState) {
		t.Fatalf("allowed stale Developer handoff: %v", err)
	}
	view, err := s.mockup(ctx, project)
	if err != nil || !view.Busy || view.Approved || len(view.Revisions) != 1 {
		t.Fatalf("bad revision view: %+v %v", view, err)
	}
	task, err := s.task(ctx, view.Revisions[0].TaskID)
	if err != nil {
		t.Fatal(err)
	}
	mockup := 645
	if err := s.changeAgent(ctx, "designer", "Design", true, 350, &mockup); err != nil {
		t.Fatal(err)
	}
	task = stepTest(t, s, task, "running")
	if worker.lastStart.Timeout != mockup || worker.lastStart.Action != "revise" || !worker.lastStart.Valid() ||
		!strings.Contains(worker.lastStart.Prompt, original) || !strings.Contains(worker.lastStart.Prompt, input.Feedback) ||
		len(worker.lastStart.References) != 1 || !bytes.Equal(worker.lastStart.References[0].Data, encoded.Bytes()) {
		t.Fatal("missing original mockup, feedback or reference image")
	}
	worker.results[task.runID] = workerrpc.Result{ID: task.runID, State: "failed", Code: "usage_limited"}
	task = stepTest(t, s, task, "paused")
	closeDB()
	s, closeDB = openRuntime(t, path, worker)
	var hold int64
	if err := s.db.QueryRow("SELECT hold_version FROM runtime_account WHERE id=?", task.AccountID).Scan(&hold); err != nil {
		t.Fatal(err)
	}
	if err := s.resumeAccount(ctx, task.AccountID, true, hold); err != nil {
		t.Fatal(err)
	}
	resumed := stepTest(t, s, task, "running")
	if resumed.runID == task.runID || resumed.AccountID != task.AccountID ||
		len(worker.lastStart.References) != 1 || !bytes.Equal(worker.lastStart.References[0].Data, encoded.Bytes()) {
		t.Fatal("quota recovery lost revision input or account")
	}
	worker.results[resumed.runID] = workerrpc.Result{ID: resumed.runID, State: "passed", Code: "ok",
		Output: `{"headline":"Revised","intro":"Intro","cta":"New Action","accent":"teal"}`}
	stepTest(t, s, resumed, "passed")
	view, err = s.mockup(ctx, project)
	if err != nil || view.Approved || view.Busy || view.Version != resumed.runID || len(view.Versions) != 2 ||
		string(view.Versions[0].Mockup) != original || len(view.Decisions) != 4 {
		t.Fatalf("lost history or approval gate: %+v %v", view, err)
	}
	if err := s.approveDesign(ctx, project, base); !errors.Is(err, errState) {
		t.Fatalf("approved nonselected version: %v", err)
	}
	if err := s.approveDesign(ctx, project, resumed.runID); err != nil {
		t.Fatal(err)
	}
	if err := s.selectDesign(ctx, project, resumed.runID, base); err != nil {
		t.Fatal(err)
	}
	if err := s.startDeveloper(ctx, project, resumed.runID); !errors.Is(err, errState) {
		t.Fatalf("allowed handoff after selection changed: %v", err)
	}
	if err := s.approveDesign(ctx, project, base); err != nil {
		t.Fatal(err)
	}
	if err := s.startDeveloper(ctx, project, base); err != nil {
		t.Fatal(err)
	}
	next, err := s.claim(ctx)
	if err != nil || next.workflowStep != developerStep+2 ||
		!strings.Contains(next.Prompt, original) || strings.Contains(next.Prompt, "New Action") {
		t.Fatalf("Developer did not receive the reapproved version: %+v %v", next, err)
	}
}
