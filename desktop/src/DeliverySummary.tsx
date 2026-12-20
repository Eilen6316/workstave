import { useState, useEffect, useRef } from 'react';
import type { Messages } from './i18n';
import type { Task, TaskArtifact, TaskDetail, TaskDiffSummary } from './types';
import { focusTask } from './TaskFlow';

interface Props {
  tasks: Task[];
  t: Messages;
  detail: (id: string) => Promise<TaskDetail | null>;
  diff: (id: string) => Promise<TaskDiffSummary | null>;
}
interface Result {
  artifacts?: TaskArtifact[];
  changes?: string;
  unavailable: boolean;
}

function Results({ tasks, t, detail, diff }: Props) {
  const [records, setRecords] = useState(new Map<string, Result>());
  // The caller remounts this snapshot when a delivery changes or the user refreshes.
  const snapshot = useRef({ tasks, detail, diff });
  useEffect(() => {
    const batch = snapshot.current;
    let stopped = false,
      next = 0;
    async function read() {
      while (!stopped && next < batch.tasks.length) {
        const task = batch.tasks[next++];
        const record = await batch.detail(task.id);
        if (stopped) return;
        const fresh =
          record?.task?.id === task.id &&
          record.task.state === task.state &&
          record.task.current_run_id === task.current_run_id &&
          record.task.updated_at === task.updated_at &&
          record.task.run_count === task.run_count;
        const git = fresh && task.worktree_branch ? await batch.diff(task.id) : null;
        if (stopped) return;
        const valid = git?.has_worktree && git.branch === task.worktree_branch;
        const changes =
          git && valid
            ? [git.stat, ...(git.uncommitted_files || [])].filter(Boolean).join('\n')
            : undefined;
        const result: Result = {
          artifacts: fresh ? record.artifacts || [] : undefined,
          changes,
          unavailable: !fresh || (!!task.worktree_branch && !valid),
        };
        setRecords((prev) => new Map(prev).set(task.id, result));
      }
    }
    for (let i = 0; i < Math.min(tasks.length, 3); i++) void read();
    return () => {
      stopped = true;
    };
  }, [tasks.length]);
  return (
    <div className="delivery-list" aria-busy={records.size < tasks.length}>
      {tasks.map((task) => {
        const result = records.get(task.id);
        return (
          <article key={task.id}>
            <div className="card-row">
              <button type="button" className="drawer-link-btn" onClick={() => focusTask(task.id)}>
                {task.title} ›
              </button>
              <span className="meta-text">{t.taskState(task.state)}</span>
            </div>
            {task.needs_revalidation && <div className="warn-note">{t.needsRevalidation}</div>}
            {task.result_summary && <p>{task.result_summary}</p>}
            {!result && <span className="meta-text">{t.readingResults}…</span>}
            {result?.unavailable && (
              <div role="status" className="warn-note">
                {t.partialData}
              </div>
            )}
            {result?.artifacts &&
              (result.artifacts.length ? (
                <ul>
                  {result.artifacts.map((item) => (
                    <li key={item.id}>
                      <span className="mono">{item.location}</span> ·{' '}
                      {item.verified ? t.artifactVerified : t.artifactUnverified}
                      {item.run_id && <small> · {item.run_id}</small>}
                    </li>
                  ))}
                </ul>
              ) : (
                <div className="meta-text">{t.noArtifacts}</div>
              ))}
            {task.worktree_branch && (
              <div className="meta-text">
                {t.branchChanges} · {task.worktree_branch}
              </div>
            )}
            {result?.changes !== undefined && <pre>{result.changes || t.diffNoChanges}</pre>}
          </article>
        );
      })}
    </div>
  );
}

export function DeliverySummary(props: Props) {
  const [open, setOpen] = useState(false);
  const [revision, refresh] = useState(0);
  const tasks = props.tasks.filter((task) => ['pending_acceptance', 'completed'].includes(task.state));
  if (!tasks.length) return null;
  const key = JSON.stringify([
    revision,
    tasks.map((task) => [
      task.id,
      task.state,
      task.updated_at,
      task.current_run_id,
      task.worktree_branch,
      task.run_count,
    ]),
  ]);
  return (
    <details className="surface-card deliveries" onToggle={(e) => setOpen(e.currentTarget.open)}>
      <summary>
        {props.t.deliveries} · {tasks.length}
      </summary>
      {open && (
        <>
          <button className="btn btn-sm" type="button" onClick={() => refresh((v) => v + 1)}>
            {props.t.refresh}
          </button>
          <Results key={key} {...props} tasks={tasks} />
        </>
      )}
    </details>
  );
}
