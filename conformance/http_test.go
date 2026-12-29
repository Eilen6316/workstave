package conformance

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/Eilen6316/workstave/internal/daemonapi"
	"github.com/Eilen6316/workstave/internal/store"
)

func (s scenario) transport() {
	srv, err := daemonapi.New(s.db, "")
	s.check(err)
	srv.SetTaskCanceller(func(id string) bool { return id == "A" })
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	ctx, stop := context.WithTimeout(s.Context(), 10*time.Second)
	defer stop()
	request := func(method, path, body, cursor string) *http.Response {
		req, err := http.NewRequestWithContext(ctx, method, ts.URL+path, strings.NewReader(body))
		s.check(err)
		req.Header.Set("Authorization", "Bearer "+srv.Token())
		if cursor != "" {
			req.Header.Set("Last-Event-ID", cursor)
		}
		resp, err := ts.Client().Do(req)
		s.check(err)
		return resp
	}
	if s.id == "cancel" {
		s.create("A", nil, nil)
		s.check(s.begin("A", "run"))
		resp := request("POST", "/v1/tasks/A/cancel", "", "")
		defer resp.Body.Close()
		var result daemonapi.CancelTaskResult
		s.check(json.NewDecoder(resp.Body).Decode(&result))
		s.require(resp.StatusCode == 200 && result.SignalSent && result.Task.CancelRequested)
		s.require(s.get("A").State == store.TaskRunning)
		return
	}
	if s.id == "resume" {
		for range 10 {
			s.check(s.db.SetWorkPaused(ctx, "w", true))
		}
		const stream = "/v1/works/w/events/stream"
		first := request("GET", stream+"?after=9", "", "")
		defer first.Body.Close()
		reader := bufio.NewScanner(first.Body)
		s.require(s.frame(reader) == "10")
		srv.PublishLive(daemonapi.LiveEvent{WorkID: "w", EventType: "live.delta", Delta: "hello"})
		s.require(s.frame(reader) == "")
		s.check(first.Body.Close())
		s.check(s.db.SetWorkPaused(ctx, "w", false))
		next := request("GET", stream+"?after=0", "", "10")
		defer next.Body.Close()
		s.require(s.frame(bufio.NewScanner(next.Body)) == "11")
		return
	}

	create := func(goal string, want int) string {
		raw, err := json.Marshal(map[string]string{
			"op_id": "op1", "harness": "codex", "title": "CSV", "goal": goal,
		})
		s.check(err)
		resp := request("POST", "/v1/works/w/tasks", string(raw), "")
		defer resp.Body.Close()
		if resp.StatusCode != want {
			s.Fatalf("got %d, want %d", resp.StatusCode, want)
		}
		if want == http.StatusBadRequest {
			return ""
		}
		var result struct {
			Task    store.Task `json:"task"`
			Created bool       `json:"created"`
		}
		s.check(json.NewDecoder(resp.Body).Decode(&result))
		s.require(result.Created == (want == http.StatusCreated))
		return result.Task.ID
	}
	id := create("inspect", 201)
	if s.id == "task-replay" {
		s.require(create("inspect", 200) == id)
	} else {
		create("rewrite", 400)
	}
	tasks, err := s.db.TasksForWork(ctx, "w")
	s.check(err)
	s.require(len(tasks) == 1 && tasks[0].ID == id && tasks[0].Goal == "inspect")
}

func (s scenario) frame(scanner *bufio.Scanner) string {
	var id string
	var data bool
	for scanner.Scan() {
		line := scanner.Text()
		if value, ok := strings.CutPrefix(line, "id: "); ok {
			id = value
		}
		if strings.HasPrefix(line, "data: ") {
			data = true
		}
		if line == "" && data {
			return id
		}
	}
	s.Fatalf("stream ended early: %v", scanner.Err())
	return ""
}
