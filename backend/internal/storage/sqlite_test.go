package storage

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func TestMigrateExistingDatabase(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.sqlite")
	old, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = old.Exec("CREATE TABLE existing (value TEXT); INSERT INTO existing VALUES ('keep')")
	_ = old.Close()
	if err != nil {
		t.Fatal(err)
	}
	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("repeat migration: %v", err)
	}
	var value, mode string
	var version int
	if err := db.QueryRow("SELECT value FROM existing").Scan(&value); err != nil || value != "keep" {
		t.Fatal("migration did not preserve existing data")
	}
	if err := db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Fatal("migration did not retain WAL")
	}
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != len(versions) {
		t.Fatal("schema version was not advanced")
	}
	if _, err := db.Exec("PRAGMA user_version = 99"); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, db); err == nil {
		t.Fatal("a newer schema was accepted by the older app")
	}
}

func TestRuntimeMigrationPreservesOwnerSession(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "phase01.sqlite")
	previous, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	v1, err := migrations.ReadFile(versions[0])
	if err != nil {
		previous.Close()
		t.Fatal(err)
	}
	_, err = previous.Exec(string(v1) + `
		PRAGMA user_version=1;
		INSERT INTO owner VALUES (1, 'Owner', 'owner@example.test', 'Workspace', X'01');
		INSERT INTO owner_session VALUES (X'AB', 1, 2000000000);
	`)
	previous.Close()
	if err != nil {
		t.Fatal(err)
	}
	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var workspace string
	if err := db.QueryRow(`SELECT workspace FROM owner JOIN owner_session ON owner.id=owner_session.owner_id WHERE token_hash=X'AB'`).Scan(&workspace); err != nil || workspace != "Workspace" {
		t.Fatal("runtime migration lost the existing Owner session")
	}
}

func TestProjectTaskMigrationPreservesExistingTask(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "phase03.sqlite")
	previous, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	defer previous.Close()
	for _, version := range versions[:3] {
		script, err := migrations.ReadFile(version)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := previous.Exec(string(script)); err != nil {
			t.Fatal(err)
		}
	}
	_, err = previous.Exec(`
		PRAGMA user_version=3;
		INSERT INTO runtime_agent VALUES ('leader','Leader','Instruction',1,120);
		INSERT INTO runtime_task (id,run_id,agent_id,title,prompt,instruction,timeout,state,output,created_at,updated_at)
		VALUES ('task','run','leader','Old Task','Prompt','Instruction',120,'passed','Result',1,2);
		INSERT INTO runtime_event (task_id,state,code,occurred_at) VALUES ('task','passed','ok',2);
	`)
	if err != nil {
		t.Fatal(err)
	}
	if err := previous.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var projectID sql.NullString
	var output string
	if err := db.QueryRow(`
		SELECT t.project_id, t.output FROM runtime_task t JOIN runtime_event e ON e.task_id=t.id
		WHERE t.id='task' AND e.state='passed'
	`).Scan(&projectID, &output); err != nil || projectID.Valid || output != "Result" {
		t.Fatalf("migration lost old task or event: %v, %q, %v", projectID, output, err)
	}
	if _, err := db.Exec("UPDATE runtime_task SET project_id='missing' WHERE id='task'"); err == nil {
		t.Fatal("foreign key accepted a missing project")
	}
}

func TestV12TimeoutMigration(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "v11.sqlite")+"?_foreign_keys=on")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, name := range versions[:11] {
		script, err := migrations.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec(string(script)); err != nil {
			t.Fatal(err)
		}
	}
	_, err = db.Exec(`PRAGMA user_version=11;
 INSERT INTO runtime_agent(id,name,instruction,enabled,timeout) VALUES
 ('research','Research','investigate',1,120),('designer','Designer','design',1,80);
 INSERT INTO runtime_task(id,run_id,agent_id,title,prompt,instruction,timeout,state,created_at,updated_at)
 VALUES ('task','run','research','Title','Prompt','Instruction',120,'running',1,2);`)
	if err != nil {
		t.Fatal(err)
	}
	if err = Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	var current, next, designer, mockup int
	err = db.QueryRow(`SELECT t.timeout,r.timeout,d.timeout,d.mockup_timeout FROM runtime_task t
 JOIN runtime_agent r ON r.id=t.agent_id JOIN runtime_agent d ON d.id='designer' WHERE t.run_id='run'`).Scan(&current, &next, &designer, &mockup)
	if err != nil || current != 120 || next != 300 || designer != 80 || mockup != 80 {
		t.Fatal(err, current, next, designer, mockup)
	}
}

func TestV13UpgradeExhaustedResearch(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "v12.sqlite")+"?_foreign_keys=on")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, name := range versions[:12] {
		script, err := migrations.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec(string(script)); err != nil {
			t.Fatal(err)
		}
	}
	_, err = db.Exec(`PRAGMA user_version=12;
 INSERT INTO runtime_agent(id,name,instruction,enabled,timeout) VALUES ('growth','Growth','Grow',1,120),('research','Research','Check',1,450);
 INSERT INTO project (id,name,kind,requirements,mode,created_at) VALUES ('photos','Editor','idea','contrast','semi_auto',1);
 INSERT INTO runtime_task(id,run_id,agent_id,title,prompt,instruction,timeout,state,created_at,updated_at,project_id,workflow_step,attempt,code)
 VALUES ('task','expired','research','Title','Prompt','Instruction',120,'timed_out',1,2,'photos',2,4,'deadline');`)
	if err != nil {
		t.Fatal(err)
	}
	if err = Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = db.QueryRow(`SELECT count(*) FROM runtime_task t JOIN runtime_agent r ON r.id=t.agent_id JOIN runtime_agent g ON g.id='growth'
 WHERE t.state='timed_out' AND t.expired_research_run=t.run_id AND t.attempt=4 AND r.timeout=450 AND g.timeout=300`).Scan(&count); err != nil || count != 1 {
		t.Fatal(err, count)
	}
}
