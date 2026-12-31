package workstave

import (
	"context"
	"fmt"
	"sync"

	"github.com/Eilen6316/workstave/internal/store"
)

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

// schedule reserves local slots before starting executors. The store still
// rechecks eligibility in BeginTaskRun, after prompt and workspace preparation.
func (r *reservations) schedule(ctx context.Context, db *store.DB, cfg Config, launch func(store.Task)) error {
	tasks, err := db.DispatchableTasks(ctx, "", cfg.MaxWorkers)
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return fmt.Errorf("workstave: list dispatchable tasks: %w", err)
	}
	for _, task := range tasks {
		work, err := db.Work(ctx, task.WorkID)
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
		launch(task)
	}
	return nil
}
