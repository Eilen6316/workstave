# Read-only replay

```go
before, err := rt.Replay(ctx, workID, cursor)
if err != nil { return err }
now, err := rt.Replay(ctx, workID, 0)
if err != nil { return err }
changed, err := before.ChangedTasks(now)
if err != nil { return err }
fmt.Println(changed, now.Cursor)
```

A positive cursor is inclusive. Zero captures the latest committed event
cursor before paging. Each transition records task state before and after.
Runs retain their own observations, including late results and Unknown
attempts. Inspect Runs[runID].Context for the Worker input manifest.
Decisions contains the revisions and status of recorded fact changes.

ReplayEvents(workID, events) operates on a complete ordered export from the
first event. Cursors can skip numbers because different Works share a
sequence. Truncated input cannot be inferred from gaps. The projection does
not reconstruct unrecorded state, native session memory or file contents.
Missing context metadata on older attempts stays nil. Replay does not call
tools, reserve workers, change tasks, or replace the authoritative store.
