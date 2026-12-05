package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// ErrConversationReferencedByFacts is returned when a hard delete is requested on a
// Conversation whose messages are cited as provenance by persisted Work facts.
// Callers should guide the user to archive the Conversation instead.
var ErrConversationReferencedByFacts = errors.New("store: conversation is referenced by Work facts; archive it instead to preserve provenance")

// SetWorkArchived archives or unarchives a Work. Archiving requires no active or unresolved
// Main/Worker executions and atomically pauses future dispatch authorization (C2.1).
func (d *DB) SetWorkArchived(ctx context.Context, workID string, archived bool) (Work, error) {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return Work{}, fmt.Errorf("store: begin archive update for Work %q: %w", workID, err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := tx.QueryRowContext(ctx, `SELECT id FROM works WHERE id = ?`, workID).Scan(new(string)); err != nil {
		return Work{}, fmt.Errorf("store: Work %q: %w", workID, err)
	}
	if archived {
		if err := ensureWorkIdleForRemovalTx(ctx, tx, workID, "archive"); err != nil {
			return Work{}, err
		}
		now := nowMS()
		if _, err := tx.ExecContext(ctx, `UPDATE works SET archived_at = ? WHERE id = ?`, now, workID); err != nil {
			return Work{}, fmt.Errorf("store: archive Work %q: %w", workID, err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE work_pause SET paused = 1 WHERE work_id = ?`, workID); err != nil {
			return Work{}, fmt.Errorf("store: pause archived Work %q: %w", workID, err)
		}
		if err := appendWorkEventTx(ctx, tx, workID, "", "", "", "work.archived", map[string]any{"archived": true}); err != nil {
			return Work{}, err
		}
	} else {
		if _, err := tx.ExecContext(ctx, `UPDATE works SET archived_at = NULL WHERE id = ?`, workID); err != nil {
			return Work{}, fmt.Errorf("store: unarchive Work %q: %w", workID, err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE work_pause SET paused = 0 WHERE work_id = ?`, workID); err != nil {
			return Work{}, fmt.Errorf("store: unpause unarchived Work %q: %w", workID, err)
		}
		if err := appendWorkEventTx(ctx, tx, workID, "", "", "", "work.unarchived", map[string]any{"archived": false}); err != nil {
			return Work{}, err
		}
	}

	var w Work
	if err := tx.QueryRowContext(ctx, `SELECT id, main_session_id, main_harness, main_model, working_dir, revision, controller_epoch, created_at, COALESCE(archived_at, 0)
		FROM works WHERE id = ?`, workID).
		Scan(&w.ID, &w.MainSessionID, &w.MainHarness, &w.MainModel, &w.WorkingDir, &w.Revision, &w.ControllerEpoch, &w.CreatedAt, &w.ArchivedAt); err != nil {
		return Work{}, fmt.Errorf("store: reload Work %q: %w", workID, err)
	}
	if err := tx.Commit(); err != nil {
		return Work{}, fmt.Errorf("store: commit archive update for Work %q: %w", workID, err)
	}
	return w, nil
}

// DeleteWork permanently deletes a Work and all of its SQLite records (Conversations, Messages,
// Facts, Tasks, Runs, Sessions, Events). It NEVER deletes files in the user's local working
// directory. Deletion is refused if any Run or Task is still active or unresolved (unknown).
func (d *DB) DeleteWork(ctx context.Context, workID string) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin delete Work %q: %w", workID, err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := tx.QueryRowContext(ctx, `SELECT id FROM works WHERE id = ?`, workID).Scan(new(string)); err != nil {
		return fmt.Errorf("store: Work %q: %w", workID, err)
	}
	if err := ensureWorkIdleForRemovalTx(ctx, tx, workID, "delete"); err != nil {
		return err
	}

	// Delete in strict foreign-key child-before-parent order.
	stmts := []struct {
		desc string
		sql  string
	}{
		{"task_artifacts", `DELETE FROM task_artifacts WHERE task_id IN (SELECT id FROM tasks WHERE work_id = ?)`},
		{"task_runs", `DELETE FROM task_runs WHERE task_id IN (SELECT id FROM tasks WHERE work_id = ?)`},
		{"task_input_refs", `DELETE FROM task_input_refs WHERE task_id IN (SELECT id FROM tasks WHERE work_id = ?)`},
		{"task_dependencies", `DELETE FROM task_dependencies WHERE task_id IN (SELECT id FROM tasks WHERE work_id = ?) OR depends_on_task_id IN (SELECT id FROM tasks WHERE work_id = ?)`},
		{"tasks", `DELETE FROM tasks WHERE work_id = ?`},
		{"work_events", `DELETE FROM work_events WHERE work_id = ?`},
		{"work_facts", `DELETE FROM work_facts WHERE work_id = ?`},
		{"main_run_fact_refs", `DELETE FROM main_run_fact_refs WHERE run_id IN (SELECT run_id FROM main_runs WHERE work_id = ?)`},
		{"main_runs", `DELETE FROM main_runs WHERE work_id = ?`},
		{"mailbox", `DELETE FROM mailbox WHERE work_id = ?`},
		{"message_fact_proposals", `DELETE FROM message_fact_proposals WHERE message_id IN (SELECT id FROM messages WHERE work_id = ?)`},
		{"clear reply_to", `UPDATE messages SET reply_to = NULL WHERE work_id = ?`},
		{"messages", `DELETE FROM messages WHERE work_id = ?`},
		{"conversations", `DELETE FROM conversations WHERE work_id = ?`},
		{"runs", `DELETE FROM runs WHERE session_id IN (SELECT id FROM sessions WHERE work_id = ?)`},
		{"native_bindings", `DELETE FROM native_bindings WHERE session_id IN (SELECT id FROM sessions WHERE work_id = ?)`},
		{"work_pause", `DELETE FROM work_pause WHERE work_id = ?`},
		{"works", `DELETE FROM works WHERE id = ?`},
		{"sessions", `DELETE FROM sessions WHERE work_id = ?`},
	}
	for _, s := range stmts {
		var err error
		if s.desc == "task_dependencies" {
			_, err = tx.ExecContext(ctx, s.sql, workID, workID)
		} else {
			_, err = tx.ExecContext(ctx, s.sql, workID)
		}
		if err != nil {
			return fmt.Errorf("store: delete %s for Work %q: %w", s.desc, workID, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit delete Work %q: %w", workID, err)
	}
	return nil
}

// SetConversationArchived archives or unarchives a single Conversation. Archiving preserves
// all messages and fact provenance while removing it from the active sidebar list.
func (d *DB) SetConversationArchived(ctx context.Context, conversationID string, archived bool) (Conversation, error) {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return Conversation{}, fmt.Errorf("store: begin archive update for Conversation %q: %w", conversationID, err)
	}
	defer func() { _ = tx.Rollback() }()

	var workID string
	if err := tx.QueryRowContext(ctx, `SELECT work_id FROM conversations WHERE id = ?`, conversationID).Scan(&workID); err != nil {
		return Conversation{}, fmt.Errorf("store: Conversation %q: %w", conversationID, err)
	}
	if archived {
		var active int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM mailbox WHERE conversation_id = ? AND state IN ('processing','pending')`, conversationID).Scan(&active); err != nil {
			return Conversation{}, fmt.Errorf("store: inspect active inputs for Conversation %q: %w", conversationID, err)
		}
		if active > 0 {
			return Conversation{}, fmt.Errorf("store: cannot archive Conversation %q while it has queued or processing messages", conversationID)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE conversations SET archived_at = ? WHERE id = ?`, nowMS(), conversationID); err != nil {
			return Conversation{}, fmt.Errorf("store: archive Conversation %q: %w", conversationID, err)
		}
		if err := appendWorkEventTx(ctx, tx, workID, conversationID, "", "", "conversation.archived", map[string]any{"archived": true}); err != nil {
			return Conversation{}, err
		}
	} else {
		if _, err := tx.ExecContext(ctx, `UPDATE conversations SET archived_at = NULL WHERE id = ?`, conversationID); err != nil {
			return Conversation{}, fmt.Errorf("store: unarchive Conversation %q: %w", conversationID, err)
		}
		if err := appendWorkEventTx(ctx, tx, workID, conversationID, "", "", "conversation.unarchived", map[string]any{"archived": false}); err != nil {
			return Conversation{}, err
		}
	}

	var c Conversation
	if err := tx.QueryRowContext(ctx, `SELECT id, work_id, title, created_at, COALESCE(archived_at, 0) FROM conversations WHERE id = ?`, conversationID).
		Scan(&c.ID, &c.WorkID, &c.Title, &c.CreatedAt, &c.ArchivedAt); err != nil {
		return Conversation{}, fmt.Errorf("store: reload Conversation %q: %w", conversationID, err)
	}
	if err := tx.Commit(); err != nil {
		return Conversation{}, fmt.Errorf("store: commit archive update for Conversation %q: %w", conversationID, err)
	}
	return c, nil
}

// DeleteConversation permanently deletes one Conversation and its local history.
// Refuses deletion when:
//   - any message in this Conversation is still queued, processing, or has an unresolved/unknown Main Run;
//   - any persisted WorkFact cites a message from this Conversation as provenance (Option A: guide user to archive).
func (d *DB) DeleteConversation(ctx context.Context, conversationID string) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin delete Conversation %q: %w", conversationID, err)
	}
	defer func() { _ = tx.Rollback() }()

	var workID string
	if err := tx.QueryRowContext(ctx, `SELECT work_id FROM conversations WHERE id = ?`, conversationID).Scan(&workID); err != nil {
		return fmt.Errorf("store: Conversation %q: %w", conversationID, err)
	}

	var activeMailbox int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM mailbox WHERE conversation_id = ? AND state IN ('pending','processing','unknown')`, conversationID).Scan(&activeMailbox); err != nil {
		return fmt.Errorf("store: inspect mailbox for Conversation %q: %w", conversationID, err)
	}
	if activeMailbox > 0 {
		return fmt.Errorf("store: cannot delete Conversation %q while it has queued, processing, or unknown messages", conversationID)
	}
	var unresolvedRuns int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM main_runs mr JOIN runs r ON r.id = mr.run_id
		WHERE mr.conversation_id = ? AND (r.outcome IS NULL OR r.outcome = 'unknown')`, conversationID).Scan(&unresolvedRuns); err != nil {
		return fmt.Errorf("store: inspect Main Runs for Conversation %q: %w", conversationID, err)
	}
	if unresolvedRuns > 0 {
		return fmt.Errorf("store: cannot delete Conversation %q while it has an unresolved Main Run", conversationID)
	}

	// Option A provenance guard: refuse hard delete if any WorkFact cites messages in this Conversation.
	var factRefs int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM work_facts wf JOIN messages m ON m.id = wf.source_message_id
		WHERE m.conversation_id = ?`, conversationID).Scan(&factRefs); err != nil {
		return fmt.Errorf("store: inspect fact provenance for Conversation %q: %w", conversationID, err)
	}
	if factRefs > 0 {
		return fmt.Errorf("%w (%d fact version(s))", ErrConversationReferencedByFacts, factRefs)
	}

	// Safe to delete Conversation records while retaining runs/usage rows for audit accuracy.
	stmts := []struct {
		desc string
		sql  string
	}{
		{"main_run_fact_refs", `DELETE FROM main_run_fact_refs WHERE run_id IN (SELECT run_id FROM main_runs WHERE conversation_id = ?)`},
		{"main_runs", `DELETE FROM main_runs WHERE conversation_id = ?`},
		{"mailbox", `DELETE FROM mailbox WHERE conversation_id = ?`},
		{"message_fact_proposals", `DELETE FROM message_fact_proposals WHERE message_id IN (SELECT id FROM messages WHERE conversation_id = ?)`},
		{"clear reply_to", `UPDATE messages SET reply_to = NULL WHERE conversation_id = ?`},
		{"messages", `DELETE FROM messages WHERE conversation_id = ?`},
		{"conversations", `DELETE FROM conversations WHERE id = ?`},
	}
	for _, s := range stmts {
		if _, err := tx.ExecContext(ctx, s.sql, conversationID); err != nil {
			return fmt.Errorf("store: delete %s for Conversation %q: %w", s.desc, conversationID, err)
		}
	}
	if err := appendWorkEventTx(ctx, tx, workID, conversationID, "", "", "conversation.deleted", map[string]any{"conversation_id": conversationID}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit delete Conversation %q: %w", conversationID, err)
	}
	return nil
}

func ensureWorkIdleForRemovalTx(ctx context.Context, tx *sql.Tx, workID, action string) error {
	var unresolvedRuns int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM runs r JOIN sessions s ON s.id = r.session_id
		WHERE s.work_id = ? AND (r.outcome IS NULL OR (r.outcome = 'unknown' AND r.reconciled_at IS NULL))`, workID).Scan(&unresolvedRuns); err != nil {
		return fmt.Errorf("store: inspect Runs for Work %q: %w", workID, err)
	}
	if unresolvedRuns > 0 {
		return fmt.Errorf("store: cannot %s Work %q while %d Run(s) are still active or unknown", action, workID, unresolvedRuns)
	}
	var activeMailbox int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM mailbox WHERE work_id = ? AND state = 'processing'`, workID).Scan(&activeMailbox); err != nil {
		return fmt.Errorf("store: inspect Mailbox for Work %q: %w", workID, err)
	}
	if activeMailbox > 0 {
		return fmt.Errorf("store: cannot %s Work %q while a message is currently processing", action, workID)
	}
	var activeTasks int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM tasks WHERE work_id = ? AND state IN ('running','needs_reconciliation')`, workID).Scan(&activeTasks); err != nil {
		return fmt.Errorf("store: inspect Tasks for Work %q: %w", workID, err)
	}
	if activeTasks > 0 {
		return fmt.Errorf("store: cannot %s Work %q while %d Task(s) are running or need reconciliation", action, workID, activeTasks)
	}
	return nil
}
