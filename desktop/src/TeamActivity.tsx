import type { LiveReply } from './liveReplies';
import { useEffect, useState } from 'react';
import { HarnessIcon } from './HarnessSelect';
import { formatHarnessName, formatTokens, formatUSD, type Messages } from './i18n';
import type { LiveEvent, Task, TaskDiffSummary, Work, WorkTopology } from './types';

interface TeamProps {
  t: Messages;
  selectedWork: Work;
  topology: WorkTopology | null;
  tasks: Task[];
  replies: LiveReply[];
  entries: LiveEvent[];
  nowMS: number;
  onOpenMembers: () => void;
  onOpenTasks: () => void;
  onAcceptTask: (id: string) => Promise<void>;
  onApproveTask: (id: string, harness: string) => Promise<void>;
  onCancelTask: (id: string) => Promise<void>;
  onLoadTaskDiff: (id: string) => Promise<TaskDiffSummary | null>;
}

function Worker({ task, activity, team }: { task: Task; activity?: LiveEvent; team: TeamProps }) {
  const { t, tasks } = team;
  const [busy, setBusy] = useState(false);
  const [diff, setDiff] = useState<TaskDiffSummary | null>(null);
  const awaiting = task.approval_pending && ['pending', 'waiting_deps'].includes(task.state);
  const running = task.state === 'running';
  const usage = task.usage;
  const [started, setStarted] = useState<number>();
  useEffect(() => {
    if (!running || !task.current_run_id) return;
    let closed = false;
    window.workstave?.getTaskDetail(task.id).then(detail => {
      const run = detail.runs?.find(r => r.run_id === task.current_run_id);
      if (!closed && run?.started_at) setStarted(run.started_at);
    }).catch(() => {
      // Optional timing data is unavailable. Keep the persisted task state visible.
      if (!closed) setStarted(undefined);
    });
    return () => { closed = true; };
  }, [running, task.id, task.current_run_id]);
  const label = awaiting
    ? t.awaitingApproval
    : running && task.cancel_requested
      ? t.cancelRequestedNote
      : t.taskState(task.state);
  async function perform(action: () => Promise<void>) {
    if (busy) return;
    setBusy(true);
    try {
      await action();
    } finally {
      setBusy(false);
    }
  }
  return (
    <article className="worker-row">
      <div className="drawer-fact-top">
        <strong>
          <HarnessIcon harness={task.harness} size={14} /> {formatHarnessName(task.harness)}
        </strong>
        <span className={running ? 'live-state' : 'meta-text'}>{label}</span>
      </div>
      <div>{task.title}</div>
      {running && started && started <= team.nowMS && <div className="meta-text mono">
        {t.workerRunningHint(Math.floor((team.nowMS - started) / 1000))}
      </div>}
      {!!task.depends_on?.length && (
        <div className="meta-text">
          {t.dependsOn} ·{' '}
          {task.depends_on.map((id) => tasks.find((item) => item.id === id)?.title || id).join(', ')}
        </div>
      )}
      {running && activity?.summary && <div className="worker-log">{activity.summary}</div>}
      {team.replies.filter(reply => reply.task === task.id &&
        (!task.current_run_id || reply.run === task.current_run_id)).map(reply =>
        <div key={reply.key} className="worker-log">
          {reply.interrupted ? t.partialInterruptedBadge : t.streamingBadge} · {reply.text.slice(-320)}
        </div>)}
      {task.result_summary && <div className="worker-log">{task.result_summary}</div>}
      {usage?.reported && (
        <div className="mono meta-text">
          {formatTokens(
            usage.input_tokens + usage.output_tokens + usage.cache_read_tokens + usage.cache_write_tokens
          )}{' '}
          tokens
          {usage.has_cost && usage.cost_usd !== undefined && ' · ' + formatUSD(usage.cost_usd)}
        </div>
      )}
      <div className="actions-row">
        {awaiting && (
          <button
            disabled={busy}
            className="mini-action-btn primary"
            onClick={() => void perform(() => team.onApproveTask(task.id, task.harness))}
          >
            {t.approveAndRun}
          </button>
        )}
        {task.state === 'pending_acceptance' && !task.needs_revalidation && (
          <button
            className="mini-action-btn primary"
            disabled={busy}
            onClick={() => void perform(() => team.onAcceptTask(task.id))}
          >
            {t.accept}
          </button>
        )}
        {task.state === 'needs_reconciliation' && (
          <button className="drawer-link-btn" onClick={team.onOpenTasks}>
            {t.reviewResult}
          </button>
        )}
        {running && !task.cancel_requested && (
          <button
            className="drawer-link-btn"
            disabled={busy}
            onClick={() => void perform(() => team.onCancelTask(task.id))}
          >
            {t.cancelTask}
          </button>
        )}
        {task.worktree_branch && (
          <button
            className="drawer-link-btn"
            disabled={busy}
            onClick={() =>
              void perform(async () => setDiff(diff ? null : await team.onLoadTaskDiff(task.id)))
            }
          >
            {diff ? t.hideDiff : t.viewDiff}
          </button>
        )}
      </div>
      {diff && (
        <div>
          <strong>{diff.branch}</strong>
          <pre>
            {[diff.stat, diff.uncommitted_files?.join('\n'), diff.patch].filter(Boolean).join('\n') ||
              t.diffNoChanges}
          </pre>
          {diff.patch_truncated && <span>{t.diffTruncated}</span>}
        </div>
      )}
    </article>
  );
}

export function TeamActivity(team: TeamProps) {
  const { t, tasks, entries, topology, selectedWork } = team;
  const active = tasks.filter((task) => !['completed', 'cancelled'].includes(task.state));
  const recent = new Map<string, LiveEvent>();
  for (const entry of entries) {
    if (entry.work_id !== selectedWork.ID || !entry.summary) continue;
    if (entry.task_id) recent.set(entry.task_id, entry);
    else if (entry.role === 'main') recent.set('', entry);
  }
  const main = topology?.main_state;
  return (
    <section className="drawer-section team-activity" aria-label={t.teamActivity}>
      <div className="drawer-section-head">
        <span>{t.teamActivity}</span>
        <button className="drawer-link-btn" onClick={team.onOpenMembers}>
          {t.navMembers} ›
        </button>
      </div>
      <div className="drawer-fact-top">
        <strong>
          {formatHarnessName(selectedWork.MainHarness)} · {t.roleMain}
        </strong>
        <span className="meta-text">
          {main === 'processing'
            ? t.mainProcessing
            : main === 'blocked_unknown'
              ? t.mainBlockedUnknown
              : main === 'idle'
                ? t.mainIdle
                : '…'}
        </span>
      </div>
      {main === 'processing' && <div className="worker-log">{recent.get('')?.summary}</div>}
      <details open>
        <summary>
          {t.navTasks} · {active.length}
        </summary>
        {active.map((task) => {
          const entry = recent.get(task.id);
          return (
            <Worker
              key={JSON.stringify([task.id, task.current_run_id, task.updated_at])}
              task={task}
              team={team}
              activity={entry?.run_id && entry.run_id !== task.current_run_id ? undefined : entry}
            />
          );
        })}
      </details>
      <button className="drawer-link-btn" onClick={team.onOpenTasks}>
        {t.tabTasks} ({tasks.length}) ›
      </button>
    </section>
  );
}
