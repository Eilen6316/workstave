//go:build windows

package claudecode

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// This local shim exercises the driver boundary without contacting a real Harness.
func TestDriverRedactsEventsCallbacksAndStderr(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed; the npm-style shim needs it")
	}
	dir := t.TempDir()
	script := `const value = "ghp_" + "example".repeat(5);
console.log(JSON.stringify({type:"system",subtype:"init",system_prompt:value}));
console.log(JSON.stringify({type:"result",subtype:"success",result:value}));
console.error("Bearer " + "example".repeat(5));`
	if err := os.WriteFile(filepath.Join(dir, "output.js"), []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "shim.cmd")
	if err := os.WriteFile(bin, []byte("@ECHO off\r\nnode \"%~dp0output.js\" %*\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := Run(context.Background(), Options{
		Bin: bin, Dir: dir, SessionID: "redaction-test", CaptureSystemPrompt: true,
		OnEvent: func(event Event) {
			if strings.Contains(string(event.Raw), "example") || strings.Contains(event.Result, "example") {
				t.Error("callback received a synthetic credential")
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Events) != 2 || result.Events[1].Result != "ghp_<redacted>" || result.SystemPrompt != "ghp_<redacted>" {
		t.Fatal("driver did not return the expected masked events and prompt")
	}
	if strings.TrimSpace(result.Stderr) != "Bearer <redacted>" {
		t.Fatal("stderr did not contain the expected masked credential")
	}
}
