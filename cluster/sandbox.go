package cluster

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

// Sandbox runs an offline WASI command selected by the host. The guest gets
// only stdin and bounded stdout with no host paths, environment or network.
// MemoryMiB caps guest linear memory, not aggregate host process memory.
type Sandbox struct {
	Module      []byte
	MemoryMiB   uint32
	OutputBytes int
	Timeout     time.Duration
}

// Tool charges one call before starting a fresh, cancellable guest. The return
// value is untrusted tool data, never the terminal outcome of an Agent run.
func (q *Queue) Tool(ctx context.Context, l Lease, s Sandbox, input []byte) ([]byte, error) {
	if err := s.validate(); err != nil {
		return nil, err
	}
	if err := q.owned(ctx, l, func(tx *sql.Tx) error { return q.charge(ctx, tx, l, 0, 0, 1) }); err != nil {
		return nil, err
	}
	return s.execute(ctx, input)
}

func (s Sandbox) validate() error {
	if len(s.Module) == 0 || len(s.Module) > 32<<20 || s.MemoryMiB == 0 || s.MemoryMiB > 1024 ||
		s.OutputBytes <= 0 || s.OutputBytes > 16<<20 || s.Timeout <= 0 {
		return errors.New("cluster: invalid sandbox module or limits")
	}
	return nil
}

var errOutputLimit = errors.New("cluster: sandbox output too large")

type limitedOutput struct {
	data     bytes.Buffer
	max      int
	overflow bool
}

func (o *limitedOutput) Write(p []byte) (int, error) {
	if len(p) > o.max-o.data.Len() {
		o.overflow = true
		return 0, errOutputLimit
	}
	return o.data.Write(p)
}

func (s Sandbox) execute(ctx context.Context, input []byte) (result []byte, err error) {
	ctx, cancel := context.WithTimeout(ctx, s.Timeout)
	defer cancel()
	config := wazero.NewRuntimeConfigInterpreter().WithMemoryLimitPages(s.MemoryMiB * 16).WithCloseOnContextDone(true)
	rt := wazero.NewRuntimeWithConfig(ctx, config)
	defer func() { err = errors.Join(err, rt.Close(context.WithoutCancel(ctx))) }()
	if _, err = wasi_snapshot_preview1.Instantiate(ctx, rt); err != nil {
		return nil, err
	}
	output := limitedOutput{max: s.OutputBytes}
	_, err = rt.InstantiateWithConfig(ctx, s.Module, wazero.NewModuleConfig().WithStdin(bytes.NewReader(input)).WithStdout(&output))
	if output.overflow {
		return nil, errOutputLimit
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, fmt.Errorf("cluster: run isolated tool: %w", err)
	}
	return output.data.Bytes(), nil
}
