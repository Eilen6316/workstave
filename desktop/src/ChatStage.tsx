import { WelcomeGuide } from './WelcomeGuide';
import type { LiveReply } from './liveReplies';
import { Transcript } from './Transcript';
import { ChatComposer, type ChatComposerProps } from './ChatComposer';
import { MessageList } from './MessageList';
import { HARNESS_OPTIONS, HarnessIcon } from './HarnessSelect';
import {
  formatFactKey,
  formatHarnessName,
  type Locale,
} from './i18n';
import {
  AlertIcon,
  CheckIcon,
  CopyIcon,
  MoreIcon,
  PauseIcon,
  PinNoteIcon,
  PlayIcon,
  PlusIcon,
  RefreshIcon,
  TerminalIcon,
} from './icons';
import { Markdown } from './Markdown';
import type {
  Message,
  RuntimeMeta,
  Task,
  Work,
  WorkFact,
  WorkNotification,
} from './types';

interface ChatStageProps extends ChatComposerProps {
  locale: Locale;
  connected: boolean;
  connProblem: '' | 'missing' | 'unreachable';
  startingDaemon: boolean;
  showManualCmd: boolean;
  daemonCommand: string;
  copiedCmd: boolean;
  runtimeMeta: RuntimeMeta | null;
  error: string;
  works: Work[];
  selectedConvID: string;
  currentConvLabel: string;
  facts: WorkFact[];
  notifications: WorkNotification[];
  tasks: Task[];
  messages: Message[];
  historyLoading: boolean;
  earlier?: () => Promise<void>;
  replies: LiveReply[];
  activeHarness: string;
  nowMS: number;
  hasRunningTask: boolean;
  consoleOpen: boolean;
  infoDrawerOpen: boolean;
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
  onApproveTask: (taskID: string, harness: string) => void;
  onAcceptTask: (taskID: string) => void;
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
  earlier,
  historyLoading,
  replies,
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
        earlier={earlier} earlierLabel={locale === 'zh-CN' ? '加载更早的消息' : 'Load older messages'}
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
              <WelcomeGuide key={runtimeMeta?.stateDir} dir={runtimeMeta?.stateDir || ""} t={t} locale={locale}
                ready={harnesses.some(h => h.installed)} setup={onSetup} configure={onOpenNewWorkModal}
                compose={() => composerRef.current?.focus()} />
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
          ) : historyLoading && !replies.length ? (
            <div className="history-skeleton" role="status" aria-busy="true"
              aria-label={locale === 'zh-CN' ? '正在加载对话' : 'Loading chat'}>
              <span /><span /><span />
            </div>
          ) : messages.length === 0 && !replies.length ? (
            <div className="nx-empty-thread">
              <span>{t.emptyChatGuide}</span>
            </div>
          ) : (
            <div className="nx-thread-list">
              <MessageList messages={messages} tasks={tasks} t={t} activeHarness={activeHarness} nowMS={nowMS}
                onCopyText={onCopyText} onOpenTasksView={onOpenTasksView} onToggleConsole={onToggleConsole}
                onApproveTask={onApproveTask} onAcceptTask={onAcceptTask} />

              {replies.map(reply => (
                <div key={reply.key} className="nx-msg" data-pos="single">
                  <div className="nx-msg-gutter">
                    <div className={`nx-msg-avatar ${reply.harness || activeHarness}`} aria-hidden="true">
                      <HarnessIcon harness={reply.harness || activeHarness} size={15} />
                    </div>
                  </div>
                  <div className="nx-msg-col">
                    <div className="nx-msg-name">
                      <span>{formatHarnessName(reply.harness || activeHarness)}</span>
                      <span
                        className={`nx-inline-chip ${reply.interrupted ? 'err' : 'live'}`}
                      >
                        {reply.interrupted ? t.partialInterruptedBadge : t.streamingBadge}
                      </span>
                    </div>
                    <div className="nx-bubble">
                      <Markdown
                        content={reply.text}
                        copyLabel={t.copyCode}
                        copiedLabel={t.copied}
                        onCopy={onCopyText}
                      />
                    </div>
                  </div>
                </div>
              ))}

              {(activeHere || queuedHere) &&
                !replies.some(reply => !reply.interrupted) && (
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

      {connected && <ChatComposer
        t={t}
        selectedWork={selectedWork}
        status={status}
        harnesses={harnesses}
        newWorkHarness={newWorkHarness}
        newWorkModel={newWorkModel}
        sending={sending}
        prompt={prompt}
        composerRef={composerRef}
        onSwitchWorkHarness={onSwitchWorkHarness}
        onChangeNewWorkHarness={onChangeNewWorkHarness}
        onPromptChange={onPromptChange}
        onSubmitMessage={onSubmitMessage}
        onUpdateWorkModel={onUpdateWorkModel}
        onChangeNewWorkModel={onChangeNewWorkModel}
        onOpenTasksView={onOpenTasksView}
      />}
    </section>
  );
}
