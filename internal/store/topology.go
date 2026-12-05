package store

import (
	"context"
	"database/sql"
	"fmt"
)

// ConversationNode summarizes one independent Conversation feeding the Work's Main Session.
type ConversationNode struct {
	ID              string `json:"id"`
	Title           string `json:"title,omitempty"`
	MessageCount    int    `json:"message_count"`
	PendingCount    int    `json:"pending_count"`
	ProcessingCount int    `json:"processing_count"`
}

// MainSessionNode captures the logical Main Session, its active Native Binding, and Run usage.
type MainSessionNode struct {
	SessionID      string   `json:"session_id"`
	Harness        string   `json:"harness"`
	Model          string   `json:"model,omitempty"`
	ActiveNativeID string   `json:"active_native_id,omitempty"`
	BindingCount   int      `json:"binding_count"`
	RunCount       int      `json:"run_count"`
	Usage          RunUsage `json:"usage"`
}

// WorkerSessionNode captures one delegated Task's Worker Session, Harness binding, Join edges,
// and observed token consumption.
type WorkerSessionNode struct {
	TaskID            string   `json:"task_id"`
	Title             string   `json:"title"`
	State             string   `json:"state"`
	Harness           string   `json:"harness"`
	Model             string   `json:"model,omitempty"`
	WorkerSessionID   string   `json:"worker_session_id"`
	ActiveNativeID    string   `json:"active_native_id,omitempty"`
	BindingCount      int      `json:"binding_count"`
	CurrentRunID      string   `json:"current_run_id,omitempty"`
	RunCount          int      `json:"run_count"`
	DependsOn         []string `json:"depends_on"`
	NeedsRevalidation bool     `json:"needs_revalidation"`
	CancelRequested   bool     `json:"cancel_requested"`
	ResultSummary     string   `json:"result_summary,omitempty"`
	Usage             RunUsage `json:"usage"`
}

// WorkTopology is a consistent read-only snapshot of Conversations, the logical Main Session,
// shared Work State counts, and delegated cross-Harness Worker Sessions for visualization.
type WorkTopology struct {
	WorkID          string              `json:"work_id"`
	Revision        int64               `json:"revision"`
	ControllerEpoch int64               `json:"controller_epoch"`
	Paused          bool                `json:"paused"`
	MainState       string              `json:"main_state"`
	ConfirmedFacts  int                 `json:"confirmed_facts"`
	CandidateFacts  int                 `json:"candidate_facts"`
	MainSession     MainSessionNode     `json:"main_session"`
	Conversations   []ConversationNode  `json:"conversations"`
	Workers         []WorkerSessionNode `json:"workers"`
}

// WorkTopology reads a consistent snapshot of all Conversations, Main/Worker logical sessions,
// native bindings, Join dependencies, and Run usage for one Work.
func (d *DB) WorkTopology(ctx context.Context, workID string) (WorkTopology, error) {
	tx, err := d.sql.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return WorkTopology{}, fmt.Errorf("store: begin topology read for Work %q: %w", workID, err)
	}
	defer func() { _ = tx.Rollback() }()

	topo := WorkTopology{
		WorkID:        workID,
		MainState:     "idle",
		Conversations: make([]ConversationNode, 0),
		Workers:       make([]WorkerSessionNode, 0),
	}
	var paused int
	if err := tx.QueryRowContext(ctx, `SELECT w.main_session_id, w.main_harness, w.main_model, w.revision, w.controller_epoch, COALESCE(p.paused, 0)
		FROM works w LEFT JOIN work_pause p ON p.work_id = w.id WHERE w.id = ?`, workID).
		Scan(&topo.MainSession.SessionID, &topo.MainSession.Harness, &topo.MainSession.Model, &topo.Revision, &topo.ControllerEpoch, &paused); err != nil {
		return WorkTopology{}, fmt.Errorf("store: topology Work %q: %w", workID, err)
	}
	topo.Paused = paused == 1

	var unknownRuns, activeRuns int
	if err := tx.QueryRowContext(ctx, `SELECT
		COALESCE(SUM(CASE WHEN r.outcome = 'unknown' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN r.outcome IS NULL THEN 1 ELSE 0 END), 0)
		FROM main_runs mr JOIN runs r ON r.id = mr.run_id
		WHERE mr.work_id = ? AND (r.outcome IS NULL OR r.outcome = 'unknown')`, workID).
		Scan(&unknownRuns, &activeRuns); err != nil {
		return WorkTopology{}, fmt.Errorf("store: topology Main state for Work %q: %w", workID, err)
	}
	var processingMailbox int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM mailbox WHERE work_id = ? AND state = 'processing'`, workID).Scan(&processingMailbox); err != nil {
		return WorkTopology{}, fmt.Errorf("store: topology mailbox processing for Work %q: %w", workID, err)
	}
	if unknownRuns > 0 {
		topo.MainState = "blocked_unknown"
	} else if activeRuns > 0 || processingMailbox > 0 {
		topo.MainState = "processing"
	}

	if err := tx.QueryRowContext(ctx, `SELECT
		COALESCE(SUM(CASE WHEN status = 'confirmed' THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN status = 'candidate' THEN 1 ELSE 0 END), 0)
		FROM work_facts WHERE work_id = ?`, workID).
		Scan(&topo.ConfirmedFacts, &topo.CandidateFacts); err != nil {
		return WorkTopology{}, fmt.Errorf("store: topology fact counts for Work %q: %w", workID, err)
	}

	// Main session binding & usage.
	if err := loadSessionBindingAndUsageTx(ctx, tx, topo.MainSession.SessionID,
		&topo.MainSession.ActiveNativeID, &topo.MainSession.BindingCount,
		&topo.MainSession.RunCount, &topo.MainSession.Usage); err != nil {
		return WorkTopology{}, err
	}

	// Conversations (active only in topology view).
	convRows, err := tx.QueryContext(ctx, `SELECT c.id, c.title,
		(SELECT COUNT(*) FROM messages m WHERE m.conversation_id = c.id),
		(SELECT COUNT(*) FROM mailbox b WHERE b.conversation_id = c.id AND b.state = 'pending'),
		(SELECT COUNT(*) FROM mailbox b WHERE b.conversation_id = c.id AND b.state = 'processing')
		FROM conversations c WHERE c.work_id = ? AND c.archived_at IS NULL ORDER BY c.created_at DESC, c.id DESC`, workID)
	if err != nil {
		return WorkTopology{}, fmt.Errorf("store: topology conversations for Work %q: %w", workID, err)
	}
	for convRows.Next() {
		var cn ConversationNode
		if err := convRows.Scan(&cn.ID, &cn.Title, &cn.MessageCount, &cn.PendingCount, &cn.ProcessingCount); err != nil {
			_ = convRows.Close()
			return WorkTopology{}, fmt.Errorf("store: scan topology conversation: %w", err)
		}
		topo.Conversations = append(topo.Conversations, cn)
	}
	if err := convRows.Close(); err != nil {
		return WorkTopology{}, fmt.Errorf("store: close topology conversations: %w", err)
	}
	if err := convRows.Err(); err != nil {
		return WorkTopology{}, fmt.Errorf("store: read topology conversations: %w", err)
	}

	// Worker tasks & sessions.
	taskRows, err := tx.QueryContext(ctx, `SELECT id, title, state, harness, model, worker_session_id,
		COALESCE(current_run_id,''), needs_revalidation, cancel_requested, result_summary
		FROM tasks WHERE work_id = ? ORDER BY created_at ASC, id ASC`, workID)
	if err != nil {
		return WorkTopology{}, fmt.Errorf("store: topology tasks for Work %q: %w", workID, err)
	}
	for taskRows.Next() {
		var wn WorkerSessionNode
		var reval, cancelReq int
		if err := taskRows.Scan(&wn.TaskID, &wn.Title, &wn.State, &wn.Harness, &wn.Model,
			&wn.WorkerSessionID, &wn.CurrentRunID, &reval, &cancelReq, &wn.ResultSummary); err != nil {
			_ = taskRows.Close()
			return WorkTopology{}, fmt.Errorf("store: scan topology worker task: %w", err)
		}
		wn.NeedsRevalidation = reval == 1
		wn.CancelRequested = cancelReq == 1
		wn.DependsOn = make([]string, 0)
		topo.Workers = append(topo.Workers, wn)
	}
	if err := taskRows.Close(); err != nil {
		return WorkTopology{}, fmt.Errorf("store: close topology tasks: %w", err)
	}
	if err := taskRows.Err(); err != nil {
		return WorkTopology{}, fmt.Errorf("store: read topology tasks: %w", err)
	}

	for i := range topo.Workers {
		w := &topo.Workers[i]
		if err := loadSessionBindingAndUsageTx(ctx, tx, w.WorkerSessionID,
			&w.ActiveNativeID, &w.BindingCount, &w.RunCount, &w.Usage); err != nil {
			return WorkTopology{}, err
		}
		depRows, err := tx.QueryContext(ctx, `SELECT depends_on_task_id FROM task_dependencies WHERE task_id = ? ORDER BY depends_on_task_id ASC`, w.TaskID)
		if err != nil {
			return WorkTopology{}, fmt.Errorf("store: topology dependencies for task %q: %w", w.TaskID, err)
		}
		for depRows.Next() {
			var dep string
			if err := depRows.Scan(&dep); err != nil {
				_ = depRows.Close()
				return WorkTopology{}, fmt.Errorf("store: scan topology dependency: %w", err)
			}
			w.DependsOn = append(w.DependsOn, dep)
		}
		if err := depRows.Close(); err != nil {
			return WorkTopology{}, fmt.Errorf("store: close topology dependencies: %w", err)
		}
		if err := depRows.Err(); err != nil {
			return WorkTopology{}, fmt.Errorf("store: read topology dependencies: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return WorkTopology{}, fmt.Errorf("store: commit topology read for Work %q: %w", workID, err)
	}
	return topo, nil
}

func loadSessionBindingAndUsageTx(ctx context.Context, tx *sql.Tx, sessionID string, activeNativeID *string, bindingCount, runCount *int, usage *RunUsage) error {
	var native sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT native_id FROM native_bindings WHERE session_id = ? AND active = 1`, sessionID).Scan(&native)
	if err != nil && err != sql.ErrNoRows {
		return fmt.Errorf("store: topology active binding for session %q: %w", sessionID, err)
	}
	if native.Valid {
		*activeNativeID = native.String
	}
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM native_bindings WHERE session_id = ?`, sessionID).Scan(bindingCount); err != nil {
		return fmt.Errorf("store: topology binding count for session %q: %w", sessionID, err)
	}
	var reportedCount, costCount int
	var totalCost float64
	var lastModel sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT
		COUNT(*),
		COALESCE(SUM(CASE WHEN usage_reported = 1 THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(input_tokens), 0),
		COALESCE(SUM(output_tokens), 0),
		COALESCE(SUM(cache_read_tokens), 0),
		COALESCE(SUM(cache_write_tokens), 0),
		COUNT(cost_usd),
		COALESCE(SUM(cost_usd), 0.0),
		(SELECT model FROM runs WHERE session_id = ? AND model IS NOT NULL AND model != '' ORDER BY started_at DESC LIMIT 1)
		FROM runs WHERE session_id = ?`, sessionID, sessionID).
		Scan(runCount, &reportedCount, &usage.InputTokens, &usage.OutputTokens,
			&usage.CacheReadTokens, &usage.CacheWriteTokens, &costCount, &totalCost, &lastModel); err != nil {
		return fmt.Errorf("store: topology run usage for session %q: %w", sessionID, err)
	}
	usage.Reported = reportedCount > 0
	if costCount > 0 {
		usage.HasCost = true
		usage.CostUSD = totalCost
	}
	if lastModel.Valid {
		usage.Model = lastModel.String
	}
	return nil
}
