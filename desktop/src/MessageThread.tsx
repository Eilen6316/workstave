import React from 'react';
import { HarnessIcon } from './HarnessSelect';
import { formatHarnessName, type Messages } from './i18n';
import { Markdown } from './Markdown';
import type { Message, Task } from './types';

export interface LiveDraft {
  conversationId: string;
  messageId: string;
  text: string;
  interrupted: boolean;
}

interface MessageThreadProps {
  t: Messages;
  messages: Message[];
  tasks: Task[];
  activeHarness: string;
  selectedConvID: string;
  liveDraft: LiveDraft | null;
  activeHere: boolean;
  queuedHere: boolean;
  nowMS: number;
  messagesEndRef: React.RefObject<HTMLDivElement | null>;
  onCopyText: (txt: string) => void;
  onApproveTask: (taskID: string, harness: string) => void;
  onAcceptTask: (taskID: string) => void;
  onReconcileRetry: (taskID: string) => void;
  onOpenConsole: () => void;
  onOpenTasksTab: () => void;
}

export function MessageThread({
  t,
  messages,
  tasks,
  activeHarness,
  selectedConvID,
  liveDraft,
  activeHere,
  queuedHere,
  nowMS,
  messagesEndRef,
  onCopyText,
  onApproveTask,
  onAcceptTask,
  onReconcileRetry,
  onOpenConsole,
  onOpenTasksTab,
}: MessageThreadProps) {
  return (
    <div className="thread-column">
      {messages.map((m) =>
        m.Role === 'user' && m.SourceKind === 'worker_event' ? (
          <div key={m.ID} className="worker-event-pill" title={m.Body}>
            <span className="dot ok" />
            <span>{t.workerEventLabel}</span>
            {m.MailboxState !== 'completed' && (
              <span className="meta-text">· {t.mailboxState(m.MailboxState)}</span>
            )}
          </div>
        ) : m.Role === 'user' ? (
          <div key={m.ID} className="msg-user-row">
            <div className="msg-user-bubble">{m.Body}</div>
            {(m.MailboxState !== 'completed' ||
              m.MailboxResult === 'failed' ||
              m.MailboxResult === 'unknown') && (
              <div className="msg-user-status">
                {m.MailboxState !== 'completed' && <span>{t.mailboxState(m.MailboxState)}</span>}
                {m.MailboxResult === 'failed' && (
                  <span style={{ color: 'var(--err)' }}>
                    {t.mailboxResultDetail(m.MailboxResultDetail || 'failed')}
                  </span>
                )}
                {m.MailboxResult === 'unknown' && (
                  <span style={{ color: 'var(--err)' }}>{t.mailboxState('unknown')}</span>
                )}
              </div>
            )}
          </div>
        ) : (
          <article key={m.ID} className="msg-assistant">
            <div className="msg-assistant-head">
              <HarnessIcon harness={activeHarness} size={14} />
              <span className="msg-assistant-name">{formatHarnessName(activeHarness)}</span>
              {m.MailboxResult === 'failed' && (
                <span className="status-pill err" style={{ padding: '1px 7px' }}>
                  {t.mailboxResultDetail(m.MailboxResultDetail || 'failed')}
                </span>
              )}
              {m.MailboxResult === 'completed' &&
                m.MailboxResultDetail &&
                m.MailboxResultDetail !== 'no_change_extracted' && (
                  <span className="meta-text">
                    · {t.mailboxResultDetail(m.MailboxResultDetail)}
                  </span>
                )}
            </div>
            <Markdown
              content={m.Body}
              copyLabel={t.copyCode}
              copiedLabel={t.copied}
              onCopy={onCopyText}
            />
            {m.ReplyTo &&
              tasks
                .filter((task) => task.source_message_id === m.ReplyTo)
                .map((task) => {
                  const awaiting =
                    !!task.approval_pending &&
                    (task.state === 'pending' || task.state === 'waiting_deps');
                  const tone = awaiting
                    ? 'warn'
                    : task.state === 'completed'
                    ? 'ok'
                    : task.state === 'failed' || task.state === 'needs_reconciliation'
                    ? 'err'
                    : task.state === 'running' || task.state === 'pending_acceptance'
                    ? 'warn'
                    : '';
                  return (
                    <div key={task.id} className="inline-task-card">
                      <div className="row-head">
                        <span className="row-title harness-inline" style={{ fontSize: 13.5 }}>
                          <HarnessIcon harness={task.harness} size={15} />
                          <span>{task.title}</span>
                          <span className="meta-text">· {formatHarnessName(task.harness)}</span>
                        </span>
                        <span className={`status-pill ${tone}`}>
                          {task.state === 'running' && <span className="dot warn pulse" />}
                          {awaiting
                            ? t.awaitingApproval
                            : task.state === 'running' && task.updated_at
                            ? t.workerRunningHint(
                                Math.max(0, Math.floor((nowMS - task.updated_at) / 1000))
                              )
                            : t.taskState(task.state)}
                        </span>
                      </div>
                      {task.worktree_branch && (
                        <div className="meta-text" style={{ fontSize: 11.5 }}>
                          {t.worktreeBranchLabel}: <span className="mono">{task.worktree_branch}</span>
                        </div>
                      )}
                      {task.result_summary && (
                        <div className="inline-task-result">
                          <Markdown
                            content={task.result_summary}
                            copyLabel={t.copyCode}
                            copiedLabel={t.copied}
                            onCopy={onCopyText}
                          />
                        </div>
                      )}
                      <div className="actions-row" style={{ marginTop: 4 }}>
                        {awaiting && (
                          <button
                            type="button"
                            className="btn btn-primary"
                            style={{ minHeight: 28, fontSize: 12.5 }}
                            onClick={() => onApproveTask(task.id, task.harness)}
                          >
                            {t.approveAndRun}
                          </button>
                        )}
                        {task.state === 'running' && (
                          <button
                            type="button"
                            className="btn"
                            style={{ minHeight: 28, fontSize: 12 }}
                            onClick={onOpenConsole}
                          >
                            {t.consoleTitle}
                          </button>
                        )}
                        {task.state === 'pending_acceptance' && !task.needs_revalidation && (
                          <button
                            type="button"
                            className="btn btn-primary"
                            style={{ minHeight: 28, fontSize: 12.5 }}
                            onClick={() => onAcceptTask(task.id)}
                          >
                            {t.accept}
                          </button>
                        )}
                        {task.state === 'needs_reconciliation' && (
                          <button
                            type="button"
                            className="btn btn-primary"
                            style={{ minHeight: 28, fontSize: 12.5 }}
                            onClick={() => onReconcileRetry(task.id)}
                          >
                            {t.reconcileRetry}
                          </button>
                        )}
                        <button
                          type="button"
                          className="btn btn-ghost"
                          style={{ minHeight: 28, fontSize: 12, padding: '2px 8px' }}
                          onClick={onOpenTasksTab}
                        >
                          {t.tabTasks}
                        </button>
                      </div>
                    </div>
                  );
                })}
          </article>
        )
      )}

      {liveDraft && liveDraft.conversationId === selectedConvID && liveDraft.text && (
        <article className="msg-assistant">
          <div className="msg-assistant-head">
            <HarnessIcon harness={activeHarness} size={14} />
            <span className="msg-assistant-name">{formatHarnessName(activeHarness)}</span>
            <span
              className={`status-pill ${liveDraft.interrupted ? 'err' : 'warn'}`}
              style={{ padding: '1px 8px' }}
            >
              {!liveDraft.interrupted && <span className="dot warn pulse" />}
              {liveDraft.interrupted ? t.partialInterruptedBadge : t.streamingBadge}
            </span>
          </div>
          <Markdown
            content={liveDraft.text}
            copyLabel={t.copyCode}
            copiedLabel={t.copied}
            onCopy={onCopyText}
          />
        </article>
      )}

      {(activeHere || queuedHere) &&
        (!liveDraft || liveDraft.conversationId !== selectedConvID) && (
          <div className="live-progress">
            <span className="dot warn pulse" />
            <span>{activeHere ? t.thinkingHint : t.queuedHint}</span>
          </div>
        )}
      <div ref={messagesEndRef} />
    </div>
  );
}
