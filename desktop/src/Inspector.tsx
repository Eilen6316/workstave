import React, { useState } from 'react';
import { HARNESS_OPTIONS, HarnessIcon, HarnessSelect, ModelSelect } from './HarnessSelect';
import {
  formatFactKey,
  formatHarnessName,
  formatTokens,
  formatUSD,
  type Locale,
  type Messages,
} from './i18n';
import { PlusIcon } from './icons';
import type {
  HarnessInfo,
  Task,
  TaskDetail,
  TaskInputRef,
  Work,
  WorkEvent,
  WorkFact,
  WorkNotification,
  WorkUsageSummary,
} from './types';

export type InspectorTab = 'state' | 'tasks' | 'usage';

interface InspectorProps {
  locale: Locale;
  t: Messages;
  connected: boolean;
  tab: InspectorTab;
  onTabChange: (tab: InspectorTab) => void;
  onClose: () => void;
  selectedWork: Work | null;
  selectedWorkID: string;
  harnesses: HarnessInfo[];
  facts: WorkFact[];
  notifications: WorkNotification[];
  tasks: Task[];
  events: WorkEvent[];
  usage: WorkUsageSummary | null;
  onUpdateDelegationPolicy: (workerHarnesses: string[], delegationMode: 'auto' | 'manual') => Promise<void>;
  onUpsertFact: (payload: {
    kind: 'requirement' | 'decision';
    key: string;
    value: string;
    expected_revision: number;
  }) => Promise<void>;
  onLoadFactHistory: (kind: string, key: string) => Promise<WorkFact[]>;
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

export function Inspector({
  locale,
  t,
  connected,
  tab,
  onTabChange,
  onClose,
  selectedWork,
  selectedWorkID,
  harnesses,
  facts,
  notifications,
  tasks,
  events,
  usage,
  onUpdateDelegationPolicy,
  onUpsertFact,
  onLoadFactHistory,
  onCreateTask,
  onLoadTaskDetail,
  onApproveTask,
  onAcceptTask,
  onCancelTask,
  onDeleteTask,
  onReconcileTask,
  onRevalidateTask,
}: InspectorProps) {
  const [showAddFact, setShowAddFact] = useState(false);
  const [newFactKind, setNewFactKind] = useState<'requirement' | 'decision'>('requirement');
  const [newFactKey, setNewFactKey] = useState('');
  const [newFactValue, setNewFactValue] = useState('');

  const [editingKey, setEditingKey] = useState('');
  const [editingValue, setEditingValue] = useState('');
  const [factHistories, setFactHistories] = useState<Record<string, WorkFact[]>>({});

  const [showDelegateForm, setShowDelegateForm] = useState(false);
  const [taskTitle, setTaskTitle] = useState('');
  const [taskGoal, setTaskGoal] = useState('');
  const [taskCriteria, setTaskCriteria] = useState('');
  const [taskHarness, setTaskHarness] = useState('codex');
  const [taskModel, setTaskModel] = useState('');
  const [approvalHarnessMap, setApprovalHarnessMap] = useState<Record<string, string>>({});
  const [taskDetails, setTaskDetails] = useState<Record<string, TaskDetail>>({});
  const [showRawActivity, setShowRawActivity] = useState(false);

  const confirmedFacts = facts.filter((f) => f.Status === 'confirmed');
  const candidateFacts = facts.filter((f) => f.Status === 'candidate');

  async function submitNewFact(e: React.FormEvent) {
    e.preventDefault();
    if (!newFactKey.trim() || !newFactValue.trim()) return;
    const existing = facts.find((f) => f.Kind === newFactKind && f.Key === newFactKey.trim());
    await onUpsertFact({
      kind: newFactKind,
      key: newFactKey.trim(),
      value: newFactValue.trim(),
      expected_revision: existing ? existing.Revision : 0,
    });
    setNewFactKey('');
    setNewFactValue('');
    setShowAddFact(false);
  }

  async function toggleHistory(kind: string, key: string) {
    const id = `${kind}/${key}`;
    if (factHistories[id]) {
      setFactHistories((prev) => {
        const next = { ...prev };
        delete next[id];
        return next;
      });
      return;
    }
    const hist = await onLoadFactHistory(kind, key);
    setFactHistories((prev) => ({ ...prev, [id]: hist }));
  }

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

  return (
    <aside className="inspector" aria-label={t.toggleInspector}>
      <div className="inspector-head">
        <div className="seg-tabs" role="tablist">
          <button
            role="tab"
            aria-selected={tab === 'state'}
            className={`seg-tab ${tab === 'state' ? 'active' : ''}`}
            onClick={() => onTabChange('state')}
          >
            <span>{t.tabState}</span>
            {confirmedFacts.length > 0 && <span className="seg-count">{confirmedFacts.length}</span>}
          </button>
          <button
            role="tab"
            aria-selected={tab === 'tasks'}
            className={`seg-tab ${tab === 'tasks' ? 'active' : ''}`}
            onClick={() => onTabChange('tasks')}
          >
            <span>{t.tabTasks}</span>
            {tasks.length > 0 && <span className="seg-count">{tasks.length}</span>}
          </button>
          <button
            role="tab"
            aria-selected={tab === 'usage'}
            className={`seg-tab ${tab === 'usage' ? 'active' : ''}`}
            onClick={() => onTabChange('usage')}
          >
            <span>{t.tabUsage}</span>
          </button>
        </div>
        <button
          type="button"
          className="btn-icon"
          title={t.closePanel}
          aria-label={t.closePanel}
          onClick={onClose}
        >
          <svg
            width="16"
            height="16"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="1.8"
            strokeLinecap="round"
          >
            <path d="M6 6l12 12M18 6L6 18" />
          </svg>
        </button>
      </div>

      <div className="inspector-body">
        {!connected ? (
          <div className="meta-text" style={{ paddingTop: 4 }}>
            {t.daemonOfflineInspector}
          </div>
        ) : (
          <>
            {notifications.length > 0 && (
              <section className="notif-banner" aria-label={t.needsAttention}>
                <div className="notif-title">
                  {t.needsAttention} ({notifications.length})
                </div>
                {notifications.map((n, idx) => (
                  <button
                    key={`${n.kind}-${n.task_id || n.run_id || idx}`}
                    type="button"
                    className="notif-item-btn"
                    onClick={() => {
                      if (n.task_id) onTabChange('tasks');
                    }}
                  >
                    <strong>{t.notificationKind(n.kind)}</strong> · {n.summary}
                  </button>
                ))}
              </section>
            )}

            {tab === 'state' && (
              <>
                <section className="inspector-group">
                  <div className="row-head" style={{ marginBottom: 4 }}>
                    <h2 className="section-label">{t.confirmedFacts}</h2>
                    {selectedWorkID && (
                      <button
                        type="button"
                        className="btn"
                        style={{ minHeight: 28, padding: '2px 8px', fontSize: 12 }}
                        onClick={() => setShowAddFact((v) => !v)}
                      >
                        <PlusIcon />
                        {t.addFact}
                      </button>
                    )}
                  </div>

                  {showAddFact && selectedWorkID && (
                    <form className="inline-form" onSubmit={(e) => void submitNewFact(e)}>
                      <select
                        className="select"
                        value={newFactKind}
                        onChange={(e) => setNewFactKind(e.target.value as 'requirement' | 'decision')}
                      >
                        <option value="requirement">{t.factKind('requirement')}</option>
                        <option value="decision">{t.factKind('decision')}</option>
                      </select>
                      <input
                        className="input"
                        placeholder={t.factKeyPlaceholder}
                        value={newFactKey}
                        onChange={(e) => setNewFactKey(e.target.value)}
                        required
                      />
                      <input
                        className="input"
                        placeholder={t.factValuePlaceholder}
                        value={newFactValue}
                        onChange={(e) => setNewFactValue(e.target.value)}
                        required
                      />
                      <div className="actions-row">
                        <button type="submit" className="btn btn-primary">
                          {t.save}
                        </button>
                        <button type="button" className="btn" onClick={() => setShowAddFact(false)}>
                          {t.cancel}
                        </button>
                      </div>
                    </form>
                  )}

                  {confirmedFacts.length === 0 && (
                    <div className="meta-text" style={{ paddingTop: 6 }}>
                      {t.noFacts}
                    </div>
                  )}
                  {confirmedFacts.map((f) => {
                    const id = `${f.Kind}/${f.Key}`;
                    const isEditing = editingKey === id;
                    const history = factHistories[id];
                    return (
                      <div key={`${id}#${f.Revision}`} className="fact-row">
                        {isEditing ? (
                          <form
                            className="inline-form"
                            onSubmit={(e) => {
                              e.preventDefault();
                              void onUpsertFact({
                                kind: f.Kind as 'requirement' | 'decision',
                                key: f.Key,
                                value: editingValue.trim(),
                                expected_revision: f.Revision,
                              }).then(() => setEditingKey(''));
                            }}
                          >
                            <span className="field-label">
                              {t.factKind(f.Kind)} · {formatFactKey(locale, f.Key)}
                            </span>
                            <input
                              className="input"
                              value={editingValue}
                              onChange={(e) => setEditingValue(e.target.value)}
                              autoFocus
                              required
                            />
                            <div className="actions-row">
                              <button type="submit" className="btn btn-primary">
                                {t.save}
                              </button>
                              <button
                                type="button"
                                className="btn"
                                onClick={() => setEditingKey('')}
                              >
                                {t.cancel}
                              </button>
                            </div>
                          </form>
                        ) : (
                          <>
                            <div className="row-head">
                              <span className="row-title">{f.Value}</span>
                              <button
                                type="button"
                                className="status-pill ok"
                                style={{ border: 'none', cursor: 'pointer' }}
                                title={t.factHistory}
                                onClick={() => void toggleHistory(f.Kind, f.Key)}
                              >
                                v{f.Revision}
                              </button>
                            </div>
                            <div className="row-head">
                              <span className="meta-text">
                                {t.factKind(f.Kind)} · {formatFactKey(locale, f.Key)}
                              </span>
                              <div className="row-hover-actions">
                                <button
                                  type="button"
                                  className="btn-ghost"
                                  style={{ minHeight: 24, padding: '2px 6px', fontSize: 12 }}
                                  onClick={() => {
                                    setEditingKey(id);
                                    setEditingValue(f.Value);
                                  }}
                                >
                                  {t.editFact}
                                </button>
                                <button
                                  type="button"
                                  className="btn-ghost"
                                  style={{ minHeight: 24, padding: '2px 6px', fontSize: 12 }}
                                  onClick={() => void toggleHistory(f.Kind, f.Key)}
                                >
                                  {history ? t.hideDetails : t.factHistory}
                                </button>
                              </div>
                            </div>
                            {history && (
                              <div className="sub-detail">
                                {history.map((h) => (
                                  <div key={h.Revision} className="meta-text">
                                    <strong>v{h.Revision}</strong> ({h.Status}): {h.Value} ·{' '}
                                    <span className="mono">{h.SourceMessageID}</span>
                                  </div>
                                ))}
                              </div>
                            )}
                          </>
                        )}
                      </div>
                    );
                  })}
                </section>

                {candidateFacts.length > 0 && (
                  <section className="inspector-group">
                    <h2 className="section-label">{t.candidateFacts}</h2>
                    {candidateFacts.map((f) => (
                      <div key={`${f.Kind}/${f.Key}#${f.Revision}`} className="fact-row">
                        <div className="row-head">
                          <span className="row-title">{f.Value}</span>
                          <span className="status-pill warn">v{f.Revision}</span>
                        </div>
                        <div className="meta-text">
                          {t.factKind(f.Kind)} · {formatFactKey(locale, f.Key)}
                        </div>
                      </div>
                    ))}
                  </section>
                )}
              </>
            )}

            {tab === 'tasks' && (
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
                              'auto'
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
                              'manual'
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
                            selectedWork.DelegationMode || 'auto'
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
                              const next = selected
                                ? pool.filter((x) => x !== h)
                                : [...pool, h];
                              void onUpdateDelegationPolicy(
                                next,
                                selectedWork.DelegationMode || 'auto'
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
            )}

            {tab === 'usage' && (
              <>
                <section className="inspector-group">
                  <h2 className="section-label">{t.usageTotalTokens}</h2>
                  {!usage || usage.total_runs === 0 ? (
                    <div className="meta-text" style={{ paddingTop: 6 }}>
                      {t.usageNoData}
                    </div>
                  ) : (
                    <>
                      <div className="usage-total">
                        <div className="row-head">
                          <span className="usage-big">
                            {usage.reported_runs > 0
                              ? `${formatTokens(usage.total_tokens)} tokens`
                              : t.usageUnreported}
                          </span>
                          {usage.has_cost && usage.cost_usd !== undefined && (
                            <span className="status-pill">
                              {t.usageReportedCost}: {formatUSD(usage.cost_usd)}
                            </span>
                          )}
                        </div>
                        <div className="usage-grid meta-text">
                          <span>
                            {t.usageInput}: <strong>{formatTokens(usage.input_tokens)}</strong>
                          </span>
                          <span>
                            {t.usageOutput}: <strong>{formatTokens(usage.output_tokens)}</strong>
                          </span>
                          <span>
                            {t.usageCacheRead}:{' '}
                            <strong>{formatTokens(usage.cache_read_tokens)}</strong>
                          </span>
                          <span>
                            {t.usageCacheWrite}:{' '}
                            <strong>{formatTokens(usage.cache_write_tokens)}</strong>
                          </span>
                        </div>
                        {usage.unreported_runs > 0 && (
                          <div className="meta-text" style={{ color: 'var(--warn)' }}>
                            {t.usageUnreportedCount(usage.unreported_runs)}
                          </div>
                        )}
                      </div>

                      <h2 className="section-label" style={{ marginTop: 12 }}>
                        {t.usageByHarness}
                      </h2>
                      {usage.by_harness.map((h) => {
                        const pct =
                          usage.total_tokens > 0
                            ? Math.max(4, Math.round((h.total_tokens / usage.total_tokens) * 100))
                            : 0;
                        return (
                          <div key={h.harness} className="fact-row">
                            <div className="row-head">
                              <span className="row-title harness-inline">
                                <HarnessIcon harness={h.harness} size={15} />
                                {formatHarnessName(h.harness)}
                              </span>
                              <span className="meta-text">
                                {h.reported_runs > 0
                                  ? `${formatTokens(h.total_tokens)} tokens`
                                  : t.usageUnreported}
                              </span>
                            </div>
                            {h.reported_runs > 0 && usage.total_tokens > 0 && (
                              <div className="usage-bar-track">
                                <div className="usage-bar-fill" style={{ width: `${pct}%` }} />
                              </div>
                            )}
                            <div className="meta-text">
                              {t.usageRuns(h.total_runs)}
                              {h.has_cost && h.cost_usd !== undefined
                                ? ` · ${formatUSD(h.cost_usd)}`
                                : ''}
                            </div>
                            {h.reported_runs > 0 && (
                              <div className="usage-grid meta-text" style={{ marginTop: 2 }}>
                                <span>
                                  {t.usageInput}: <strong>{formatTokens(h.input_tokens)}</strong>
                                </span>
                                <span>
                                  {t.usageOutput}: <strong>{formatTokens(h.output_tokens)}</strong>
                                </span>
                                <span>
                                  {t.usageCacheRead}:{' '}
                                  <strong>{formatTokens(h.cache_read_tokens)}</strong>
                                </span>
                                <span>
                                  {t.usageCacheWrite}:{' '}
                                  <strong>{formatTokens(h.cache_write_tokens)}</strong>
                                </span>
                              </div>
                            )}
                            {h.unreported_runs > 0 && (
                              <div className="meta-text" style={{ color: 'var(--warn)' }}>
                                {t.usageUnreportedCount(h.unreported_runs)}
                              </div>
                            )}
                          </div>
                        );
                      })}
                    </>
                  )}
                </section>

                <section className="inspector-group">
                  <div className="row-head">
                    <h2 className="section-label">{t.rawActivityToggle}</h2>
                    <button
                      type="button"
                      className="btn-ghost"
                      style={{ minHeight: 24, padding: '2px 6px', fontSize: 12 }}
                      onClick={() => setShowRawActivity((v) => !v)}
                    >
                      {showRawActivity ? t.hideDetails : `${events.length}`}
                    </button>
                  </div>
                  {showRawActivity &&
                    (events.length === 0 ? (
                      <div className="meta-text">{t.noEvents}</div>
                    ) : (
                      events
                        .slice()
                        .reverse()
                        .slice(0, 30)
                        .map((evt) => (
                          <div key={evt.cursor} className="event-row">
                            <div className="row-head">
                              <span className="mono" style={{ fontWeight: 500 }}>
                                {evt.event_type}
                              </span>
                              <span className="meta-text mono">#{evt.cursor}</span>
                            </div>
                            <div className="meta-text mono">
                              {[evt.conversation_id, evt.task_id, evt.run_id]
                                .filter(Boolean)
                                .join(' · ') || evt.work_id}
                            </div>
                          </div>
                        ))
                    ))}
                </section>
              </>
            )}
          </>
        )}
      </div>
    </aside>
  );
}
