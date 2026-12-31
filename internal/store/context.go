package store

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
)

// WorkerContext records provenance, not private prompts or tool output.
type WorkerContext struct {
	Facts    []ContextFact       `json:"facts"`
	Upstream []ContextDependency `json:"upstream"`
	Required []TaskInputRef      `json:"required"`
	Omitted  int                 `json:"omitted"`
	Size     int                 `json:"size"`
	Unit     string              `json:"unit"`
	Digest   string              `json:"digest"`
}

type ContextFact struct {
	TaskInputRef
	SourceMessageID string `json:"source_message_id"`
	Basis           string `json:"basis"`
}

type ContextDependency struct {
	TaskID    string   `json:"task_id"`
	RunID     string   `json:"run_id"`
	Artifacts []string `json:"artifacts,omitempty"`
}

// Revalidate in the authorization transaction, even when the task was
// explicitly revalidated by another controller after prompt assembly.
func checkContext(ctx context.Context, tx *sql.Tx, work, task string, s *WorkerContext) error {
	refs, err := loadTaskInputRefsTx(ctx, tx, task)
	if err != nil {
		return err
	}
	if !slices.Equal(refs, s.Required) {
		return fmt.Errorf("store: input set changed while compiling %q", task)
	}
	for _, f := range s.Facts {
		var current bool
		err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM work_facts WHERE work_id=? AND kind=? AND fact_key=? AND revision=? AND status='confirmed')`, work, f.Kind, f.Key, f.FactRevision).Scan(&current)
		if err != nil {
			return err
		}
		if !current {
			return fmt.Errorf("store: worker context changed for %s/%s", f.Kind, f.Key)
		}
	}
	return nil
}
