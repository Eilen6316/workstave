# PostgreSQL Worker queue (experimental)

The embedding host owns its local Work, Main, task transitions, Git worktree
and acceptance. Different hosts can share execution capacity. Never point
multiple hosts at the same SQLite directory. The queue carries authorized
Worker runs only. It does not replicate SQLite or elect a new Main.

A tenant groups Works that share capacity. For one team, use one stable
queue name on the host and workers and call Serve. Use ServeFair only for
sharing slots across multiple queues. The embedded runtime has no tenant
configuration and needs no PostgreSQL database.

Use a dedicated PostgreSQL database for trusted consumers. This package
registers the postgres database/sql driver. Use an authenticated, encrypted
connection and keep the DSN outside the repository. All consumers with table
access can see assignments (including prompts, paths and native IDs).
Use separate credentials and databases across trust boundaries. Establish a
retention policy before enabling real workloads.

    db, err := sql.Open("postgres", os.Getenv("WORKSTAVE_POSTGRES"))
    if err != nil { return err }
    defer db.Close()
    q, err := cluster.New(db, "project-a", 30*time.Second)
    if err != nil { return err }
    if err := q.Install(ctx); err != nil { return err }

On the host wrap the configured harness with q.Route(local) inside
workstave.Config.NewHarness. Main still uses local. On each worker call
q.Serve(ctx, cluster.Worker{ID: slotID, Harness: name, Handle: handler}).
Use a unique slot per concurrent handler. Keep host and worker lease settings
consistent. The handler receives the assignment, a cancellation context
and an acknowledgement callback. It must resolve the workspace and verify
native resume support on that node. Never interpret an arbitrary host path
as permission to access the local disk. Only report completion after a
terminal event. Supply the same clock-independent logical operation ID to
external providers across retries when applicable.

Registration, owner presence and run leases use database time. The queue
can reassign a lease lost before start. After start, expiry stops further
writes and returns unknown. Run Sweep periodically for abandoned hosts.
Inspect by run ID for evidence before explicitly reconciling a task. A fence
cannot undo external effects. Cancellation propagates on renewal and depends
on the handler actually stopping. No live console forwarding or automatic
native session migration is provided.

Run the integration suite with WORKSTAVE_TEST_POSTGRES pointing to a disposable
database and run `go test -count=1 ./cluster`. The tests create tables there.
They exercise real SQL and scripted handlers, without paid model calls.

## Recovery

If a host crashed after a remote completion, call RecoverCompleted with the
exact task, run and current controller epoch. It verifies the retained result
and moves a matching unknown task only to pending acceptance. Independently
verify files and business effects before accepting. For other unknown runs,
first establish that old execution has stopped and inspect provider state.

Inside a handler, wrap side effects with Effect. Supply a globally unique,
stable operation key and a digest of the intended action. A missing receipt
blocks replay across attempts. VerifyEffect requires a read-only lookup that
checks that same key and intent with the external provider. Never return
a receipt on ambiguous or missing evidence. Unresolved effects prevent a
successful result. Only operations routed through this API are tracked.
Keep job rows as long as their effects might be replayed.

Use Checkpoint.Capture with an allowlist of non-secret regular files from a
quiescent workspace, then Save with an increasing sequence. On a separately
authorized attempt Load by source run ID and compatible input revision.
Restore creates a private directory owned by the caller. Capture excludes
hidden paths, permissions and native session state. The snapshot is limited
to 4 MiB of file data and 6 MiB encoded. Use external storage for large
artifacts. Do not treat text redaction as protection for binary snapshots.

## Admission, budgets and offline tools

Call Configure before serving to store a tenant policy. Active and PerWork
count unexpired reservations and executions. A tenant admission lock protects
both checks in one transaction. ServeFair rotates a shared slot across the
specified queues. Give the handler independent credentials and workspace
mappings per Lease.Tenant(). Do not run mutually untrusted tenants with shared
database credentials.

    err := q.Configure(ctx, cluster.Limits{
        Active: 8, PerWork: 2, Timeout: 15*time.Minute,
        Tokens: 50000, CostMicros: 2000000, Tools: 40,
    })

Tokens, cost in millionths of a billing unit, and tool calls are ceilings per
run. Zero disables the corresponding limit. Call Lease.Queue().Reserve with
an upper bound before every model call and enforce it at the provider gateway.
Effect charges new operations once. Tool charges each offline invocation.
A handler calling external services directly bypasses these budgets. Timeout
cancels the handler context. It cannot forcibly terminate arbitrary Go code.
Pass an OpenTelemetry tracer to Worker.Tracer to collect execution spans.
The embedding service owns exporting and sampling.

Tool runs host-selected WASI modules with no host files, network or inherited
environment. Supply module bytes, MemoryMiB, OutputBytes and Timeout on
Sandbox. Each invocation gets a new interpreter and receives only the supplied
stdin bytes. This limits guest linear memory and wall time. Use a separate
OS boundary for native harnesses, aggregate CPU and resident memory limits,
and mutually untrusted workloads.

To exercise the sandbox and database tests together, set WORKSTAVE_TEST_POSTGRES
to a disposable PostgreSQL database, then from the repository root run

```sh
out=$(mktemp -d)
GOOS=wasip1 GOARCH=wasm go build -o "$out/offline.wasm" ./cluster/testdata/offline
WORKSTAVE_TEST_WASM="$out/offline.wasm" go test -race -count=1 ./cluster
go test -run '^$' -bench BenchmarkPostgresRoundTrip ./cluster
```

The benchmark measures one submit, claim, start and settlement in sequence.
It excludes model execution, polling and external effects.

## Connecting a native harness

The following host factory delegates Worker calls and keeps Main local.

```go
local := workstave.BuiltinHarnesses(cfg.ClaudeBudget)
cfg.NewHarness = func(name string) (workstave.Harness, error) {
    h, err := local(name)
    if err != nil { return nil, err }
    return q.Route(h), nil
}
```

In the separate trusted worker process, open the queue for the same tenant.
For a shared workspace, supply a resolve function that maps a lease to an
authorized absolute directory on this worker. Verify session affinity before
returning a path for a resume. Reject assignments if the files or native
session are unavailable. The operating system paths may differ between hosts.

```go
h, err := workstave.BuiltinHarnesses("")("codex")
if err != nil { return err }
return q.Serve(ctx, cluster.Worker{
    ID: slotID, Harness: h.Name(),
    Handle: cluster.Adapt(h, resolve),
})
```

Adapt runs a native CLI under the worker's own configuration. Real runs may
incur charges. This adapter refuses assignments with model or tool budgets
because it cannot intercept the CLI's internal calls. Provide a custom
Handler for metered execution or checkpoint integration. If no matching slot
is available, queued work waits until cancellation or owner loss.
