package daemonapi

import (
	"database/sql"
	"errors"
	"net/http"

	"workstave/internal/store"
)

func (s *Server) handleListWorks(w http.ResponseWriter, r *http.Request) {
	works, err := s.db.Works(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"works": works})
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
	conversations, err := s.db.ConversationsForWork(r.Context(), workID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"work_id": workID, "conversations": conversations})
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
