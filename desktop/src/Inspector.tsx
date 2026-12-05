import React, { useState } from 'react';
import { formatFactKey, formatHarnessName, type Locale, type Messages } from './i18n';
import { PlusIcon } from './icons';
import type { Task, WorkEvent, WorkFact, WorkNotification } from './types';

export type InspectorTab = 'state' | 'tasks' | 'activity';

interface InspectorProps {
  locale: Locale;
  t: Messages;
  connected: boolean;
  tab: InspectorTab;
  onTabChange: (tab: InspectorTab) => void;
  selectedWorkID: string;
  facts: WorkFact[];
  notifications: WorkNotification[];
  tasks: Task[];
  events: WorkEvent[];
  onCreateTask: (payload: {
    title: string;
    goal: string;
    harness: string;
    acceptance_criteria?: string;
  }) => Promise<void>;
  onAcceptTask: (taskID: string) => Promise<void>;
  onCancelTask: (taskID: string) => Promise<void>;
  onReconcileTask: (
    taskID: string,
    resolution: 'retry' | 'cancel' | 'pending_acceptance',
    note: string
  ) => Promise<void>;
}

function taskPillTone(state: string, needsRevalidation: boolean): string {
  if (state === 'completed') return 'ok';
  if (state === 'failed' || state === 'needs_reconciliation') return 'err';
  if (state === 'pending_acceptance' || state === 'running' || needsRevalidation) return 'warn';
  return '';
}

export function Inspector({
  locale,
  t,
  connected,
  tab,
  onTabChange,
  selectedWorkID,
  facts,
  notifications,
  tasks,
  events,
  onCreateTask,
  onAcceptTask,
  onCancelTask,
  onReconcileTask,
}: InspectorProps) {
  const [showDelegateForm, setShowDelegateForm] = useState(false);
  const [taskTitle, setTaskTitle] = useState('');
  const [taskGoal, setTaskGoal] = useState('');
  const [taskCriteria, setTaskCriteria] = useState('');
  const [taskHarness, setTaskHarness] = useState('codex');
  const [expandedFacts, setExpandedFacts] = useState<Record<string, boolean>>({});

  const confirmedFacts = facts.filter((f) => f.Status === 'confirmed');
  const candidateFacts = facts.filter((f) => f.Status === 'candidate');

  async function submitTask(e: React.FormEvent) {
    e.preventDefault();
    if (!taskTitle.trim() || !taskGoal.trim()) return;
    await onCreateTask({
      title: taskTitle.trim(),
      goal: taskGoal.trim(),
      acceptance_criteria: taskCriteria.trim() || undefined,
      harness: taskHarness,
    });
    setTaskTitle('');
    setTaskGoal('');
    setTaskCriteria('');
    setShowDelegateForm(false);
  }

  return (
    <aside className="inspector" aria-label={t.toggleInspector}>
      <div className="tabs" role="tablist">
        <button
          role="tab"
          aria-selected={tab === 'state'}
          className={`tab-btn ${tab === 'state' ? 'active' : ''}`}
          onClick={() => onTabChange('state')}
        >
          {t.tabState}
          {confirmedFacts.length > 0 && <span className="tab-count">{confirmedFacts.length}</span>}
        </button>
        <button
          role="tab"
          aria-selected={tab === 'tasks'}
          className={`tab-btn ${tab === 'tasks' ? 'active' : ''}`}
          onClick={() => onTabChange('tasks')}
        >
          {t.tabTasks}
          {tasks.length > 0 && <span className="tab-count">{tasks.length}</span>}
        </button>
        <button
          role="tab"
          aria-selected={tab === 'activity'}
          className={`tab-btn ${tab === 'activity' ? 'active' : ''}`}
          onClick={() => onTabChange('activity')}
        >
          {t.tabActivity}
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
                  <h2 className="section-label">{t.confirmedFacts}</h2>
                  {confirmedFacts.length === 0 && (
                    <div className="meta-text" style={{ paddingTop: 6 }}>
                      {t.noFacts}
                    </div>
                  )}
                  {confirmedFacts.map((f) => {
                    const key = `${f.Kind}/${f.Key}#${f.Revision}`;
                    const open = !!expandedFacts[key];
                    return (
                      <div key={key} className="fact-row">
                        <div className="row-head">
                          <span className="row-title">{f.Value}</span>
                          <span className="status-pill ok">v{f.Revision}</span>
                        </div>
                        <div className="row-head">
                          <span className="meta-text">
                            {t.factKind(f.Kind)} · {formatFactKey(locale, f.Key)}
                          </span>
                          <button
                            type="button"
                            className="btn-ghost"
                            style={{ minHeight: 24, padding: '2px 6px', fontSize: 12 }}
                            onClick={() => setExpandedFacts((prev) => ({ ...prev, [key]: !open }))}
                          >
                            {open ? t.hideDetails : t.traceability}
                          </button>
                        </div>
                        {open && (
                          <div className="meta-text" style={{ paddingTop: 4 }}>
                            <span className="mono">{f.Key}</span> · {t.sourceLabel}:{' '}
                            <span className="mono">{f.SourceMessageID}</span> · {t.basisLabel}:{' '}
                            <span className="mono">{f.ConfirmationBasis}</span>
                          </div>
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
                <div className="row-head" style={{ marginBottom: 4 }}>
                  <h2 className="section-label">{t.tabTasks}</h2>
                  {selectedWorkID && (
                    <button
                      type="button"
                      className="btn"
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
                      <select
                        className="select"
                        value={taskHarness}
                        onChange={(e) => setTaskHarness(e.target.value)}
                      >
                        <option value="codex">Codex</option>
                        <option value="claude-code">Claude Code</option>
                        <option value="pi">Pi</option>
                      </select>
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
                {tasks.map((task) => (
                  <div key={task.id} className="task-row">
                    <div className="row-head">
                      <span className="row-title">{task.title}</span>
                      <span
                        className={`status-pill ${taskPillTone(task.state, task.needs_revalidation)}`}
                      >
                        {t.taskState(task.state)}
                      </span>
                    </div>
                    <div className="meta-text">
                      {formatHarnessName(task.harness)} · <span className="mono">{task.id}</span>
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
                    <div className="actions-row">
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
                              void onReconcileTask(task.id, 'cancel', 'Cancelled via reconciliation')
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
                    </div>
                  </div>
                ))}
              </section>
            )}

            {tab === 'activity' && (
              <section className="inspector-group">
                <h2 className="section-label">{t.tabActivity}</h2>
                {events.length === 0 && (
                  <div className="meta-text" style={{ paddingTop: 6 }}>
                    {t.noEvents}
                  </div>
                )}
                {events
                  .slice()
                  .reverse()
                  .slice(0, 40)
                  .map((evt) => (
                    <div key={evt.cursor} className="event-row">
                      <div className="row-head">
                        <span className="mono" style={{ color: 'var(--text-primary)', fontWeight: 500 }}>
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
                  ))}
              </section>
            )}
          </>
        )}
      </div>
    </aside>
  );
}
