package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// EnqueueTaskCompletionReview idempotently inserts a Kernel-generated worker_event Mailbox item
// into the originating Conversation so Main wakes up to inspect, accept, retry, or report a
// finished Worker Task. It returns enqueued=false when the Task has no originating Conversation,
// is not in a reviewable terminal state, is cancelled/archived, or already has a review queued
// for the same (taskID, runID).
func (d *DB) EnqueueTaskCompletionReview(ctx context.Context, taskID, runID string) (MailboxItem, bool, error) {
	if taskID == "" || runID == "" {
		return MailboxItem{}, false, fmt.Errorf("store: taskID and runID are required to enqueue task review")
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return MailboxItem{}, false, fmt.Errorf("store: begin task review enqueue for %q: %w", taskID, err)
	}
	defer func() { _ = tx.Rollback() }()

	var workID, title, acceptanceCriteria, harness, state, sourceMessageID, resultSummary, worktreeBranch string
	var needsRevalidation, cancelRequested int
	err = tx.QueryRowContext(ctx, `SELECT work_id, title, acceptance_criteria, harness, state, needs_revalidation,
		cancel_requested, source_message_id, result_summary, worktree_branch
		FROM tasks WHERE id = ?`, taskID).
		Scan(&workID, &title, &acceptanceCriteria, &harness, &state, &needsRevalidation,
			&cancelRequested, &sourceMessageID, &resultSummary, &worktreeBranch)
	if err != nil {
		return MailboxItem{}, false, fmt.Errorf("store: load task %q for review enqueue: %w", taskID, err)
	}
	if cancelRequested == 1 {
		return MailboxItem{}, false, nil
	}
	switch state {
	case TaskPendingAcceptance, TaskFailed, TaskNeedsReconciliation:
	default:
		return MailboxItem{}, false, nil
	}
	if strings.TrimSpace(sourceMessageID) == "" {
		return MailboxItem{}, false, nil
	}

	var conversationID, currentHarness string
	var convArchived, workArchived sql.NullInt64
	err = tx.QueryRowContext(ctx, `SELECT m.conversation_id,
		COALESCE((SELECT b.harness FROM native_bindings b WHERE b.session_id = w.main_session_id AND b.active = 1), w.main_harness),
		c.archived_at, w.archived_at
		FROM messages m
		JOIN conversations c ON c.id = m.conversation_id
		JOIN works w ON w.id = c.work_id
		WHERE m.id = ? AND c.work_id = ?`, sourceMessageID, workID).
		Scan(&conversationID, &currentHarness, &convArchived, &workArchived)
	if errors.Is(err, sql.ErrNoRows) {
		return MailboxItem{}, false, nil
	}
	if err != nil {
		return MailboxItem{}, false, fmt.Errorf("store: resolve originating conversation for task %q: %w", taskID, err)
	}
	if convArchived.Valid || workArchived.Valid {
		return MailboxItem{}, false, nil
	}

	msgID := fmt.Sprintf("sys-task-review-%s-%s", taskID, runID)
	var existing MailboxItem
	err = tx.QueryRowContext(ctx, `SELECT b.sequence, b.work_id, b.conversation_id, b.message_id, b.op_id, b.harness,
		b.harness_experiment, b.state, COALESCE(b.result,''), COALESCE(b.result_detail,''), m.source_kind, m.body
		FROM mailbox b JOIN messages m ON m.id = b.message_id WHERE b.message_id = ?`, msgID).
		Scan(&existing.Sequence, &existing.WorkID, &existing.ConversationID, &existing.MessageID, &existing.OpID,
			&existing.Harness, &existing.CrossHarnessExperiment, &existing.State, &existing.Result,
			&existing.ResultDetail, &existing.SourceKind, &existing.Body)
	if err == nil {
		if err := tx.Commit(); err != nil {
			return MailboxItem{}, false, fmt.Errorf("store: commit idempotent task review lookup: %w", err)
		}
		return existing, false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return MailboxItem{}, false, fmt.Errorf("store: inspect existing task review %q: %w", msgID, err)
	}

	artRows, err := tx.QueryContext(ctx, `SELECT kind, location, version FROM task_artifacts WHERE task_id = ? ORDER BY created_at ASC, id ASC`, taskID)
	if err != nil {
		return MailboxItem{}, false, fmt.Errorf("store: list artifacts for task review %q: %w", taskID, err)
	}
	var artifacts []string
	for artRows.Next() {
		var kind, loc, ver string
		if err := artRows.Scan(&kind, &loc, &ver); err != nil {
			_ = artRows.Close()
			return MailboxItem{}, false, fmt.Errorf("store: scan artifact for task review %q: %w", taskID, err)
		}
		artifacts = append(artifacts, fmt.Sprintf("%s:%s@%s", kind, loc, ver))
	}
	if err := artRows.Close(); err != nil {
		return MailboxItem{}, false, fmt.Errorf("store: close artifacts for task review %q: %w", taskID, err)
	}
	if err := artRows.Err(); err != nil {
		return MailboxItem{}, false, fmt.Errorf("store: read artifacts for task review %q: %w", taskID, err)
	}

	body := formatTaskReviewNotice(taskID, title, harness, state, needsRevalidation == 1, worktreeBranch, acceptanceCriteria, artifacts, resultSummary)
	opID := fmt.Sprintf("op-review-%s-%s", taskID, runID)
	now := nowMS()
	if _, err := tx.ExecContext(ctx, `INSERT INTO messages(id, work_id, conversation_id, role, source_kind, body, created_at)
		VALUES (?,?,?,'user','worker_event',?,?)`, msgID, workID, conversationID, body, now); err != nil {
		return MailboxItem{}, false, fmt.Errorf("store: insert task review message %q: %w", msgID, err)
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO mailbox(work_id, conversation_id, message_id, op_id, harness, harness_experiment, accepted_at)
		VALUES (?,?,?,?,?,0,?)`, workID, conversationID, msgID, opID, currentHarness, now)
	if err != nil {
		return MailboxItem{}, false, fmt.Errorf("store: enqueue task review %q into Mailbox: %w", msgID, err)
	}
	seq, err := res.LastInsertId()
	if err != nil {
		return MailboxItem{}, false, fmt.Errorf("store: read sequence for task review %q: %w", msgID, err)
	}
	if err := appendWorkEventTx(ctx, tx, workID, conversationID, taskID, runID, "task.review_enqueued", map[string]any{
		"message_id": msgID,
		"sequence":   seq,
		"task_state": state,
	}); err != nil {
		return MailboxItem{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return MailboxItem{}, false, fmt.Errorf("store: commit task review enqueue %q: %w", msgID, err)
	}
	return MailboxItem{
		Sequence:       seq,
		WorkID:         workID,
		ConversationID: conversationID,
		MessageID:      msgID,
		OpID:           opID,
		Harness:        currentHarness,
		State:          "pending",
		SourceKind:     "worker_event",
		Body:           body,
	}, true, nil
}

func formatTaskReviewNotice(taskID, title, harness, state string, needsRevalidation bool, worktreeBranch, acceptanceCriteria string, artifacts []string, resultSummary string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[Worker event] Task %s (%s) finished on %s -> state=%s", taskID, title, harness, state)
	if needsRevalidation {
		b.WriteString(" (needs_revalidation=true)")
	}
	if worktreeBranch != "" {
		fmt.Fprintf(&b, " [branch: %s]", worktreeBranch)
	}
	if acceptanceCriteria != "" {
		fmt.Fprintf(&b, "\nAcceptance criteria: %s", acceptanceCriteria)
	}
	if len(artifacts) > 0 {
		fmt.Fprintf(&b, "\nArtifacts: %s", strings.Join(artifacts, ", "))
	}
	summary := strings.TrimSpace(resultSummary)
	if len([]rune(summary)) > 1200 {
		summary = string([]rune(summary)[:1200]) + "…"
	}
	if summary != "" {
		fmt.Fprintf(&b, "\nWorker output:\n%s", summary)
	}
	return b.String()
}
