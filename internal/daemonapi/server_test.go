package daemonapi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Eilen6316/workstave/internal/outcome"
	"github.com/Eilen6316/workstave/internal/store"
	"github.com/Eilen6316/workstave/internal/worktree"
)

func openTestAPI(t *testing.T) (*Server, *store.DB, *httptest.Server) {
	t.Helper()
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "workstave.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	srv, err := New(db, "test-local-token")
	if err != nil {
		t.Fatal(err)
	}
	srv.pollInterval = 20 * time.Millisecond
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return srv, db, ts
}

func doJSON(t *testing.T, ts *httptest.Server, token, method, path string, body any) *http.Response {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, ts.URL+path, reader)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestListenLoopbackRejectsNonLoopbackAddresses(t *testing.T) {
	if ln, err := ListenLoopback("0.0.0.0:0"); err == nil {
		_ = ln.Close()
		t.Fatal("ListenLoopback accepted non-loopback 0.0.0.0")
	}
	ln, err := ListenLoopback("127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenLoopback rejected 127.0.0.1: %v", err)
	}
	_ = ln.Close()
}

func TestAuthAndFastPathEndpoints(t *testing.T) {
	srv, _, ts := openTestAPI(t)

	// Missing or invalid token rejected.
	resp := doJSON(t, ts, "", http.MethodGet, "/v1/health", nil)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status=%d, want 401", resp.StatusCode)
	}
	resp = doJSON(t, ts, "wrong-token", http.MethodGet, "/v1/health", nil)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong-token status=%d, want 401", resp.StatusCode)
	}

	// Create Work, Conversation, accept message, inspect status, pause/unpause, create & cancel task.
	resp = doJSON(t, ts, srv.Token(), http.MethodPost, "/v1/works", map[string]any{
		"id": "work-1", "harness": "claude-code", "working_dir": "/repo",
	})
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create work status=%d, want 201", resp.StatusCode)
	}

	resp = doJSON(t, ts, srv.Token(), http.MethodPost, "/v1/works/work-1/conversations", map[string]any{"id": "conv-a"})
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create conv status=%d, want 201", resp.StatusCode)
	}

	resp = doJSON(t, ts, srv.Token(), http.MethodPost, "/v1/conversations/conv-a/messages", map[string]any{
		"message_id": "msg-1", "body": "Use JWT.",
	})
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("accept message status=%d, want 202", resp.StatusCode)
	}

	resp = doJSON(t, ts, srv.Token(), http.MethodPost, "/v1/works/work-1/pause", nil)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("pause status=%d, want 200", resp.StatusCode)
	}

	resp = doJSON(t, ts, srv.Token(), http.MethodGet, "/v1/works/work-1/status", nil)
	var status store.WorkQueueStatus
	if err := json.NewDecoder(resp.Body).Decode(&status); err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if !status.Paused || status.PendingCount != 1 || status.MainState != "idle" {
		t.Fatalf("status=%+v", status)
	}

	resp = doJSON(t, ts, srv.Token(), http.MethodPost, "/v1/works/work-1/tasks", map[string]any{
		"id": "task-1", "op_id": "op-1", "title": "Build auth", "goal": "Implement JWT", "harness": "codex",
	})
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create task status=%d, want 201", resp.StatusCode)
	}

	// Idempotent task creation returns 200.
	resp = doJSON(t, ts, srv.Token(), http.MethodPost, "/v1/works/work-1/tasks", map[string]any{
		"id": "task-1-dup", "op_id": "op-1", "title": "Build auth", "goal": "Implement JWT", "harness": "codex",
	})
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("idempotent task status=%d, want 200", resp.StatusCode)
	}

	var cancelledSignalID string
	srv.SetTaskCanceller(func(taskID string) bool {
		cancelledSignalID = taskID
		return true
	})
	resp = doJSON(t, ts, srv.Token(), http.MethodPost, "/v1/tasks/task-1/cancel", nil)
	var cancelResp struct {
		Task       store.Task `json:"task"`
		SignalSent bool       `json:"signal_sent"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&cancelResp); err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || cancelResp.Task.State != store.TaskCancelled || !cancelResp.SignalSent || cancelledSignalID != "task-1" {
		t.Fatalf("cancel task status=%d resp=%+v signalID=%q", resp.StatusCode, cancelResp, cancelledSignalID)
	}
}

func TestSSEEventStreamAndCursorReconnect(t *testing.T) {
	srv, db, ts := openTestAPI(t)
	ctx := context.Background()
	if err := db.CreateWork(ctx, "work-sse", "main-sse"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conv-a", "work-sse"); err != nil {
		t.Fatal(err)
	}

	// Stream 1: connect, trigger one event, read it, then disconnect (Detach).
	streamCtx1, cancel1 := context.WithTimeout(ctx, 5*time.Second)
	defer cancel1()
	req1, err := http.NewRequestWithContext(streamCtx1, http.MethodGet, ts.URL+"/v1/works/work-sse/events/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	req1.Header.Set("Authorization", "Bearer "+srv.Token())
	resp1, err := http.DefaultClient.Do(req1)
	if err != nil {
		t.Fatal(err)
	}
	defer resp1.Body.Close()
	if resp1.StatusCode != http.StatusOK || !strings.HasPrefix(resp1.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("SSE headers=%v status=%d", resp1.Header, resp1.StatusCode)
	}

	if _, err := db.AcceptUserMessage(ctx, "msg-1", "conv-a", "Hello SSE", nil); err != nil {
		t.Fatal(err)
	}
	firstID, firstType := readOneSSEEvent(t, bufio.NewScanner(resp1.Body))
	if firstID == "" || firstType != "mailbox.accepted" {
		t.Fatalf("first SSE event id=%q type=%q", firstID, firstType)
	}
	cancel1()
	_ = resp1.Body.Close()

	// While disconnected, emit another event.
	if err := db.SetWorkPaused(ctx, "work-sse", true); err != nil {
		t.Fatal(err)
	}

	// Stream 2: reconnect with Last-Event-ID and receive only the missed pause event.
	streamCtx2, cancel2 := context.WithTimeout(ctx, 5*time.Second)
	defer cancel2()
	req2, err := http.NewRequestWithContext(streamCtx2, http.MethodGet, ts.URL+"/v1/works/work-sse/events/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	req2.Header.Set("Authorization", "Bearer "+srv.Token())
	req2.Header.Set("Last-Event-ID", firstID)
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()

	secondID, secondType := readOneSSEEvent(t, bufio.NewScanner(resp2.Body))
	if secondID == firstID || secondType != "work.paused" {
		t.Fatalf("reconnected SSE event id=%q type=%q, want work.paused after %q", secondID, secondType, firstID)
	}

	// Ephemeral live streaming event arrives on the same SSE stream with NO id cursor.
	streamCtx3, cancel3 := context.WithTimeout(ctx, 5*time.Second)
	defer cancel3()
	req3, err := http.NewRequestWithContext(streamCtx3, http.MethodGet, ts.URL+"/v1/works/work-sse/events/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	req3.Header.Set("Authorization", "Bearer "+srv.Token())
	req3.Header.Set("Last-Event-ID", secondID)
	resp3, err := http.DefaultClient.Do(req3)
	if err != nil {
		t.Fatal(err)
	}
	defer resp3.Body.Close()

	go func() {
		time.Sleep(40 * time.Millisecond)
		srv.PublishLive(LiveEvent{
			EventType:      "live.delta",
			WorkID:         "work-sse",
			ConversationID: "conv-a",
			MessageID:      "msg-1",
			RunID:          "r-live",
			Delta:          "Hello live",
		})
	}()
	liveID, liveType := readOneSSEEvent(t, bufio.NewScanner(resp3.Body))
	if liveID != "" || liveType != "live.delta" {
		t.Fatalf("ephemeral SSE event id=%q type=%q, want empty id and live.delta", liveID, liveType)
	}
}

func readOneSSEEvent(t *testing.T, scanner *bufio.Scanner) (string, string) {
	t.Helper()
	var id, eventType string
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if id != "" || eventType != "" {
				return id, eventType
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		if v, ok := strings.CutPrefix(line, "id: "); ok {
			id = v
		} else if v, ok := strings.CutPrefix(line, "event: "); ok {
			eventType = v
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("read SSE stream: %v", err)
	}
	t.Fatal("SSE stream ended before an event arrived")
	return "", ""
}

func TestDelegationPolicyConcurrencyAndWorkerEventMessages(t *testing.T) {
	ctx := context.Background()
	srv, db, ts := openTestAPI(t)

	if err := db.CreateWorkWithHarness(ctx, "work-api-pol", "main-pol", "claude-code", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conv-pol", "work-api-pol"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AcceptUserMessage(ctx, "msg-origin-pol", "conv-pol", "Delegate task", nil); err != nil {
		t.Fatal(err)
	}

	// Update delegation policy including max_concurrent_workers=3.
	body := `{"worker_harnesses":["codex"],"delegation_mode":"auto","max_concurrent_workers":3}`
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+"/v1/works/work-api-pol/delegation-policy", bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+srv.Token())
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delegation-policy status=%d, want 200", resp.StatusCode)
	}
	var updated store.Work
	if err := json.NewDecoder(resp.Body).Decode(&updated); err != nil {
		t.Fatal(err)
	}
	if updated.MaxConcurrentWorkers != 3 {
		t.Fatalf("MaxConcurrentWorkers=%d, want 3", updated.MaxConcurrentWorkers)
	}

	// Status endpoint reflects max_concurrent_workers.
	client := NewClient(RuntimeInfo{URL: ts.URL, Token: srv.Token()})
	status, err := client.WorkStatus(ctx, "work-api-pol")
	if err != nil {
		t.Fatal(err)
	}
	if status.MaxConcurrentWorkers != 3 {
		t.Fatalf("WorkStatus.MaxConcurrentWorkers=%d, want 3", status.MaxConcurrentWorkers)
	}

	// Enqueue a worker_event completion review and verify messages endpoint exposes SourceKind.
	if _, _, err := db.CreateTask(ctx, store.TaskSpec{
		ID: "task-pol-1", WorkID: "work-api-pol", OpID: "op-pol-1", Title: "Check API", Goal: "Verify endpoint",
		Harness: "codex", WorkerSessionID: "ws-pol-1", ControllerEpoch: 1, SourceMessageID: "msg-origin-pol",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.BeginTaskRun(ctx, store.TaskRunStart{
		TaskID: "task-pol-1", RunID: "r-pol-1", OpID: "op-r-pol-1", Harness: "codex", WorkingDir: t.TempDir(), IntentHash: "ih-pol-1",
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.CompleteTaskRun(ctx, "task-pol-1", "r-pol-1", outcome.Completed, "API verified."); err != nil {
		t.Fatal(err)
	}
	if _, enqueued, err := db.EnqueueTaskCompletionReview(ctx, "task-pol-1", "r-pol-1"); err != nil || !enqueued {
		t.Fatalf("EnqueueTaskCompletionReview=(%v,%v)", enqueued, err)
	}

	msgReq, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/v1/conversations/conv-pol/messages", nil)
	if err != nil {
		t.Fatal(err)
	}
	msgReq.Header.Set("Authorization", "Bearer "+srv.Token())
	msgResp, err := http.DefaultClient.Do(msgReq)
	if err != nil {
		t.Fatal(err)
	}
	defer msgResp.Body.Close()
	if msgResp.StatusCode != http.StatusOK {
		t.Fatalf("messages status=%d, want 200", msgResp.StatusCode)
	}
	var payload struct {
		Messages []store.Message `json:"messages"`
	}
	if err := json.NewDecoder(msgResp.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Messages) != 2 || payload.Messages[1].SourceKind != "worker_event" {
		t.Fatalf("messages=%+v, want 2 messages with second SourceKind=worker_event", payload.Messages)
	}
}

func TestTaskDiffAndMergeEndpoints(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not available")
	}
	ctx := context.Background()
	srv, db, ts := openTestAPI(t)

	repo := t.TempDir()
	runGit := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, string(out))
		}
	}
	runGit(repo, "init")
	runGit(repo, "config", "user.email", "test@workstave.local")
	runGit(repo, "config", "user.name", "Workstave Test")
	if err := os.WriteFile(filepath.Join(repo, "base.txt"), []byte("base\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(repo, "add", "base.txt")
	runGit(repo, "commit", "-m", "Base commit")

	if err := db.CreateWorkWithHarness(ctx, "work-merge-api", "main-m", "claude-code", repo); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.CreateTask(ctx, store.TaskSpec{
		ID: "task-m1", WorkID: "work-merge-api", OpID: "op-m1", Title: "Add API feature", Goal: "Write api.go",
		Harness: "codex", WorkingDir: repo, WorkerSessionID: "ws-m1", ControllerEpoch: 1,
	}); err != nil {
		t.Fatal(err)
	}
	wtDir := filepath.Join(t.TempDir(), "wt-task-m1")
	branch := "workstave/task-m1"
	if _, _, err := worktree.EnsureWorktree(ctx, repo, wtDir, branch); err != nil {
		t.Fatal(err)
	}
	if err := db.SetTaskWorktree(ctx, "task-m1", wtDir, branch); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wtDir, "api.go"), []byte("package api\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(wtDir, "add", "api.go")
	runGit(wtDir, "commit", "-m", "Add api.go")

	if _, err := db.BeginTaskRun(ctx, store.TaskRunStart{
		TaskID: "task-m1", RunID: "r-m1", OpID: "op-r-m1", Harness: "codex", WorkingDir: wtDir, IntentHash: "ih-m1",
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.CompleteTaskRun(ctx, "task-m1", "r-m1", outcome.Completed, "Added api.go"); err != nil {
		t.Fatal(err)
	}

	// GET /v1/tasks/task-m1/diff
	diffReq, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/v1/tasks/task-m1/diff", nil)
	if err != nil {
		t.Fatal(err)
	}
	diffReq.Header.Set("Authorization", "Bearer "+srv.Token())
	diffResp, err := http.DefaultClient.Do(diffReq)
	if err != nil {
		t.Fatal(err)
	}
	defer diffResp.Body.Close()
	if diffResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /diff status=%d, want 200", diffResp.StatusCode)
	}
	var diff worktree.DiffSummary
	if err := json.NewDecoder(diffResp.Body).Decode(&diff); err != nil {
		t.Fatal(err)
	}
	if !diff.HasWorktree || !diff.CanMerge || diff.CommitsAhead != 1 || !strings.Contains(diff.Patch, "package api") {
		t.Fatalf("unexpected diff response: %+v", diff)
	}

	// POST /v1/tasks/task-m1/merge
	mergeReq, err := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+"/v1/tasks/task-m1/merge", bytes.NewBufferString(`{"cleanup_worktree":true}`))
	if err != nil {
		t.Fatal(err)
	}
	mergeReq.Header.Set("Authorization", "Bearer "+srv.Token())
	mergeReq.Header.Set("Content-Type", "application/json")
	mergeResp, err := http.DefaultClient.Do(mergeReq)
	if err != nil {
		t.Fatal(err)
	}
	defer mergeResp.Body.Close()
	if mergeResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /merge status=%d, want 200", mergeResp.StatusCode)
	}
	var mergeRes worktree.MergeResult
	if err := json.NewDecoder(mergeResp.Body).Decode(&mergeRes); err != nil {
		t.Fatal(err)
	}
	if !mergeRes.Merged || !mergeRes.WorktreeRemoved {
		t.Fatalf("unexpected merge result: %+v", mergeRes)
	}
	if _, err := os.Stat(filepath.Join(repo, "api.go")); err != nil {
		t.Fatalf("merged api.go missing in repo: %v", err)
	}
}
