package workstave

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Eilen6316/workstave/internal/store"
)

// Answer separates the persisted processing result from any assistant text.
type Answer struct {
	Item  MailboxItem
	Reply *Message
}

// Ask submits one idempotent input and waits for its recorded conclusion.
// A caller timeout stops waiting only. Keep messageID to resume with WaitMessage.
func (rt *Runtime) Ask(ctx context.Context, conversationID, messageID, body string) (Answer, error) {
	item, err := rt.Send(ctx, conversationID, messageID, body)
	if err != nil {
		return Answer{}, err
	}
	return rt.WaitMessage(ctx, item.MessageID)
}

// WaitMessage returns the durable answer even on a processing failure. A failed
// or unknown result always returns a non-nil error, including when text exists.
func (rt *Runtime) WaitMessage(ctx context.Context, id string) (Answer, error) {
	item, err := waitFor(ctx, rt.done, func() (MailboxItem, bool, error) {
		m, err := rt.Mailbox(ctx, id)
		return m, m.State == "completed" || m.State == "unknown", err
	})
	answer := Answer{Item: item}
	if err != nil {
		return answer, err
	}
	run, found, err := rt.db.MainRunForMessage(ctx, id)
	if err != nil {
		return answer, err
	}
	if found && run.OutputMessageID != "" {
		msg, err := rt.db.MessageByID(ctx, run.OutputMessageID)
		if err != nil {
			return answer, err
		}
		answer.Reply = &msg
	}
	if item.Result != "completed" {
		return answer, fmt.Errorf("workstave: message %q result %q (%s)", id, item.Result, item.ResultDetail)
	}
	return answer, nil
}

// WaitTask returns when a task needs a decision or reaches a terminal state.
// Waiting never approves, accepts, reconciles or cancels a task.
func (rt *Runtime) WaitTask(ctx context.Context, id string) (Task, error) {
	return waitFor(ctx, rt.done, func() (Task, bool, error) {
		task, err := rt.Task(ctx, id)
		switch task.State {
		case store.TaskRunning:
			return task, false, err
		case store.TaskPending, store.TaskWaitingDeps:
			return task, task.ApprovalPending || task.NeedsRevalidation, err
		default:
			return task, true, err
		}
	})
}

func waitFor[T any](ctx context.Context, done <-chan struct{}, read func() (T, bool, error)) (T, error) {
	var zero T
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		value, ready, err := read()
		if err != nil || ready {
			return value, err
		}
		select {
		case <-ctx.Done():
			return zero, ctx.Err()
		case <-done:
			return zero, errors.New("workstave: runtime stopped while waiting")
		case <-ticker.C:
		}
	}
}
