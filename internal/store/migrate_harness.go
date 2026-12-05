package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// migrateHarnessChecks removes hardcoded two-Harness CHECK constraints from pre-v10 works,
// mailbox, and tasks tables so additional Harnesses (such as pi) can be persisted without
// future schema rewrites. Remove this migration once pre-v10 databases are no longer supported.
func migrateHarnessChecks(ctx context.Context, db *sql.DB) error {
	var version int
	if err := db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		return fmt.Errorf("store: read harness migration version: %w", err)
	}
	if version >= 10 {
		return nil
	}
	needWorks, err := tableHasHardcodedHarnessCheck(ctx, db, "works")
	if err != nil {
		return err
	}
	needMailbox, err := tableHasHardcodedHarnessCheck(ctx, db, "mailbox")
	if err != nil {
		return err
	}
	needTasks, err := tableHasHardcodedHarnessCheck(ctx, db, "tasks")
	if err != nil {
		return err
	}
	if !needWorks && !needMailbox && !needTasks {
		return nil
	}

	// Rebuilding referenced parent tables in SQLite requires toggling foreign_keys on the same
	// single connection outside the transaction.
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("store: acquire connection for harness check migration: %w", err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
		return fmt.Errorf("store: disable foreign_keys for migration: %w", err)
	}
	defer func() { _, _ = conn.ExecContext(context.WithoutCancel(ctx), `PRAGMA foreign_keys = ON`) }()

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin harness check migration: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if needWorks {
		stmts := []string{
			`CREATE TABLE works_new (
				id               TEXT PRIMARY KEY,
				main_session_id  TEXT NOT NULL UNIQUE REFERENCES sessions(id),
				main_harness     TEXT NOT NULL DEFAULT 'codex' CHECK (length(trim(main_harness)) > 0),
				working_dir      TEXT NOT NULL DEFAULT '',
				revision         INTEGER NOT NULL DEFAULT 0,
				controller_epoch INTEGER NOT NULL DEFAULT 1,
				created_at       INTEGER NOT NULL
			)`,
			`INSERT INTO works_new(id, main_session_id, main_harness, working_dir, revision, controller_epoch, created_at)
			 SELECT id, main_session_id, main_harness, working_dir, revision, controller_epoch, created_at FROM works`,
			`DROP TABLE works`,
			`ALTER TABLE works_new RENAME TO works`,
		}
		for _, stmt := range stmts {
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("store: migrate works harness check: %w", err)
			}
		}
	}

	if needMailbox {
		stmts := []string{
			`CREATE TABLE mailbox_new (
				sequence           INTEGER PRIMARY KEY AUTOINCREMENT,
				work_id            TEXT NOT NULL REFERENCES works(id),
				conversation_id    TEXT NOT NULL REFERENCES conversations(id),
				message_id         TEXT NOT NULL UNIQUE REFERENCES messages(id),
				op_id              TEXT NOT NULL DEFAULT '',
				harness            TEXT NOT NULL CHECK (length(trim(harness)) > 0),
				harness_experiment INTEGER NOT NULL DEFAULT 0 CHECK (harness_experiment IN (0,1)),
				state              TEXT NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','processing','completed','unknown')),
				result             TEXT CHECK (result IN ('completed','failed','unknown')),
				result_detail      TEXT,
				accepted_at        INTEGER NOT NULL,
				started_at         INTEGER,
				finished_at        INTEGER
			)`,
			`INSERT INTO mailbox_new(sequence, work_id, conversation_id, message_id, op_id, harness, harness_experiment, state, result, result_detail, accepted_at, started_at, finished_at)
			 SELECT sequence, work_id, conversation_id, message_id, op_id, harness, harness_experiment, state, result, result_detail, accepted_at, started_at, finished_at FROM mailbox`,
			`DROP TABLE mailbox`,
			`ALTER TABLE mailbox_new RENAME TO mailbox`,
			`CREATE INDEX IF NOT EXISTS pending_mailbox_by_work ON mailbox(work_id, state, sequence)`,
			`CREATE UNIQUE INDEX IF NOT EXISTS unique_mailbox_op_id ON mailbox(op_id) WHERE op_id != ''`,
		}
		for _, stmt := range stmts {
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("store: migrate mailbox harness check: %w", err)
			}
		}
	}

	if needTasks {
		stmts := []string{
			`CREATE TABLE tasks_new (
				id                  TEXT PRIMARY KEY,
				work_id             TEXT NOT NULL REFERENCES works(id),
				op_id               TEXT NOT NULL UNIQUE,
				intent_hash         TEXT NOT NULL,
				title               TEXT NOT NULL,
				goal                TEXT NOT NULL,
				acceptance_criteria TEXT NOT NULL DEFAULT '',
				harness             TEXT NOT NULL CHECK (length(trim(harness)) > 0),
				working_dir         TEXT NOT NULL DEFAULT '',
				worker_session_id   TEXT NOT NULL UNIQUE REFERENCES sessions(id),
				current_run_id      TEXT REFERENCES runs(id),
				state               TEXT NOT NULL CHECK (state IN ('pending','waiting_deps','running','pending_acceptance','completed','failed','cancelled','needs_reconciliation')),
				needs_revalidation  INTEGER NOT NULL DEFAULT 0 CHECK (needs_revalidation IN (0,1)),
				cancel_requested    INTEGER NOT NULL DEFAULT 0 CHECK (cancel_requested IN (0,1)),
				controller_epoch    INTEGER NOT NULL,
				source_message_id   TEXT NOT NULL DEFAULT '',
				result_summary      TEXT NOT NULL DEFAULT '',
				created_at          INTEGER NOT NULL,
				updated_at          INTEGER NOT NULL,
				completed_at        INTEGER
			)`,
			`INSERT INTO tasks_new(id, work_id, op_id, intent_hash, title, goal, acceptance_criteria, harness, working_dir, worker_session_id, current_run_id, state, needs_revalidation, cancel_requested, controller_epoch, source_message_id, result_summary, created_at, updated_at, completed_at)
			 SELECT id, work_id, op_id, intent_hash, title, goal, acceptance_criteria, harness, working_dir, worker_session_id, current_run_id, state, needs_revalidation, cancel_requested, controller_epoch, source_message_id, result_summary, created_at, updated_at, completed_at FROM tasks`,
			`DROP TABLE tasks`,
			`ALTER TABLE tasks_new RENAME TO tasks`,
			`CREATE INDEX IF NOT EXISTS tasks_by_work ON tasks(work_id, state, created_at, id)`,
		}
		for _, stmt := range stmts {
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("store: migrate tasks harness check: %w", err)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit harness check migration: %w", err)
	}
	return nil
}

func tableHasHardcodedHarnessCheck(ctx context.Context, db *sql.DB, table string) (bool, error) {
	var ddl sql.NullString
	err := db.QueryRowContext(ctx, `SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&ddl)
	if err == sql.ErrNoRows || !ddl.Valid {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("store: inspect DDL for %s: %w", table, err)
	}
	return strings.Contains(ddl.String, "IN ('claude-code'") || strings.Contains(ddl.String, "IN ('codex'"), nil
}
