package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// migrateModels adds optional explicit model override columns to works and tasks for pre-v12
// databases. Empty string preserves the Harness's own user-configured default model.
func migrateModels(ctx context.Context, db *sql.DB) error {
	targets := []struct{ table, column, ddl string }{
		{"works", "main_model", "main_model TEXT NOT NULL DEFAULT ''"},
		{"tasks", "model", "model TEXT NOT NULL DEFAULT ''"},
	}
	for _, t := range targets {
		var count int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM pragma_table_info('`+t.table+`') WHERE name = ?`, t.column).Scan(&count); err != nil {
			return fmt.Errorf("store: inspect %s.%s: %w", t.table, t.column, err)
		}
		if count == 0 {
			if _, err := db.ExecContext(ctx, `ALTER TABLE `+t.table+` ADD COLUMN `+t.ddl); err != nil {
				return fmt.Errorf("store: add %s.%s: %w", t.table, t.column, err)
			}
		}
	}
	return nil
}

// SetWorkMainModel updates the optional explicit Main model override for a Work.
// An empty string clears the override so the Harness uses its own configured default.
func (d *DB) SetWorkMainModel(ctx context.Context, workID, model string) error {
	model = strings.TrimSpace(model)
	res, err := d.sql.ExecContext(ctx, `UPDATE works SET main_model = ? WHERE id = ?`, model, workID)
	if err != nil {
		return fmt.Errorf("store: update Main model for Work %q: %w", workID, err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return fmt.Errorf("store: Work %q not found", workID)
	}
	return nil
}

// SwitchWorkMainHarness moves a Work's logical Main Session to another Harness at a safe
// point (no processing Mailbox input and no unresolved Main Run). Existing Conversations,
// message histories, confirmed Work facts, historical Native Bindings, and Worker tasks are
// preserved, and controller_epoch is bumped to fence any stale controller (C1.2, C2.4).
func (d *DB) SwitchWorkMainHarness(ctx context.Context, workID, harness, model string) (Work, error) {
	if !IsSupportedHarness(harness) {
		return Work{}, fmt.Errorf("store: unsupported Main harness %q", harness)
	}
	model = strings.TrimSpace(model)
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return Work{}, fmt.Errorf("store: begin Main Harness switch for Work %q: %w", workID, err)
	}
	defer func() { _ = tx.Rollback() }()

	var mainSessionID, currentHarness string
	var currentEpoch int64
	if err := tx.QueryRowContext(ctx, `SELECT main_session_id, main_harness, controller_epoch FROM works WHERE id = ?`, workID).
		Scan(&mainSessionID, &currentHarness, &currentEpoch); err != nil {
		return Work{}, fmt.Errorf("store: load Work %q for Harness switch: %w", workID, err)
	}

	var activeMailbox int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM mailbox WHERE work_id = ? AND state = 'processing'`, workID).Scan(&activeMailbox); err != nil {
		return Work{}, fmt.Errorf("store: check active Mailbox for Work %q: %w", workID, err)
	}
	var unresolvedRuns int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM main_runs mr JOIN runs r ON r.id = mr.run_id
		WHERE mr.work_id = ? AND (r.outcome IS NULL OR r.outcome = 'unknown')`, workID).Scan(&unresolvedRuns); err != nil {
		return Work{}, fmt.Errorf("store: check unresolved Main Runs for Work %q: %w", workID, err)
	}
	if activeMailbox > 0 || unresolvedRuns > 0 {
		return Work{}, fmt.Errorf("store: cannot switch Main Harness while Work %q has an active or unresolved Main Run", workID)
	}

	if harness == currentHarness {
		if _, err := tx.ExecContext(ctx, `UPDATE works SET main_model = ? WHERE id = ?`, model, workID); err != nil {
			return Work{}, fmt.Errorf("store: update Main model for Work %q: %w", workID, err)
		}
	} else {
		if _, err := tx.ExecContext(ctx, `UPDATE native_bindings SET active = 0 WHERE session_id = ? AND active = 1`, mainSessionID); err != nil {
			return Work{}, fmt.Errorf("store: deactivate prior Main binding for Work %q: %w", workID, err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE works SET main_harness = ?, main_model = ?, controller_epoch = controller_epoch + 1 WHERE id = ?`,
			harness, model, workID); err != nil {
			return Work{}, fmt.Errorf("store: switch Main Harness for Work %q: %w", workID, err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE mailbox SET harness = ? WHERE work_id = ? AND state = 'pending' AND harness_experiment = 0`,
			harness, workID); err != nil {
			return Work{}, fmt.Errorf("store: update pending Mailbox harness for Work %q: %w", workID, err)
		}
		if err := appendWorkEventTx(ctx, tx, workID, "", "", "", "work.main_harness_switched", map[string]any{
			"from_harness":     currentHarness,
			"to_harness":       harness,
			"model":            model,
			"controller_epoch": currentEpoch + 1,
		}); err != nil {
			return Work{}, err
		}
	}

	var updated Work
	if err := tx.QueryRowContext(ctx, `SELECT id, main_session_id, main_harness, main_model, working_dir, revision, controller_epoch, created_at
		FROM works WHERE id = ?`, workID).
		Scan(&updated.ID, &updated.MainSessionID, &updated.MainHarness, &updated.MainModel,
			&updated.WorkingDir, &updated.Revision, &updated.ControllerEpoch, &updated.CreatedAt); err != nil {
		return Work{}, fmt.Errorf("store: reload Work %q after Harness switch: %w", workID, err)
	}
	if err := tx.Commit(); err != nil {
		return Work{}, fmt.Errorf("store: commit Main Harness switch for Work %q: %w", workID, err)
	}
	return updated, nil
}
