package procgroup

import (
	"errors"
	"strings"
	"testing"
)

func TestLinuxStartTickHandlesCommandNamesAndExitedProcesses(t *testing.T) {
	stat := "123 (command ) with spaces) S " + strings.Repeat("0 ", 18) + "4567 0"
	if start, err := linuxStartTick(stat); err != nil || start != "4567" {
		t.Fatalf("start tick=%q err=%v", start, err)
	}
	zombie := strings.Replace(stat, ") S ", ") Z ", 1)
	if _, err := linuxStartTick(zombie); !errors.Is(err, errProcessNotFound) {
		t.Fatalf("zombie error=%v", err)
	}
	for _, invalid := range []string{"missing fields", "123 (short) S 0", strings.Replace(stat, "4567", "invalid", 1)} {
		if _, err := linuxStartTick(invalid); err == nil {
			t.Fatal("malformed process stat accepted")
		}
	}
}
