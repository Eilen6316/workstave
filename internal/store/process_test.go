package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/Eilen6316/workstave/internal/outcome"
)

func TestRunProcessIdentityIsImmutableAndRequiresDispatch(t *testing.T) {
	db := openWithSession(t)
	ctx := context.Background()
	seedRunForSession(t, db, "process-run", "process-session")
	if err := db.RecordRunProcess(ctx, "process-run", 123, "start-1"); err == nil {
		t.Fatal("pending Run accepted a process")
	}
	if err := db.AuthorizeDispatch(ctx, "process-run"); err != nil {
		t.Fatal(err)
	}
	if err := db.RecordRunProcess(ctx, "process-run", 123, "start-1"); err != nil {
		t.Fatal(err)
	}
	if err := db.RecordRunProcess(ctx, "process-run", 123, "start-2"); err == nil {
		t.Fatal("process start identity was overwritten")
	}
	run, found, err := db.RunForOp(ctx, "op-process-run")
	if err != nil || !found || run.ProcessID.Int64 != 123 || run.ProcessStartTime != "start-1" {
		t.Fatalf("stored process=%+v found=%t err=%v", run, found, err)
	}
	if err := db.FinishRun(ctx, "process-run", outcome.Completed); err != nil {
		t.Fatal(err)
	}
	if err := db.RecordRunProcess(ctx, "process-run", 456, "start-3"); err == nil {
		t.Fatal("terminal Run accepted another process")
	}
}

func TestOpenMigratesRunProcessIdentityFromV6(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v6.db")
	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	seedRunForSession(t, db, "legacy", "legacy-session")
	if err := db.AuthorizeDispatch(ctx, "legacy"); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		`ALTER TABLE runs DROP COLUMN process_id`,
		`ALTER TABLE runs DROP COLUMN process_start_time`,
		`PRAGMA user_version = 6`,
	} {
		if _, err := db.sql.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	run, found, err := db.RunForOp(ctx, "op-legacy")
	if err != nil || !found || run.ProcessID.Valid || run.ProcessStartTime != "" {
		t.Fatalf("legacy process=%+v found=%t err=%v", run, found, err)
	}
	result, err := db.RecoverOnStart(ctx)
	if err != nil || result.Unknown != 1 || result.Running != 0 {
		t.Fatalf("legacy recovery=%+v err=%v", result, err)
	}
}

func TestRecoveryPreservesOnlyMatchingLiveProcessEvidence(t *testing.T) {
	db := openWithSession(t)
	ctx := context.Background()
	for _, id := range []string{"live", "reused", "unrecorded"} {
		seedRunForSession(t, db, id, "s-"+id)
		if err := db.AuthorizeDispatch(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"live", "reused"} {
		if err := db.RecordRunProcess(ctx, id, 123, "start-1"); err != nil {
			t.Fatal(err)
		}
	}
	result, err := db.RecoverOnStart(ctx,
		Run{ID: "live", ProcessID: sql.NullInt64{Int64: 123, Valid: true}, ProcessStartTime: "start-1"},
		Run{ID: "reused", ProcessID: sql.NullInt64{Int64: 123, Valid: true}, ProcessStartTime: "start-2"},
	)
	if err != nil || result.Running != 1 || result.Unknown != 2 {
		t.Fatalf("recovery=%+v err=%v", result, err)
	}
	if got := outcomeOf(t, db, "live"); got != "" {
		t.Fatalf("matching live Run outcome=%s", got)
	}
	for _, id := range []string{"reused", "unrecorded"} {
		if got := outcomeOf(t, db, id); got != "unknown" {
			t.Fatalf("Run %s outcome=%s", id, got)
		}
	}
}
