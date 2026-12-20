package store

import (
	"context"
	"fmt"
)

// MessageHit carries a bounded excerpt, never a copy of the whole conversation.
type MessageHit struct {
	ID     string
	Work   string
	Chat   string
	Title  string
	Role   string
	Time   int64
	Text   string
	Offset int
}

// SearchMessages searches active projects in stable, newest-first order. SQLite
// lower folds ASCII. instr treats punctuation and wildcard characters literally.
func (d *DB) SearchMessages(ctx context.Context, q, before string, limit int) ([]MessageHit, bool, error) {
	if q == "" || limit < 1 || limit > 100 {
		return nil, false, fmt.Errorf("store: invalid message search")
	}
	query := `WITH matches AS (
		SELECT m.id, m.work_id, m.conversation_id, c.title, m.role, m.created_at, m.body,
		       instr(lower(m.body),lower(?)) AS pos
		FROM messages m JOIN conversations c ON c.id=m.conversation_id AND c.work_id=m.work_id
		JOIN works w ON w.id=m.work_id
		WHERE c.archived_at IS NULL AND w.archived_at IS NULL`
	args := []any{q}
	if before != "" {
		query += " AND (m.created_at,m.id) < (SELECT created_at,id FROM messages WHERE id=?)"
		args = append(args, before)
	}
	query += `) SELECT id,work_id,conversation_id,COALESCE(title,''),role,created_at,
		substr(body,max(1,pos-64),256),min(64,pos-1)
		FROM matches WHERE pos>0 ORDER BY created_at DESC,id DESC LIMIT ?`
	rows, err := d.sql.QueryContext(ctx, query, append(args, limit+1)...)
	if err != nil {
		return nil, false, fmt.Errorf("store: search messages: %w", err)
	}
	defer rows.Close()
	hits := make([]MessageHit, 0, limit)
	for rows.Next() {
		if len(hits) == limit {
			return hits, true, nil
		}
		var h MessageHit
		if err := rows.Scan(&h.ID, &h.Work, &h.Chat, &h.Title, &h.Role, &h.Time, &h.Text, &h.Offset); err != nil {
			return nil, false, fmt.Errorf("store: read search hit: %w", err)
		}
		hits = append(hits, h)
	}
	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("store: iterate search hits: %w", err)
	}
	return hits, false, nil
}
