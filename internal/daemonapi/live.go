package daemonapi

import "sync"

// LiveEvent is an ephemeral in-memory streaming update (C4.4). It is NEVER persisted and is
// sent over SSE without an `id:` cursor so durable `Last-Event-ID` tracking stays exact.
type LiveEvent struct {
	EventType      string `json:"event_type"` // live.delta or live.clear
	WorkID         string `json:"work_id"`
	ConversationID string `json:"conversation_id,omitempty"`
	MessageID      string `json:"message_id,omitempty"`
	RunID          string `json:"run_id,omitempty"`
	Delta          string `json:"delta,omitempty"`
	Outcome        string `json:"outcome,omitempty"`
}

type liveHub struct {
	mu   sync.RWMutex
	subs map[string]map[chan LiveEvent]struct{}
}

func newLiveHub() *liveHub {
	return &liveHub{subs: make(map[string]map[chan LiveEvent]struct{})}
}

func (h *liveHub) subscribe(workID string) (<-chan LiveEvent, func()) {
	ch := make(chan LiveEvent, 64)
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
	h.mu.RLock()
	set := h.subs[evt.WorkID]
	for ch := range set {
		select {
		case ch <- evt:
		default:
			// Drop ephemeral delta if a subscriber is stalled; never block Harness execution.
		}
	}
	h.mu.RUnlock()
}
