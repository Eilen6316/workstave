import { TaskForm, type TaskFormProps } from './TaskForm';
import { useState } from 'react';
import { HARNESS_OPTIONS, HarnessIcon, HarnessSelect } from './HarnessSelect';
import { formatHarnessName, formatTokens, formatUSD, type Messages } from './i18n';
import { BranchIcon, PlusIcon } from './icons';
import type {
  HarnessInfo,
  Task,
  TaskDetail,
  TaskDiffSummary,
  TaskInputRef,
  TaskMergeResult,
  Work,
  WorkFact,
} from './types';

interface TasksWorkspaceProps {
  t: Messages;
  error: string;
  selectedWork: Work | null;
  harnesses: HarnessInfo[];
  facts: WorkFact[];
  tasks: Task[];
  onUpdateDelegationPolicy: (
    workerHarnesses: string[],
    delegationMode: 'auto' | 'manual',
    maxConcurrentWorkers?: number
  ) => Promise<void>;
  onCreateTask: TaskFormProps['onCreateTask'];
  onLoadTaskDetail: (taskID: string) => Promise<TaskDetail | null>;
  onLoadTaskDiff: (taskID: string) => Promise<TaskDiffSummary | null>;
  onMergeTaskWorktree: (taskID: string) => Promise<TaskMergeResult | null>;
  onApproveTask: (taskID: string, harness?: string, model?: string) => Promise<void>;
  onAcceptTask: (taskID: string) => Promise<void>;
  onCancelTask: (taskID: string) => Promise<void>;
  onDeleteTask: (taskID: string) => Promise<void>;
  onReconcileTask: (
    taskID: string,
    resolution: 'retry' | 'cancel' | 'pending_acceptance',
    note: string
  ) => Promise<void>;
  onRevalidateTask: (taskID: string, inputRefs: TaskInputRef[]) => Promise<void>;
}

function usageTotal(u?: {
  reported: boolean;
  input_tokens: number;
  output_tokens: number;
  cache_read_tokens: number;
  cache_write_tokens: number;
}): number {
  if (!u || !u.reported) return 0;
  return u.input_tokens + u.output_tokens + u.cache_read_tokens + u.cache_write_tokens;
}

function toneForTask(state: string, needsRevalidation: boolean): string {
  if (state === 'completed') return 'ok';
  if (state === 'failed' || state === 'needs_reconciliation') return 'err';
  if (state === 'pending_acceptance' || state === 'running' || needsRevalidation) return 'warn';
  return 'neutral';
}

export function TasksWorkspace({
  t,
  error,
  selectedWork,
  harnesses,
  facts,
  tasks,
  onUpdateDelegationPolicy,
  onCreateTask,
  onLoadTaskDetail,
  onLoadTaskDiff,
  onMergeTaskWorktree,
  onApproveTask,
  onAcceptTask,
  onCancelTask,
  onDeleteTask,
  onReconcileTask,
  onRevalidateTask,
}: TasksWorkspaceProps) {
  const [showCreate, setShowCreate] = useState(false);
  const [approvalHarnessMap, setApprovalHarnessMap] = useState<Record<string, string>>({});
  const [details, setDetails] = useState<Record<string, TaskDetail>>({});
  const [diffs, setDiffs] = useState<Record<string, TaskDiffSummary>>({});
  const [mergingTaskID, setMergingTaskID] = useState('');
  const [mergedInfo, setMergedInfo] = useState<Record<string, TaskMergeResult>>({});

  if (!selectedWork) {
    return (
      <section className="im-panel-stage">
        <header className="im-chat-header">
          <h1 className="chat-header-title">{t.navTasks}</h1>
        </header>
        <div className="panel-scroll">
          <div className="meta-text">{t.noWorksSidebar}</div>
        </div>
      </section>
    );
  }

  const confirmedFacts = facts.filter((f) => f.Status === 'confirmed');
  const effectiveWorkers =
    selectedWork.MaxConcurrentWorkers && selectedWork.MaxConcurrentWorkers > 0
      ? selectedWork.MaxConcurrentWorkers
      : 2;

  async function toggleDetail(taskID: string) {
    if (details[taskID]) {
      setDetails((prev) => {
        const next = { ...prev };
        delete next[taskID];
        return next;
      });
      return;
    }
    const d = await onLoadTaskDetail(taskID);
    if (d) setDetails((prev) => ({ ...prev, [taskID]: d }));
  }

  async function toggleDiff(taskID: string) {
    if (diffs[taskID]) {
      setDiffs((prev) => {
        const next = { ...prev };
        delete next[taskID];
        return next;
      });
      return;
    }
    const d = await onLoadTaskDiff(taskID);
    if (d) setDiffs((prev) => ({ ...prev, [taskID]: d }));
  }

  async function handleMerge(taskID: string) {
    setMergingTaskID(taskID);
    try {
      const res = await onMergeTaskWorktree(taskID);
      if (res && res.merged) {
        setMergedInfo((prev) => ({ ...prev, [taskID]: res }));
        const refreshed = await onLoadTaskDiff(taskID);
        if (refreshed) setDiffs((prev) => ({ ...prev, [taskID]: refreshed }));
      }
    } finally {
      setMergingTaskID('');
    }
  }

  async function handleRevalidate(task: Task) {
    const latestRefs: TaskInputRef[] = (task.input_refs || []).map((ref) => {
      const current = confirmedFacts.find((f) => f.Kind === ref.kind && f.Key === ref.key);
      return {
        kind: ref.kind,
        key: ref.key,
        fact_revision: current ? current.Revision : ref.fact_revision,
      };
    });
    await onRevalidateTask(task.id, latestRefs);
  }

  return (
    <section className="im-panel-stage">
      <header className="im-chat-header">
        <div className="chat-header-left">
          <h1 className="chat-header-title">{t.tabTasks}</h1>
          <span className="chat-header-work-tag">{selectedWork.ID}</span>
        </div>
        <div className="chat-header-actions">
          <button
            type="button"
            className="btn btn-primary btn-sm"
            onClick={() => setShowCreate((v) => !v)}
          >
            <PlusIcon size={14} />
            {t.delegateTask}
          </button>
        </div>
      </header>

      <div className="panel-scroll">
        <div className="panel-container">
          {error && <p role="alert">{error}</p>}
          {/* Delegate Task Form */}
          {showCreate && (
            <TaskForm
              t={t}
              harnesses={harnesses}
              selectedWork={selectedWork}
              onCreateTask={onCreateTask}
              onClose={() => setShowCreate(false)}
            />
          )}

          {/* Delegation Policy & Concurrency Card */}
          <details className="surface-card advanced-options">
            <summary>{t.delegationPolicyTitle} · {selectedWork.DelegationMode === 'manual' ? t.delegationModeManual : t.delegationModeAuto}</summary>
            <div className="card-row">

              <div className="seg-group">
                <button
                  type="button"
                  className={`seg-btn ${
                    (selectedWork.DelegationMode || 'auto') === 'auto' ? 'active' : ''
                  }`}
                  onClick={() =>
                    void onUpdateDelegationPolicy(
                      selectedWork.WorkerHarnesses || [],
                      'auto',
                      selectedWork.MaxConcurrentWorkers
                    )
                  }
                >
                  {t.delegationModeAuto}
                </button>
                <button
                  type="button"
                  className={`seg-btn ${selectedWork.DelegationMode === 'manual' ? 'active' : ''}`}
                  onClick={() =>
                    void onUpdateDelegationPolicy(
                      selectedWork.WorkerHarnesses || [],
                      'manual',
                      selectedWork.MaxConcurrentWorkers
                    )
                  }
                >
                  {t.delegationModeManual}
                </button>
              </div>
            </div>

            <div className="policy-controls">
              <div className="policy-group">
                <span className="meta-text">{t.workerPoolLabel}</span>
                <div className="chip-row">
                  <button
                    type="button"
                    className={`chip-btn ${
                      !selectedWork.WorkerHarnesses || selectedWork.WorkerHarnesses.length === 0
                        ? 'active'
                        : ''
                    }`}
                    onClick={() =>
                      void onUpdateDelegationPolicy(
                        [],
                        selectedWork.DelegationMode || 'auto',
                        selectedWork.MaxConcurrentWorkers
                      )
                    }
                  >
                    {t.workerPoolAuto}
                  </button>
                  {HARNESS_OPTIONS.map((h) => {
                    const pool = selectedWork.WorkerHarnesses || [];
                    const on = pool.includes(h);
                    return (
                      <button
                        key={h}
                        type="button"
                        className={`chip-btn ${on ? 'active' : ''}`}
                        onClick={() => {
                          const next = on ? pool.filter((x) => x !== h) : [...pool, h];
                          void onUpdateDelegationPolicy(
                            next,
                            selectedWork.DelegationMode || 'auto',
                            selectedWork.MaxConcurrentWorkers
                          );
                        }}
                      >
                        <HarnessIcon harness={h} size={13} />
                        <span>{formatHarnessName(h)}</span>
                      </button>
                    );
                  })}
                </div>
              </div>

              <div className="policy-group">
                <span className="meta-text">{t.maxConcurrentWorkersLabel}</span>
                <div className="seg-group">
                  {[1, 2, 4, 8].map((cap) => (
                    <button
                      key={cap}
                      type="button"
                      className={`seg-btn ${effectiveWorkers === cap ? 'active' : ''}`}
                      onClick={() =>
                        void onUpdateDelegationPolicy(
                          selectedWork.WorkerHarnesses || [],
                          selectedWork.DelegationMode || 'auto',
                          cap
                        )
                      }
                    >
                      {cap}
                    </button>
                  ))}
                </div>
              </div>
            </div>
          </details>

          {/* Task List */}
          {tasks.length === 0 ? (
            <div className="surface-card empty-card">{t.noTasks}</div>
          ) : (
            <div className="card-stack">
              {tasks.map((task) => {
                const detail = details[task.id];
                const diff = diffs[task.id];
                const merged = mergedInfo[task.id];
                const tok = usageTotal(task.usage);
                const awaiting =
                  !!task.approval_pending &&
                  (task.state === 'pending' || task.state === 'waiting_deps');
                const chosenApprovalHarness = approvalHarnessMap[task.id] || task.harness;
                const tone = awaiting ? 'warn' : toneForTask(task.state, task.needs_revalidation);

                return (
                  <article key={task.id} className={`surface-card task-item-card tone-${tone}`}>
                    <div className="card-row">
                      <div className="task-title-group">
                        <HarnessIcon harness={task.harness} size={16} />
                        <strong>{task.title}</strong>
                        <span className="meta-text">
                          {formatHarnessName(task.harness)}
                          {task.model ? ` (${task.model})` : ''}
                        </span>
                      </div>
                      <span className={`im-pill ${tone}`}>
                        {awaiting ? t.awaitingApproval : t.taskState(task.state)}
                      </span>
                    </div>

                    <p className="task-goal-text">{task.goal}</p>

                    <div className="task-meta-line">
                      {task.worktree_branch && (
                        <>
                          <span className="im-branch-chip">
                            <BranchIcon size={12} />
                            <span className="mono">{task.worktree_branch}</span>
                          </span>
                          <button
                            type="button"
                            className="drawer-link-btn"
                            onClick={() => void toggleDiff(task.id)}
                          >
                            {diff ? t.hideDiff : t.viewDiff}
                          </button>
                        </>
                      )}
                      {task.depends_on && task.depends_on.length > 0 && (
                        <span className="meta-text">
                          {t.dependsOn}: <span className="mono">{task.depends_on.join(', ')}</span>
                        </span>
                      )}
                      {task.usage?.reported && (
                        <span className="meta-text mono">
                          {formatTokens(tok)} tokens
                          {task.usage.has_cost && task.usage.cost_usd
                            ? ` (${formatUSD(task.usage.cost_usd)})`
                            : ''}
                        </span>
                      )}
                      <button
                        type="button"
                        className="drawer-link-btn"
                        onClick={() => void toggleDetail(task.id)}
                      >
                        {detail ? t.hideDetails : t.traceability}
                      </button>
                    </div>

                    {task.needs_revalidation && (
                      <div className="warn-note">{t.needsRevalidation}</div>
                    )}
                    {task.cancel_requested && task.state === 'running' && (
                      <div className="warn-note">{t.cancelRequestedNote}</div>
                    )}
                    {task.result_summary && (
                      <div className="task-summary-box">{task.result_summary}</div>
                    )}
                    {task.state === 'needs_reconciliation' && (
                      <div className="err-note">{t.reconcileHint}</div>
                    )}

                    {merged && (
                      <div className="im-pill ok" style={{ alignSelf: 'flex-start' }}>
                        {t.mergedNotice(merged.target_branch, merged.merge_commit)}
                      </div>
                    )}

                    {diff && (
                      <div className="diff-panel">
                        <div className="diff-head">
                          <span className="mono">
                            {diff.branch} → {diff.target_branch || 'HEAD'}
                          </span>
                          <div className="actions-row">
                            {diff.commits_ahead > 0 && (
                              <span className="im-pill ok">
                                {t.commitsAheadLabel(diff.commits_ahead)}
                              </span>
                            )}
                            {diff.uncommitted_files && diff.uncommitted_files.length > 0 && (
                              <span className="im-pill warn">
                                {t.uncommittedFilesLabel(diff.uncommitted_files.length)}
                              </span>
                            )}
                          </div>
                        </div>

                        {diff.commit_summaries && diff.commit_summaries.length > 0 && (
                          <div className="diff-commits mono">
                            {diff.commit_summaries.map((line, idx) => (
                              <div key={idx}>{line}</div>
                            ))}
                          </div>
                        )}

                        {diff.stat && <pre className="diff-stat mono">{diff.stat}</pre>}

                        {diff.patch ? (
                          <pre className="diff-patch mono">
                            {diff.patch.split('\n').map((line, idx) => {
                              const cls = line.startsWith('+') && !line.startsWith('+++')
                                ? 'diff-add'
                                : line.startsWith('-') && !line.startsWith('---')
                                ? 'diff-del'
                                : line.startsWith('@@')
                                ? 'diff-hunk'
                                : '';
                              return (
                                <span key={idx} className={cls}>
                                  {line}
                                  {'\n'}
                                </span>
                              );
                            })}
                          </pre>
                        ) : (
                          <div className="meta-text">{t.diffNoChanges}</div>
                        )}

                        {diff.patch_truncated && (
                          <div className="meta-text">{t.diffTruncated}</div>
                        )}

                        {diff.merge_blocked_note && !diff.can_merge && (
                          <div className="warn-note">{diff.merge_blocked_note}</div>
                        )}

                        {diff.can_merge &&
                          (task.state === 'completed' || task.state === 'pending_acceptance') && (
                            <div className="actions-row">
                              <button
                                type="button"
                                className="btn btn-primary btn-sm"
                                disabled={mergingTaskID === task.id}
                                onClick={() => void handleMerge(task.id)}
                              >
                                {mergingTaskID === task.id ? t.merging : t.mergeToMain}
                              </button>
                            </div>
                          )}
                      </div>
                    )}

                    {detail && (
                      <div className="detail-inset">
                        <div className="meta-text">
                          <strong>{t.taskRunsLabel}</strong> ({detail.runs.length})
                        </div>
                        {detail.runs.map((r) => (
                          <div key={r.run_id} className="meta-text mono">
                            #{r.attempt} · {r.outcome || r.dispatch}
                            {r.usage.reported
                              ? ` · ${formatTokens(usageTotal(r.usage))} tok`
                              : ` · ${t.usageUnreported}`}
                          </div>
                        ))}
                        {detail.artifacts.length > 0 && (
                          <>
                            <div className="meta-text" style={{ marginTop: 6 }}>
                              <strong>{t.taskArtifactsLabel}</strong> ({detail.artifacts.length})
                            </div>
                            {detail.artifacts.map((a) => (
                              <div key={a.id} className="meta-text mono">
                                {a.kind} · {a.verified ? t.artifactVerified : t.artifactUnverified} ·{' '}
                                {a.location}
                              </div>
                            ))}
                          </>
                        )}
                      </div>
                    )}

                    {awaiting && (
                      <div className="approval-row">
                        <HarnessSelect
                          value={chosenApprovalHarness}
                          onChange={(h) =>
                            setApprovalHarnessMap((prev) => ({ ...prev, [task.id]: h }))
                          }
                          harnesses={harnesses}
                          notInstalledLabel={t.notInstalled}
                          ariaLabel={t.taskHarnessLabel}
                        />
                        <button
                          type="button"
                          className="btn btn-primary btn-sm"
                          onClick={() => void onApproveTask(task.id, chosenApprovalHarness)}
                        >
                          {t.approveAndRun}
                        </button>
                      </div>
                    )}

                    <div className="actions-row">
                      {task.needs_revalidation && (
                        <button
                          type="button"
                          className="btn btn-primary btn-sm"
                          onClick={() => void handleRevalidate(task)}
                        >
                          {t.revalidateTask}
                        </button>
                      )}
                      {task.state === 'pending_acceptance' && !task.needs_revalidation && (
                        <button
                          type="button"
                          className="btn btn-primary btn-sm"
                          onClick={() => void onAcceptTask(task.id)}
                        >
                          {t.accept}
                        </button>
                      )}
                      {task.state === 'needs_reconciliation' && (
                        <>
                          <button
                            type="button"
                            className="btn btn-primary btn-sm"
                            onClick={() =>
                              void onReconcileTask(task.id, 'retry', 'Reconciled via desktop')
                            }
                          >
                            {t.reconcileRetry}
                          </button>
                          <button
                            type="button"
                            className="btn btn-sm"
                            onClick={() =>
                              void onReconcileTask(
                                task.id,
                                'pending_acceptance',
                                'Verified externally'
                              )
                            }
                          >
                            {t.reconcileAccept}
                          </button>
                          <button
                            type="button"
                            className="btn btn-danger btn-sm"
                            onClick={() =>
                              void onReconcileTask(
                                task.id,
                                'cancel',
                                'Cancelled via reconciliation'
                              )
                            }
                          >
                            {t.reconcileCancel}
                          </button>
                        </>
                      )}
                      {task.state !== 'completed' &&
                        task.state !== 'cancelled' &&
                        task.state !== 'needs_reconciliation' && (
                          <button
                            type="button"
                            className="btn btn-danger btn-sm"
                            onClick={() => void onCancelTask(task.id)}
                          >
                            {t.cancelTask}
                          </button>
                        )}
                      {task.state !== 'running' && task.state !== 'needs_reconciliation' && (
                        <button
                          type="button"
                          className="btn btn-ghost btn-sm danger-text"
                          onClick={() => void onDeleteTask(task.id)}
                        >
                          {t.deleteTask}
                        </button>
                      )}
                    </div>
                  </article>
                );
              })}
            </div>
          )}
        </div>
      </div>
    </section>
  );
}
