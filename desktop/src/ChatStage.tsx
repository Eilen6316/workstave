import { Transcript } from './Transcript';
import React, { useState } from 'react';
import { HARNESS_OPTIONS, HarnessIcon, HarnessSelect, ModelSelect } from './HarnessSelect';
import {
  formatFactKey,
  formatHarnessName,
  type Locale,
  type Messages,
} from './i18n';
import {
  AlertIcon,
  ArrowUpIcon,
  BranchIcon,
  CheckIcon,
  CopyIcon,
  MoreIcon,
  PauseIcon,
  PinNoteIcon,
  PlayIcon,
  PlusIcon,
  RefreshIcon,
  TasksIcon,
  TerminalIcon,
  XIcon,
} from './icons';
import { Markdown } from './Markdown';
import type {
  HarnessInfo,
  Message,
  RuntimeMeta,
  Task,
  Work,
  WorkFact,
  WorkNotification,
  WorkQueueStatus,
} from './types';

export interface LiveDraft {
  conversationId: string;
  messageId: string;
  runId: string;
  text: string;
  interrupted: boolean;
}

interface ChatStageProps {
  locale: Locale;
  t: Messages;
  connected: boolean;
  connProblem: '' | 'missing' | 'unreachable';
  startingDaemon: boolean;
  showManualCmd: boolean;
  daemonCommand: string;
  copiedCmd: boolean;
  runtimeMeta: RuntimeMeta | null;
  error: string;
  works: Work[];
  selectedWork: Work | null;
  selectedConvID: string;
  currentConvLabel: string;
  status: WorkQueueStatus | null;
  facts: WorkFact[];
  notifications: WorkNotification[];
  tasks: Task[];
  messages: Message[];
  liveDraft: LiveDraft | null;
  harnesses: HarnessInfo[];
  activeHarness: string;
  newWorkHarness: string;
  newWorkModel: string;
  sending: boolean;
  prompt: string;
  nowMS: number;
  hasRunningTask: boolean;
  consoleOpen: boolean;
  infoDrawerOpen: boolean;
  composerRef: React.RefObject<HTMLTextAreaElement | null>;
  onSetup: () => void;
  onStartDaemon: () => void;
  onRefresh: () => void;
  onToggleManualCmd: () => void;
  onCopyDaemonCommand: () => void;
  onCopyText: (txt: string) => void;
  onTogglePause: () => void;
  onToggleConsole: () => void;
  onToggleInfoDrawer: () => void;
  onCreateConversation: () => void;
  onOpenNewWorkModal: () => void;
  onOpenFactsView: () => void;
  onOpenTasksView: () => void;
  onPromptChange: (val: string) => void;
  onSubmitMessage: () => void;
  onSwitchWorkHarness: (h: string) => void;
  onUpdateWorkModel: (m: string) => void;
  onChangeNewWorkHarness: (h: string) => void;
  onChangeNewWorkModel: (m: string) => void;
  onApproveTask: (taskID: string, harness: string) => void;
  onAcceptTask: (taskID: string) => void;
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

export function ChatStage({
  locale,
  t,
  connected,
  connProblem,
  startingDaemon,
  showManualCmd,
  daemonCommand,
  copiedCmd,
  runtimeMeta,
  error,
  works,
  selectedWork,
  selectedConvID,
  currentConvLabel,
  status,
  facts,
  notifications,
  tasks,
  messages,
  liveDraft,
  harnesses,
  activeHarness,
  newWorkHarness,
  newWorkModel,
  sending,
  prompt,
  nowMS,
  hasRunningTask,
  consoleOpen,
  infoDrawerOpen,
  composerRef,
  onSetup,
  onStartDaemon,
  onRefresh,
  onToggleManualCmd,
  onCopyDaemonCommand,
  onCopyText,
  onTogglePause,
  onToggleConsole,
  onToggleInfoDrawer,
  onCreateConversation,
  onOpenNewWorkModal,
  onOpenFactsView,
  onOpenTasksView,
  onPromptChange,
  onSubmitMessage,
  onSwitchWorkHarness,
  onUpdateWorkModel,
  onChangeNewWorkHarness,
  onChangeNewWorkModel,
  onApproveTask,
  onAcceptTask,
}: ChatStageProps) {
  const [copiedMsgID, setCopiedMsgID] = useState('');
  const confirmedFacts = facts.filter((f) => f.Status === 'confirmed');
  const activeHere =
    status?.main_state === 'processing' && status.active_item?.conversation_id === selectedConvID;
  const queuedHere =
    status?.pending_items?.some((item) => item.conversation_id === selectedConvID) ?? false;

  const headerSubtitle = !connected
    ? t.daemonDisconnected
    : status?.main_state === 'blocked_unknown'
    ? t.mainBlockedUnknown
    : status?.main_state === 'processing'
    ? t.typingIndicator
    : status?.paused
    ? t.pauseDispatch
    : status && status.pending_count > 0
    ? t.queuedCount(status.pending_count)
    : selectedWork
    ? `${selectedWork.ID} · ${formatHarnessName(selectedWork.MainHarness)}`
    : '';

  function handleQuickCopy(id: string, body: string) {
    onCopyText(body);
    setCopiedMsgID(id);
    window.setTimeout(() => setCopiedMsgID((cur) => (cur === id ? '' : cur)), 1400);
  }

  return (
    <section className="nx-chat">
      {/* Cumora-style Floating Glass Header over soft top fade */}
      <header className="nx-chat-head">
        <div className="nx-chat-side" />

        <button
          type="button"
          className="nx-room-pill"
          disabled={!connected || !selectedWork}
          onClick={onToggleInfoDrawer}
          title={t.chatInfoTitle}
        >
          <span className={`nx-room-pill-icon ${activeHarness}`}>
            <HarnessIcon harness={activeHarness} size={14} />
          </span>
          <span className="nx-room-pill-text">
            <span className="nx-room-pill-title">
              {connected ? currentConvLabel || selectedWork?.ID || t.appName : t.appName}
            </span>
            {headerSubtitle && (
              <span
                className={`nx-room-pill-sub ${
                  status?.main_state === 'blocked_unknown'
                    ? 'err'
                    : status?.main_state === 'processing'
                    ? 'live'
                    : ''
                }`}
              >
                {headerSubtitle}
              </span>
            )}
          </span>
        </button>

        <div className="nx-chat-side end">
          {connected && selectedWork && status && (
            <button
              type="button"
              className={`nx-ring-btn ${status.paused ? 'warn' : ''}`}
              title={status.paused ? t.unpauseTooltip : t.pauseTooltip}
              aria-label={status.paused ? t.unpauseDispatch : t.pauseDispatch}
              onClick={onTogglePause}
            >
              {status.paused ? <PlayIcon size={15} /> : <PauseIcon size={15} />}
            </button>
          )}
          {connected && selectedWork && (
            <button
              type="button"
              className={`nx-ring-btn ${consoleOpen ? 'active' : ''}`}
              title={t.consoleShortcut}
              aria-label={t.consoleTitle}
              onClick={onToggleConsole}
            >
              <TerminalIcon size={16} />
              {hasRunningTask && <span className="ring-dot warn" />}
            </button>
          )}
          {connected && selectedWork && (
            <button
              type="button"
              className={`nx-ring-btn ${infoDrawerOpen ? 'active' : ''}`}
              title={t.teamActivity}
              aria-expanded={infoDrawerOpen}
              aria-label={t.teamActivity}
              onClick={onToggleInfoDrawer}
            >
              <MoreIcon size={16} />
              {notifications.length > 0 && <span className="ring-dot err" />}
            </button>
          )}
        </div>
      </header>

      {/* Scrollable Pure-White Transcript */}
      <Transcript key={JSON.stringify([selectedWork?.ID, selectedConvID])}
        room={JSON.stringify([selectedWork?.ID, selectedConvID])} count={messages.length}
        label={locale === 'zh-CN' ? '回到最新消息' : 'Jump to latest'}>
          {/* Quiet floating status pills tucked cleanly below the floating header */}
          {connected && (status?.paused || error || confirmedFacts.length > 0 || notifications.length > 0) && (
            <div className="nx-float-pills">
              {status?.paused && (
                <button type="button" className="nx-soft-pill warn" onClick={onTogglePause}>
                  <PauseIcon size={13} />
                  <span>{t.pausedBanner}</span>
                  <strong>{t.unpauseDispatch}</strong>
                </button>
              )}
              {error && (
                <div className="nx-soft-pill err" role="alert">
                  <AlertIcon size={13} />
                  <span>{error}</span>
                </div>
              )}
              {confirmedFacts.length > 0 && (
                <button type="button" className="nx-soft-pill" onClick={onOpenFactsView}>
                  <PinNoteIcon size={13} />
                  <strong>
                    {t.sharedNoticeTitle} ({confirmedFacts.length})
                  </strong>
                  <span className="nx-soft-pill-sub">
                    {confirmedFacts
                      .slice(0, 2)
                      .map((f) => `${formatFactKey(locale, f.Key)}: ${f.Value}`)
                      .join(' · ')}
                  </span>
                </button>
              )}
              {notifications.length > 0 && (
                <button type="button" className="nx-soft-pill warn" onClick={onOpenTasksView}>
                  <AlertIcon size={13} />
                  <span>
                    {t.needsAttention} ({notifications.length}) · {notifications[0].summary}
                  </span>
                </button>
              )}
            </div>
          )}

          {!connected ? (
            <div className="im-center-card">
              {error && <p role="alert">{error}</p>}
              <h2>{t.daemonMissingTitle}</h2>
              <p>{connProblem === 'unreachable' ? t.daemonUnreachableDesc : t.daemonMissingDesc}</p>
              <div className="im-center-actions">
                <button type="button" className="btn" onClick={onSetup}>{t.setup}</button>
                <button
                  type="button"
                  className="btn btn-primary"
                  disabled={startingDaemon}
                  onClick={onStartDaemon}
                >
                  <PlayIcon size={15} />
                  {startingDaemon ? t.daemonStarting : t.daemonStartButton}
                </button>
                <button
                  type="button"
                  className="btn"
                  disabled={startingDaemon}
                  onClick={onRefresh}
                >
                  <RefreshIcon size={15} />
                  {t.retryConnect}
                </button>
                <button type="button" className="btn btn-ghost" onClick={onToggleManualCmd}>
                  {t.showTerminalCommand}
                </button>
              </div>
              {showManualCmd && (
                <div className="im-cmd-box">
                  <code>{daemonCommand}</code>
                  <button type="button" className="btn btn-sm" onClick={onCopyDaemonCommand}>
                    {copiedCmd ? <CheckIcon size={14} /> : <CopyIcon size={14} />}
                    {copiedCmd ? t.copied : t.copy}
                  </button>
                  {runtimeMeta && (
                    <div className="meta-text" style={{ width: '100%' }}>
                      {t.daemonDiscoveryPath}:{' '}
                      <span className="mono">{runtimeMeta.runtimeFile}</span>
                    </div>
                  )}
                </div>
              )}
            </div>
          ) : works.length === 0 ? (
            <div className="im-center-card">
              <h2>{t.noWorksTitle}</h2>
              <p>{t.noWorksDesc}</p>
              {harnesses.length > 0 && !harnesses.some(h => h.installed) && (
                <p role="status">{t.installHint}</p>
              )}
              <div className="harness-picker-row">
                {HARNESS_OPTIONS.map((h) => (
                  <button
                    key={h}
                    type="button"
                    aria-pressed={newWorkHarness === h}
                    disabled={harnesses.some(item => item.id === h && !item.installed)}
                    className={`harness-pill ${newWorkHarness === h ? 'active' : ''}`}
                    onClick={() => onChangeNewWorkHarness(h)}
                  >
                    <HarnessIcon harness={h} size={15} />
                    <span>{formatHarnessName(h)}</span>
                  </button>
                ))}
              </div>
              {!prompt && <div className="im-center-actions">
                {t.starterPrompts.map(example => (
                  <button className="btn btn-sm" key={example} type="button" onClick={() => {
                    onPromptChange(example + ' ');
                    composerRef.current?.focus();
                  }}>{example}</button>
                ))}
              </div>}
              <div className="im-center-actions">
                <button type="button" className="btn" onClick={onSetup}>{t.setup}</button>
                <button type="button" className="btn" onClick={onOpenNewWorkModal}>
                  <PlusIcon size={15} />
                  {t.createWorkButton}
                </button>
              </div>
            </div>
          ) : !selectedConvID ? (
            <div className="im-center-card">
              <h2>{selectedWork?.ID}</h2>
              <p>{t.emptyChatGuide}</p>
              <div className="im-center-actions">
                <button type="button" className="btn" onClick={onSetup}>{t.setup}</button>
                <button type="button" className="btn btn-primary" onClick={onCreateConversation}>
                  <PlusIcon size={15} />
                  {t.newConversation}
                </button>
              </div>
            </div>
          ) : messages.length === 0 ? (
            <div className="nx-empty-thread">
              <span>{t.emptyChatGuide}</span>
            </div>
          ) : (
            <div className="nx-thread-list">
              {messages.map((m, idx) => {
                const prev = idx > 0 ? messages[idx - 1] : null;
                const showDay =
                  !prev ||
                  (m.CreatedAt && prev.CreatedAt && m.CreatedAt - prev.CreatedAt > 15 * 60_000);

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
                        {m.MailboxState !== 'completed' && (
                          <span> · {t.mailboxState(m.MailboxState)}</span>
                        )}
                      </div>
                    </div>
                  );
                }

                const pos = groupPosition(messages, idx);
                const isMine = m.Role === 'user';
                const showHeader = !isMine && (pos === 'single' || pos === 'first');
                const linkedTasks =
                  !isMine && m.ReplyTo
                    ? tasks.filter((task) => task.source_message_id === m.ReplyTo)
                    : [];

                return (
                  <div key={m.ID}>
                    {showDay && m.CreatedAt > 0 && (
                      <div className="nx-day">
                        <span className="mono">{formatMessageTime(m.CreatedAt)}</span>
                      </div>
                    )}

                    <div
                      className="nx-msg"
                      data-mine={isMine ? '' : undefined}
                      data-pos={pos}
                    >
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
                              <span className="nx-stamp-inline mono">
                                {formatClockOnly(m.CreatedAt)}
                              </span>
                            )}
                            {m.MailboxResult === 'failed' && (
                              <span className="nx-inline-chip err">
                                {t.mailboxResultDetail(m.MailboxResultDetail || 'failed')}
                              </span>
                            )}
                            {m.MailboxResult === 'completed' &&
                              m.MailboxResultDetail &&
                              m.MailboxResultDetail !== 'no_change_extracted' && (
                                <span className="nx-inline-chip">
                                  {t.mailboxResultDetail(m.MailboxResultDetail)}
                                </span>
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
                            <span className="nx-hover-stamp mono">
                              {formatClockOnly(m.CreatedAt)}
                            </span>
                          )}

                          <button
                            type="button"
                            className="nx-copy-btn"
                            title={copiedMsgID === m.ID ? t.copied : t.copyCode}
                            aria-label={t.copyCode}
                            onClick={() => handleQuickCopy(m.ID, m.Body)}
                          >
                            {copiedMsgID === m.ID ? (
                              <CheckIcon size={14} />
                            ) : (
                              <CopyIcon size={14} />
                            )}
                          </button>
                        </div>

                        {isMine &&
                          (m.MailboxState !== 'completed' ||
                            m.MailboxResult === 'failed' ||
                            m.MailboxResult === 'unknown') && (
                            <div className="nx-delivery">
                              {m.MailboxState !== 'completed' && (
                                <span>{t.mailboxState(m.MailboxState)}</span>
                              )}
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
                            : 'neutral';

                          return (
                            <div key={task.id} className="nx-task-card">
                              <div className="nx-task-status">
                                <span className={`nx-status-dot ${tone}`} />
                                <span className="nx-task-status-text">
                                  {awaiting
                                    ? t.awaitingApproval
                                    : task.state === 'running' && task.updated_at
                                    ? t.workerRunningHint(
                                        Math.max(0, Math.floor((nowMS - task.updated_at) / 1000))
                                      )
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
                                  <button
                                    type="button"
                                    className="nx-pill-action"
                                    onClick={onToggleConsole}
                                  >
                                    {t.consoleTitle}
                                  </button>
                                )}
                                {task.state === 'pending_acceptance' &&
                                  !task.needs_revalidation && (
                                    <button
                                      type="button"
                                      className="nx-pill-action primary"
                                      onClick={() => onAcceptTask(task.id)}
                                    >
                                      {t.accept}
                                    </button>
                                  )}
                                {task.state === 'needs_reconciliation' && (
                                  <button
                                    type="button"
                                    className="nx-pill-action primary"
                                    onClick={onOpenTasksView}
                                  >
                                    {t.reviewResult}
                                  </button>
                                )}
                                <button
                                  type="button"
                                  className="nx-pill-action"
                                  onClick={onOpenTasksView}
                                >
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
              })}

              {liveDraft && liveDraft.conversationId === selectedConvID && liveDraft.text && (
                <div className="nx-msg" data-pos="single">
                  <div className="nx-msg-gutter">
                    <div className={`nx-msg-avatar ${activeHarness}`} aria-hidden="true">
                      <HarnessIcon harness={activeHarness} size={15} />
                    </div>
                  </div>
                  <div className="nx-msg-col">
                    <div className="nx-msg-name">
                      <span>{formatHarnessName(activeHarness)}</span>
                      <span
                        className={`nx-inline-chip ${liveDraft.interrupted ? 'err' : 'live'}`}
                      >
                        {liveDraft.interrupted ? t.partialInterruptedBadge : t.streamingBadge}
                      </span>
                    </div>
                    <div className="nx-bubble">
                      <Markdown
                        content={liveDraft.text}
                        copyLabel={t.copyCode}
                        copiedLabel={t.copied}
                        onCopy={onCopyText}
                      />
                    </div>
                  </div>
                </div>
              )}

              {(activeHere || queuedHere) &&
                (!liveDraft || liveDraft.conversationId !== selectedConvID) && (
                  <div className="nx-msg" data-pos="single">
                    <div className="nx-msg-gutter">
                      <div className={`nx-msg-avatar ${activeHarness}`} aria-hidden="true">
                        <HarnessIcon harness={activeHarness} size={15} />
                      </div>
                    </div>
                    <div className="nx-msg-col">
                      <div className="nx-bubble typing-bubble">
                        <span className="typing-dots" aria-hidden="true">
                          <i />
                          <i />
                          <i />
                        </span>
                        <span>{activeHere ? t.thinkingHint : t.queuedHint}</span>
                      </div>
                    </div>
                  </div>
                )}

            </div>
          )}
      </Transcript>

      {/* Cumora-style Single Floating 24px Pill Composer over soft bottom fade */}
      {connected && (
        <div className="nx-composer-fade">
          <form
            className="nx-composer"
            onSubmit={(e) => {
              e.preventDefault();
              onSubmitMessage();
            }}
          >
            <div className="nx-composer-bar">
              <div className="nx-composer-left">
                {selectedWork ? (
                  <HarnessSelect
                    value={selectedWork.MainHarness}
                    onChange={onSwitchWorkHarness}
                    harnesses={harnesses}
                    notInstalledLabel={t.notInstalled}
                    ariaLabel={t.assistantLabel}
                    title={t.switchHarnessSafeOnly}
                    disabled={status?.main_state !== 'idle'}
                    direction="up"
                    variant="ghost"
                  />
                ) : (
                  <HarnessSelect
                    value={newWorkHarness}
                    onChange={onChangeNewWorkHarness}
                    harnesses={harnesses}
                    notInstalledLabel={t.notInstalled}
                    ariaLabel={t.assistantLabel}
                    direction="up"
                    variant="ghost"
                  />
                )}
              </div>

              <textarea
                ref={composerRef}
                className="nx-composer-input"
                rows={1}
                placeholder={
                  currentConvLabel ? `${t.composerPlaceholder}` : t.composerPlaceholder
                }
                value={prompt}
                onChange={(e) => onPromptChange(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
                    e.preventDefault();
                    onSubmitMessage();
                  }
                }}
              />

              <div className="nx-composer-right">
                {prompt && <button className="nx-composer-icon-btn" type="button" title={t.clearDraft}
                  aria-label={t.clearDraft} onClick={() => onPromptChange('')}><XIcon size={14} /></button>}
                {selectedWork ? (
                  <ModelSelect
                    harness={selectedWork.MainHarness}
                    value={selectedWork.MainModel || ''}
                    onChange={onUpdateWorkModel}
                    harnesses={harnesses}
                    defaultLabel={t.modelDefault}
                    direction="up"
                    variant="ghost"
                    ariaLabel={t.modelLabel}
                  />
                ) : (
                  <ModelSelect
                    harness={newWorkHarness}
                    value={newWorkModel}
                    onChange={onChangeNewWorkModel}
                    harnesses={harnesses}
                    defaultLabel={t.modelDefault}
                    direction="up"
                    variant="ghost"
                    ariaLabel={t.modelLabel}
                  />
                )}

                {selectedWork && (
                  <button
                    type="button"
                    className="nx-composer-icon-btn"
                    title={t.delegateTask}
                    aria-label={t.delegateTask}
                    onClick={onOpenTasksView}
                  >
                    <TasksIcon size={16} />
                  </button>
                )}

                <button
                  type="submit"
                  className="nx-send-btn"
                  data-ready={prompt.trim() ? '' : undefined}
                  disabled={sending || !prompt.trim()}
                  title={t.sendShortcut}
                  aria-label={t.send}
                >
                  <ArrowUpIcon size={16} />
                </button>
              </div>
            </div>
          </form>
        </div>
      )}
    </section>
  );
}
