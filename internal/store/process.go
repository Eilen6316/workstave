package store

import (
	"context"
	"database/sql"
	"fmt"
)

// RecordRunProcess stores the OS identity immediately after launch, before acknowledgement.
// The identity remains attached to this execution attempt when acknowledgement arrives.
func (d *DB) RecordRunProcess(ctx context.Context, runID string, pid int, startTime string) error {
	if pid <= 0 || startTime == "" {
		return fmt.Errorf("store: process PID and start time are required")
	}
	result, err := d.sql.ExecContext(ctx, `UPDATE runs SET process_id = ?, process_start_time = ?
		WHERE id = ? AND dispatch = 'dispatching' AND outcome IS NULL AND process_id IS NULL`, pid, startTime, runID)
	if err != nil {
		return fmt.Errorf("store: record process identity for Run %q: %w", runID, err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("store: record process identity for Run %q: %w", runID, err)
	}
	if n != 1 {
		return fmt.Errorf("store: Run %q is not an unrecorded dispatching execution", runID)
	}
	return nil
}

// migrateRunProcess adds optional process identities for pre-v7 databases. Older Runs have
// no process evidence and retain conservative recovery. Remove when pre-v7 support ends.
func migrateRunProcess(ctx context.Context, db *sql.DB) error {
	for _, column := range []struct{ name, declaration string }{
		{"process_id", "process_id INTEGER"},
		{"process_start_time", "process_start_time TEXT"},
	} {
		var count int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM pragma_table_info('runs') WHERE name = ?`, column.name).Scan(&count); err != nil {
			return fmt.Errorf("store: inspect Run %s: %w", column.name, err)
		}
		if count == 0 {
			if _, err := db.ExecContext(ctx, `ALTER TABLE runs ADD COLUMN `+column.declaration); err != nil {
				return fmt.Errorf("store: add Run %s: %w", column.name, err)
			}
		}
	}
	return nil
}
