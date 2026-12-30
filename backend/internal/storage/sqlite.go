package storage

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"net/url"

	_ "github.com/mattn/go-sqlite3"
)

const DatabasePath = "/data/xom-agent.sqlite"

//go:embed migrations/*.sql
var migrations embed.FS

var versions = []string{
	"migrations/001_owner.sql",
	"migrations/002_runtime.sql",
	"migrations/003_projects.sql",
	"migrations/004_project_tasks.sql",
	"migrations/005_project_workflow.sql",
	"migrations/006_design_approval.sql",
	"migrations/007_accounts.sql",
	"migrations/008_quota_recovery.sql",
	"migrations/009_developer_workspace.sql",
	"migrations/010_design_revision.sql",
	"migrations/011_advanced.sql",
	"migrations/012_task_timeouts.sql",
	"migrations/013_research_recovery.sql",
}

func Open(ctx context.Context, path string) (*sql.DB, error) {
	dsn := url.URL{Scheme: "file", Path: path}
	dsn.RawQuery = "_busy_timeout=5000&_foreign_keys=on&_journal_mode=WAL&_txlock=immediate"
	db, err := sql.Open("sqlite3", dsn.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := Migrate(ctx, db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate SQLite: %w", err)
	}
	return db, nil
}

func Migrate(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version < 0 || version > len(versions) {
		return fmt.Errorf("unsupported schema version %d", version)
	}
	for i := version; i < len(versions); i++ {
		script, err := migrations.ReadFile(versions[i])
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, string(script)); err != nil {
			return fmt.Errorf("%s: %w", versions[i], err)
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", i+1)); err != nil {
			return err
		}
	}
	return tx.Commit()
}
