package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
)

// DefaultMaxConcurrentWorkers is the per-Work concurrent Worker limit applied when
// Work.MaxConcurrentWorkers is 0 (unset).
const DefaultMaxConcurrentWorkers = 2

// Work is the authority boundary and owns one logical Main session.
type Work struct {
	ID                   string
	MainSessionID        string
	MainHarness          string
	MainModel            string
	WorkerHarnesses      []string
	DelegationMode       string // auto or manual
	MaxConcurrentWorkers int
	WorkingDir           string
	Revision             int64
	ControllerEpoch      int64
	CreatedAt            int64
	ArchivedAt           int64
}

// EffectiveMaxConcurrentWorkers returns the enforced per-Work concurrent Worker limit.
func (w Work) EffectiveMaxConcurrentWorkers() int {
	if w.MaxConcurrentWorkers <= 0 {
		return DefaultMaxConcurrentWorkers
	}
	return w.MaxConcurrentWorkers
}

// Conversation has its own message history and belongs to exactly one Work.
type Conversation struct {
	ID         string
	WorkID     string
	Title      string
	CreatedAt  int64
	ArchivedAt int64
}

// FactProposal is derived from an explicitly marked user statement at the input boundary.
type FactProposal struct {
	Kind   string
	Key    string
	Value  string
	Status string
}

// WorkFact is a versioned, sourced Work state record.
type WorkFact struct {
	Kind              string
	Key               string
	Value             string
	Status            string
	Revision          int64
	SourceMessageID   string
	ConfirmationBasis string
}

// ContextMessage is a prior message from the current Conversation only.
type ContextMessage struct {
	ID                  string
	Role                string
	Body                string
	MailboxResult       string
	MailboxResultDetail string
}

// TaskSummary is the authoritative view of a Work Task supplied to Main before a decision.
type TaskSummary struct {
	ID                string
	Title             string
	Harness           string
	State             string
	NeedsRevalidation bool
	CancelRequested   bool
	DependsOn         []string
	ResultSummary     string
}

// MainContext is a consistent authority snapshot used to compile one Main input.
type MainContext struct {
	WorkID          string
	MainSessionID   string
	Revision        int64
	ControllerEpoch int64
	WorkerHarnesses []string
	DelegationMode  string
	Facts           []WorkFact
	Tasks           []TaskSummary
	History         []ContextMessage
}

// CreateWork creates the Work and its stable logical Main session atomically.
func (d *DB) CreateWork(ctx context.Context, workID, mainSessionID string) error {
	return d.CreateWorkWithHarness(ctx, workID, mainSessionID, "codex", "")
}

// CreateWorkWithHarness selects the Main Harness used for ordinary Conversation messages.
func (d *DB) CreateWorkWithHarness(ctx context.Context, workID, mainSessionID, mainHarness, workingDir string) error {
	if !IsSupportedHarness(mainHarness) {
		return fmt.Errorf("store: unsupported Main harness %q", mainHarness)
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin work %q: %w", workID, err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO work_pause(work_id) VALUES (?)`, workID); err != nil {
		return fmt.Errorf("store: initialize pause state for work %q: %w", workID, err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO sessions(id, work_id, role, created_at) VALUES (?,?,'main',?)`, mainSessionID, workID, nowMS()); err != nil {
		return fmt.Errorf("store: create Main session for work %q: %w", workID, err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO works(id, main_session_id, main_harness, working_dir, created_at) VALUES (?,?,?,?,?)`, workID, mainSessionID, mainHarness, workingDir, nowMS()); err != nil {
		return fmt.Errorf("store: create work %q: %w", workID, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit work %q: %w", workID, err)
	}
	return nil
}

// Work returns one persisted Work and its stable Main session identity.
func (d *DB) Work(ctx context.Context, workID string) (Work, error) {
	var w Work
	var rawWorkers string
	err := d.sql.QueryRowContext(ctx, `SELECT id, main_session_id, main_harness, main_model, worker_harnesses, delegation_mode, max_concurrent_workers, working_dir, revision, controller_epoch, created_at, COALESCE(archived_at, 0) FROM works WHERE id = ?`, workID).
		Scan(&w.ID, &w.MainSessionID, &w.MainHarness, &w.MainModel, &rawWorkers, &w.DelegationMode, &w.MaxConcurrentWorkers, &w.WorkingDir, &w.Revision, &w.ControllerEpoch, &w.CreatedAt, &w.ArchivedAt)
	if err != nil {
		return Work{}, fmt.Errorf("store: work %q: %w", workID, err)
	}
	w.WorkerHarnesses = parseWorkerHarnesses(rawWorkers)
	return w, nil
}

// Works lists all active (non-archived) persisted Works in creation order.
func (d *DB) Works(ctx context.Context) ([]Work, error) {
	return d.WorksList(ctx, false)
}

// WorksList lists persisted Works, optionally including archived Works.
func (d *DB) WorksList(ctx context.Context, includeArchived bool) ([]Work, error) {
	query := `SELECT id, main_session_id, main_harness, main_model, worker_harnesses, delegation_mode, max_concurrent_workers, working_dir, revision, controller_epoch, created_at, COALESCE(archived_at, 0) FROM works`
	if !includeArchived {
		query += ` WHERE archived_at IS NULL`
	}
	query += ` ORDER BY CASE WHEN archived_at IS NULL THEN 0 ELSE 1 END, created_at ASC, id ASC`
	rows, err := d.sql.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("store: list works: %w", err)
	}
	defer rows.Close()
	out := make([]Work, 0)
	for rows.Next() {
		var w Work
		var rawWorkers string
		if err := rows.Scan(&w.ID, &w.MainSessionID, &w.MainHarness, &w.MainModel, &rawWorkers, &w.DelegationMode, &w.MaxConcurrentWorkers, &w.WorkingDir, &w.Revision, &w.ControllerEpoch, &w.CreatedAt, &w.ArchivedAt); err != nil {
			return nil, fmt.Errorf("store: scan work: %w", err)
		}
		w.WorkerHarnesses = parseWorkerHarnesses(rawWorkers)
		out = append(out, w)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: list works: %w", err)
	}
	return out, nil
}

// ConversationsForWork lists all active (non-archived) independent Conversations belonging to one Work.
func (d *DB) ConversationsForWork(ctx context.Context, workID string) ([]Conversation, error) {
	return d.ConversationsForWorkList(ctx, workID, false)
}

// ConversationsForWorkList lists Conversations for one Work, optionally including archived ones.
func (d *DB) ConversationsForWorkList(ctx context.Context, workID string, includeArchived bool) ([]Conversation, error) {
	query := `SELECT id, work_id, title, created_at, COALESCE(archived_at, 0) FROM conversations WHERE work_id = ?`
	if !includeArchived {
		query += ` AND archived_at IS NULL`
	}
	query += ` ORDER BY CASE WHEN archived_at IS NULL THEN 0 ELSE 1 END, created_at DESC, id DESC`
	rows, err := d.sql.QueryContext(ctx, query, workID)
	if err != nil {
		return nil, fmt.Errorf("store: list conversations for Work %q: %w", workID, err)
	}
	defer rows.Close()
	out := make([]Conversation, 0)
	for rows.Next() {
		var c Conversation
		if err := rows.Scan(&c.ID, &c.WorkID, &c.Title, &c.CreatedAt, &c.ArchivedAt); err != nil {
			return nil, fmt.Errorf("store: scan conversation: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: list conversations for Work %q: %w", workID, err)
	}
	return out, nil
}

// CreateConversation creates a new independent message history inside a Work.
func (d *DB) CreateConversation(ctx context.Context, id, workID string) error {
	if _, err := d.sql.ExecContext(ctx, `INSERT INTO conversations(id, work_id, title, created_at) VALUES (?,?,'',?)`, id, workID, nowMS()); err != nil {
		return fmt.Errorf("store: create Conversation %q in Work %q: %w", id, workID, err)
	}
	return nil
}

// Conversation returns one Conversation and its Work owner.
func (d *DB) Conversation(ctx context.Context, id string) (Conversation, error) {
	var c Conversation
	err := d.sql.QueryRowContext(ctx, `SELECT id, work_id, title, created_at, COALESCE(archived_at, 0) FROM conversations WHERE id = ?`, id).
		Scan(&c.ID, &c.WorkID, &c.Title, &c.CreatedAt, &c.ArchivedAt)
	if err != nil {
		return Conversation{}, fmt.Errorf("store: Conversation %q: %w", id, err)
	}
	return c, nil
}

// MainContext reads confirmed shared facts and a bounded history from this Conversation in
// one SQLite read transaction. Messages from other Conversations are never included.
func (d *DB) MainContext(ctx context.Context, workID, conversationID string, beforeSequence int64) (MainContext, error) {
	tx, err := d.sql.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return MainContext{}, fmt.Errorf("store: begin Main context read: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var c MainContext
	var rawWorkers string
	err = tx.QueryRowContext(ctx, `SELECT id, main_session_id, revision, controller_epoch, worker_harnesses, delegation_mode FROM works WHERE id = ?`, workID).
		Scan(&c.WorkID, &c.MainSessionID, &c.Revision, &c.ControllerEpoch, &rawWorkers, &c.DelegationMode)
	if err != nil {
		return MainContext{}, fmt.Errorf("store: Main context Work %q: %w", workID, err)
	}
	c.WorkerHarnesses = parseWorkerHarnesses(rawWorkers)
	rows, err := tx.QueryContext(ctx, `SELECT kind, fact_key, value, status, revision, source_message_id, confirmation_basis
		FROM work_facts WHERE work_id = ? AND status IN ('confirmed','candidate')
		ORDER BY kind, fact_key, revision`, workID)
	if err != nil {
		return MainContext{}, fmt.Errorf("store: read Work facts for %q: %w", workID, err)
	}
	for rows.Next() {
		var f WorkFact
		if err := rows.Scan(&f.Kind, &f.Key, &f.Value, &f.Status, &f.Revision, &f.SourceMessageID, &f.ConfirmationBasis); err != nil {
			_ = rows.Close()
			return MainContext{}, fmt.Errorf("store: scan Work fact: %w", err)
		}
		c.Facts = append(c.Facts, f)
	}
	if err := rows.Close(); err != nil {
		return MainContext{}, fmt.Errorf("store: close Work facts: %w", err)
	}
	if err := rows.Err(); err != nil {
		return MainContext{}, fmt.Errorf("store: read Work facts: %w", err)
	}
	taskRows, err := tx.QueryContext(ctx, `SELECT id, title, harness, state, needs_revalidation, cancel_requested, result_summary
		FROM tasks WHERE work_id = ? ORDER BY created_at ASC, id ASC`, workID)
	if err != nil {
		return MainContext{}, fmt.Errorf("store: read Work tasks for %q: %w", workID, err)
	}
	for taskRows.Next() {
		var ts TaskSummary
		var needsReval, cancelReq int
		if err := taskRows.Scan(&ts.ID, &ts.Title, &ts.Harness, &ts.State, &needsReval, &cancelReq, &ts.ResultSummary); err != nil {
			_ = taskRows.Close()
			return MainContext{}, fmt.Errorf("store: scan Work task: %w", err)
		}
		ts.NeedsRevalidation = needsReval == 1
		ts.CancelRequested = cancelReq == 1
		c.Tasks = append(c.Tasks, ts)
	}
	if err := taskRows.Close(); err != nil {
		return MainContext{}, fmt.Errorf("store: close Work tasks: %w", err)
	}
	if err := taskRows.Err(); err != nil {
		return MainContext{}, fmt.Errorf("store: read Work tasks: %w", err)
	}
	for i := range c.Tasks {
		depRows, err := tx.QueryContext(ctx, `SELECT depends_on_task_id FROM task_dependencies WHERE task_id = ? ORDER BY depends_on_task_id ASC`, c.Tasks[i].ID)
		if err != nil {
			return MainContext{}, fmt.Errorf("store: read dependencies for task %q: %w", c.Tasks[i].ID, err)
		}
		for depRows.Next() {
			var dep string
			if err := depRows.Scan(&dep); err != nil {
				_ = depRows.Close()
				return MainContext{}, fmt.Errorf("store: scan dependency for task %q: %w", c.Tasks[i].ID, err)
			}
			c.Tasks[i].DependsOn = append(c.Tasks[i].DependsOn, dep)
		}
		if err := depRows.Close(); err != nil {
			return MainContext{}, fmt.Errorf("store: close dependencies for task %q: %w", c.Tasks[i].ID, err)
		}
		if err := depRows.Err(); err != nil {
			return MainContext{}, fmt.Errorf("store: read dependencies for task %q: %w", c.Tasks[i].ID, err)
		}
	}
	if beforeSequence > 0 {
		rows, err = tx.QueryContext(ctx, `SELECT m.id, m.role, m.body, COALESCE(b.result,''), COALESCE(b.result_detail,'')
			FROM messages m JOIN mailbox b ON b.message_id = CASE WHEN m.role = 'user' THEN m.id ELSE m.reply_to END
			WHERE m.conversation_id = ? AND b.sequence < ?
			ORDER BY b.sequence DESC, CASE m.role WHEN 'assistant' THEN 1 ELSE 0 END DESC LIMIT 12`, conversationID, beforeSequence)
		if err != nil {
			return MainContext{}, fmt.Errorf("store: read Conversation history %q: %w", conversationID, err)
		}
		var reverse []ContextMessage
		for rows.Next() {
			var m ContextMessage
			if err := rows.Scan(&m.ID, &m.Role, &m.Body, &m.MailboxResult, &m.MailboxResultDetail); err != nil {
				_ = rows.Close()
				return MainContext{}, fmt.Errorf("store: scan Conversation history: %w", err)
			}
			reverse = append(reverse, m)
		}
		if err := rows.Close(); err != nil {
			return MainContext{}, fmt.Errorf("store: close Conversation history: %w", err)
		}
		if err := rows.Err(); err != nil {
			return MainContext{}, fmt.Errorf("store: read Conversation history: %w", err)
		}
		for i := len(reverse) - 1; i >= 0; i-- {
			c.History = append(c.History, reverse[i])
		}
	}
	if err := tx.Commit(); err != nil {
		return MainContext{}, fmt.Errorf("store: commit Main context read: %w", err)
	}
	return c, nil
}

// WorkFacts lists the current confirmed and candidate records without conversation history.
func (d *DB) WorkFacts(ctx context.Context, workID string) ([]WorkFact, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT kind, fact_key, value, status, revision, source_message_id, confirmation_basis
		FROM work_facts WHERE work_id = ? AND status IN ('confirmed','candidate')
		ORDER BY kind, fact_key, revision`, workID)
	if err != nil {
		return nil, fmt.Errorf("store: list Work facts %q: %w", workID, err)
	}
	defer rows.Close()
	var facts []WorkFact
	for rows.Next() {
		var f WorkFact
		if err := rows.Scan(&f.Kind, &f.Key, &f.Value, &f.Status, &f.Revision, &f.SourceMessageID, &f.ConfirmationBasis); err != nil {
			return nil, fmt.Errorf("store: scan Work fact: %w", err)
		}
		facts = append(facts, f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: list Work facts: %w", err)
	}
	return facts, nil
}

// WorkFactVersions lists every current and superseded version for one Work.
func (d *DB) WorkFactVersions(ctx context.Context, workID string) ([]WorkFact, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT kind, fact_key, value, status, revision, source_message_id, confirmation_basis
		FROM work_facts WHERE work_id = ? ORDER BY kind, fact_key, revision`, workID)
	if err != nil {
		return nil, fmt.Errorf("store: list Work fact versions %q: %w", workID, err)
	}
	defer rows.Close()
	var facts []WorkFact
	for rows.Next() {
		var fact WorkFact
		if err := rows.Scan(&fact.Kind, &fact.Key, &fact.Value, &fact.Status, &fact.Revision, &fact.SourceMessageID, &fact.ConfirmationBasis); err != nil {
			return nil, fmt.Errorf("store: scan Work fact version: %w", err)
		}
		facts = append(facts, fact)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: list Work fact versions: %w", err)
	}
	return facts, nil
}

// WorkFactHistory returns every version of one fact, including superseded values.
func (d *DB) WorkFactHistory(ctx context.Context, workID, kind, key string) ([]WorkFact, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT kind, fact_key, value, status, revision, source_message_id, confirmation_basis
		FROM work_facts WHERE work_id = ? AND kind = ? AND fact_key = ? ORDER BY revision`, workID, kind, key)
	if err != nil {
		return nil, fmt.Errorf("store: read Work fact history %q/%q: %w", kind, key, err)
	}
	defer rows.Close()
	var history []WorkFact
	for rows.Next() {
		var fact WorkFact
		if err := rows.Scan(&fact.Kind, &fact.Key, &fact.Value, &fact.Status, &fact.Revision, &fact.SourceMessageID, &fact.ConfirmationBasis); err != nil {
			return nil, fmt.Errorf("store: scan Work fact history: %w", err)
		}
		history = append(history, fact)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: read Work fact history: %w", err)
	}
	return history, nil
}

// ConversationMessages returns one Conversation's messages in submission order, including
// the mailbox state of each user input.
func (d *DB) ConversationMessages(ctx context.Context, conversationID string) ([]Message, error) {
	return d.messageWindow(ctx, conversationID, "", 0)
}

// MessagePage returns up to limit messages immediately preceding beforeID.
// An empty anchor starts at the newest message. Preserve mailbox order even
// when a late assistant reply is inserted before a newer user input.
func (d *DB) MessagePage(ctx context.Context, conversationID, beforeID string, limit int) ([]Message, bool, error) {
	if limit < 1 || limit > 500 {
		return nil, false, fmt.Errorf("store: message page limit must be in [1,500]")
	}
	messages, err := d.messageWindow(ctx, conversationID, beforeID, limit+1)
	if err != nil {
		return nil, false, err
	}
	if len(messages) > limit {
		return messages[1:], true, nil
	}
	return messages, false, nil
}

func (d *DB) messageWindow(ctx context.Context, conversationID, beforeID string, limit int) ([]Message, error) {
	const source = ` FROM messages m LEFT JOIN mailbox b ON b.message_id = CASE WHEN m.role = 'user' THEN m.id ELSE m.reply_to END
		WHERE m.conversation_id = ?`
	const order = `COALESCE(b.sequence, 0), CASE m.role WHEN 'assistant' THEN 1 ELSE 0 END, m.id`
	query := `SELECT m.id, m.work_id, m.conversation_id, m.role, m.source_kind, m.body,
		COALESCE(m.reply_to,''), m.created_at, COALESCE(b.state,'completed'), COALESCE(b.result,''), COALESCE(b.result_detail,'')` + source
	args := []any{conversationID}
	if beforeID != "" {
		query += " AND (" + order + ") < (SELECT " + order + source + " AND m.id = ?)"
		args = append(args, conversationID, beforeID)
	}
	if limit > 0 {
		query += ` ORDER BY COALESCE(b.sequence, 0) DESC, CASE m.role WHEN 'assistant' THEN 1 ELSE 0 END DESC, m.id DESC LIMIT ?`
		args = append(args, limit)
	} else {
		query += " ORDER BY " + order
	}
	rows, err := d.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: list messages for Conversation %q: %w", conversationID, err)
	}
	defer rows.Close()
	var messages []Message
	for rows.Next() {
		var m Message
		if err := rows.Scan(&m.ID, &m.WorkID, &m.ConversationID, &m.Role, &m.SourceKind, &m.Body, &m.ReplyTo, &m.CreatedAt,
			&m.MailboxState, &m.MailboxResult, &m.MailboxResultDetail); err != nil {
			return nil, fmt.Errorf("store: scan Conversation message: %w", err)
		}
		messages = append(messages, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: list Conversation messages: %w", err)
	}
	if limit > 0 {
		slices.Reverse(messages)
	}
	return messages, nil
}

// Message is a persisted Conversation message with its source input's Mailbox conclusion.
type Message struct {
	ID                  string
	WorkID              string
	ConversationID      string
	Role                string
	SourceKind          string
	Body                string
	ReplyTo             string
	CreatedAt           int64
	MailboxState        string
	MailboxResult       string
	MailboxResultDetail string
}

// MainRun is the causal association between one accepted input and one runner Run.
type MainRun struct {
	RunID           string
	OpID            string
	Dispatch        string
	WorkID          string
	ConversationID  string
	MailboxSequence int64
	SourceMessageID string
	InputSnapshot   string
	ContextRevision int64
	ControllerEpoch int64
	OutputMessageID string
	StartedAt       int64
	EndedAt         sql.NullInt64
	Outcome         sql.NullString
}

// MainRunForMessage returns the Main Run associated with a source Message, if one exists.
func (d *DB) MainRunForMessage(ctx context.Context, messageID string) (MainRun, bool, error) {
	var r MainRun
	err := d.sql.QueryRowContext(ctx, `SELECT mr.run_id, r.op_id, r.dispatch, mr.work_id, mr.conversation_id, mr.mailbox_sequence,
		mr.source_message_id, mr.input_snapshot, mr.context_revision, mr.controller_epoch,
		COALESCE(mr.output_message_id,''), mr.started_at, r.ended_at, r.outcome
		FROM main_runs mr JOIN runs r ON r.id = mr.run_id WHERE mr.source_message_id = ?`, messageID).
		Scan(&r.RunID, &r.OpID, &r.Dispatch, &r.WorkID, &r.ConversationID, &r.MailboxSequence, &r.SourceMessageID,
			&r.InputSnapshot, &r.ContextRevision, &r.ControllerEpoch, &r.OutputMessageID,
			&r.StartedAt, &r.EndedAt, &r.Outcome)
	if errors.Is(err, sql.ErrNoRows) {
		return MainRun{}, false, nil
	}
	if err != nil {
		return MainRun{}, false, fmt.Errorf("store: Main Run for message %q: %w", messageID, err)
	}
	return r, true, nil
}

// UnresolvedMainRuns returns Main executions that still require observation or reconciliation.
func (d *DB) UnresolvedMainRuns(ctx context.Context, workID string) ([]MainRun, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT mr.run_id, r.op_id, r.dispatch, mr.work_id, mr.conversation_id,
		mr.mailbox_sequence, mr.source_message_id, mr.input_snapshot, mr.context_revision, mr.controller_epoch,
		COALESCE(mr.output_message_id,''), mr.started_at, r.ended_at, r.outcome
		FROM main_runs mr JOIN runs r ON r.id = mr.run_id
		WHERE mr.work_id = ? AND (r.outcome IS NULL OR r.outcome = 'unknown') ORDER BY mr.started_at, mr.run_id`, workID)
	if err != nil {
		return nil, fmt.Errorf("store: list unresolved Main Runs for Work %q: %w", workID, err)
	}
	defer rows.Close()
	var runs []MainRun
	for rows.Next() {
		var run MainRun
		if err := rows.Scan(&run.RunID, &run.OpID, &run.Dispatch, &run.WorkID, &run.ConversationID,
			&run.MailboxSequence, &run.SourceMessageID, &run.InputSnapshot, &run.ContextRevision,
			&run.ControllerEpoch, &run.OutputMessageID, &run.StartedAt, &run.EndedAt, &run.Outcome); err != nil {
			return nil, fmt.Errorf("store: scan unresolved Main Run: %w", err)
		}
		runs = append(runs, run)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: read unresolved Main Runs: %w", err)
	}
	return runs, nil
}
