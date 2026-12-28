// Package daemonapi serves the local loopback HTTP/JSON and SSE API for host applications.
//
// All endpoints require a local bearer token and bind strictly to loopback addresses.
// Structured queries, pause/unpause, event subscriptions, and task controls run on the Fast
// Path without waiting for Main inference.
package daemonapi

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/Eilen6316/workstave/internal/store"
)

// Server exposes the Workstave Daemon over local loopback HTTP/JSON and SSE.
type Server struct {
	db           *store.DB
	token        string
	pollInterval time.Duration
	cancelTask   func(taskID string) bool
	live         *liveHub
	mux          *http.ServeMux
}

// New constructs an authenticated Daemon API server backed by db. If token is empty, a random
// 256-bit bearer token is generated.
func New(db *store.DB, token string) (*Server, error) {
	if db == nil {
		return nil, fmt.Errorf("daemonapi: store is required")
	}
	if token == "" {
		var raw [32]byte
		if _, err := rand.Read(raw[:]); err != nil {
			return nil, fmt.Errorf("daemonapi: generate bearer token: %w", err)
		}
		token = hex.EncodeToString(raw[:])
	}
	s := &Server{
		db:           db,
		token:        token,
		pollInterval: 100 * time.Millisecond,
		live:         newLiveHub(),
		mux:          http.NewServeMux(),
	}
	s.registerRoutes()
	return s, nil
}

// Token returns the bearer token required in the Authorization header.
func (s *Server) Token() string { return s.token }

// SetTaskCanceller wires a Runtime callback that signals an in-flight Worker process tree
// after RequestCancelTask has been persisted.
func (s *Server) SetTaskCanceller(fn func(taskID string) bool) {
	s.cancelTask = fn
}

// PublishLive fans out an ephemeral streaming update to active SSE clients subscribed to
// evt.WorkID without touching SQLite or advancing durable event cursors.
func (s *Server) PublishLive(evt LiveEvent) {
	s.live.publish(evt)
}

// Handler returns the authenticated HTTP handler.
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.authorized(r) {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		s.mux.ServeHTTP(w, r)
	})
}

// ListenLoopback binds a TCP listener strictly on a loopback interface (127.0.0.1, ::1, or localhost).
func ListenLoopback(addr string) (net.Listener, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("daemonapi: invalid listen address %q: %w", addr, err)
	}
	if host != "localhost" {
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			return nil, fmt.Errorf("daemonapi: listen address %q must be loopback", addr)
		}
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("daemonapi: listen on %q: %w", addr, err)
	}
	return ln, nil
}

// Serve runs the HTTP server on ln until ctx is cancelled, then performs a bounded graceful shutdown.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	requests, cancel := context.WithCancel(ctx)
	defer cancel()
	srv := &http.Server{
		Handler:           s.Handler(),
		BaseContext:       func(net.Listener) context.Context { return requests },
		ReadHeaderTimeout: 10 * time.Second,
	}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	var serveErr error
	select {
	case serveErr = <-served:
		cancel()
	case <-ctx.Done():
	}
	shutdown, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	shutdownErr := srv.Shutdown(shutdown)
	if shutdownErr != nil {
		shutdownErr = errors.Join(shutdownErr, srv.Close())
	}
	if serveErr == nil {
		serveErr = <-served
	}
	if errors.Is(serveErr, http.ErrServerClosed) {
		serveErr = nil
	}
	return errors.Join(serveErr, shutdownErr)
}

func (s *Server) authorized(r *http.Request) bool {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	const prefix = "Bearer "
	if !strings.HasPrefix(header, prefix) {
		return false
	}
	supplied := header[len(prefix):]
	return len(supplied) == len(s.token) && subtle.ConstantTimeCompare([]byte(supplied), []byte(s.token)) == 1
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /v1/health", s.handleHealth)
	s.mux.HandleFunc("GET /v1/harnesses", s.handleListHarnesses)
	s.mux.HandleFunc("POST /v1/messages/search", s.handleMessageSearch)
	s.mux.HandleFunc("GET /v1/works", s.handleListWorks)
	s.mux.HandleFunc("POST /v1/works", s.handleCreateWork)
	s.mux.HandleFunc("GET /v1/works/{workID}", s.handleGetWork)
	s.mux.HandleFunc("DELETE /v1/works/{workID}", s.handleDeleteWork)
	s.mux.HandleFunc("POST /v1/works/{workID}/archive", s.handleArchiveWork)
	s.mux.HandleFunc("POST /v1/works/{workID}/harness", s.handleSwitchWorkHarness)
	s.mux.HandleFunc("POST /v1/works/{workID}/model", s.handleUpdateWorkModel)
	s.mux.HandleFunc("POST /v1/works/{workID}/delegation-policy", s.handleUpdateDelegationPolicy)
	s.mux.HandleFunc("GET /v1/works/{workID}/console", s.handleWorkConsole)
	s.mux.HandleFunc("GET /v1/works/{workID}/status", s.handleWorkStatus)
	s.mux.HandleFunc("GET /v1/works/{workID}/topology", s.handleWorkTopology)
	s.mux.HandleFunc("GET /v1/works/{workID}/usage", s.handleWorkUsage)
	s.mux.HandleFunc("POST /v1/works/{workID}/facts", s.handleUpsertWorkFact)
	s.mux.HandleFunc("GET /v1/works/{workID}/facts/history", s.handleWorkFactHistory)
	s.mux.HandleFunc("GET /v1/works/{workID}/notifications", s.handleWorkNotifications)
	s.mux.HandleFunc("POST /v1/works/{workID}/pause", s.handleSetPaused(true))
	s.mux.HandleFunc("POST /v1/works/{workID}/unpause", s.handleSetPaused(false))
	s.mux.HandleFunc("GET /v1/works/{workID}/conversations", s.handleListConversations)
	s.mux.HandleFunc("POST /v1/works/{workID}/conversations", s.handleCreateConversation)
	s.mux.HandleFunc("POST /v1/conversations/{conversationID}/title", s.handleRenameConversation)
	s.mux.HandleFunc("POST /v1/conversations/{conversationID}/archive", s.handleArchiveConversation)
	s.mux.HandleFunc("DELETE /v1/conversations/{conversationID}", s.handleDeleteConversation)
	s.mux.HandleFunc("POST /v1/conversations/{conversationID}/messages", s.handleAcceptMessage)
	s.mux.HandleFunc("GET /v1/conversations/{conversationID}/messages", s.handleListMessages)
	s.mux.HandleFunc("GET /v1/mailbox/{messageID}", s.handleMailboxStatus)
	s.mux.HandleFunc("GET /v1/works/{workID}/events", s.handleWorkEvents)
	s.mux.HandleFunc("GET /v1/works/{workID}/events/stream", s.handleWorkEventStream)
	s.mux.HandleFunc("POST /v1/works/{workID}/tasks", s.handleCreateTask)
	s.mux.HandleFunc("GET /v1/works/{workID}/tasks", s.handleListTasks)
	s.mux.HandleFunc("GET /v1/tasks/{taskID}", s.handleGetTask)
	s.mux.HandleFunc("DELETE /v1/tasks/{taskID}", s.handleDeleteTask)
	s.mux.HandleFunc("POST /v1/tasks/{taskID}/artifacts", s.handleRegisterArtifact)
	s.mux.HandleFunc("POST /v1/tasks/{taskID}/approve", s.handleApproveTask)
	s.mux.HandleFunc("POST /v1/tasks/{taskID}/accept", s.handleAcceptTask)
	s.mux.HandleFunc("POST /v1/tasks/{taskID}/cancel", s.handleCancelTask)
	s.mux.HandleFunc("POST /v1/tasks/{taskID}/reconcile", s.handleReconcileTask)
	s.mux.HandleFunc("POST /v1/tasks/{taskID}/revalidate", s.handleRevalidateTask)
	s.mux.HandleFunc("GET /v1/tasks/{taskID}/diff", s.handleTaskDiff)
	s.mux.HandleFunc("POST /v1/tasks/{taskID}/merge", s.handleMergeTaskWorktree)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}

func randomID(prefix string) (string, error) {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(raw[:]), nil
}
