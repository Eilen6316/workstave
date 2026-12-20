import { useEffect, useRef, useState } from 'react';
import type { Task } from './types';
import type { Messages } from './i18n';

const outcomes = new Set(['pending_acceptance', 'completed', 'failed', 'needs_reconciliation']);
export function TaskAlerts({
  tasks,
  work,
  enabled,
  zh,
  t,
  open,
}: {
  tasks: Task[];
  work: string;
  enabled: boolean;
  zh: boolean;
  t: Messages;
  open: () => void;
}) {
  const previous = useRef(new Map<string, string>());
  const [id, setID] = useState('');
  useEffect(() => {
    const current = tasks.filter((task) => !task.work_id || task.work_id === work);
    const changed = current.find((task) => {
      const before = previous.current.get(task.id);
      return before && before !== task.state && outcomes.has(task.state) && !task.cancel_requested;
    });
    previous.current = new Map(current.map((task) => [task.id, task.state]));
    if (!changed) return;
    setID(changed.id);
    if (enabled)
      void window.workstave?.notifyTask(changed.state, zh).catch(() => {
        /* Keep the in-app notice. */
      });
  }, [tasks, work, enabled, zh]);
  const task = tasks.find((item) => item.id === id);
  if (!task || !outcomes.has(task.state) || task.cancel_requested) return null;
  return (
    <div role="status" className="resume-row task-alert">
      <button
        className="drawer-link-btn"
        onClick={() => {
          setID('');
          open();
        }}
      >
        {t.taskState(task.state)} · {task.title || id}
      </button>
      <button className="mini-icon-btn" aria-label={t.close} onClick={() => setID('')}>
        ×
      </button>
    </div>
  );
}
