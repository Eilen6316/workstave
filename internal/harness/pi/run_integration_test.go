package pi

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Eilen6316/workstave/internal/outcome"
)

// TestRealCreateThenResume exercises a real `pi --mode json` session Create followed by Resume.
// Opt-in and billable: only runs when WORKSTAVE_REAL_HARNESS=1.
func TestRealCreateThenResume(t *testing.T) {
	if os.Getenv("WORKSTAVE_REAL_HARNESS") != "1" {
		t.Skip("set WORKSTAVE_REAL_HARNESS=1 to run billable real Pi CLI test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	dir := t.TempDir()
	sessionID := "workstave-pi-probe-" + time.Now().Format("20060102150405")

	var ack1 string
	res1, err := Run(ctx, Options{
		Dir:       dir,
		SessionID: sessionID,
		Prompt:    "The weekly report format for this project is TSV. Do not run tools; reply with Noted.",
		OnEvent: func(ev Event) {
			if ev.Type == "session" {
				ack1 = ev.ID
			}
		},
	})
	if err != nil {
		t.Fatalf("first pi run: %v (stderr=%s)", err, res1.Stderr)
	}
	if res1.Outcome() != outcome.Completed || ack1 != sessionID {
		t.Logf("first pi run fail_message=%q final_text=%q exit=%d events=%d", res1.FailMessage, res1.FinalText(), res1.ExitCode, len(res1.Events))
		for i, ev := range res1.Events {
			t.Logf("ev[%d] type=%s stopReason=%s aborted=%t err=%q", i, ev.Type, ev.Message.StopReason, ev.Aborted, ev.Message.ErrorMessage)
		}
		t.Fatalf("first pi run outcome=%q ack=%q want completed and %q (stderr=%s)", res1.Outcome(), ack1, sessionID, res1.Stderr)
	}

	var ack2 string
	res2, err := Run(ctx, Options{
		Dir:       dir,
		SessionID: sessionID,
		Prompt:    "What weekly report format was stated earlier? Do not run tools; reply with the format name only.",
		OnEvent: func(ev Event) {
			if ev.Type == "session" {
				ack2 = ev.ID
			}
		},
	})
	if err != nil {
		t.Fatalf("second pi run: %v (stderr=%s)", err, res2.Stderr)
	}
	if res2.Outcome() != outcome.Completed || ack2 != sessionID {
		t.Fatalf("second pi run outcome=%q ack=%q want completed and %q (stderr=%s)", res2.Outcome(), ack2, sessionID, res2.Stderr)
	}
	if !strings.Contains(strings.ToUpper(res2.FinalText()), "TSV") {
		t.Fatalf("resume did not recall format: %q", res2.FinalText())
	}
}
