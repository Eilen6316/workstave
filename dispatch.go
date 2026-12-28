package workstave

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/Eilen6316/workstave/internal/daemonapi"
	"github.com/Eilen6316/workstave/internal/runner"
	"github.com/Eilen6316/workstave/internal/store"
	"github.com/Eilen6316/workstave/internal/workflow"
)

func builtins(budget string) func(string) (Harness, error) {
	if budget == "" {
		budget = "0.05"
	}
	return func(name string) (Harness, error) {
		switch name {
		case "codex":
			return runner.Codex{}, nil
		case "claude-code":
			return runner.Claude{MaxBudget: budget}, nil
		case "pi":
			return runner.Pi{}, nil
		default:
			return nil, fmt.Errorf("workstave: unsupported harness %q", name)
		}
	}
}

// The store enforces durable eligibility. These reservations also cover the
// interval between launching a goroutine and persisting its Run.
type reservations struct {
	mu     sync.Mutex
	mains  map[string]bool
	tasks  map[string]bool
	counts map[string]int
}

func (r *reservations) claim(task store.Task, limit, global int) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.tasks[task.ID] || r.counts[task.WorkID] >= limit || (global > 0 && len(r.tasks) >= global) {
		return false
	}
	r.tasks[task.ID] = true
	r.counts[task.WorkID]++
	return true
}

func (r *reservations) release(task store.Task) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.tasks, task.ID)
	r.counts[task.WorkID]--
	if r.counts[task.WorkID] == 0 {
		delete(r.counts, task.WorkID)
	}
}

func (rt *Runtime) dispatch(ctx context.Context, cfg Config, api *daemonapi.Server) error {
	var workers sync.WaitGroup
	defer workers.Wait()
	defer rt.stop()
	r := reservations{mains: make(map[string]bool), tasks: make(map[string]bool), counts: make(map[string]int)}
	var onMain func(workflow.StreamReplyEvent)
	var onWorker func(store.Task, string, runner.ActivityEvent)
	if api != nil {
		onMain = func(ev workflow.StreamReplyEvent) { publishMain(api, ev) }
		onWorker = func(task store.Task, runID string, ev runner.ActivityEvent) {
			api.PublishLive(daemonapi.LiveEvent{
				EventType: "live.console", WorkID: task.WorkID, TaskID: task.ID,
				TaskTitle: task.Title, RunID: runID, Role: "worker", Harness: task.Harness,
				Kind: ev.Kind, Summary: ev.Summary, Detail: ev.Detail,
			})
		}
	}

	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for ctx.Err() == nil {
		ids, err := rt.db.PendingWorkIDs(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("workstave: list pending work: %w", err)
		}
		for _, id := range ids {
			r.mu.Lock()
			busy := r.mains[id]
			r.mains[id] = true
			r.mu.Unlock()
			if busy {
				continue
			}
			workers.Go(func() {
				defer func() {
					r.mu.Lock()
					delete(r.mains, id)
					r.mu.Unlock()
				}()
				if err := workflow.ProcessPendingWithStream(ctx, rt.db, id, "", cfg.NewHarness, onMain); err != nil && ctx.Err() == nil {
					cfg.Logger.Error("workstave: process messages", "work", id, "err", err)
				}
			})
		}

		tasks, err := rt.db.DispatchableTasks(ctx, "", cfg.MaxWorkers)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("workstave: list dispatchable tasks: %w", err)
		}
		for _, task := range tasks {
			work, err := rt.db.Work(ctx, task.WorkID)
			if err != nil {
				if ctx.Err() != nil {
					return nil
				}
				cfg.Logger.Error("workstave: load task owner", "work", task.WorkID, "err", err)
				continue
			}
			if !r.claim(task, work.EffectiveMaxConcurrentWorkers(), cfg.MaxWorkers) {
				continue
			}
			workers.Go(func() {
				defer r.release(task)
				rt.runTask(ctx, cfg, task.ID, onWorker)
			})
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
	return nil
}

func (rt *Runtime) runTask(ctx context.Context, cfg Config, id string, activity func(store.Task, string, runner.ActivityEvent)) {
	taskCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	unregister := rt.active.Register(id, cancel)
	defer unregister()
	if _, err := workflow.RunTaskWithActivity(taskCtx, rt.db, id, cfg.NewHarness, activity); err != nil && taskCtx.Err() == nil {
		cfg.Logger.Error("workstave: run task", "task", id, "err", err)
	}

	// Persist the review request even when the host is shutting down.
	finish := context.WithoutCancel(ctx)
	task, err := rt.db.Task(finish, id)
	if err != nil {
		cfg.Logger.Error("workstave: load finished task", "task", id, "err", err)
		return
	}
	if task.CurrentRunID != "" && task.SourceMessageID != "" {
		if _, _, err := workflow.NotifyMainOfTaskCompletion(finish, rt.db, id, task.CurrentRunID); err != nil {
			cfg.Logger.Error("workstave: notify main", "task", id, "err", err)
		}
	}
}

func publishMain(api *daemonapi.Server, ev workflow.StreamReplyEvent) {
	live := daemonapi.LiveEvent{
		EventType: "live.delta", WorkID: ev.WorkID, ConversationID: ev.ConversationID,
		MessageID: ev.MessageID, RunID: ev.RunID, Role: "main", Harness: ev.Harness,
		Delta: ev.Delta, Outcome: ev.Outcome,
	}
	if ev.Activity != nil {
		live.EventType = "live.console"
		live.Kind, live.Summary, live.Detail = ev.Activity.Kind, ev.Activity.Summary, ev.Activity.Detail
	} else if ev.Done {
		live.EventType = "live.clear"
	}
	api.PublishLive(live)
}
