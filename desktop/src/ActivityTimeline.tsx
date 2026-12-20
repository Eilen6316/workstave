import { useState } from 'react';
import type { Locale, Messages } from './i18n';
import type { Task, WorkEvent } from './types';

const labels: Record<string, [string, string]> = {
  'task.created': ['创建任务', 'Task created'],
  'task.approved': ['批准派发', 'Dispatch approved'],
  'task.awaiting_approval': ['等待批准', 'Approval requested'],
  'task.dispatched': ['派发执行', 'Run dispatched'],
  'task.run_finished': ['本次执行结束', 'Run ended'],
  'task.accepted': ['已验收', 'Result accepted'],
  'task.cancel_requested': ['已申请取消', 'Cancellation requested'],
  'task.cancelled': ['已取消', 'Task cancelled'],
  'task.retry_scheduled': ['已安排重试', 'Retry scheduled'],
  'task.join_ready': ['前置任务已就绪', 'Dependencies ready'],
  'task.worktree_assigned': ['分配工作目录', 'Worktree assigned'],
  'task.worktree_merged': ['已合并改动', 'Worktree merged'],
  'task.recovered': ['恢复任务记录', 'Task record recovered'],
  'task.revalidation_required': ['需要重验', 'Revalidation required'],
  'task.revalidated': ['已重验', 'Revalidated'],
  'task.reconciled': ['已核对结果', 'Outcome reconciled'],
  'task.deleted': ['删除任务', 'Task deleted'],
  'task.review_enqueued': ['已排队等待核对', 'Review queued'],
  'mailbox.accepted': ['收到消息', 'Message received'],
  'mailbox.processing': ['处理消息', 'Processing message'],
  'work.paused': ['暂停派发', 'Dispatch paused'],
  'work.unpaused': ['恢复派发', 'Dispatch resumed'],
  'work.archived': ['归档项目', 'Project archived'],
  'work.unarchived': ['恢复项目', 'Project restored'],
  'work.main_harness_switched': ['切换主助手', 'Main assistant switched'],
  'work.delegation_policy_updated': ['更新分派策略', 'Delegation policy updated'],
  'work.concurrency_updated': ['更新并发限制', 'Concurrency updated'],
  'work_fact.updated': ['更新共识', 'Shared context updated'],
  'conversation.archived': ['归档对话', 'Chat archived'],
  'conversation.unarchived': ['恢复对话', 'Chat restored'],
  'conversation.deleted': ['删除对话', 'Chat deleted'],
};

function describe(event: WorkEvent, t: Messages, locale: Locale) {
  const title = labels[event.event_type]?.[locale === 'zh-CN' ? 0 : 1] ?? event.event_type;
  if (event.event_type === 'task.run_finished' && event.payload) {
    try {
      const data = JSON.parse(event.payload);
      if (data?.is_current_run === true && typeof data.task_state === 'string')
        return title + ' · ' + t.taskState(data.task_state);
    } catch {
      // Older records can lack structured state. The event alone conveys no result.
      return title;
    }
  }
  return title;
}

export function ActivityTimeline({
  events,
  tasks,
  work,
  t,
  locale,
}: {
  events: WorkEvent[];
  tasks: Task[];
  work: string;
  t: Messages;
  locale: Locale;
}) {
  const [onlyTasks, setOnlyTasks] = useState(false);
  const [open, setOpen] = useState(false);
  const rows = events
    .filter((e) => e.work_id === work && (!onlyTasks || e.event_type.startsWith('task.')))
    .reverse();
  const names = new Map(tasks.map((task) => [task.id, task.title]));
  return (
    <details className="surface-card activity-timeline" onToggle={(e) => setOpen(e.currentTarget.open)}>
      <summary>
        {t.timeline} · {rows.length}
      </summary>
      {open && (
        <>
          <div className="seg-group">
            {[false, true].map((flag) => (
              <button
                type="button"
                key={String(flag)}
                aria-pressed={flag === onlyTasks}
                className={'seg-btn ' + (onlyTasks === flag ? 'active' : '')}
                onClick={() => setOnlyTasks(flag)}
              >
                {flag ? t.taskEvents : t.allEvents}
              </button>
            ))}
          </div>
          {rows.length === 0 && <p className="meta-text">{t.noEvents}</p>}
          <ol>
            {rows.map((e) => (
              <li key={e.cursor} title={e.event_type + ' #' + e.cursor}>
                <time className="meta-text">
                  {e.created_at
                    ? new Date(e.created_at).toLocaleString(locale, {
                        month: 'short',
                        day: 'numeric',
                        hour: '2-digit',
                        minute: '2-digit',
                        second: '2-digit',
                      })
                    : '#' + e.cursor}
                </time>
                <div>
                  <strong>{describe(e, t, locale)}</strong>
                  <div className="meta-text">
                    {e.task_id ? names.get(e.task_id) || e.task_id : e.conversation_id}{' '}
                    {e.run_id && ' · ' + e.run_id}
                  </div>
                </div>
              </li>
            ))}
          </ol>
        </>
      )}
    </details>
  );
}
