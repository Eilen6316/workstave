import type { Task } from './types';

export type Reason = 'uncertain' | 'failed' | 'revalidate' | 'blocked' | 'approval' | 'acceptance';
export interface AttentionItem {
  task: Task;
  reason: Reason;
  blockers: string[];
}

export function attentionItems(tasks: Task[]): AttentionItem[] {
  const index = new Map(tasks.map((t) => [t.id, t]));
  const items: AttentionItem[] = [];
  for (const task of tasks) {
    if (task.state === 'cancelled') continue;
    const waiting = task.state === 'pending' || task.state === 'waiting_deps';
    const blockers = waiting
      ? (task.depends_on || []).filter((id) => {
          const dependency = index.get(id);
          return (
            !dependency ||
            ['failed', 'cancelled', 'needs_reconciliation'].includes(dependency.state) ||
            dependency.needs_revalidation
          );
        })
      : [];
    let reason: Reason;
    if (task.state === 'needs_reconciliation') reason = 'uncertain';
    else if (task.state === 'failed') reason = 'failed';
    else if (task.needs_revalidation) reason = 'revalidate';
    else if (blockers.length) reason = 'blocked';
    else if (waiting && task.approval_pending) reason = 'approval';
    else if (task.state === 'pending_acceptance') reason = 'acceptance';
    else continue;
    items.push({ task, reason, blockers });
  }
  return items;
}
