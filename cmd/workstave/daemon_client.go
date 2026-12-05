package main

import (
	"context"
	"path/filepath"
	"time"

	"workstave/internal/daemonapi"
)

// tryDaemonClient checks whether a live Workstave Daemon is serving the loopback HTTP/SSE API
// for the state directory containing dbPath. It returns nil when no healthy Daemon is active.
func tryDaemonClient(ctx context.Context, dbPath string) *daemonapi.Client {
	info, err := daemonapi.ReadRuntimeInfo(filepath.Dir(dbPath))
	if err != nil {
		return nil
	}
	client := daemonapi.NewClient(info)
	checkCtx, cancel := context.WithTimeout(ctx, 1*time.Second)
	defer cancel()
	if err := client.Health(checkCtx); err != nil {
		return nil
	}
	return client
}
