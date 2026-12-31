package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

// WorkEvent is one durable, cursor-ordered fact emitted atomically with a Work state transition.
type WorkEvent struct {
	Cursor         int64  `json:"cursor"`
	WorkID         string `json:"work_id"`
	ConversationID string `json:"conversation_id,omitempty"`
	TaskID         string `json:"task_id,omitempty"`
	RunID          string `json:"run_id,omitempty"`
	EventType      string `json:"event_type"`
	Payload        string `json:"payload"`
	CreatedAt      int64  `json:"created_at"`
}

// QueueItem describes one queued or actively processing Mailbox input for Fast Path inspection.
type QueueItem struct {
	Sequence       int64  `json:"sequence"`
	ConversationID string `json:"conversation_id"`
	MessageID      string `json:"message_id"`
	OpID           string `json:"op_id"`
	Harness        string `json:"harness"`
	State          string `json:"state"`
	AcceptedAt     int64  `json:"accepted_at"`
	StartedAt      int64  `json:"started_at,omitempty"`
	RunID          string `json:"run_id,omitempty"`
	Dispatch       string `json:"dispatch,omitempty"`
}

// WorkQueueStatus is a consistent Fast Path snapshot of Main activity, queue depth, pause state,
// and Task counts for one Work.
type WorkQueueStatus struct {
	WorkID               string         `json:"work_id"`
	Revision             int64          `json:"revision"`
	ControllerEpoch      int64          `json:"controller_epoch"`
	MainHarness          string         `json:"main_harness"`
	Paused               bool           `json:"paused"`
	MaxConcurrentWorkers int            `json:"max_concurrent_workers"`
	MainState            string         `json:"main_state"` // idle, processing, blocked_unknown
	PendingCount         int            `json:"pending_count"`
	UnresolvedRunCount   int            `json:"unresolved_run_count"`
	ActiveItem           *QueueItem     `json:"active_item,omitempty"`
	PendingItems         []QueueItem    `json:"pending_items"`
	TaskCounts           map[string]int `json:"task_counts"`
}

func appendWorkEventTx(ctx context.Context, tx *sql.Tx, workID, conversationID, taskID, runID, eventType string, payload any) error {
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM works WHERE id = ?)`, workID).Scan(&exists); err != nil {
		return fmt.Errorf("store: check Work %q before emitting event %q: %w", workID, eventType, err)
	}
	if exists == 0 {
		return nil
	}
	encoded := "{}"
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("store: encode event payload %q: %w", eventType, err)
		}
		encoded = string(raw)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO work_events(work_id, conversation_id, task_id, run_id, event_type, payload, created_at)
		VALUES (?,?,?,?,?,?,?)`, workID, conversationID, taskID, runID, eventType, encoded, nowMS()); err != nil {
		return fmt.Errorf("store: append event %q for Work %q: %w", eventType, workID, err)
	}
	return nil
}

// WorkEvents returns persistent Work events strictly after afterCursor in ascending cursor order.
func (d *DB) WorkEvents(ctx context.Context, workID string, afterCursor int64, limit int) ([]WorkEvent, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := d.sql.QueryContext(ctx, `SELECT cursor, work_id, conversation_id, task_id, run_id, event_type, payload, created_at
		FROM work_events WHERE work_id = ? AND cursor > ? ORDER BY cursor ASC LIMIT ?`, workID, afterCursor, limit)
	if err != nil {
		return nil, fmt.Errorf("store: list events for Work %q: %w", workID, err)
	}
	defer rows.Close()
	events := make([]WorkEvent, 0)
	for rows.Next() {
		var e WorkEvent
		if err := rows.Scan(&e.Cursor, &e.WorkID, &e.ConversationID, &e.TaskID, &e.RunID, &e.EventType, &e.Payload, &e.CreatedAt); err != nil {
			return nil, fmt.Errorf("store: scan event for Work %q: %w", workID, err)
		}
		events = append(events, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: list events for Work %q: %w", workID, err)
	}
	return events, nil
}

// WorkQueueStatus returns a consistent read-only Fast Path view of Main activity, queued inputs,
// pause state, unresolved Runs, and Task state counts for one Work.
func (d *DB) WorkQueueStatus(ctx context.Context, workID string) (WorkQueueStatus, error) {
	tx, err := d.sql.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return WorkQueueStatus{}, fmt.Errorf("store: begin queue status read for Work %q: %w", workID, err)
	}
	defer func() { _ = tx.Rollback() }()

	status := WorkQueueStatus{
		WorkID:       workID,
		MainState:    "idle",
		PendingItems: make([]QueueItem, 0),
		TaskCounts:   make(map[string]int),
	}
	var paused, maxWorkers int
	if err := tx.QueryRowContext(ctx, `SELECT w.revision, w.controller_epoch, w.main_harness, w.max_concurrent_workers, COALESCE(p.paused, 0)
		FROM works w LEFT JOIN work_pause p ON p.work_id = w.id WHERE w.id = ?`, workID).
		Scan(&status.Revision, &status.ControllerEpoch, &status.MainHarness, &maxWorkers, &paused); err != nil {
		return WorkQueueStatus{}, fmt.Errorf("store: read Work %q status: %w", workID, err)
	}
	status.Paused = paused == 1
	if maxWorkers <= 0 {
		maxWorkers = DefaultMaxConcurrentWorkers
	}
	status.MaxConcurrentWorkers = maxWorkers

	var unknownRuns, inFlightRuns int
	if err := tx.QueryRowContext(ctx, `SELECT
		COALESCE(SUM(CASE WHEN r.outcome = 'unknown' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN r.outcome IS NULL THEN 1 ELSE 0 END), 0)
		FROM main_runs mr JOIN runs r ON r.id = mr.run_id
		WHERE mr.work_id = ? AND (r.outcome IS NULL OR r.outcome = 'unknown')`, workID).
		Scan(&unknownRuns, &inFlightRuns); err != nil {
		return WorkQueueStatus{}, fmt.Errorf("store: inspect unresolved Main Runs for Work %q: %w", workID, err)
	}
	status.UnresolvedRunCount = unknownRuns + inFlightRuns

	rows, err := tx.QueryContext(ctx, `SELECT b.sequence, b.conversation_id, b.message_id, b.op_id, b.harness, b.state,
		b.accepted_at, COALESCE(b.started_at, 0), COALESCE(mr.run_id, ''), COALESCE(r.dispatch, '')
		FROM mailbox b
		LEFT JOIN main_runs mr ON mr.mailbox_sequence = b.sequence
		LEFT JOIN runs r ON r.id = mr.run_id
		WHERE b.work_id = ? AND b.state IN ('processing', 'pending')
		ORDER BY b.sequence ASC`, workID)
	if err != nil {
		return WorkQueueStatus{}, fmt.Errorf("store: inspect Mailbox queue for Work %q: %w", workID, err)
	}
	for rows.Next() {
		var item QueueItem
		if err := rows.Scan(&item.Sequence, &item.ConversationID, &item.MessageID, &item.OpID, &item.Harness, &item.State,
			&item.AcceptedAt, &item.StartedAt, &item.RunID, &item.Dispatch); err != nil {
			_ = rows.Close()
			return WorkQueueStatus{}, fmt.Errorf("store: scan queue item for Work %q: %w", workID, err)
		}
		if item.State == "processing" {
			copied := item
			status.ActiveItem = &copied
		} else {
			status.PendingItems = append(status.PendingItems, item)
		}
	}
	if err := rows.Close(); err != nil {
		return WorkQueueStatus{}, fmt.Errorf("store: close queue rows for Work %q: %w", workID, err)
	}
	if err := rows.Err(); err != nil {
		return WorkQueueStatus{}, fmt.Errorf("store: read queue rows for Work %q: %w", workID, err)
	}
	status.PendingCount = len(status.PendingItems)

	if unknownRuns > 0 {
		status.MainState = "blocked_unknown"
	} else if status.ActiveItem != nil || inFlightRuns > 0 {
		status.MainState = "processing"
	}

	taskRows, err := tx.QueryContext(ctx, `SELECT state, COUNT(*) FROM tasks WHERE work_id = ? GROUP BY state`, workID)
	if err != nil {
		return WorkQueueStatus{}, fmt.Errorf("store: count tasks for Work %q: %w", workID, err)
	}
	for taskRows.Next() {
		var state string
		var count int
		if err := taskRows.Scan(&state, &count); err != nil {
			_ = taskRows.Close()
			return WorkQueueStatus{}, fmt.Errorf("store: scan task count for Work %q: %w", workID, err)
		}
		status.TaskCounts[state] = count
	}
	if err := taskRows.Close(); err != nil {
		return WorkQueueStatus{}, fmt.Errorf("store: close task counts for Work %q: %w", workID, err)
	}
	if err := taskRows.Err(); err != nil {
		return WorkQueueStatus{}, fmt.Errorf("store: read task counts for Work %q: %w", workID, err)
	}

	if err := tx.Commit(); err != nil {
		return WorkQueueStatus{}, fmt.Errorf("store: commit queue status read for Work %q: %w", workID, err)
	}
	return status, nil
}

// EventHead fixes a replay boundary before a reader starts paging.
func (d *DB) EventHead(ctx context.Context, workID string) (int64, error) {
	var last int64
	err := d.sql.QueryRowContext(ctx, `SELECT COALESCE((SELECT MAX(cursor) FROM work_events WHERE work_id=works.id),0) FROM works WHERE id=?`, workID).Scan(&last)
	if err != nil {
		return 0, fmt.Errorf("store: read event head of %q: %w", workID, err)
	}
	return last, nil
}
