package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Eilen6316/workstave/internal/worktree"
)

// ArtifactSpec registers an artifact produced by a Task Run.
type ArtifactSpec struct {
	ID        string `json:"id"`
	TaskID    string `json:"task_id"`
	RunID     string `json:"run_id"`
	Kind      string `json:"kind"` // file, git_commit, external, log
	Location  string `json:"location"`
	Version   string `json:"version"`
	Retention string `json:"retention"`
}

// TaskArtifact is a persisted artifact record associated with a Task and Run.
type TaskArtifact struct {
	ID        string `json:"id"`
	TaskID    string `json:"task_id"`
	RunID     string `json:"run_id"`
	Kind      string `json:"kind"`
	Location  string `json:"location"`
	Version   string `json:"version"`
	Retention string `json:"retention"`
	Verified  bool   `json:"verified"`
	CreatedAt int64  `json:"created_at"`
}

// ArtifactVerification separates metadata presence from real content verification (C3.3).
type ArtifactVerification struct {
	ArtifactID    string `json:"artifact_id"`
	Exists        bool   `json:"exists"`
	VersionMatch  bool   `json:"version_match"`
	ActualVersion string `json:"actual_version,omitempty"`
	Reason        string `json:"reason,omitempty"`
}

// RegisterTaskArtifact records artifact metadata for a Task Run. File artifacts start unverified
// until VerifyTaskArtifact confirms the real file exists and matches its version digest.
func (d *DB) RegisterTaskArtifact(ctx context.Context, spec ArtifactSpec) (TaskArtifact, error) {
	if spec.ID == "" || spec.TaskID == "" || spec.RunID == "" || spec.Location == "" || spec.Version == "" {
		return TaskArtifact{}, fmt.Errorf("store: artifact id, task, run, location and version are required")
	}
	if spec.Kind != "file" && spec.Kind != "git_commit" && spec.Kind != "external" && spec.Kind != "log" {
		return TaskArtifact{}, fmt.Errorf("store: unsupported artifact kind %q", spec.Kind)
	}
	if spec.Retention == "" {
		spec.Retention = "workspace"
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return TaskArtifact{}, fmt.Errorf("store: begin artifact registration %q: %w", spec.ID, err)
	}
	defer func() { _ = tx.Rollback() }()
	var linkedTaskID string
	if err := tx.QueryRowContext(ctx, `SELECT task_id FROM task_runs WHERE run_id = ?`, spec.RunID).Scan(&linkedTaskID); err != nil {
		return TaskArtifact{}, fmt.Errorf("store: artifact Run %q: %w", spec.RunID, err)
	}
	if linkedTaskID != spec.TaskID {
		return TaskArtifact{}, fmt.Errorf("store: Run %q does not belong to task %q", spec.RunID, spec.TaskID)
	}
	now := nowMS()
	if _, err := tx.ExecContext(ctx, `INSERT INTO task_artifacts(id, task_id, run_id, kind, location, version, retention, verified, created_at)
		VALUES (?,?,?,?,?,?,?,0,?)`, spec.ID, spec.TaskID, spec.RunID, spec.Kind, spec.Location, spec.Version, spec.Retention, now); err != nil {
		return TaskArtifact{}, fmt.Errorf("store: insert artifact %q: %w", spec.ID, err)
	}
	if err := tx.Commit(); err != nil {
		return TaskArtifact{}, fmt.Errorf("store: commit artifact %q: %w", spec.ID, err)
	}
	return TaskArtifact{
		ID: spec.ID, TaskID: spec.TaskID, RunID: spec.RunID, Kind: spec.Kind,
		Location: spec.Location, Version: spec.Version, Retention: spec.Retention, Verified: false, CreatedAt: now,
	}, nil
}

// VerifyTaskArtifact checks the real asset behind a persisted artifact record (for file artifacts,
// existence on disk and SHA-256 content match) and updates its verified flag.
func (d *DB) VerifyTaskArtifact(ctx context.Context, artifactID string) (ArtifactVerification, error) {
	var art TaskArtifact
	var verified int
	if err := d.sql.QueryRowContext(ctx, `SELECT id, task_id, run_id, kind, location, version, retention, verified, created_at
		FROM task_artifacts WHERE id = ?`, artifactID).
		Scan(&art.ID, &art.TaskID, &art.RunID, &art.Kind, &art.Location, &art.Version, &art.Retention, &verified, &art.CreatedAt); err != nil {
		return ArtifactVerification{}, fmt.Errorf("store: artifact %q: %w", artifactID, err)
	}
	result := ArtifactVerification{ArtifactID: artifactID}
	switch art.Kind {
	case "file":
		digest, err := fileSHA256(art.Location)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				result.Reason = "file missing"
			} else {
				result.Reason = err.Error()
			}
		} else {
			result.Exists = true
			result.ActualVersion = digest
			if strings.EqualFold(digest, art.Version) {
				result.VersionMatch = true
			} else {
				result.Reason = fmt.Sprintf("digest mismatch: expected %s, got %s", art.Version, digest)
			}
		}
	case "git_commit":
		resolved, err := worktree.VerifyCommit(ctx, art.Location, art.Version, art.Retention)
		if err != nil {
			result.ActualVersion = resolved
			result.Reason = err.Error()
		} else {
			result.Exists = true
			result.ActualVersion = resolved
			if strings.EqualFold(resolved, art.Version) || strings.HasPrefix(strings.ToLower(resolved), strings.ToLower(art.Version)) {
				result.VersionMatch = true
			} else {
				result.Reason = fmt.Sprintf("commit mismatch: expected %s, got %s", art.Version, resolved)
			}
		}
	default:
		result.Reason = fmt.Sprintf("automatic content verification unsupported for kind %q", art.Kind)
	}
	v := 0
	if result.Exists && result.VersionMatch {
		v = 1
	}
	if _, err := d.sql.ExecContext(ctx, `UPDATE task_artifacts SET verified = ? WHERE id = ?`, v, artifactID); err != nil {
		return result, fmt.Errorf("store: update verification for artifact %q: %w", artifactID, err)
	}
	return result, nil
}

// TaskArtifacts lists all registered artifacts for a Task.
func (d *DB) TaskArtifacts(ctx context.Context, taskID string) ([]TaskArtifact, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT id, task_id, run_id, kind, location, version, retention, verified, created_at
		FROM task_artifacts WHERE task_id = ? ORDER BY created_at ASC, id ASC`, taskID)
	if err != nil {
		return nil, fmt.Errorf("store: list artifacts for task %q: %w", taskID, err)
	}
	defer rows.Close()
	artifacts := make([]TaskArtifact, 0)
	for rows.Next() {
		var art TaskArtifact
		var verified int
		if err := rows.Scan(&art.ID, &art.TaskID, &art.RunID, &art.Kind, &art.Location, &art.Version, &art.Retention, &verified, &art.CreatedAt); err != nil {
			return nil, fmt.Errorf("store: scan artifact for task %q: %w", taskID, err)
		}
		art.Verified = verified == 1
		artifacts = append(artifacts, art)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: list artifacts for task %q: %w", taskID, err)
	}
	return artifacts, nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
