package cluster

import (
	"context"
	"errors"
	"path/filepath"

	ws "github.com/Eilen6316/workstave"
)

// Adapt connects a trusted native harness. Resolve must return an authorized
// local path and verify native session availability for Resume. It must reject
// assignments that cannot run safely on this worker. A CLI with internal model
// or tool calls cannot guarantee per-call accounting; use a metered Handler
// instead when the tenant requests those limits.
func Adapt(h ws.Harness, resolve func(context.Context, Lease) (string, error)) Handler {
	return func(ctx context.Context, l Lease, ack func(string)) (ws.Execution, error) {
		if h == nil || resolve == nil || h.Name() != l.Harness {
			return ws.Execution{}, errors.New("cluster: missing workspace resolver or wrong harness")
		}
		p := l.Limits()
		if p.Tokens != 0 || p.CostMicros != 0 || p.Tools != 0 {
			return ws.Execution{}, errors.New("cluster: handler must support budget enforcement")
		}
		dir, err := resolve(ctx, l)
		if err != nil {
			return ws.Execution{}, err
		}
		if !filepath.IsAbs(dir) {
			return ws.Execution{}, errors.New("cluster: expected an absolute worker directory")
		}
		if err = ctx.Err(); err != nil {
			return ws.Execution{}, err
		}
		return h.Execute(ctx, ws.Request{Worker: l.Token, Dir: dir, Model: l.Model, NativeID: l.NativeID, Resume: l.Resume, Prompt: l.Prompt}, ack)
	}
}
