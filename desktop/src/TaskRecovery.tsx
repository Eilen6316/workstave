import { useState } from 'react';
import type { Messages } from './i18n';
import type { Task, TaskDetail } from './types';

type Resolution = 'retry' | 'pending_acceptance' | 'cancel';

export function TaskRecovery({ task, t, load, resolve }: {
  task: Task;
  t: Messages;
  load: (id: string) => Promise<TaskDetail | null>;
  resolve: (id: string, action: Resolution, note: string) => Promise<boolean>;
}) {
  const [record, setRecord] = useState<TaskDetail | null>(null);
  const [busy, setBusy] = useState(false);
  const [note, setNote] = useState('');
  const [changed, setChanged] = useState(false);

  async function check(action?: Resolution) {
    if (busy) return;
    setBusy(true);
    try {
      const latest = await load(task.id);
      if (!latest) return;
      if (latest.task.id !== task.id || latest.task.state !== 'needs_reconciliation' ||
          latest.task.current_run_id !== task.current_run_id ||
          (action && (latest.task.run_count !== record?.task.run_count ||
                      latest.task.updated_at !== record?.task.updated_at))) {
        setChanged(true);
        setRecord(null);
        setNote('');
        return;
      }
      setChanged(false);
      if (!action) {
        setRecord(latest);
        return;
      }
      if (note.trim() && await resolve(task.id, action, note.trim())) {
        setRecord(null);
        setNote('');
      }
    } finally {
      setBusy(false);
    }
  }

  return <section className="task-recovery">
    <strong>{t.reconcileHint}</strong>
    {changed && <p role="alert">{t.recordChanged}</p>}
    {!record ? <button type="button" className="btn btn-sm" disabled={busy} onClick={() => void check()}>
      {t.reviewResult}
    </button> : <>
      <div className="mono">{task.worktree_path || task.working_dir}</div>
      {(record.runs || []).map(run => <details key={run.run_id}>
        <summary>{t.taskRunsLabel} #{run.attempt} · {run.outcome || t.mainBlockedUnknown}</summary>
        <pre>{run.output_text || run.run_id}</pre>
      </details>)}
      {(record.artifacts || []).map(item => <div key={item.id}>
        {item.verified ? t.artifactVerified : t.artifactUnverified} · {item.location}
      </div>)}
      <label>{t.reviewNote}
        <input className="input" value={note} disabled={busy} onChange={e => setNote(e.target.value)} />
      </label>
      <div className="actions-row">
        {(['pending_acceptance','retry','cancel'] as const).map(action =>
          <button key={action} type="button" className="btn btn-sm" disabled={busy || !note.trim()}
            onClick={() => void check(action)}>
            {action === 'retry' ? t.reconcileRetry : action === 'cancel' ? t.reconcileCancel : t.reconcileAccept}
          </button>)}
      </div>
    </>}
  </section>;
}
