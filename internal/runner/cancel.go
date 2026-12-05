package runner

import (
	"context"
	"sync"
)

// ActiveRuns tracks cancel functions for in-flight Worker Tasks owned by one Runtime instance.
// Cancelling a tracked Task signals its context, which triggers procgroup.Kill on the Harness
// process tree; actual termination is observed and persisted separately by the Runner.
type ActiveRuns struct {
	mu      sync.Mutex
	cancels map[string]activeEntry
	seq     uint64
}

type activeEntry struct {
	token  uint64
	cancel context.CancelFunc
}

// NewActiveRuns creates a new per-Runtime cancellation tracker.
func NewActiveRuns() *ActiveRuns {
	return &ActiveRuns{cancels: make(map[string]activeEntry)}
}

// Register binds a cancel function to taskID and returns an unregister callback safe to defer.
func (a *ActiveRuns) Register(taskID string, cancel context.CancelFunc) func() {
	a.mu.Lock()
	a.seq++
	token := a.seq
	a.cancels[taskID] = activeEntry{token: token, cancel: cancel}
	a.mu.Unlock()
	return func() {
		a.mu.Lock()
		if cur, ok := a.cancels[taskID]; ok && cur.token == token {
			delete(a.cancels, taskID)
		}
		a.mu.Unlock()
	}
}

// Cancel signals the currently registered Run for taskID, returning true when a live cancel
// handle was found and invoked. Returning true means the cancel signal was sent, not that the
// child process has exited.
func (a *ActiveRuns) Cancel(taskID string) bool {
	a.mu.Lock()
	entry, ok := a.cancels[taskID]
	a.mu.Unlock()
	if !ok {
		return false
	}
	entry.cancel()
	return true
}
