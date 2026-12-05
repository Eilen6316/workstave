package store

import (
	"context"
	"database/sql"
	"fmt"
)

// RunUsage captures observed token and optional cost metrics for one Run.
// Reported distinguishes Harnesses/Runs that reported usage from those that did not,
// so unreported executions are never silently treated as zero cost (Engineering Contracts C2.7).
type RunUsage struct {
	Reported         bool    `json:"reported"`
	Model            string  `json:"model,omitempty"`
	InputTokens      int64   `json:"input_tokens"`
	OutputTokens     int64   `json:"output_tokens"`
	CacheReadTokens  int64   `json:"cache_read_tokens"`
	CacheWriteTokens int64   `json:"cache_write_tokens"`
	HasCost          bool    `json:"has_cost"`
	CostUSD          float64 `json:"cost_usd,omitempty"`
}

// TotalTokens returns the sum of input, output, cache read, and cache write tokens.
func (u RunUsage) TotalTokens() int64 {
	return u.InputTokens + u.OutputTokens + u.CacheReadTokens + u.CacheWriteTokens
}

// HarnessUsage aggregates Run token consumption for one Harness within a Work.
type HarnessUsage struct {
	Harness          string  `json:"harness"`
	TotalRuns        int     `json:"total_runs"`
	ReportedRuns     int     `json:"reported_runs"`
	UnreportedRuns   int     `json:"unreported_runs"`
	InputTokens      int64   `json:"input_tokens"`
	OutputTokens     int64   `json:"output_tokens"`
	CacheReadTokens  int64   `json:"cache_read_tokens"`
	CacheWriteTokens int64   `json:"cache_write_tokens"`
	TotalTokens      int64   `json:"total_tokens"`
	HasCost          bool    `json:"has_cost"`
	CostUSD          float64 `json:"cost_usd,omitempty"`
}

// WorkUsageSummary aggregates observed token consumption across all Main and Worker Runs of a Work.
type WorkUsageSummary struct {
	WorkID           string         `json:"work_id"`
	TotalRuns        int            `json:"total_runs"`
	ReportedRuns     int            `json:"reported_runs"`
	UnreportedRuns   int            `json:"unreported_runs"`
	InputTokens      int64          `json:"input_tokens"`
	OutputTokens     int64          `json:"output_tokens"`
	CacheReadTokens  int64          `json:"cache_read_tokens"`
	CacheWriteTokens int64          `json:"cache_write_tokens"`
	TotalTokens      int64          `json:"total_tokens"`
	HasCost          bool           `json:"has_cost"`
	CostUSD          float64        `json:"cost_usd,omitempty"`
	ByHarness        []HarnessUsage `json:"by_harness"`
}

// RecordRunUsage persists observed Harness usage metrics for one Run.
func (d *DB) RecordRunUsage(ctx context.Context, runID string, u RunUsage) error {
	if !u.Reported && u.Model == "" && !u.HasCost {
		return nil
	}
	reported := 0
	if u.Reported {
		reported = 1
	}
	var cost any
	if u.HasCost {
		cost = u.CostUSD
	}
	var inTok, outTok, cacheRead, cacheWrite any
	if u.Reported {
		inTok = u.InputTokens
		outTok = u.OutputTokens
		cacheRead = u.CacheReadTokens
		cacheWrite = u.CacheWriteTokens
	}
	_, err := d.sql.ExecContext(ctx, `UPDATE runs
		SET usage_reported = ?, input_tokens = ?, output_tokens = ?, cache_read_tokens = ?, cache_write_tokens = ?, cost_usd = ?, model = NULLIF(?, '')
		WHERE id = ?`, reported, inTok, outTok, cacheRead, cacheWrite, cost, u.Model, runID)
	if err != nil {
		return fmt.Errorf("store: record usage for Run %q: %w", runID, err)
	}
	return nil
}

// WorkUsage returns per-Harness and total token consumption across all Runs belonging to workID.
func (d *DB) WorkUsage(ctx context.Context, workID string) (WorkUsageSummary, error) {
	if err := d.sql.QueryRowContext(ctx, `SELECT id FROM works WHERE id = ?`, workID).Scan(new(string)); err != nil {
		return WorkUsageSummary{}, fmt.Errorf("store: usage Work %q: %w", workID, err)
	}
	rows, err := d.sql.QueryContext(ctx, `SELECT
		COALESCE(b.harness, 'unknown'),
		COUNT(*),
		COALESCE(SUM(CASE WHEN r.usage_reported = 1 THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN r.usage_reported = 0 THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(r.input_tokens), 0),
		COALESCE(SUM(r.output_tokens), 0),
		COALESCE(SUM(r.cache_read_tokens), 0),
		COALESCE(SUM(r.cache_write_tokens), 0),
		COUNT(r.cost_usd),
		COALESCE(SUM(r.cost_usd), 0.0)
		FROM runs r
		JOIN sessions s ON s.id = r.session_id
		LEFT JOIN native_bindings b ON b.id = r.binding_id
		WHERE s.work_id = ?
		GROUP BY COALESCE(b.harness, 'unknown')
		ORDER BY COALESCE(b.harness, 'unknown') ASC`, workID)
	if err != nil {
		return WorkUsageSummary{}, fmt.Errorf("store: aggregate usage for Work %q: %w", workID, err)
	}
	defer rows.Close()

	summary := WorkUsageSummary{
		WorkID:    workID,
		ByHarness: make([]HarnessUsage, 0),
	}
	for rows.Next() {
		var h HarnessUsage
		var costCount int
		if err := rows.Scan(&h.Harness, &h.TotalRuns, &h.ReportedRuns, &h.UnreportedRuns,
			&h.InputTokens, &h.OutputTokens, &h.CacheReadTokens, &h.CacheWriteTokens,
			&costCount, &h.CostUSD); err != nil {
			return WorkUsageSummary{}, fmt.Errorf("store: scan usage for Work %q: %w", workID, err)
		}
		h.TotalTokens = h.InputTokens + h.OutputTokens + h.CacheReadTokens + h.CacheWriteTokens
		h.HasCost = costCount > 0
		if !h.HasCost {
			h.CostUSD = 0
		}
		summary.ByHarness = append(summary.ByHarness, h)
		summary.TotalRuns += h.TotalRuns
		summary.ReportedRuns += h.ReportedRuns
		summary.UnreportedRuns += h.UnreportedRuns
		summary.InputTokens += h.InputTokens
		summary.OutputTokens += h.OutputTokens
		summary.CacheReadTokens += h.CacheReadTokens
		summary.CacheWriteTokens += h.CacheWriteTokens
		summary.TotalTokens += h.TotalTokens
		if h.HasCost {
			summary.HasCost = true
			summary.CostUSD += h.CostUSD
		}
	}
	if err := rows.Err(); err != nil {
		return WorkUsageSummary{}, fmt.Errorf("store: read usage for Work %q: %w", workID, err)
	}
	return summary, nil
}

// migrateRunUsage adds optional usage columns for pre-v11 databases. Remove when pre-v11 support ends.
func migrateRunUsage(ctx context.Context, db *sql.DB) error {
	cols := []struct{ name, ddl string }{
		{"usage_reported", "usage_reported INTEGER NOT NULL DEFAULT 0 CHECK (usage_reported IN (0,1))"},
		{"input_tokens", "input_tokens INTEGER"},
		{"output_tokens", "output_tokens INTEGER"},
		{"cache_read_tokens", "cache_read_tokens INTEGER"},
		{"cache_write_tokens", "cache_write_tokens INTEGER"},
		{"cost_usd", "cost_usd REAL"},
		{"model", "model TEXT"},
	}
	for _, col := range cols {
		var count int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM pragma_table_info('runs') WHERE name = ?`, col.name).Scan(&count); err != nil {
			return fmt.Errorf("store: inspect runs.%s: %w", col.name, err)
		}
		if count == 0 {
			if _, err := db.ExecContext(ctx, `ALTER TABLE runs ADD COLUMN `+col.ddl); err != nil {
				return fmt.Errorf("store: add runs.%s: %w", col.name, err)
			}
		}
	}
	return nil
}
