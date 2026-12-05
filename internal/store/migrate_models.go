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
