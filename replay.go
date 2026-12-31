package workstave

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
)

// Trace projects durable events for one Work. It never executes a model or
// tool. Older events may lack context manifests and decision metadata.
type Trace struct {
	WorkID    string
	Cursor    int64
	Paused    bool
	Tasks     map[string]TaskView
	Runs      map[string]RunView
	Decisions []FactDecision
	Timeline  []Transition
}

type TaskView struct {
	State, RunID                                        string
	ApprovalPending, NeedsRevalidation, CancelRequested bool
}

type RunView struct {
	TaskID  string
	Outcome string
	Context *WorkerContext
}

type FactDecision struct {
	Cursor            int64
	Kind, Key, Status string
	Revision          int64
}

type Transition struct {
	Cursor, CreatedAt   int64
	Type, TaskID, RunID string
	Before, After       TaskView
}

// Replay reads up to and including through. Zero fixes the upper bound at
// the last durable cursor visible at entry. Global cursor gaps are normal.
func (rt *Runtime) Replay(ctx context.Context, workID string, through int64) (Trace, error) {
	if through < 0 {
		return Trace{}, fmt.Errorf("workstave: negative replay cursor")
	}
	high, err := rt.db.EventHead(ctx, workID)
	if err != nil {
		return Trace{}, err
	}
	if through == 0 || through > high {
		through = high
	}
	out := newTrace(workID)
	for out.Cursor < through {
		events, err := rt.Events(ctx, workID, out.Cursor, 500)
		if err != nil {
			return Trace{}, err
		}
		if len(events) == 0 {
			break
		}
		for _, e := range events {
			if e.Cursor > through {
				return out, nil
			}
			if err = out.apply(e); err != nil {
				return Trace{}, err
			}
		}
	}
	return out, nil
}

func newTrace(id string) Trace {
	return Trace{WorkID: id, Tasks: make(map[string]TaskView), Runs: make(map[string]RunView)}
}

// ReplayEvents supports offline analysis of a complete exported prefix,
// ordered by cursor. The caller is responsible for the prefix's completeness.
func ReplayEvents(workID string, events []WorkEvent) (Trace, error) {
	t := newTrace(workID)
	for _, e := range events {
		if err := t.apply(e); err != nil {
			return Trace{}, err
		}
	}
	return t, nil
}

type eventDetail struct {
	State             string         `json:"state"`
	TaskState         string         `json:"task_state"`
	Outcome           string         `json:"outcome"`
	RunOutcome        string         `json:"run_outcome"`
	Current           *bool          `json:"is_current_run"`
	Stale             bool           `json:"needs_revalidation"`
	Context           *WorkerContext `json:"context"`
	Kind, Key, Status string
	Revision          int64
}

func (t *Trace) apply(e WorkEvent) error {
	if e.WorkID != t.WorkID || e.Cursor <= t.Cursor {
		return fmt.Errorf("workstave: mismatched work or out-of-order event at %d", e.Cursor)
	}
	var p eventDetail
	if e.Payload != "" {
		if err := json.Unmarshal([]byte(e.Payload), &p); err != nil {
			return fmt.Errorf("workstave: event %d: %w", e.Cursor, err)
		}
	}
	prev, exists := t.Tasks[e.TaskID]
	next := prev
	switch e.EventType {
	case "work.paused":
		t.Paused = true
	case "work.unpaused":
		t.Paused = false
	case "work_fact.updated":
		t.Decisions = append(t.Decisions, FactDecision{e.Cursor, p.Kind, p.Key, p.Status, p.Revision})
	case "task.created", "task.awaiting_approval":
		next = TaskView{State: p.State, ApprovalPending: e.EventType == "task.awaiting_approval"}
		exists = true
	case "task.approved":
		next.ApprovalPending = false
	case "task.join_ready":
		next.State = "pending"
	case "task.dispatched":
		next.State = "running"
		next.RunID = e.RunID
		t.Runs[e.RunID] = RunView{TaskID: e.TaskID, Context: p.Context}
	case "task.run_finished", "task.recovered":
		run := t.Runs[e.RunID]
		run.TaskID = e.TaskID
		run.Outcome = p.Outcome
		if e.EventType == "task.recovered" {
			run.Outcome = p.RunOutcome
		}
		t.Runs[e.RunID] = run
		if (p.Current == nil || *p.Current) && e.RunID == next.RunID {
			next.State = p.TaskState
			if e.EventType == "task.run_finished" {
				next.NeedsRevalidation = p.Stale
			}
		}
	case "task.accepted":
		next.State = "completed"
	case "task.cancel_requested", "task.cancelled":
		next.State = p.State
		next.CancelRequested = true
	case "task.retry_scheduled":
		next.State = "pending"
		next.RunID = ""
	case "task.revalidation_required":
		next.NeedsRevalidation = true
	case "task.reconciled", "task.revalidated":
		next.State = p.TaskState
		if next.State == "pending" {
			next.RunID = ""
		}
		if e.EventType == "task.revalidated" {
			next.NeedsRevalidation = false
		}
		if next.State == "cancelled" {
			next.CancelRequested = true
		}
	case "task.deleted":
		delete(t.Tasks, e.TaskID)
		exists = false
		next = TaskView{}
	}
	if exists && e.TaskID != "" {
		t.Tasks[e.TaskID] = next
	}
	t.Timeline = append(t.Timeline, Transition{e.Cursor, e.CreatedAt, e.EventType, e.TaskID, e.RunID, prev, next})
	t.Cursor = e.Cursor
	return nil
}

// ChangedTasks returns stable IDs, including added and removed tasks.
func (t Trace) ChangedTasks(other Trace) ([]string, error) {
	if t.WorkID != other.WorkID {
		return nil, fmt.Errorf("workstave: cannot compare different Works")
	}
	var ids []string
	for id, a := range t.Tasks {
		if b, ok := other.Tasks[id]; !ok || a != b {
			ids = append(ids, id)
		}
	}
	for id := range other.Tasks {
		if _, ok := t.Tasks[id]; !ok {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids, nil
}
