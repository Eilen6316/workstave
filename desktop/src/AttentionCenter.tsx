import { useState } from 'react';
import type { Task } from './types';
import type { Messages } from './i18n';
import type { AttentionItem, Reason } from './attention';
import { focusTask } from './TaskFlow';

export function AttentionCenter({
  items,
  t,
  tasks,
}: {
  items: AttentionItem[];
  t: Messages;
  tasks: Task[];
}) {
  const [filter, setFilter] = useState<'all' | 'issues' | 'decisions'>('all');
  const index = new Map(tasks.map((task) => [task.id, task]));
  if (!items.length) return null;
  const labels: Record<Reason, string> = {
    uncertain: t.taskState('needs_reconciliation'),
    failed: t.taskState('failed'),
    revalidate: t.needsRevalidation,
    blocked: t.blockedTasks,
    approval: t.awaitingApproval,
    acceptance: t.taskState('pending_acceptance'),
  };
  const issues = items.filter((i) => ['failed', 'uncertain', 'blocked'].includes(i.reason));
  const decisions = items.filter((i) => !['failed', 'uncertain', 'blocked'].includes(i.reason));
  const groups = { all: [...issues, ...decisions], issues, decisions };
  const visible = groups[filter].length ? filter : 'all';
  return (
    <section className="surface-card attention-center" aria-label={t.attentionCenter}>
      <div className="card-row">
        <strong>
          {t.attentionCenter} · {items.length}
        </strong>
        <div className="seg-group">
          {(['all', 'issues', 'decisions'] as const).map((k) => (
            <button
              key={k}
              type="button"
              className={'seg-btn ' + (visible === k ? 'active' : '')}
              aria-pressed={visible === k}
              disabled={!groups[k].length}
              onClick={() => setFilter(k)}
            >
              {k === 'all' ? t.navTasks : k === 'issues' ? t.issues : t.decisions} · {groups[k].length}
            </button>
          ))}
        </div>
      </div>
      <div className="attention-list">
        {groups[visible].map(({ task, reason, blockers }) => (
          <article key={task.id} data-reason={reason}>
            <button type="button" onClick={() => focusTask(task.id)}>
              <strong>{task.title} ›</strong>
              <span>{labels[reason]}</span>
            </button>
            {reason === 'failed' && <div className="meta-text">{t.failedHint}</div>}
            {blockers.length > 0 && (
              <div className="meta-text">
                {t.dependsOn} ·{' '}
                {blockers.map((id) => (
                  <button
                    type="button"
                    key={id}
                    className="drawer-link-btn"
                    disabled={!index.has(id)}
                    onClick={() => focusTask(id)}
                  >
                    {index.get(id)?.title || id}
                  </button>
                ))}
              </div>
            )}
          </article>
        ))}
      </div>
    </section>
  );
}
