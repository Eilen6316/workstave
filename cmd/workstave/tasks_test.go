package main

import (
	"path/filepath"
	"testing"
)

func TestCLIStatusEventsAndTasks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "workstave.db")
	if code := run([]string{"work", "create", "-id", "work-1", "-harness", "claude", "-db", path}); code != 0 {
		t.Fatalf("work create exit=%d", code)
	}
	if code := run([]string{"conversation", "create", "-work", "work-1", "-id", "conv-a", "-db", path}); code != 0 {
		t.Fatalf("conversation create exit=%d", code)
	}
	if code := run([]string{"status", "-work", "work-1", "-db", path}); code != 0 {
		t.Fatalf("status exit=%d", code)
	}
	if code := run([]string{"task", "create", "-work", "work-1", "-id", "task-1", "-op", "op-1", "-title", "Build auth", "-goal", "Implement JWT", "-harness", "codex", "-db", path}); code != 0 {
		t.Fatalf("task create exit=%d", code)
	}
	if code := run([]string{"task", "list", "-work", "work-1", "-db", path}); code != 0 {
		t.Fatalf("task list exit=%d", code)
	}
	if code := run([]string{"task", "show", "-id", "task-1", "-db", path}); code != 0 {
		t.Fatalf("task show exit=%d", code)
	}
	if code := run([]string{"events", "-work", "work-1", "-db", path}); code != 0 {
		t.Fatalf("events exit=%d", code)
	}
	if code := run([]string{"task", "cancel", "-id", "task-1", "-db", path}); code != 0 {
		t.Fatalf("task cancel exit=%d", code)
	}
}
