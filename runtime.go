// Package workstave embeds a persistent multi-agent runtime in a Go application.
// Start owns one state directory until Close returns. Network access is opt-in.
package workstave

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"

	"github.com/Eilen6316/workstave/internal/daemonapi"
	"github.com/Eilen6316/workstave/internal/lock"
	"github.com/Eilen6316/workstave/internal/runner"
	"github.com/Eilen6316/workstave/internal/store"
)

// Config controls one runtime. Its zero values select the built-in adapters,
// four concurrent workers and in-process access only. DBPath is required.
type Config struct {
	// WorkerContext selects optional facts and caps the Worker prompt.
	WorkerContext ContextPolicy
	// DBPath is a SQLite file in a dedicated state directory.
	DBPath string
	// ListenAddr enables authenticated HTTP and SSE, e.g. "127.0.0.1:0".
	// The service publishes daemon.json in the state directory while running.
	ListenAddr string
	// MaxWorkers limits workers across Works. Negative removes the global cap.
	MaxWorkers int
	// ClaudeBudget sets the built-in Claude adapter's per-run USD cap (default "0.05").
	ClaudeBudget string
	// AdditionalHarnesses registers extra names for this runtime only. Supply
	// NewHarness for every name the host intends to use, including built-ins.
	AdditionalHarnesses []string
	// NewHarness replaces the built-in factory. It may be
	// called concurrently. Implementations must respect context cancellation.
	NewHarness func(name string) (Harness, error)
	// Logger receives recovery warnings and individual work and task failures.
	Logger *slog.Logger
}

// Runtime owns the store, dispatch loop, in-flight executions and optional API.
type Runtime struct {
	policy ContextPolicy
	db     *store.DB
	active *runner.ActiveRuns
	info   daemonapi.RuntimeInfo
	stop   context.CancelFunc
	done   chan struct{}
	err    error
}

// Start acquires the state directory, recovers interrupted work and starts
// dispatching. Cancelling ctx initiates shutdown. Always call Close or Wait
// before reusing the state directory.
func Start(ctx context.Context, cfg Config) (*Runtime, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if cfg.WorkerContext.MaxTokens < 0 {
		return nil, errors.New("workstave: negative context budget")
	}
	if strings.TrimSpace(cfg.DBPath) == "" {
		return nil, errors.New("workstave: DBPath is required")
	}
	path, err := filepath.Abs(cfg.DBPath)
	if err != nil {
		return nil, fmt.Errorf("workstave: resolve DBPath: %w", err)
	}
	name := filepath.Base(path)
	if strings.EqualFold(name, "daemon.json") || strings.EqualFold(name, "workstave.lock") {
		return nil, errors.New("workstave: reserved state file name")
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.MaxWorkers == 0 {
		cfg.MaxWorkers = 4
	}
	if cfg.NewHarness == nil {
		if len(cfg.AdditionalHarnesses) > 0 {
			return nil, errors.New("workstave: additional harnesses require NewHarness")
		}
		cfg.NewHarness = BuiltinHarnesses(cfg.ClaudeBudget)
	} else {
		factory := cfg.NewHarness
		cfg.NewHarness = func(name string) (Harness, error) {
			h, err := factory(name)
			if err != nil {
				return nil, err
			}
			if h == nil || h.Name() != name {
				return nil, fmt.Errorf("workstave: factory did not return harness %q", name)
			}
			return h, nil
		}
	}

	dir := filepath.Dir(path)
	owner, err := lock.Acquire(dir)
	if err != nil {
		return nil, err
	}
	db, err := store.Open(ctx, path, cfg.AdditionalHarnesses...)
	if err != nil {
		return nil, errors.Join(err, owner.Release())
	}
	release := func() error {
		closeErr := db.Close()
		return errors.Join(closeErr, owner.Release())
	}
	if err := recoverState(ctx, db, cfg.Logger); err != nil {
		return nil, errors.Join(fmt.Errorf("workstave: recover: %w", err), release())
	}

	rt := &Runtime{db: db, policy: cfg.WorkerContext, active: runner.NewActiveRuns(), done: make(chan struct{})}
	var api *daemonapi.Server
	var ln net.Listener
	if cfg.ListenAddr != "" {
		api, err = daemonapi.New(db, "")
		if err != nil {
			return nil, errors.Join(err, release())
		}
		api.SetTaskCanceller(rt.active.Cancel)
		ln, err = daemonapi.ListenLoopback(cfg.ListenAddr)
		if err != nil {
			return nil, errors.Join(err, release())
		}
		rt.info = daemonapi.RuntimeInfo{
			URL:   "http://" + ln.Addr().String(),
			Token: api.Token(),
			PID:   os.Getpid(),
		}
		if err := daemonapi.WriteRuntimeInfo(dir, rt.info); err != nil {
			return nil, errors.Join(err, ln.Close(), release())
		}
	}

	runCtx, stop := context.WithCancel(ctx)
	rt.stop = stop
	go func() {
		defer close(rt.done)
		var served chan error
		if api != nil {
			served = make(chan error, 1)
			go func() {
				served <- api.Serve(runCtx, ln)
				stop()
			}()
		}
		err := rt.dispatch(runCtx, cfg, api)
		stop()
		if api != nil {
			err = errors.Join(err, <-served, daemonapi.RemoveRuntimeInfo(dir))
		}
		rt.err = errors.Join(err, release())
	}()
	return rt, nil
}

func recoverState(ctx context.Context, db *store.DB, logger *slog.Logger) error {
	recovery, err := runner.RecoverOnStart(ctx, db)
	if err != nil {
		return err
	}
	for _, detail := range recovery.ProcessErrors {
		logger.Warn("workstave: process inspection failed", "detail", detail)
	}
	if recovery.Running != 0 {
		logger.Warn("workstave: live processes block conflicting dispatch", "count", recovery.Running)
	}
	if err := db.RecoverMailboxOnStart(ctx); err != nil {
		return err
	}
	return db.RecoverTasksOnStart(ctx)
}

// Endpoint returns the local API URL and bearer token, or two empty strings
// when HTTP is disabled. Keep the token private.
func (rt *Runtime) Endpoint() (url, token string) { return rt.info.URL, rt.info.Token }

// Wait blocks until shutdown and reports fatal dispatch, API or cleanup errors.
func (rt *Runtime) Wait() error {
	<-rt.done
	return rt.err
}

// Close stops dispatch, cancels active runs and waits for cleanup. It is idempotent.
func (rt *Runtime) Close() error {
	rt.stop()
	return rt.Wait()
}
