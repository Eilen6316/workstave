package daemonapi

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Eilen6316/workstave/internal/workflow"
)

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleCreateWork(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID              string   `json:"id"`
		Harness         string   `json:"harness"`
		Model           string   `json:"model"`
		WorkerHarnesses []string `json:"worker_harnesses"`
		DelegationMode  string   `json:"delegation_mode"`
		WorkingDir      string   `json:"working_dir"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.ID == "" {
		id, err := randomID("w-")
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		req.ID = id
	}
	if req.Harness == "" {
		req.Harness = "codex"
	}
	if req.WorkingDir == "" {
		if wd, err := os.Getwd(); err == nil {
			req.WorkingDir = wd
		}
	}
	mainSessionID, err := randomID("main-")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.db.CreateWorkWithHarness(r.Context(), req.ID, mainSessionID, req.Harness, req.WorkingDir); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Model != "" {
		if err := s.db.SetWorkMainModel(r.Context(), req.ID, req.Model); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if len(req.WorkerHarnesses) > 0 || req.DelegationMode != "" {
		if _, err := s.db.SetWorkDelegationPolicy(r.Context(), req.ID, req.WorkerHarnesses, req.DelegationMode); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	work, err := s.db.Work(r.Context(), req.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, work)
}

func (s *Server) handleGetWork(w http.ResponseWriter, r *http.Request) {
	workID := r.PathValue("workID")
	work, err := s.db.Work(r.Context(), workID)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, sql.ErrNoRows) {
			status = http.StatusNotFound
		}
		writeError(w, status, err.Error())
		return
	}
	facts, err := s.db.WorkFacts(r.Context(), workID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"work": work, "facts": facts})
}

func (s *Server) handleWorkStatus(w http.ResponseWriter, r *http.Request) {
	workID := r.PathValue("workID")
	status, err := s.db.WorkQueueStatus(r.Context(), workID)
	if err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, sql.ErrNoRows) {
			code = http.StatusNotFound
		}
		writeError(w, code, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleSetPaused(paused bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		workID := r.PathValue("workID")
		if err := s.db.SetWorkPaused(r.Context(), workID, paused); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"work_id": workID, "paused": paused})
	}
}

func (s *Server) handleCreateConversation(w http.ResponseWriter, r *http.Request) {
	workID := r.PathValue("workID")
	var req struct {
		ID string `json:"id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.ID == "" {
		id, err := randomID("c-")
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		req.ID = id
	}
	if err := s.db.CreateConversation(r.Context(), req.ID, workID); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	conv, err := s.db.Conversation(r.Context(), req.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, conv)
}

func (s *Server) handleAcceptMessage(w http.ResponseWriter, r *http.Request) {
	conversationID := r.PathValue("conversationID")
	var req struct {
		MessageID string `json:"message_id"`
		Body      string `json:"body"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.MessageID == "" {
		id, err := randomID("msg-")
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		req.MessageID = id
	}
	item, err := workflow.Accept(r.Context(), s.db, req.MessageID, conversationID, req.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, item)
}

func (s *Server) handleListMessages(w http.ResponseWriter, r *http.Request) {
	conversationID := r.PathValue("conversationID")
	if raw := r.URL.Query().Get("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > 500 {
			writeError(w, http.StatusBadRequest, "message limit must be between 1 and 500")
			return
		}
		page, more, err := s.db.MessagePage(r.Context(), conversationID, r.URL.Query().Get("before"), limit)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"conversation_id": conversationID, "messages": page, "has_more": more})
		return
	}
	messages, err := s.db.ConversationMessages(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversation_id": conversationID, "messages": messages})
}

func (s *Server) handleMailboxStatus(w http.ResponseWriter, r *http.Request) {
	messageID := r.PathValue("messageID")
	item, err := s.db.MailboxByMessage(r.Context(), messageID)
	if err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, sql.ErrNoRows) {
			code = http.StatusNotFound
		}
		writeError(w, code, err.Error())
		return
	}
	resp := MailboxStatus{Item: item}
	if mainRun, found, err := s.db.MainRunForMessage(r.Context(), messageID); err == nil && found && mainRun.OutputMessageID != "" {
		if reply, err := s.db.MessageByID(r.Context(), mainRun.OutputMessageID); err == nil {
			resp.Reply = &reply
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleWorkEvents(w http.ResponseWriter, r *http.Request) {
	workID := r.PathValue("workID")
	after, err := parseCursorParam(r.URL.Query().Get("after"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid after cursor")
		return
	}
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			writeError(w, http.StatusBadRequest, "invalid limit")
			return
		}
		limit = n
	}
	events, err := s.db.WorkEvents(r.Context(), workID, after, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"work_id": workID, "events": events})
}

// handleWorkEventStream streams cursor-ordered Work events over Server-Sent Events (C5.1).
// Reconnecting clients pass Last-Event-ID or ?after=CURSOR to resume without losing persisted events.
func (s *Server) handleWorkEventStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	workID := r.PathValue("workID")
	if _, err := s.db.Work(r.Context(), workID); err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, sql.ErrNoRows) {
			code = http.StatusNotFound
		}
		writeError(w, code, err.Error())
		return
	}
	cursorRaw := strings.TrimSpace(r.Header.Get("Last-Event-ID"))
	if cursorRaw == "" {
		cursorRaw = strings.TrimSpace(r.URL.Query().Get("after"))
	}
	cursor, err := parseCursorParam(cursorRaw)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid cursor")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()

	poll := time.NewTicker(s.pollInterval)
	defer poll.Stop()
	keepalive := time.NewTicker(15 * time.Second)
	defer keepalive.Stop()
	liveCh, unsubscribeLive := s.live.subscribe(workID)
	defer unsubscribeLive()

	emitPending := func() bool {
		events, err := s.db.WorkEvents(r.Context(), workID, cursor, 100)
		if err != nil {
			return false
		}
		for _, evt := range events {
			encoded, err := json.Marshal(evt)
			if err != nil {
				return false
			}
			if _, err := fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", evt.Cursor, evt.EventType, encoded); err != nil {
				return false
			}
			cursor = evt.Cursor
		}
		if len(events) > 0 {
			flusher.Flush()
		}
		return true
	}

	if !emitPending() {
		return
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case liveEvt := <-liveCh:
			encoded, err := json.Marshal(liveEvt)
			if err != nil {
				continue
			}
			// Ephemeral streaming frames omit `id:` so Last-Event-ID only tracks durable events.
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", liveEvt.EventType, encoded); err != nil {
				return
			}
			flusher.Flush()
		case <-poll.C:
			if !emitPending() {
				return
			}
		case <-keepalive.C:
			if _, err := fmt.Fprint(w, ": keepalive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func parseCursorParam(raw string) (int64, error) {
	if raw == "" {
		return 0, nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 0 {
		return 0, fmt.Errorf("invalid cursor %q", raw)
	}
	return v, nil
}
