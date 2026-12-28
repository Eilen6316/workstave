package daemonapi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Eilen6316/workstave/internal/store"
)

// Client is a thin authenticated HTTP/JSON and SSE client for a local Workstave Daemon.
type Client struct {
	baseURL string
	token   string
	http    *http.Client
	stream  *http.Client
}

// MailboxStatus combines the persisted Mailbox record with its associated assistant reply if any.
type MailboxStatus struct {
	Item  store.MailboxItem `json:"item"`
	Reply *store.Message    `json:"reply,omitempty"`
}

// TaskDetail aggregates a Task Contract with its dependency status, artifacts, and Run history.
type TaskDetail struct {
	Task       store.Task            `json:"task"`
	Dependency store.DependencyCheck `json:"dependency"`
	Artifacts  []store.TaskArtifact  `json:"artifacts"`
	Runs       []store.TaskRunRecord `json:"runs"`
}

// CancelTaskResult distinguishes persisted cancellation acceptance from live process signaling.
type CancelTaskResult struct {
	Task       store.Task `json:"task"`
	SignalSent bool       `json:"signal_sent"`
}

// CreateTaskRequest matches POST /v1/works/{workID}/tasks.
type CreateTaskRequest struct {
	ID                 string               `json:"id,omitempty"`
	OpID               string               `json:"op_id,omitempty"`
	Title              string               `json:"title"`
	Goal               string               `json:"goal"`
	AcceptanceCriteria string               `json:"acceptance_criteria,omitempty"`
	Harness            string               `json:"harness"`
	WorkingDir         string               `json:"working_dir,omitempty"`
	SourceMessageID    string               `json:"source_message_id,omitempty"`
	ControllerEpoch    int64                `json:"controller_epoch,omitempty"`
	DependsOn          []string             `json:"depends_on,omitempty"`
	InputRefs          []store.TaskInputRef `json:"input_refs,omitempty"`
}

// NewClient constructs a Client from RuntimeInfo.
func NewClient(info RuntimeInfo) *Client {
	return &Client{
		baseURL: strings.TrimRight(info.URL, "/"),
		token:   info.Token,
		http:    &http.Client{Timeout: 10 * time.Second},
		stream:  &http.Client{}, // SSE streams stay open until ctx cancellation
	}
}

func (c *Client) do(ctx context.Context, method, path string, body any, out any) (int, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, fmt.Errorf("daemonapi client: encode request: %w", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		var errBody struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&errBody)
		if errBody.Error != "" {
			return resp.StatusCode, fmt.Errorf("daemon API (%d): %s", resp.StatusCode, errBody.Error)
		}
		return resp.StatusCode, fmt.Errorf("daemon API returned status %d", resp.StatusCode)
	}
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return resp.StatusCode, fmt.Errorf("daemonapi client: decode response: %w", err)
		}
	}
	return resp.StatusCode, nil
}

// Health verifies the local Daemon is reachable and accepts the bearer token.
func (c *Client) Health(ctx context.Context) error {
	_, err := c.do(ctx, http.MethodGet, "/v1/health", nil, nil)
	return err
}

// WorkStatus queries Fast Path queue and Main activity status.
func (c *Client) WorkStatus(ctx context.Context, workID string) (store.WorkQueueStatus, error) {
	var out store.WorkQueueStatus
	_, err := c.do(ctx, http.MethodGet, "/v1/works/"+url.PathEscape(workID)+"/status", nil, &out)
	return out, err
}

// WorkEvents fetches cursor-paginated durable Work events.
func (c *Client) WorkEvents(ctx context.Context, workID string, after int64, limit int) ([]store.WorkEvent, error) {
	var out struct {
		Events []store.WorkEvent `json:"events"`
	}
	q := fmt.Sprintf("?after=%d&limit=%d", after, limit)
	_, err := c.do(ctx, http.MethodGet, "/v1/works/"+url.PathEscape(workID)+"/events"+q, nil, &out)
	return out.Events, err
}

// SetPaused pauses or unpauses dispatch authorization for a Work.
func (c *Client) SetPaused(ctx context.Context, workID string, paused bool) error {
	action := "unpause"
	if paused {
		action = "pause"
	}
	_, err := c.do(ctx, http.MethodPost, "/v1/works/"+url.PathEscape(workID)+"/"+action, nil, nil)
	return err
}

// AcceptMessage submits a natural-language Conversation message idempotently.
func (c *Client) AcceptMessage(ctx context.Context, conversationID, messageID, body string) (store.MailboxItem, error) {
	var out store.MailboxItem
	_, err := c.do(ctx, http.MethodPost, "/v1/conversations/"+url.PathEscape(conversationID)+"/messages", map[string]string{
		"message_id": messageID,
		"body":       body,
	}, &out)
	return out, err
}

// MailboxStatus reads the current Mailbox item and its associated assistant reply if completed.
func (c *Client) MailboxStatus(ctx context.Context, messageID string) (MailboxStatus, error) {
	var out MailboxStatus
	_, err := c.do(ctx, http.MethodGet, "/v1/mailbox/"+url.PathEscape(messageID), nil, &out)
	return out, err
}

// CreateTask creates or idempotently looks up a Task Contract under workID.
func (c *Client) CreateTask(ctx context.Context, workID string, req CreateTaskRequest) (store.Task, bool, error) {
	var out struct {
		Task    store.Task `json:"task"`
		Created bool       `json:"created"`
	}
	_, err := c.do(ctx, http.MethodPost, "/v1/works/"+url.PathEscape(workID)+"/tasks", req, &out)
	return out.Task, out.Created, err
}

// ListTasks returns all Tasks belonging to workID.
func (c *Client) ListTasks(ctx context.Context, workID string) ([]store.Task, error) {
	var out struct {
		Tasks []store.Task `json:"tasks"`
	}
	_, err := c.do(ctx, http.MethodGet, "/v1/works/"+url.PathEscape(workID)+"/tasks", nil, &out)
	return out.Tasks, err
}

// GetTask returns a Task with its dependency evaluation, artifacts, and Run attempts.
func (c *Client) GetTask(ctx context.Context, taskID string) (TaskDetail, error) {
	var out TaskDetail
	_, err := c.do(ctx, http.MethodGet, "/v1/tasks/"+url.PathEscape(taskID), nil, &out)
	return out, err
}

// AcceptTask accepts a pending_acceptance Task via the Daemon API.
func (c *Client) AcceptTask(ctx context.Context, taskID string) (store.Task, error) {
	var out store.Task
	_, err := c.do(ctx, http.MethodPost, "/v1/tasks/"+url.PathEscape(taskID)+"/accept", nil, &out)
	return out, err
}

// CancelTask persists cancellation and triggers live process-tree signaling on the Daemon.
func (c *Client) CancelTask(ctx context.Context, taskID string) (CancelTaskResult, error) {
	var out CancelTaskResult
	_, err := c.do(ctx, http.MethodPost, "/v1/tasks/"+url.PathEscape(taskID)+"/cancel", nil, &out)
	return out, err
}

// ReconcileTask explicitly resolves a Task in needs_reconciliation via the Daemon API.
func (c *Client) ReconcileTask(ctx context.Context, taskID, resolution, note string) (store.Task, error) {
	var out store.Task
	_, err := c.do(ctx, http.MethodPost, "/v1/tasks/"+url.PathEscape(taskID)+"/reconcile", map[string]any{
		"resolution": resolution,
		"note":       note,
	}, &out)
	return out, err
}

// WorkNotifications fetches actionable Work-level notifications via the Daemon API.
func (c *Client) WorkNotifications(ctx context.Context, workID string) ([]store.WorkNotification, error) {
	var out struct {
		Notifications []store.WorkNotification `json:"notifications"`
	}
	_, err := c.do(ctx, http.MethodGet, "/v1/works/"+url.PathEscape(workID)+"/notifications", nil, &out)
	return out.Notifications, err
}

// StreamEvents subscribes to a Work's SSE stream starting strictly after afterCursor.
// It delivers each decoded WorkEvent to onEvent until onEvent returns false, ctx is cancelled,
// or the stream encounters an error.
func (c *Client) StreamEvents(ctx context.Context, workID string, afterCursor int64, onEvent func(store.WorkEvent) bool) error {
	path := "/v1/works/" + url.PathEscape(workID) + "/events/stream"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "text/event-stream")
	if afterCursor > 0 {
		req.Header.Set("Last-Event-ID", strconv.FormatInt(afterCursor, 10))
	}
	resp, err := c.stream.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("daemon API SSE returned status %d", resp.StatusCode)
	}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 2*1024*1024)
	var dataLines []string
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if len(dataLines) > 0 {
				var evt store.WorkEvent
				if err := json.Unmarshal([]byte(strings.Join(dataLines, "\n")), &evt); err != nil {
					return fmt.Errorf("daemonapi client: decode SSE event: %w", err)
				}
				dataLines = dataLines[:0]
				if !onEvent(evt) {
					return nil
				}
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		if data, ok := strings.CutPrefix(line, "data:"); ok {
			dataLines = append(dataLines, strings.TrimPrefix(data, " "))
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return ctx.Err()
}
