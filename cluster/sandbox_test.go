package cluster

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

func TestWASI(t *testing.T) {
	path := os.Getenv("WORKSTAVE_TEST_WASM")
	if path == "" {
		t.Skip("build testdata/offline for wasip1/wasm and set WORKSTAVE_TEST_WASM")
	}
	module, err := os.ReadFile(path)
	check(t, err)
	s := Sandbox{Module: module, MemoryMiB: 64, OutputBytes: 128, Timeout: 5 * time.Second}
	check(t, s.validate())
	data, err := s.execute(t.Context(), []byte("example"))
	check(t, err)
	if string(data) != "checked example" {
		t.Fatalf("unexpected response %q", data)
	}
	if _, err := s.execute(t.Context(), []byte("large")); err == nil {
		t.Fatal("output limit ignored")
	}
	tiny := s
	tiny.MemoryMiB = 1
	if _, err := tiny.execute(t.Context(), nil); err == nil {
		t.Fatal("memory limit ignored")
	}
	s.Timeout = 200 * time.Millisecond
	if _, err := s.execute(t.Context(), []byte("loop")); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}
