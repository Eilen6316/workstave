import React, { useState } from 'react';
import { HARNESS_OPTIONS, HarnessIcon, HarnessSelect, ModelSelect } from './HarnessSelect';
import { formatHarnessName, formatTokens, formatUSD, type Messages } from './i18n';
import { PlusIcon } from './icons';
import type { HarnessInfo, Task, TaskDetail, TaskInputRef, Work, WorkFact } from './types';

interface InspectorTasksTabProps {
  t: Messages;
  selectedWork: Work | null;
  selectedWorkID: string;
  harnesses: HarnessInfo[];
  confirmedFacts: WorkFact[];
  tasks: Task[];
  onUpdateDelegationPolicy: (
    workerHarnesses: string[],
    delegationMode: 'auto' | 'manual',
    maxConcurrentWorkers?: number
  ) => Promise<void>;
  onCreateTask: (payload: {
    title: string;
    goal: string;
    harness: string;
    model?: string;
    acceptance_criteria?: string;
  }) => Promise<void>;
  onLoadTaskDetail: (taskID: string) => Promise<TaskDetail | null>;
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

function taskPillTone(state: string, needsRevalidation: boolean): string {
  if (state === 'completed') return 'ok';
  if (state === 'failed' || state === 'needs_reconciliation') return 'err';
  if (state === 'pending_acceptance' || state === 'running' || needsRevalidation) return 'warn';
  return '';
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

export function InspectorTasksTab({
  t,
  selectedWork,
  selectedWorkID,
  harnesses,
  confirmedFacts,
  tasks,
  onUpdateDelegationPolicy,
  onCreateTask,
  onLoadTaskDetail,
  onApproveTask,
  onAcceptTask,
  onCancelTask,
  onDeleteTask,
  onReconcileTask,
  onRevalidateTask,
}: InspectorTasksTabProps) {
  const [showDelegateForm, setShowDelegateForm] = useState(false);
  const [taskTitle, setTaskTitle] = useState('');
  const [taskGoal, setTaskGoal] = useState('');
  const [taskCriteria, setTaskCriteria] = useState('');
  const [taskHarness, setTaskHarness] = useState('codex');
  const [taskModel, setTaskModel] = useState('');
  const [approvalHarnessMap, setApprovalHarnessMap] = useState<Record<string, string>>({});
  const [taskDetails, setTaskDetails] = useState<Record<string, TaskDetail>>({});

  async function toggleTaskDetail(taskID: string) {
    if (taskDetails[taskID]) {
      setTaskDetails((prev) => {
        const next = { ...prev };
        delete next[taskID];
        return next;
      });
      return;
    }
    const detail = await onLoadTaskDetail(taskID);
    if (detail) {
      setTaskDetails((prev) => ({ ...prev, [taskID]: detail }));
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

  async function submitTask(e: React.FormEvent) {
    e.preventDefault();
    if (!taskTitle.trim() || !taskGoal.trim()) return;
    await onCreateTask({
      title: taskTitle.trim(),
      goal: taskGoal.trim(),
      acceptance_criteria: taskCriteria.trim() || undefined,
      harness: taskHarness,
      model: taskModel || undefined,
    });
    setTaskTitle('');
    setTaskGoal('');
    setTaskCriteria('');
    setTaskModel('');
    setShowDelegateForm(false);
  }

  const effectiveWorkers =
    selectedWork?.MaxConcurrentWorkers && selectedWork.MaxConcurrentWorkers > 0
      ? selectedWork.MaxConcurrentWorkers
      : 2;

  return (
    <section className="inspector-group">
      {selectedWork && (
        <div className="policy-panel">
          <div className="row-head">
            <span className="section-label">{t.delegationPolicyTitle}</span>
            <div className="seg-mini">
              <button
                type="button"
                className={`seg-mini-btn ${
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
                className={`seg-mini-btn ${
                  selectedWork.DelegationMode === 'manual' ? 'active' : ''
                }`}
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
          <div className="meta-text" style={{ fontSize: 11.5 }}>
            {t.workerPoolLabel}
          </div>
          <div className="chip-row">
            <button
              type="button"
              className={`policy-chip ${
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
              const selected = pool.includes(h);
              return (
                <button
                  key={h}
                  type="button"
                  className={`policy-chip ${selected ? 'active' : ''}`}
                  onClick={() => {
                    const next = selected ? pool.filter((x) => x !== h) : [...pool, h];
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
          <div className="row-head" style={{ marginTop: 8 }}>
            <span className="meta-text" style={{ fontSize: 11.5 }}>
              {t.maxConcurrentWorkersLabel}
            </span>
            <div className="seg-mini">
              {[1, 2, 4, 8].map((cap) => (
                <button
                  key={cap}
                  type="button"
                  className={`seg-mini-btn ${effectiveWorkers === cap ? 'active' : ''}`}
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
      )}

      <div className="row-head" style={{ marginBottom: 4, marginTop: 6 }}>
        <h2 className="section-label">{t.tabTasks}</h2>
        {selectedWorkID && (
          <button
            type="button"
            className="btn"
            style={{ minHeight: 28, padding: '2px 8px', fontSize: 12 }}
            onClick={() => setShowDelegateForm((v) => !v)}
          >
            <PlusIcon />
            {t.delegateTask}
          </button>
        )}
      </div>

      {showDelegateForm && selectedWorkID && (
        <form className="inline-form" onSubmit={(e) => void submitTask(e)}>
          <input
            className="input"
            placeholder={t.taskTitlePlaceholder}
            value={taskTitle}
            onChange={(e) => setTaskTitle(e.target.value)}
            required
          />
          <input
            className="input"
            placeholder={t.taskGoalPlaceholder}
            value={taskGoal}
            onChange={(e) => setTaskGoal(e.target.value)}
            required
          />
          <input
            className="input"
            placeholder={t.taskCriteriaPlaceholder}
            value={taskCriteria}
            onChange={(e) => setTaskCriteria(e.target.value)}
          />
          <div className="field-group">
            <span className="field-label">{t.taskHarnessLabel}</span>
            <HarnessSelect
              value={taskHarness}
              onChange={(next) => {
                setTaskHarness(next);
                setTaskModel('');
              }}
              harnesses={harnesses}
              notInstalledLabel={t.notInstalled}
              ariaLabel={t.taskHarnessLabel}
            />
          </div>
          <div className="field-group">
            <span className="field-label">{t.modelLabel}</span>
            <ModelSelect
              harness={taskHarness}
              value={taskModel}
              onChange={setTaskModel}
              harnesses={harnesses}
              defaultLabel={t.modelDefault}
              ariaLabel={t.modelLabel}
            />
          </div>
          <div className="actions-row">
            <button type="submit" className="btn btn-primary">
              {t.create}
            </button>
            <button
              type="button"
              className="btn"
              onClick={() => setShowDelegateForm(false)}
            >
              {t.cancel}
            </button>
          </div>
        </form>
      )}

      {tasks.length === 0 && (
        <div className="meta-text" style={{ paddingTop: 6 }}>
          {t.noTasks}
        </div>
      )}
      {tasks.map((task) => {
        const detail = taskDetails[task.id];
        const tok = usageTotal(task.usage);
        const awaiting =
          !!task.approval_pending &&
          (task.state === 'pending' || task.state === 'waiting_deps');
        const chosenApprovalHarness = approvalHarnessMap[task.id] || task.harness;
        return (
          <div key={task.id} className="task-row">
            <div className="row-head">
              <span className="row-title">{task.title}</span>
              <span
                className={`status-pill ${
                  awaiting ? 'warn' : taskPillTone(task.state, task.needs_revalidation)
                }`}
              >
                {awaiting ? t.awaitingApproval : t.taskState(task.state)}
              </span>
            </div>
            <div className="row-head">
              <span className="meta-text harness-inline">
                <HarnessIcon harness={task.harness} size={14} />
                <span>
                  {formatHarnessName(task.harness)}
                  {task.model ? ` (${task.model})` : ''}
                  {task.usage?.reported
                    ? ` · ${formatTokens(tok)} tokens${
                        task.usage.has_cost && task.usage.cost_usd
                          ? ` (${formatUSD(task.usage.cost_usd)})`
                          : ''
                      }`
                    : task.run_count
                    ? ` · ${t.usageUnreported}`
                    : ''}
                </span>
              </span>
              <button
                type="button"
                className="btn-ghost"
                style={{ minHeight: 24, padding: '2px 6px', fontSize: 12 }}
                onClick={() => void toggleTaskDetail(task.id)}
              >
                {detail ? t.hideDetails : t.traceability}
              </button>
            </div>
            {task.worktree_branch && (
              <div className="meta-text">
                {t.worktreeBranchLabel}: <span className="mono">{task.worktree_branch}</span>
              </div>
            )}
            {task.depends_on && task.depends_on.length > 0 && (
              <div className="meta-text">
                {t.dependsOn}: <span className="mono">{task.depends_on.join(', ')}</span>
              </div>
            )}
            {task.needs_revalidation && (
              <div className="meta-text" style={{ color: 'var(--warn)' }}>
                {t.needsRevalidation}
              </div>
            )}
            {task.cancel_requested && task.state === 'running' && (
              <div className="meta-text" style={{ color: 'var(--warn)' }}>
                {t.cancelRequestedNote}
              </div>
            )}
            {task.result_summary && <div className="row-value">{task.result_summary}</div>}
            {task.state === 'needs_reconciliation' && (
              <div className="meta-text" style={{ color: 'var(--err)', paddingTop: 2 }}>
                {t.reconcileHint}
              </div>
            )}

            {detail && (
              <div className="sub-detail">
                <div className="meta-text">
                  <strong>{t.taskRunsLabel}</strong> ({detail.runs.length})
                </div>
                {detail.runs.map((r) => (
                  <div key={r.run_id} className="meta-text">
                    #{r.attempt} · {r.outcome || r.dispatch}
                    {r.usage.reported
                      ? ` · ${formatTokens(usageTotal(r.usage))} tokens (${t.usageInput} ${formatTokens(
                          r.usage.input_tokens
                        )} / ${t.usageOutput} ${formatTokens(r.usage.output_tokens)})`
                      : ` · ${t.usageUnreported}`}
                  </div>
                ))}
                {detail.artifacts.length > 0 && (
                  <>
                    <div className="meta-text" style={{ marginTop: 4 }}>
                      <strong>{t.taskArtifactsLabel}</strong> ({detail.artifacts.length})
                    </div>
                    {detail.artifacts.map((a) => (
                      <div key={a.id} className="meta-text">
                        <span className="mono">{a.kind}</span> ·{' '}
                        {a.verified ? t.artifactVerified : t.artifactUnverified} ·{' '}
                        <span className="mono">{a.location}</span>
                      </div>
                    ))}
                  </>
                )}
              </div>
            )}

            {awaiting && (
              <div className="approval-bar">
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
                  className="btn btn-primary"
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
                  className="btn btn-primary"
                  onClick={() => void handleRevalidate(task)}
                >
                  {t.revalidateTask}
                </button>
              )}
              {task.state === 'pending_acceptance' && !task.needs_revalidation && (
                <button
                  type="button"
                  className="btn btn-primary"
                  onClick={() => void onAcceptTask(task.id)}
                >
                  {t.accept}
                </button>
              )}
              {task.state === 'needs_reconciliation' && (
                <>
                  <button
                    type="button"
                    className="btn btn-primary"
                    onClick={() =>
                      void onReconcileTask(task.id, 'retry', 'Reconciled via desktop')
                    }
                  >
                    {t.reconcileRetry}
                  </button>
                  <button
                    type="button"
                    className="btn"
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
                    className="btn btn-danger"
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
                    className="btn btn-danger"
                    onClick={() => void onCancelTask(task.id)}
                  >
                    {t.cancelTask}
                  </button>
                )}
              {task.state !== 'running' && task.state !== 'needs_reconciliation' && (
                <button
                  type="button"
                  className="btn btn-ghost danger-text"
                  style={{ minHeight: 28, fontSize: 12.5, padding: '2px 8px' }}
                  onClick={() => void onDeleteTask(task.id)}
                >
                  {t.deleteTask}
                </button>
              )}
            </div>
          </div>
        );
      })}
    </section>
  );
}
