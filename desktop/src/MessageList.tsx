import { memo, useCallback, useContext, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { useVirtualizer } from '@tanstack/react-virtual';
import { Viewport } from './Transcript';
import type { Message, Task } from './types';
import { formatHarnessName, type Messages } from './i18n';
import { HarnessIcon } from './HarnessSelect';
import { BranchIcon, CheckIcon, CopyIcon } from './icons';
import { Markdown } from './Markdown';

interface Actions {
  onCopyText: (text: string) => void;
  onToggleConsole: () => void;
  onOpenTasksView: () => void;
  onApproveTask: (id: string, harness: string) => void;
  onAcceptTask: (id: string) => void;
}
interface Props extends Actions {
  messages: Message[];
  tasks: Task[];
  t: Messages;
  activeHarness: string;
  nowMS: number;
}

const emptyTasks: Task[] = [];

export function MessageList({ messages, tasks, t, activeHarness, nowMS, ...actions }: Props) {
  const viewport = useContext(Viewport);
  const key = useCallback((i: number) => messages[i].ID, [messages]);
  const virtual = useVirtualizer({
    count: messages.length,
    getScrollElement: () => viewport?.current ?? null,
    getItemKey: key,
    estimateSize: () => 82,
    overscan: 10,
    gap: 2,
    enabled: messages.length > 60,
  });
  const index = useMemo(() => {
    const result = new Map<string, Task[]>();
    for (const task of tasks) {
      if (!task.source_message_id) continue;
      const items = result.get(task.source_message_id) || [];
      items.push(task);
      result.set(task.source_message_id, items);
    }
    return result;
  }, [tasks]);
  const handlers = useRef(actions);
  useLayoutEffect(() => {
    handlers.current = actions;
  });
  const stable = useMemo<Actions>(
    () => ({
      onCopyText: (text) => handlers.current.onCopyText(text),
      onToggleConsole: () => handlers.current.onToggleConsole(),
      onOpenTasksView: () => handlers.current.onOpenTasksView(),
      onApproveTask: (id, harness) => handlers.current.onApproveTask(id, harness),
      onAcceptTask: (id) => handlers.current.onAcceptTask(id),
    }),
    []
  );
  function item(idx: number) {
    const m = messages[idx];
    const linkedTasks =
      m.Role === 'assistant' && m.ReplyTo ? index.get(m.ReplyTo) || emptyTasks : emptyTasks;
    return (
      <MessageRow
        key={m.ID}
        m={m}
        prev={messages[idx - 1]}
        pos={groupPosition(messages, idx)}
        linkedTasks={linkedTasks}
        t={t}
        activeHarness={activeHarness}
        nowMS={linkedTasks.some((task) => task.state === 'running') ? nowMS : 0}
        {...stable}
      />
    );
  }
  if (messages.length <= 60) return <>{messages.map((_, i) => item(i))}</>;
  return (
    <div className="message-window" style={{ height: virtual.getTotalSize(), position: 'relative' }}>
      {virtual.getVirtualItems().map((row) => (
        <div
          key={row.key}
          data-index={row.index}
          ref={virtual.measureElement}
          style={{
            position: 'absolute',
            top: 0,
            left: 0,
            width: '100%',
            transform: 'translateY(' + row.start + 'px)',
          }}
        >
          {item(row.index)}
        </div>
      ))}
    </div>
  );
}

function formatMessageTime(ms: number): string {
  if (!ms) return '';
  const d = new Date(ms);
  const now = new Date();
  const pad = (n: number) => String(n).padStart(2, '0');
  const time = `${pad(d.getHours())}:${pad(d.getMinutes())}`;
  const sameDay =
    d.getFullYear() === now.getFullYear() &&
    d.getMonth() === now.getMonth() &&
    d.getDate() === now.getDate();
  if (sameDay) return time;
  return `${d.getMonth() + 1}/${d.getDate()} ${time}`;
}

function formatClockOnly(ms: number): string {
  if (!ms) return '';
  const d = new Date(ms);
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function isSystemMsg(m: Message): boolean {
  return m.Role === 'user' && m.SourceKind === 'worker_event';
}

function groupPosition(messages: Message[], idx: number): 'single' | 'first' | 'middle' | 'last' {
  const cur = messages[idx];
  const prev = idx > 0 ? messages[idx - 1] : null;
  const next = idx < messages.length - 1 ? messages[idx + 1] : null;
  const samePrev =
    !!prev &&
    !isSystemMsg(prev) &&
    prev.Role === cur.Role &&
    (!cur.CreatedAt || !prev.CreatedAt || cur.CreatedAt - prev.CreatedAt <= 5 * 60_000);
  const sameNext =
    !!next &&
    !isSystemMsg(next) &&
    next.Role === cur.Role &&
    (!next.CreatedAt || !cur.CreatedAt || next.CreatedAt - cur.CreatedAt <= 5 * 60_000);
  if (samePrev && sameNext) return 'middle';
  if (samePrev) return 'last';
  if (sameNext) return 'first';
  return 'single';
}

const MessageRow = memo(function MessageRow({
  m,
  prev,
  pos,
  t,
  activeHarness,
  linkedTasks,
  nowMS,
  onCopyText,
  onOpenTasksView,
  onApproveTask,
  onAcceptTask,
  onToggleConsole,
}: Omit<Props, 'messages' | 'tasks'> & {
  m: Message;
  prev?: Message;
  pos: ReturnType<typeof groupPosition>;
  linkedTasks: Task[];
}) {
  const [copiedMsgID, setCopiedMsgID] = useState('');
  function handleQuickCopy(id: string, body: string) {
    onCopyText(body);
    setCopiedMsgID(id);
    window.setTimeout(() => setCopiedMsgID((cur) => (cur === id ? '' : cur)), 1400);
  }

  const showDay = !prev || (m.CreatedAt && prev.CreatedAt && m.CreatedAt - prev.CreatedAt > 15 * 60_000);

  if (isSystemMsg(m)) {
    return (
      <div key={m.ID} className="nx-line-wrap">
        {showDay && m.CreatedAt > 0 && (
          <div className="nx-day">
            <span className="mono">{formatMessageTime(m.CreatedAt)}</span>
          </div>
        )}
        <div className="nx-system-pill" title={m.Body}>
          <span>{t.workerEventLabel}</span>
          {m.MailboxState !== 'completed' && <span> · {t.mailboxState(m.MailboxState)}</span>}
        </div>
      </div>
    );
  }

  const isMine = m.Role === 'user';
  const showHeader = !isMine && (pos === 'single' || pos === 'first');
  return (
    <div key={m.ID}>
      {showDay && m.CreatedAt > 0 && (
        <div className="nx-day">
          <span className="mono">{formatMessageTime(m.CreatedAt)}</span>
        </div>
      )}

      <div className="nx-msg" data-mine={isMine ? '' : undefined} data-pos={pos}>
        {!isMine && (
          <div className="nx-msg-gutter">
            {showHeader && (
              <div className={`nx-msg-avatar ${activeHarness}`} aria-hidden="true">
                <HarnessIcon harness={activeHarness} size={15} />
              </div>
            )}
          </div>
        )}

        <div className="nx-msg-col">
          {showHeader && (
            <div className="nx-msg-name">
              <span>{formatHarnessName(activeHarness)}</span>
              {m.CreatedAt > 0 && (
                <span className="nx-stamp-inline mono">{formatClockOnly(m.CreatedAt)}</span>
              )}
              {m.MailboxResult === 'failed' && (
                <span className="nx-inline-chip err">
                  {t.mailboxResultDetail(m.MailboxResultDetail || 'failed')}
                </span>
              )}
              {m.MailboxResult === 'completed' &&
                m.MailboxResultDetail &&
                m.MailboxResultDetail !== 'no_change_extracted' && (
                  <span className="nx-inline-chip">{t.mailboxResultDetail(m.MailboxResultDetail)}</span>
                )}
            </div>
          )}

          <div className="nx-msg-row">
            <div className="nx-bubble">
              {isMine ? (
                m.Body
              ) : (
                <Markdown
                  content={m.Body}
                  copyLabel={t.copyCode}
                  copiedLabel={t.copied}
                  onCopy={onCopyText}
                />
              )}
            </div>

            {m.CreatedAt > 0 && (isMine || !showHeader) && (
              <span className="nx-hover-stamp mono">{formatClockOnly(m.CreatedAt)}</span>
            )}

            <button
              type="button"
              className="nx-copy-btn"
              title={copiedMsgID === m.ID ? t.copied : t.copyCode}
              aria-label={t.copyCode}
              onClick={() => handleQuickCopy(m.ID, m.Body)}
            >
              {copiedMsgID === m.ID ? <CheckIcon size={14} /> : <CopyIcon size={14} />}
            </button>
          </div>

          {isMine &&
            (m.MailboxState !== 'completed' ||
              m.MailboxResult === 'failed' ||
              m.MailboxResult === 'unknown') && (
              <div className="nx-delivery">
                {m.MailboxState !== 'completed' && <span>{t.mailboxState(m.MailboxState)}</span>}
                {m.MailboxResult === 'failed' && (
                  <span className="err-text">
                    {t.mailboxResultDetail(m.MailboxResultDetail || 'failed')}
                  </span>
                )}
                {m.MailboxResult === 'unknown' && (
                  <span className="err-text">{t.mailboxState('unknown')}</span>
                )}
              </div>
            )}

          {/* Cumora-style soft rounded-18px Ask/Task Cards (zero left stripes!) */}
          {linkedTasks.map((task) => {
            const awaiting =
              !!task.approval_pending && (task.state === 'pending' || task.state === 'waiting_deps');
            const tone = awaiting
              ? 'warn'
              : task.state === 'completed'
                ? 'ok'
                : task.state === 'failed' || task.state === 'needs_reconciliation'
                  ? 'err'
                  : task.state === 'running' || task.state === 'pending_acceptance'
                    ? 'warn'
                    : 'neutral';

            return (
              <div key={task.id} className="nx-task-card">
                <div className="nx-task-status">
                  <span className={`nx-status-dot ${tone}`} />
                  <span className="nx-task-status-text">
                    {awaiting
                      ? t.awaitingApproval
                      : task.state === 'running' && task.updated_at
                        ? t.workerRunningHint(Math.max(0, Math.floor((nowMS - task.updated_at) / 1000)))
                        : t.taskState(task.state)}
                  </span>
                  <span className="nx-task-harness">
                    <HarnessIcon harness={task.harness} size={13} />
                    {formatHarnessName(task.harness)}
                  </span>
                </div>

                <div className="nx-task-title">{task.title}</div>

                {task.worktree_branch && (
                  <div className="nx-task-branch">
                    <BranchIcon size={12} />
                    <span className="mono">{task.worktree_branch}</span>
                  </div>
                )}

                {task.result_summary && (
                  <div className="nx-task-result">
                    <Markdown
                      content={task.result_summary}
                      copyLabel={t.copyCode}
                      copiedLabel={t.copied}
                      onCopy={onCopyText}
                    />
                  </div>
                )}

                <div className="nx-task-options">
                  {awaiting && (
                    <button
                      type="button"
                      className="nx-pill-action primary"
                      onClick={() => onApproveTask(task.id, task.harness)}
                    >
                      {t.approveAndRun}
                    </button>
                  )}
                  {task.state === 'running' && (
                    <button type="button" className="nx-pill-action" onClick={onToggleConsole}>
                      {t.consoleTitle}
                    </button>
                  )}
                  {task.state === 'pending_acceptance' && !task.needs_revalidation && (
                    <button
                      type="button"
                      className="nx-pill-action primary"
                      onClick={() => onAcceptTask(task.id)}
                    >
                      {t.accept}
                    </button>
                  )}
                  {task.state === 'needs_reconciliation' && (
                    <button type="button" className="nx-pill-action primary" onClick={onOpenTasksView}>
                      {t.reviewResult}
                    </button>
                  )}
                  <button type="button" className="nx-pill-action" onClick={onOpenTasksView}>
                    {t.tabTasks}
                  </button>
                </div>
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
});
