package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// migrateModels adds optional explicit model override columns to works and tasks (v12) and
// conversation titles (v13) for older databases.
func migrateModels(ctx context.Context, db *sql.DB) error {
	targets := []struct{ table, column, ddl string }{
		{"works", "main_model", "main_model TEXT NOT NULL DEFAULT ''"},
		{"works", "worker_harnesses", "worker_harnesses TEXT NOT NULL DEFAULT ''"},
		{"works", "delegation_mode", "delegation_mode TEXT NOT NULL DEFAULT 'auto'"},
		{"works", "max_concurrent_workers", "max_concurrent_workers INTEGER NOT NULL DEFAULT 0"},
		{"tasks", "model", "model TEXT NOT NULL DEFAULT ''"},
		{"tasks", "worktree_path", "worktree_path TEXT NOT NULL DEFAULT ''"},
		{"tasks", "worktree_branch", "worktree_branch TEXT NOT NULL DEFAULT ''"},
		{"tasks", "approval_pending", "approval_pending INTEGER NOT NULL DEFAULT 0"},
		{"conversations", "title", "title TEXT NOT NULL DEFAULT ''"},
		{"messages", "source_kind", "source_kind TEXT NOT NULL DEFAULT 'user'"},
		{"works", "archived_at", "archived_at INTEGER"},
		{"conversations", "archived_at", "archived_at INTEGER"},
		{"runs", "reconciled_at", "reconciled_at INTEGER"},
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
	// Backfill readable tentative titles for existing untitled auto-ID conversations that already have messages.
	rows, err := db.QueryContext(ctx, `SELECT c.id, (SELECT m.body FROM messages m WHERE m.conversation_id = c.id AND m.role = 'user' ORDER BY m.created_at ASC, m.id ASC LIMIT 1)
		FROM conversations c WHERE c.title = '' AND c.id LIKE 'c-%'`)
	if err != nil {
		return fmt.Errorf("store: scan untitled conversations: %w", err)
	}
	type pair struct{ id, body string }
	var updates []pair
	for rows.Next() {
		var id string
		var body sql.NullString
		if err := rows.Scan(&id, &body); err != nil {
			_ = rows.Close()
			return fmt.Errorf("store: read untitled conversation: %w", err)
		}
		if body.Valid && strings.TrimSpace(body.String) != "" {
			updates = append(updates, pair{id: id, body: deriveTitleFromBody(body.String)})
		}
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("store: close untitled conversations: %w", err)
	}
	for _, u := range updates {
		if u.body == "" {
			continue
		}
		if _, err := db.ExecContext(ctx, `UPDATE conversations SET title = ? WHERE id = ? AND title = ''`, u.body, u.id); err != nil {
			return fmt.Errorf("store: backfill title for conversation %q: %w", u.id, err)
		}
	}
	// Backfill reconciled_at on unknown Runs whose parent Task was already cancelled or completed
	// under an older schema version.
	if _, err := db.ExecContext(ctx, `UPDATE runs SET reconciled_at = COALESCE(ended_at, started_at)
		WHERE outcome = 'unknown' AND reconciled_at IS NULL
		AND id IN (
			SELECT tr.run_id FROM task_runs tr JOIN tasks t ON t.id = tr.task_id
			WHERE t.state IN ('cancelled','completed','pending','pending_acceptance')
		)`); err != nil {
		return fmt.Errorf("store: backfill reconciled_at for terminal tasks: %w", err)
	}
	// Correct historical Codex runs where input_tokens included cached_input_tokens.
	if _, err := db.ExecContext(ctx, `UPDATE runs
		SET input_tokens = CASE WHEN input_tokens >= cache_read_tokens THEN input_tokens - cache_read_tokens ELSE 0 END
		WHERE usage_reported = 1 AND cache_read_tokens > 0 AND input_tokens >= cache_read_tokens
		AND binding_id IN (SELECT id FROM native_bindings WHERE harness = 'codex')
		AND (SELECT user_version FROM pragma_user_version) < 16`); err != nil {
		return fmt.Errorf("store: normalize legacy Codex cached input tokens: %w", err)
	}
	return nil
}

// deriveTitleFromBody creates a clean, single-line tentative title from a user's first message.
func deriveTitleFromBody(body string) string {
	s := strings.TrimSpace(body)
	if idx := strings.IndexAny(s, "\r\n"); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	s = strings.Join(strings.Fields(s), " ")
	runes := []rune(s)
	const maxRunes = 24
	if len(runes) > maxRunes {
		s = strings.TrimSpace(string(runes[:maxRunes])) + "…"
	}
	return s
}

// SetConversationTitle updates a Conversation's display title.
func (d *DB) SetConversationTitle(ctx context.Context, conversationID, title string) error {
	title = strings.TrimSpace(title)
	if len([]rune(title)) > 60 {
		title = strings.TrimSpace(string([]rune(title)[:60]))
	}
	res, err := d.sql.ExecContext(ctx, `UPDATE conversations SET title = ? WHERE id = ?`, title, conversationID)
	if err != nil {
		return fmt.Errorf("store: update title for Conversation %q: %w", conversationID, err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return fmt.Errorf("store: Conversation %q not found", conversationID)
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
	var rawWorkers string
	if err := tx.QueryRowContext(ctx, `SELECT id, main_session_id, main_harness, main_model, worker_harnesses, delegation_mode, max_concurrent_workers, working_dir, revision, controller_epoch, created_at
		FROM works WHERE id = ?`, workID).
		Scan(&updated.ID, &updated.MainSessionID, &updated.MainHarness, &updated.MainModel, &rawWorkers, &updated.DelegationMode, &updated.MaxConcurrentWorkers,
			&updated.WorkingDir, &updated.Revision, &updated.ControllerEpoch, &updated.CreatedAt); err != nil {
		return Work{}, fmt.Errorf("store: reload Work %q after Harness switch: %w", workID, err)
	}
	updated.WorkerHarnesses = parseWorkerHarnesses(rawWorkers)
	if err := tx.Commit(); err != nil {
		return Work{}, fmt.Errorf("store: commit Main Harness switch for Work %q: %w", workID, err)
	}
	return updated, nil
}
