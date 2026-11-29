package store

import (
	"context"
	"database/sql"
	"fmt"
)

// FactRef identifies a versioned Work fact supplied to a Main Run, including its source.
type FactRef struct {
	Kind            string
	Key             string
	Revision        int64
	SourceMessageID string
}

// FactRefsForRun returns the persisted input references independently of the input snapshot.
// References are recorded when the Main Run completion commits.
func (d *DB) FactRefsForRun(ctx context.Context, runID string) ([]FactRef, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT kind, key, revision, source_message_id
		FROM main_run_fact_refs WHERE run_id = ? ORDER BY kind, key, revision`, runID)
	if err != nil {
		return nil, fmt.Errorf("store: fact references for Main Run %q: %w", runID, err)
	}
	defer rows.Close()
	var refs []FactRef
	for rows.Next() {
		var ref FactRef
		if err := rows.Scan(&ref.Kind, &ref.Key, &ref.Revision, &ref.SourceMessageID); err != nil {
			return nil, fmt.Errorf("store: read fact reference for Main Run %q: %w", runID, err)
		}
		refs = append(refs, ref)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: fact references for Main Run %q: %w", runID, err)
	}
	return refs, nil
}

// migrateMainFactRefs copies valid input references from completed pre-v8 Main Runs.
// Legacy snapshots without a matching Main context provide no references. Remove this
// migration when databases older than v8 are no longer supported.
func migrateMainFactRefs(ctx context.Context, db *sql.DB) error {
	var version int
	if err := db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		return fmt.Errorf("store: read fact reference migration version: %w", err)
	}
	if version >= 8 {
		return nil
	}
	_, err := db.ExecContext(ctx, `WITH snapshots AS (
		SELECT run_id, work_id, context_revision,
			CASE WHEN json_valid(input_snapshot) THEN input_snapshot ELSE '{}' END AS input
		FROM main_runs WHERE ended_at IS NOT NULL
	)
	INSERT INTO main_run_fact_refs(run_id, kind, key, revision, source_message_id)
	SELECT s.run_id, json_extract(f.value, '$.Kind'), json_extract(f.value, '$.Key'),
		json_extract(f.value, '$.Revision'), json_extract(f.value, '$.SourceMessageID')
	FROM snapshots s, json_each(s.input, '$.context.Facts') f
	WHERE json_extract(s.input, '$.context.WorkID') = s.work_id
		AND json_extract(s.input, '$.context.Revision') = s.context_revision
	ON CONFLICT(run_id, kind, key, revision) DO NOTHING`)
	if err != nil {
		return fmt.Errorf("store: migrate Main Run fact references: %w", err)
	}
	return nil
}
