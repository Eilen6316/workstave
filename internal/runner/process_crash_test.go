package runner

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/Eilen6316/workstave/internal/procgroup"
	"github.com/Eilen6316/workstave/internal/store"
)

func TestHelperProcessDiscoveryOwner(t *testing.T) {
	path := os.Getenv("WORKSTAVE_DISCOVERY_OWNER_DB")
	if path == "" {
		t.Skip("owner crash fixture")
	}
	ctx := context.Background()
	db, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.CreateSession(ctx, "s1", "w1", "worker"); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := db.BeginFirstRun(ctx, "r1", "s1", "claude-code", "", "native-1", "op1", "intent-1"); err != nil {
		t.Fatal(err)
	}
	if err := db.AuthorizeDispatch(ctx, "r1"); err != nil {
		t.Fatal(err)
	}
	// This bounded OS fixture intentionally stays outside a Job Object to exercise discovery
	// after its owner exits. The production Windows adapters retain kill-on-owner-exit jobs.
	child := exec.Command(os.Args[0])
	child.Env = append(os.Environ(), "WORKSTAVE_DISCOVERY_CHILD_STOP="+path+".stop")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	start, err := procgroup.StartTime(child.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.RecordRunProcess(ctx, "r1", child.Process.Pid, start); err != nil {
		t.Fatal(err)
	}
	if err := db.MarkAcknowledged(ctx, "r1"); err != nil {
		t.Fatal(err)
	}
	os.Exit(73)
}

// This is an actual owner-process exit with a bounded test child, without a real Harness.
func TestOwnerCrashDiscoversRecordedProcessWithoutRedispatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "owner.db")
	owner := exec.Command(os.Args[0], "-test.run=^TestHelperProcessDiscoveryOwner$")
	owner.Env = append(os.Environ(), "WORKSTAVE_DISCOVERY_OWNER_DB="+path)
	output, err := owner.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 73 {
		t.Fatalf("owner did not crash at the expected boundary: %v %s", err, output)
	}
	ctx := context.Background()
	db, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	run, found, err := db.RunForOp(ctx, "op1")
	if err != nil || !found || !run.ProcessID.Valid || run.ProcessStartTime == "" {
		t.Fatalf("crash record=%+v found=%t err=%v", run, found, err)
	}
	t.Cleanup(func() {
		if err := os.WriteFile(path+".stop", nil, 0o600); err != nil {
			t.Error(err)
		}
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			alive, err := procgroup.Alive(int(run.ProcessID.Int64), run.ProcessStartTime)
			if err != nil {
				t.Error(err)
				return
			}
			if !alive {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Error("owned discovery child did not exit after its stop marker")
		process, err := os.FindProcess(int(run.ProcessID.Int64))
		if err == nil {
			_ = process.Kill()
			_ = process.Release()
		}
	})
	result, err := RecoverOnStart(ctx, db)
	if err != nil || result.Running != 1 || result.Unknown != 0 {
		t.Fatalf("crash recovery=%+v err=%v", result, err)
	}
	if _, _, _, err := db.BeginFirstRun(ctx, "duplicate", "s1", "claude-code", "", "native-2", "op2", "intent-2"); err == nil {
		t.Fatal("live discovered execution allowed conflicting dispatch")
	}
	if err := os.WriteFile(path+".stop", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		alive, err := procgroup.Alive(int(run.ProcessID.Int64), run.ProcessStartTime)
		if err != nil {
			t.Fatal(err)
		}
		if !alive {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("owned process did not exit")
		}
	}
	result, err = RecoverOnStart(ctx, db)
	if err != nil || result.Running != 0 || result.Unknown != 1 {
		t.Fatalf("exited process recovery=%+v err=%v", result, err)
	}
	stored, found, err := db.RunForOp(ctx, "op1")
	if err != nil || !found || stored.ID != run.ID || stored.Outcome.String != "unknown" || stored.ProcessStartTime != run.ProcessStartTime {
		t.Fatalf("reconciled execution=%+v found=%t err=%v", stored, found, err)
	}
}
