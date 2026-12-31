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
	// Compiling the Go WASI runtime under -race can itself exceed 5s.
	// Test cancellation separately with a tiny module that starts immediately.
	s := Sandbox{Module: module, MemoryMiB: 64, OutputBytes: 128, Timeout: time.Minute}
	check(t, s.validate())
	data, err := s.execute(t.Context(), []byte("example"))
	check(t, err)
	if string(data) != "checked example" {
		t.Fatalf("unexpected response %q", data)
	}
	if _, err := s.execute(t.Context(), []byte("large")); !errors.Is(err, errOutputLimit) {
		t.Fatalf("expected output limit, got %v", err)
	}
	tiny := s
	tiny.MemoryMiB = 1
	if _, err := tiny.execute(t.Context(), nil); err == nil || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected memory rejection, got %v", err)
	}
}

func TestSandboxExecutionDeadline(t *testing.T) {
	// (module (func (export "_start") (loop br 0)))
	loop := []byte{
		0, 97, 115, 109, 1, 0, 0, 0,
		1, 4, 1, 96, 0, 0,
		3, 2, 1, 0,
		7, 10, 1, 6, '_', 's', 't', 'a', 'r', 't', 0, 0,
		10, 9, 1, 7, 0, 3, 64, 12, 0, 11, 11,
	}
	s := Sandbox{Module: loop, MemoryMiB: 1, OutputBytes: 128, Timeout: 200 * time.Millisecond}
	if _, err := s.execute(t.Context(), []byte("loop")); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}
