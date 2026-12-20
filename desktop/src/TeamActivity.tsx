import { TaskProgress } from './TaskProgress';
import type { LiveReply } from './liveReplies';
import { useEffect, useState } from 'react';
import { HarnessIcon } from './HarnessSelect';
import { formatHarnessName, formatTokens, formatUSD, type Messages } from './i18n';
import type { LiveEvent, Task, TaskDiffSummary, Work, WorkQueueStatus, WorkTopology } from './types';

interface TeamProps {
  t: Messages;
  selectedWork: Work;
  status: WorkQueueStatus | null;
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

function RunOutput({ team, taskID, runID }: { team: TeamProps; taskID?: string; runID?: string }) {
  const matches = (task?: string, run?: string) => task === taskID && !!runID && run === runID;
  const entries = team.entries
    .filter((e) => e.work_id === team.selectedWork.ID && matches(e.task_id, e.run_id) && e.summary)
    .slice(-3);
  const replies = team.replies.filter((r) => r.work === team.selectedWork.ID && matches(r.task, r.run));
  return (
    <div className="agent-output" aria-label={team.t.recentOutput}>
      {entries.map((entry, i) => (
        <div key={entry.seq ?? i} className="worker-log">
          {entry.timestamp ? <time>{new Date(entry.timestamp).toLocaleTimeString()} · </time> : null}
          {entry.summary}
        </div>
      ))}
      {replies.map((reply) => (
        <div key={reply.key} className="worker-log">
          {reply.interrupted ? team.t.partialInterruptedBadge : team.t.streamingBadge} ·{' '}
          {reply.text.slice(-320)}
        </div>
      ))}
      {!entries.length && !replies.length && <span className="meta-text">{team.t.noOutput}</span>}
    </div>
  );
}

function Worker({ task, team }: { task: Task; team: TeamProps }) {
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
    window.workstave
      ?.getTaskDetail(task.id)
      .then((detail) => {
        const run = detail.runs?.find((r) => r.run_id === task.current_run_id);
        if (!closed && run?.started_at) setStarted(run.started_at);
      })
      .catch(() => {
        // Optional timing data is unavailable. Keep the persisted task state visible.
        if (!closed) setStarted(undefined);
      });
    return () => {
      closed = true;
    };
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
          {task.model && ' · ' + task.model}
        </strong>
        <span className={running ? 'live-state' : 'meta-text'}>{label}</span>
      </div>
      <div>{task.title}</div>
      {running && started && started <= team.nowMS && (
        <div className="meta-text mono">
          {t.workerRunningHint(Math.floor((team.nowMS - started) / 1000))}
        </div>
      )}
      {!!task.depends_on?.length && (
        <div className="meta-text">
          {t.dependsOn} ·{' '}
          {task.depends_on.map((id) => tasks.find((item) => item.id === id)?.title || id).join(', ')}
        </div>
      )}
      {running && <RunOutput team={team} taskID={task.id} runID={task.current_run_id} />}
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
  const { t, tasks, topology, selectedWork } = team;
  const active = tasks.filter((task) => !['completed', 'cancelled'].includes(task.state));
  const [onlyRunning, setOnlyRunning] = useState(false);
  const running = active.filter((task) => task.state === 'running');
  const visible = onlyRunning
    ? running
    : [...running, ...active.filter((task) => task.state !== 'running')];
  const main = team.status?.main_state ?? topology?.main_state;
  const current = team.status?.active_item;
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
      {main === 'processing' && (
        <>
          <div className="meta-text">
            {topology?.conversations?.find((c) => c.id === current?.conversation_id)?.title ||
              current?.conversation_id}
          </div>
          <RunOutput team={team} runID={current?.run_id} />
        </>
      )}
      <TaskProgress t={t} tasks={tasks} compact />
      <label className="agent-filter">
        <input
          type="checkbox"
          checked={onlyRunning}
          onChange={(e) => setOnlyRunning(e.target.checked)}
        />
        {t.onlyRunning} · {running.length}/{active.length}
      </label>
      <details open>
        <summary>
          {t.navTasks} · {visible.length}
        </summary>
        {visible.map((task) => {
          return (
            <Worker
              key={JSON.stringify([task.id, task.current_run_id, task.updated_at])}
              task={task}
              team={team}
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
