# Reliability checks

Set WORKSTAVE_TEST_POSTGRES to a disposable PostgreSQL database with schema
creation rights. These tests create isolated tenants and use no model accounts.

```sh
go test -race -count=1 ./cluster
go test -count=1 ./conformance ./internal/runner ./internal/workflow
go test -run '^$' -bench '^BenchmarkDispatchLatency$' -benchtime=200x ./cluster
```

The suite exits a child process inside a tool call and cuts connectivity for
one PostgreSQL client. It also expires leases, races claimants, changes owners
and drops terminal observations. Tests fail on a duplicate external call,
an unexpected automatic retry or an accepted stale result. The kernel suites
cover malformed replies, stale facts, atomic rollback and controller recovery.

The benchmark reports submit-to-start latency at nearest-rank P50/P95/P99
over the last 10,000 samples and serial throughput including settlement.
It excludes model time and worker polling. The crash test measures from
injected expiry to blocked replay, excluding failure detection time.
These are local observations, not production SLOs.
