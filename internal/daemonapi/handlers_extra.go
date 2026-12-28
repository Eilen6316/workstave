package daemonapi

import (
	"database/sql"
	"errors"
	"net/http"

	"github.com/Eilen6316/workstave/internal/store"
	"github.com/Eilen6316/workstave/internal/workflow"
)

func (s *Server) handleListWorks(w http.ResponseWriter, r *http.Request) {
	includeArchived := r.URL.Query().Get("include_archived") == "1" || r.URL.Query().Get("include_archived") == "true"
	works, err := s.db.WorksList(r.Context(), includeArchived)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"works": works})
}

func (s *Server) handleArchiveWork(w http.ResponseWriter, r *http.Request) {
	workID := r.PathValue("workID")
	var req struct {
		Archived bool `json:"archived"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	work, err := s.db.SetWorkArchived(r.Context(), workID, req.Archived)
	if err != nil {
		code := http.StatusConflict
		if errors.Is(err, sql.ErrNoRows) {
			code = http.StatusNotFound
		}
		writeError(w, code, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, work)
}

func (s *Server) handleDeleteWork(w http.ResponseWriter, r *http.Request) {
	workID := r.PathValue("workID")
	if err := s.db.DeleteWork(r.Context(), workID); err != nil {
		code := http.StatusConflict
		if errors.Is(err, sql.ErrNoRows) {
			code = http.StatusNotFound
		}
		writeError(w, code, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"work_id": workID, "deleted": true})
}

func (s *Server) handleListConversations(w http.ResponseWriter, r *http.Request) {
	workID := r.PathValue("workID")
	if _, err := s.db.Work(r.Context(), workID); err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, sql.ErrNoRows) {
			code = http.StatusNotFound
		}
		writeError(w, code, err.Error())
		return
	}
	includeArchived := r.URL.Query().Get("include_archived") == "1" || r.URL.Query().Get("include_archived") == "true"
	conversations, err := s.db.ConversationsForWorkList(r.Context(), workID, includeArchived)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"work_id": workID, "conversations": conversations})
}

func (s *Server) handleRenameConversation(w http.ResponseWriter, r *http.Request) {
	conversationID := r.PathValue("conversationID")
	var req struct {
		Title string `json:"title"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.db.SetConversationTitle(r.Context(), conversationID, req.Title); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	conv, err := s.db.Conversation(r.Context(), conversationID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, conv)
}

func (s *Server) handleArchiveConversation(w http.ResponseWriter, r *http.Request) {
	conversationID := r.PathValue("conversationID")
	var req struct {
		Archived bool `json:"archived"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	conv, err := s.db.SetConversationArchived(r.Context(), conversationID, req.Archived)
	if err != nil {
		code := http.StatusConflict
		if errors.Is(err, sql.ErrNoRows) {
			code = http.StatusNotFound
		}
		writeError(w, code, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, conv)
}

func (s *Server) handleDeleteConversation(w http.ResponseWriter, r *http.Request) {
	conversationID := r.PathValue("conversationID")
	if err := s.db.DeleteConversation(r.Context(), conversationID); err != nil {
		code := http.StatusConflict
		if errors.Is(err, sql.ErrNoRows) {
			code = http.StatusNotFound
		}
		if errors.Is(err, store.ErrConversationReferencedByFacts) {
			writeJSON(w, http.StatusConflict, map[string]string{
				"error": err.Error(),
				"code":  "conversation_referenced_by_facts",
			})
			return
		}
		writeError(w, code, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversation_id": conversationID, "deleted": true})
}

func (s *Server) handleWorkNotifications(w http.ResponseWriter, r *http.Request) {
	workID := r.PathValue("workID")
	notes, err := s.db.WorkNotifications(r.Context(), workID)
	if err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, sql.ErrNoRows) {
			code = http.StatusNotFound
		}
		writeError(w, code, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"work_id": workID, "notifications": notes})
}

func (s *Server) handleReconcileTask(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("taskID")
	var req struct {
		Resolution      string `json:"resolution"`
		Note            string `json:"note"`
		ControllerEpoch int64  `json:"controller_epoch"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.ControllerEpoch == 0 {
		task, err := s.db.Task(r.Context(), taskID)
		if err != nil {
			code := http.StatusInternalServerError
			if errors.Is(err, sql.ErrNoRows) {
				code = http.StatusNotFound
			}
			writeError(w, code, err.Error())
			return
		}
		work, err := s.db.Work(r.Context(), task.WorkID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		req.ControllerEpoch = work.ControllerEpoch
	}
	updated, err := s.db.ReconcileTask(r.Context(), taskID, req.Resolution, req.Note, req.ControllerEpoch)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleWorkConsole(w http.ResponseWriter, r *http.Request) {
	workID := r.PathValue("workID")
	entries := s.live.consoleSnapshot(workID)
	if entries == nil {
		entries = []LiveEvent{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"work_id": workID, "entries": entries})
}

func (s *Server) handleUpdateDelegationPolicy(w http.ResponseWriter, r *http.Request) {
	workID := r.PathValue("workID")
	var req struct {
		WorkerHarnesses      []string `json:"worker_harnesses"`
		DelegationMode       string   `json:"delegation_mode"`
		MaxConcurrentWorkers *int     `json:"max_concurrent_workers,omitempty"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	updated, err := s.db.SetWorkDelegationPolicy(r.Context(), workID, req.WorkerHarnesses, req.DelegationMode)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.MaxConcurrentWorkers != nil {
		updated, err = s.db.SetWorkMaxConcurrentWorkers(r.Context(), workID, *req.MaxConcurrentWorkers)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleApproveTask(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("taskID")
	var req struct {
		Harness string `json:"harness"`
		Model   string `json:"model"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	updated, err := s.db.ApproveTask(r.Context(), taskID, req.Harness, req.Model)
	if err != nil {
		code := http.StatusConflict
		if errors.Is(err, sql.ErrNoRows) {
			code = http.StatusNotFound
		}
		writeError(w, code, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteTask(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("taskID")
	if err := workflow.DeleteTask(r.Context(), s.db, taskID); err != nil {
		code := http.StatusConflict
		if errors.Is(err, sql.ErrNoRows) {
			code = http.StatusNotFound
		}
		writeError(w, code, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"task_id": taskID, "deleted": true})
}

func (s *Server) handleRevalidateTask(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("taskID")
	var req struct {
		InputRefs       []store.TaskInputRef `json:"input_refs"`
		ResetToPending  bool                 `json:"reset_to_pending"`
		ControllerEpoch int64                `json:"controller_epoch"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.ControllerEpoch == 0 {
		task, err := s.db.Task(r.Context(), taskID)
		if err != nil {
			code := http.StatusInternalServerError
			if errors.Is(err, sql.ErrNoRows) {
				code = http.StatusNotFound
			}
			writeError(w, code, err.Error())
			return
		}
		work, err := s.db.Work(r.Context(), task.WorkID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		req.ControllerEpoch = work.ControllerEpoch
	}
	updated, err := s.db.RevalidateTask(r.Context(), taskID, req.InputRefs, req.ResetToPending, req.ControllerEpoch)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleWorkUsage(w http.ResponseWriter, r *http.Request) {
	workID := r.PathValue("workID")
	usage, err := s.db.WorkUsage(r.Context(), workID)
	if err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, sql.ErrNoRows) {
			code = http.StatusNotFound
		}
		writeError(w, code, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, usage)
}

func (s *Server) handleWorkTopology(w http.ResponseWriter, r *http.Request) {
	workID := r.PathValue("workID")
	topo, err := s.db.WorkTopology(r.Context(), workID)
	if err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, sql.ErrNoRows) {
			code = http.StatusNotFound
		}
		writeError(w, code, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, topo)
}

func (s *Server) handleUpsertWorkFact(w http.ResponseWriter, r *http.Request) {
	workID := r.PathValue("workID")
	var req struct {
		ConversationID   string `json:"conversation_id"`
		Kind             string `json:"kind"`
		Key              string `json:"key"`
		Value            string `json:"value"`
		Status           string `json:"status"`
		ExpectedRevision int64  `json:"expected_revision"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	fact, err := s.db.ApplyDirectUserFact(r.Context(), workID, req.ConversationID, req.Kind, req.Key, req.Value, req.Status, req.ExpectedRevision)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, fact)
}

func (s *Server) handleWorkFactHistory(w http.ResponseWriter, r *http.Request) {
	workID := r.PathValue("workID")
	kind := r.URL.Query().Get("kind")
	key := r.URL.Query().Get("key")
	if kind == "" || key == "" {
		writeError(w, http.StatusBadRequest, "kind and key query parameters are required")
		return
	}
	history, err := s.db.WorkFactHistory(r.Context(), workID, kind, key)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"work_id": workID, "kind": kind, "key": key, "history": history})
}
