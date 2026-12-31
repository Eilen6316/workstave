// Package runner creates and resumes native sessions while persisting observed outcomes.
package runner

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Eilen6316/workstave/internal/outcome"
	"github.com/Eilen6316/workstave/internal/procgroup"
	"github.com/Eilen6316/workstave/internal/redact"
	"github.com/Eilen6316/workstave/internal/store"
)

// ActivityEvent describes one redacted, ephemeral execution step observed from a Harness
// stream (such as a tool invocation, command output, or reasoning note) for live console viewing.
type ActivityEvent struct {
	Kind    string // tool_start, tool_end, thinking, status, error
	Summary string
	Detail  string
}

// ExecutionToken identifies the durable authorization for one Worker attempt.
// It carries no secret. A remote executor must additionally fence its own leases.
type ExecutionToken struct {
	WorkID     string
	TaskID     string
	RunID      string
	OpID       string
	IntentHash string
}

// Request is one prompt for one native session.
type Request struct {
	// Worker is zero for Main and direct session calls.
	Worker   ExecutionToken
	Dir      string
	NativeID string
	Model    string // optional explicit model override; empty uses adapter/user config default
	Prompt   string
	Resume   bool
	// OutputSchema is an optional JSON Schema for a structured final answer. Each adapter passes
	// it through the corresponding Harness CLI option when available.
	OutputSchema string
	// AppendSystemPrompt, when non-empty, is appended to the active system prompt. Only Claude
	// Code and Pi support this; other adapters ignore it.
	AppendSystemPrompt string
	// OnProcess records the launched OS process before its first acknowledgement is read.
	OnProcess func(int)
	// OnTextDelta, when set, receives ephemeral incremental assistant text chunks as they arrive.
	// Callers must treat streamed chunks as partial until a terminal outcome is persisted (C4.4).
	OnTextDelta func(string)
	// OnActivity, when set, receives redacted ephemeral tool/command/reasoning events.
	OnActivity func(ActivityEvent)
}

// Execution contains the terminal outcome, final assistant text, and optional Harness usage.
type Execution struct {
	Outcome outcome.Outcome
	Text    string
	Usage   store.RunUsage
}

// Executor consumes a request after its dispatch authorization was persisted.
type Executor interface {
	Execute(ctx context.Context, req Request, onAcknowledged func(id string)) (Execution, error)
}

// Harness is the execution surface needed by create and resume.
type Harness interface {
	Name() string
	NewNativeID() string
	Executor
}

// Params identifies one first run. OpID is the stable operation identity of this request.
type Params struct {
	SessionID string
	RunID     string
	OpID      string
	Dir       string
	Prompt    string
}

// ResumeParams identifies a new run on an existing native session.
type ResumeParams struct {
	SessionID string
	RunID     string
	OpID      string
	Prompt    string
}

// MainParams associates a queued Conversation input with the Work's logical Main Run.
type MainParams struct {
	WorkID          string
	ConversationID  string
	MailboxSequence int64
	MessageID       string
	ReplyID         string
	RunID           string
	OpID            string
	WorkingDir      string
	Model           string
	InputSnapshot   string
	ContextRevision int64
	Prompt          string
	OutputSchema    string
	// AppendSystemPrompt, when non-empty, is forwarded to the Request so the Claude adapter can
	// pass it to --append-system-prompt. Other adapters ignore it.
	AppendSystemPrompt     string
	OnTextDelta            func(string)
	OnActivity             func(ActivityEvent)
	DecodeReply            func(string) (store.MainCompletion, error)
	CrossHarnessExperiment bool
}

// Create binds a session to a Harness, records a Run, executes it and returns its outcome.
func Create(ctx context.Context, db *store.DB, h Harness, p Params) (outcome.Outcome, error) {
	execution, err := CreateWithOutput(ctx, db, h, p)
	return execution.Outcome, err
}

// CreateWithOutput is Create with the final assistant text observed on the Harness stream.
func CreateWithOutput(ctx context.Context, db *store.DB, h Harness, p Params) (Execution, error) {
	nativeID := h.NewNativeID()
	intentHash, err := intentFingerprint("create", p.SessionID, h.Name(), p.Dir, p.Prompt)
	if err != nil {
		return Execution{}, err
	}
	bindingID, run, created, err := db.BeginFirstRun(ctx, p.RunID, p.SessionID, h.Name(), p.Dir, nativeID, p.OpID, intentHash)
	if err != nil {
		return Execution{}, err
	}
	if !created {
		if run.Dispatch != store.DispatchPending || run.Outcome.Valid {
			return Execution{}, fmt.Errorf("runner: op %q already has a dispatched or finished run %q; not launching again", p.OpID, run.ID)
		}
		binding, err := db.ActiveBinding(ctx, p.SessionID)
		if err != nil {
			return Execution{}, err
		}
		if !run.BindingID.Valid || binding.ID != run.BindingID.Int64 || binding.Harness != h.Name() {
			return Execution{}, fmt.Errorf("runner: pending op %q no longer owns the active binding", p.OpID)
		}
		bindingID = binding.ID
		nativeID = binding.NativeID
	}
	if err := db.AuthorizeDispatch(ctx, run.ID); err != nil {
		return Execution{}, err
	}
	return executeAuthorized(ctx, db, h, bindingID, run.ID, Request{Dir: p.Dir, NativeID: nativeID, Prompt: p.Prompt})
}

// Resume starts a new Run on the active native binding of the same logical session.
func Resume(ctx context.Context, db *store.DB, h Harness, p ResumeParams) (outcome.Outcome, error) {
	execution, err := ResumeWithOutput(ctx, db, h, p)
	return execution.Outcome, err
}

// ResumeWithOutput is Resume with the final assistant text observed on the Harness stream.
func ResumeWithOutput(ctx context.Context, db *store.DB, h Harness, p ResumeParams) (Execution, error) {
	binding, err := db.ActiveBinding(ctx, p.SessionID)
	if err != nil {
		return Execution{}, err
	}
	if binding.Harness != h.Name() {
		return Execution{}, fmt.Errorf("runner: session %q is bound to %q, not %q", p.SessionID, binding.Harness, h.Name())
	}
	if binding.NativeID == "" {
		return Execution{}, fmt.Errorf("runner: session %q has no recorded native id; cannot resume", p.SessionID)
	}
	intentHash, err := intentFingerprint("resume", p.SessionID, h.Name(), fmt.Sprint(binding.ID), binding.NativeID, binding.WorkingDir, p.Prompt)
	if err != nil {
		return Execution{}, err
	}
	run, created, err := db.BeginRun(ctx, p.RunID, p.SessionID, binding.ID, p.OpID, intentHash)
	if err != nil {
		return Execution{}, err
	}
	if !created && (run.Dispatch != store.DispatchPending || run.Outcome.Valid) {
		return Execution{}, fmt.Errorf("runner: op %q already has a dispatched or finished run %q; not launching again", p.OpID, run.ID)
	}
	if err := db.AuthorizeDispatch(ctx, run.ID); err != nil {
		return Execution{}, err
	}
	return executeAuthorized(ctx, db, h, binding.ID, run.ID, Request{
		Dir: binding.WorkingDir, NativeID: binding.NativeID, Prompt: p.Prompt, Resume: true,
	})
}

// ProcessMainMessage atomically authorizes a Mailbox input, runs it on the Work's logical
// Main session, and finalizes the Run, reply and Mailbox record in one completion transaction.
func ProcessMainMessage(ctx context.Context, db *store.DB, h Harness, p MainParams) (Execution, error) {
	work, err := db.Work(ctx, p.WorkID)
	if err != nil {
		return Execution{}, err
	}
	binding, err := db.ActiveBinding(ctx, work.MainSessionID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Execution{}, err
	}
	start := store.MainRunStart{
		RunID: p.RunID, OpID: p.OpID, WorkID: p.WorkID, MainSessionID: work.MainSessionID,
		ConversationID: p.ConversationID, MailboxSequence: p.MailboxSequence, SourceMessageID: p.MessageID,
		Harness: h.Name(), WorkingDir: p.WorkingDir, NativeID: h.NewNativeID(),
		AllowBindingReplacement: p.CrossHarnessExperiment,
		InputSnapshot:           p.InputSnapshot, ContextRevision: p.ContextRevision,
	}
	req := Request{Dir: p.WorkingDir, NativeID: start.NativeID, Model: p.Model, Prompt: p.Prompt, OutputSchema: p.OutputSchema, AppendSystemPrompt: p.AppendSystemPrompt, OnTextDelta: p.OnTextDelta, OnActivity: p.OnActivity}
	if err == nil {
		if binding.Harness == h.Name() {
			if binding.NativeID == "" {
				return Execution{}, fmt.Errorf("runner: Main session %q has no recorded native id", work.MainSessionID)
			}
			start.BindingID = binding.ID
			start.NativeID = binding.NativeID
			req = Request{Dir: binding.WorkingDir, NativeID: binding.NativeID, Model: p.Model, Prompt: p.Prompt, Resume: true, OutputSchema: p.OutputSchema, AppendSystemPrompt: p.AppendSystemPrompt, OnTextDelta: p.OnTextDelta, OnActivity: p.OnActivity}
		} else if !p.CrossHarnessExperiment {
			return Execution{}, fmt.Errorf("runner: Main session %q is bound to %q; cross-Harness rebuild requires an explicit experiment", work.MainSessionID, binding.Harness)
		}
	}
	intentHash, err := intentFingerprint("main", p.WorkID, p.ConversationID, p.MessageID, p.InputSnapshot, h.Name(), req.Dir, req.NativeID, fmt.Sprint(req.Resume), req.Prompt)
	if err != nil {
		return Execution{}, err
	}
	start.IntentHash = intentHash
	bindingID, err := db.BeginMainRun(ctx, start)
	if err != nil {
		return Execution{}, err
	}
	execution, runErr := runHarness(ctx, db, h, bindingID, p.RunID, req)
	if runErr != nil || execution.Outcome == "" {
		execution.Outcome = outcome.Unknown
	}
	completion := store.MainCompletion{ReplyID: p.ReplyID, Reply: execution.Text, Result: "completed"}
	// Only a Completed Run has a final reply to decode. Decoding the empty text of a failed Run
	// would replace the observed failure with invalid_main_response.
	if execution.Outcome == outcome.Completed && p.DecodeReply != nil {
		decoded, decodeErr := p.DecodeReply(execution.Text)
		if decodeErr != nil {
			completion = store.MainCompletion{ReplyID: p.ReplyID, Reply: execution.Text, Result: "failed", ResultDetail: "invalid_main_response"}
		} else {
			completion = decoded
			completion.ReplyID = p.ReplyID
			if len(decoded.Changes) == 0 && len(decoded.Delegations) == 0 && len(decoded.TaskActions) == 0 && completion.ResultDetail == "" {
				// Record the absence of proposals. The decoder can supply a more specific
				// result detail using the model's input assessment.
				completion.ResultDetail = "no_change_extracted"
			}
		}
	}
	finishErr := db.CompleteMainRun(context.WithoutCancel(ctx), p.RunID, completion, execution.Outcome)
	if finishErr != nil {
		return Execution{Outcome: outcome.Unknown}, errors.Join(runErr, finishErr)
	}
	return execution, runErr
}

func executeAuthorized(ctx context.Context, db *store.DB, h Executor, bindingID int64, runID string, req Request) (Execution, error) {
	execution, runErr := runHarness(ctx, db, h, bindingID, runID, req)
	if runErr != nil || execution.Outcome == "" {
		execution.Outcome = outcome.Unknown
	}
	if err := db.FinishRun(context.WithoutCancel(ctx), runID, execution.Outcome); err != nil {
		return Execution{Outcome: outcome.Unknown}, errors.Join(runErr, err)
	}
	return execution, runErr
}

func runHarness(ctx context.Context, db *store.DB, h Executor, bindingID int64, runID string, req Request) (Execution, error) {
	var idErr error
	recordCtx := context.WithoutCancel(ctx)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	req.OnProcess = func(pid int) {
		start, err := procgroup.StartTime(pid)
		if err == nil {
			err = db.RecordRunProcess(recordCtx, runID, pid, start)
		}
		if err != nil {
			idErr = fmt.Errorf("runner: record launched process for Run %q: %w", runID, err)
			cancel()
		}
	}
	execution, runErr := h.Execute(ctx, req, func(id string) {
		if idErr != nil {
			return
		}
		if id == "" {
			idErr = fmt.Errorf("runner: Harness acknowledged an empty native session id")
			return
		}
		if req.NativeID == "" {
			if err := db.SetNativeID(recordCtx, bindingID, id, ""); err != nil {
				idErr = err
				return
			}
		} else if id != req.NativeID {
			idErr = fmt.Errorf("runner: Harness acknowledged native session %q, want %q", id, req.NativeID)
			return
		}
		if err := db.MarkAcknowledged(recordCtx, runID); err != nil {
			idErr = err
		}
	})
	execution.Text = redact.String(execution.Text)
	if runErr != nil || idErr != nil || execution.Outcome == "" {
		execution.Outcome = outcome.Unknown
	}
	if usageErr := db.RecordRunUsage(recordCtx, runID, execution.Usage); usageErr != nil {
		idErr = errors.Join(idErr, usageErr)
	}
	return execution, errors.Join(runErr, idErr)
}

func intentFingerprint(kind string, values ...string) (string, error) {
	encoded, err := json.Marshal(append([]string{kind}, values...))
	if err != nil {
		return "", fmt.Errorf("runner: encode operation intent: %w", err)
	}
	fingerprint := sha256.Sum256(encoded)
	return hex.EncodeToString(fingerprint[:]), nil
}
