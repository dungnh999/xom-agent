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
