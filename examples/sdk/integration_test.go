// Package sdk_test exercises both clients against the same offline scenario.
package sdk_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Eilen6316/workstave/examples/internal/demo"
)

func TestSDKs(t *testing.T) {
	if os.Getenv("WORKSTAVE_SDK_TEST") != "1" {
		t.Skip("opt in after building the TypeScript client")
	}
	for _, tc := range []struct{ name, command, file string }{
		{"typescript", "node", "integration.mjs"},
		{"python", "python3", "integration.py"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := demo.Config(t)
			cfg.ListenAddr = "127.0.0.1:0"
			rt := demo.Start(t, cfg)
			url, token := rt.Endpoint()
			ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, tc.command, filepath.Join("..", "..", "sdk", tc.name, tc.file))
			cmd.Env = append(os.Environ(), "WORKSTAVE_URL="+url, "WORKSTAVE_TOKEN="+token, "WORKSTAVE_PROJECT="+t.TempDir())
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("client failed: %v\n%s", err, strings.ReplaceAll(string(out), token, "[redacted]"))
			}
		})
	}
}
