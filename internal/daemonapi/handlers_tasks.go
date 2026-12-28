package daemonapi

import (
	"database/sql"
	"errors"
	"net/http"

	"github.com/Eilen6316/workstave/internal/store"
	"github.com/Eilen6316/workstave/internal/workflow"
)

func (s *Server) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	workID := r.PathValue("workID")
	var req struct {
		ID                 string               `json:"id"`
		OpID               string               `json:"op_id"`
		Title              string               `json:"title"`
		Goal               string               `json:"goal"`
		AcceptanceCriteria string               `json:"acceptance_criteria"`
		Harness            string               `json:"harness"`
		Model              string               `json:"model"`
		WorkingDir         string               `json:"working_dir"`
		SourceMessageID    string               `json:"source_message_id"`
		ControllerEpoch    int64                `json:"controller_epoch"`
		DependsOn          []string             `json:"depends_on"`
		InputRefs          []store.TaskInputRef `json:"input_refs"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	task, created, err := workflow.DelegateTask(r.Context(), s.db, workflow.DelegateRequest{
		WorkID:             workID,
		TaskID:             req.ID,
		OpID:               req.OpID,
		Title:              req.Title,
		Goal:               req.Goal,
		AcceptanceCriteria: req.AcceptanceCriteria,
		Harness:            req.Harness,
		Model:              req.Model,
		WorkingDir:         req.WorkingDir,
		SourceMessageID:    req.SourceMessageID,
		ControllerEpoch:    req.ControllerEpoch,
		DependsOn:          req.DependsOn,
		InputRefs:          req.InputRefs,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{"task": task, "created": created})
}

func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	workID := r.PathValue("workID")
	tasks, err := s.db.TasksForWork(r.Context(), workID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"work_id": workID, "tasks": tasks})
}

func (s *Server) handleGetTask(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("taskID")
	task, err := s.db.Task(r.Context(), taskID)
	if err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, sql.ErrNoRows) {
			code = http.StatusNotFound
		}
		writeError(w, code, err.Error())
		return
	}
	depCheck, err := s.db.CheckTaskDependencies(r.Context(), taskID, false)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	artifacts, err := s.db.TaskArtifacts(r.Context(), taskID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	runs, err := s.db.TaskRuns(r.Context(), taskID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"task":       task,
		"dependency": depCheck,
		"artifacts":  artifacts,
		"runs":       runs,
	})
}

func (s *Server) handleRegisterArtifact(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("taskID")
	var req struct {
		ID        string `json:"id"`
		RunID     string `json:"run_id"`
		Kind      string `json:"kind"`
		Location  string `json:"location"`
		Version   string `json:"version"`
		Retention string `json:"retention"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.ID == "" {
		id, err := randomID("art-")
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		req.ID = id
	}
	art, err := s.db.RegisterTaskArtifact(r.Context(), store.ArtifactSpec{
		ID:        req.ID,
		TaskID:    taskID,
		RunID:     req.RunID,
		Kind:      req.Kind,
		Location:  req.Location,
		Version:   req.Version,
		Retention: req.Retention,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, art)
}

func (s *Server) handleAcceptTask(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("taskID")
	var req struct {
		ControllerEpoch int64 `json:"controller_epoch"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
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
	if err := s.db.AcceptTask(r.Context(), taskID, req.ControllerEpoch); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	task, err := s.db.Task(r.Context(), taskID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (s *Server) handleCancelTask(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("taskID")
	task, err := s.db.RequestCancelTask(r.Context(), taskID)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	signalSent := false
	if s.cancelTask != nil {
		signalSent = s.cancelTask(taskID)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"task":        task,
		"signal_sent": signalSent,
	})
}

func (s *Server) handleTaskDiff(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("taskID")
	diff, err := workflow.InspectTaskDiff(r.Context(), s.db, taskID)
	if err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, sql.ErrNoRows) {
			code = http.StatusNotFound
		}
		writeError(w, code, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, diff)
}

func (s *Server) handleMergeTaskWorktree(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("taskID")
	var req struct {
		CleanupWorktree *bool `json:"cleanup_worktree"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	cleanup := true
	if req.CleanupWorktree != nil {
		cleanup = *req.CleanupWorktree
	}
	res, err := workflow.MergeTaskWorktree(r.Context(), s.db, taskID, cleanup)
	if err != nil {
		code := http.StatusConflict
		if errors.Is(err, sql.ErrNoRows) {
			code = http.StatusNotFound
		}
		writeError(w, code, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}
