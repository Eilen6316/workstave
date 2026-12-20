import type { Messages } from './i18n';
import type { Task } from './types';

export function TaskProgress({
  tasks,
  t,
  compact = false,
}: {
  tasks: Task[];
  t: Messages;
  compact?: boolean;
}) {
  if (!tasks.length) return null;
  const buckets = new Map([
    ['completed', 0],
    ['running', 0],
    ['waiting', 0],
    ['pending_acceptance', 0],
    ['failed', 0],
    ['needs_reconciliation', 0],
    ['cancelled', 0],
    ['other', 0],
  ]);
  for (const { state } of tasks) {
    const key = ['pending', 'waiting_deps'].includes(state)
      ? 'waiting'
      : buckets.has(state)
        ? state
        : 'other';
    buckets.set(key, buckets.get(key)! + 1);
  }
  const done = buckets.get('completed')!;
  return (
    <section
      className={'task-progress ' + (compact ? 'compact' : 'surface-card')}
      aria-label={t.progress}
    >
      <div className="card-row">
        <strong>{t.progress}</strong>
        <span className="mono">
          {t.taskState('completed')} · {done}/{tasks.length}
        </span>
      </div>
      <progress aria-label={t.taskState('completed')} value={done} max={tasks.length} />
      <div className="progress-counts">
        {Array.from(
          buckets,
          ([key, n]) =>
            n > 0 &&
            key !== 'completed' && (
              <span key={key} data-bucket={key}>
                {key === 'waiting' ? t.waiting : key === 'other' ? t.otherState : t.taskState(key)}{' '}
                <b>{n}</b>
              </span>
            )
        )}
      </div>
    </section>
  );
}
