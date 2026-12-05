package daemonapi

import (
	"slices"
	"sync"
	"time"
)

// LiveEvent is an ephemeral in-memory streaming update (C4.4). It is NEVER persisted and is
// sent over SSE without an `id:` cursor so durable `Last-Event-ID` tracking stays exact.
type LiveEvent struct {
	Seq            uint64 `json:"seq,omitempty"`
	EventType      string `json:"event_type"` // live.delta, live.clear, or live.console
	WorkID         string `json:"work_id"`
	ConversationID string `json:"conversation_id,omitempty"`
	MessageID      string `json:"message_id,omitempty"`
	TaskID         string `json:"task_id,omitempty"`
	TaskTitle      string `json:"task_title,omitempty"`
	RunID          string `json:"run_id,omitempty"`
	Role           string `json:"role,omitempty"` // main or worker
	Harness        string `json:"harness,omitempty"`
	Kind           string `json:"kind,omitempty"` // tool_start, tool_end, thinking, status, error, delegate
	Summary        string `json:"summary,omitempty"`
	Detail         string `json:"detail,omitempty"`
	Delta          string `json:"delta,omitempty"`
	Outcome        string `json:"outcome,omitempty"`
	Timestamp      int64  `json:"timestamp,omitempty"`
}

const maxConsoleHistory = 200

type liveHub struct {
	mu      sync.RWMutex
	seq     uint64
	subs    map[string]map[chan LiveEvent]struct{}
	console map[string][]LiveEvent
}

func newLiveHub() *liveHub {
	return &liveHub{
		subs:    make(map[string]map[chan LiveEvent]struct{}),
		console: make(map[string][]LiveEvent),
	}
}

func (h *liveHub) subscribe(workID string) (<-chan LiveEvent, func()) {
	ch := make(chan LiveEvent, 128)
	h.mu.Lock()
	if h.subs[workID] == nil {
		h.subs[workID] = make(map[chan LiveEvent]struct{})
	}
	h.subs[workID][ch] = struct{}{}
	h.mu.Unlock()
	unsubscribe := func() {
		h.mu.Lock()
		if set := h.subs[workID]; set != nil {
			delete(set, ch)
			if len(set) == 0 {
				delete(h.subs, workID)
			}
		}
		h.mu.Unlock()
	}
	return ch, unsubscribe
}

func (h *liveHub) publish(evt LiveEvent) {
	if evt.WorkID == "" {
		return
	}
	if evt.Timestamp == 0 {
		evt.Timestamp = time.Now().UnixMilli()
	}
	h.mu.Lock()
	h.seq++
	evt.Seq = h.seq
	if evt.EventType == "live.console" {
		buf := append(h.console[evt.WorkID], evt)
		if len(buf) > maxConsoleHistory {
			buf = buf[len(buf)-maxConsoleHistory:]
		}
		h.console[evt.WorkID] = buf
	}
	set := h.subs[evt.WorkID]
	for ch := range set {
		select {
		case ch <- evt:
		default:
			// Drop ephemeral event if a subscriber is stalled; never block Harness execution.
		}
	}
	h.mu.Unlock()
}

func (h *liveHub) consoleSnapshot(workID string) []LiveEvent {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return slices.Clone(h.console[workID])
}
