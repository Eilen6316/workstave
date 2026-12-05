import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  dictionaries,
  displayConversationName,
  formatFactKey,
  formatHarnessName,
  initialLocale,
  saveLocale,
  type Locale,
} from './i18n';
import {
  AlertIcon,
  CheckIcon,
  CopyIcon,
  FolderIcon,
  GlobeIcon,
  LayersIcon,
  PanelRightIcon,
  PauseIcon,
  PlayIcon,
  PlusIcon,
  RefreshIcon,
  SendIcon,
} from './icons';
import { Inspector, type InspectorTab } from './Inspector';
import type {
  Conversation,
  Message,
  RuntimeMeta,
  Task,
  Work,
  WorkEvent,
  WorkFact,
  WorkNotification,
  WorkQueueStatus,
} from './types';

function makeID(prefix: string): string {
  return `${prefix}-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`;
}

type ConnectionProblem = '' | 'missing' | 'unreachable';

function classifyError(raw: string): { problem: ConnectionProblem; message: string } {
  if (raw.includes('DAEMON_NOT_RUNNING:')) {
    return { problem: 'missing', message: '' };
  }
  if (raw.includes('DAEMON_UNREACHABLE:')) {
    return { problem: 'unreachable', message: '' };
  }
  const cleaned = raw.replace(/^Error invoking remote method '[^']+':\s*Error:\s*/i, '');
  return { problem: '', message: cleaned };
}

export function App() {
  const api = window.workstave;
  const [locale, setLocale] = useState<Locale>(initialLocale);
  const t = dictionaries[locale];

  const [connected, setConnected] = useState(false);
  const [connProblem, setConnProblem] = useState<ConnectionProblem>('');
  const [runtimeMeta, setRuntimeMeta] = useState<RuntimeMeta | null>(null);
  const [copiedCmd, setCopiedCmd] = useState(false);
  const [error, setError] = useState('');

  const [works, setWorks] = useState<Work[]>([]);
  const [selectedWorkID, setSelectedWorkID] = useState('');
  const [facts, setFacts] = useState<WorkFact[]>([]);
  const [status, setStatus] = useState<WorkQueueStatus | null>(null);
  const [notifications, setNotifications] = useState<WorkNotification[]>([]);
  const [conversations, setConversations] = useState<Conversation[]>([]);
  const [selectedConvID, setSelectedConvID] = useState('');
  const [messages, setMessages] = useState<Message[]>([]);
  const [tasks, setTasks] = useState<Task[]>([]);
  const [events, setEvents] = useState<WorkEvent[]>([]);
  const [inspectorOpen, setInspectorOpen] = useState(true);
  const [inspectorTab, setInspectorTab] = useState<InspectorTab>('state');

  const [showNewWork, setShowNewWork] = useState(false);
  const [newWorkID, setNewWorkID] = useState('');
  const [newWorkDir, setNewWorkDir] = useState('');
  const [newWorkHarness, setNewWorkHarness] = useState('claude-code');

  const [showNewConv, setShowNewConv] = useState(false);
  const [newConvName, setNewConvName] = useState('');

  const [prompt, setPrompt] = useState('');
  const composerRef = useRef<HTMLTextAreaElement | null>(null);
  const selectedConvIDRef = useRef('');
  const lastCursorRef = useRef(0);
  const messagesEndRef = useRef<HTMLDivElement | null>(null);

  selectedConvIDRef.current = selectedConvID;

  const toggleLocale = () => {
    const next: Locale = locale === 'zh-CN' ? 'en' : 'zh-CN';
    setLocale(next);
    saveLocale(next);
  };

  const handleError = useCallback((err: unknown) => {
    const raw = String(err instanceof Error ? err.message : err);
    const parsed = classifyError(raw);
    if (parsed.problem) {
      setConnected(false);
      setConnProblem(parsed.problem);
      setError('');
    } else {
      setError(parsed.message);
    }
  }, []);

  const refreshWorks = useCallback(async () => {
    if (!api) return;
    try {
      const meta = await api.getRuntimeMeta();
      setRuntimeMeta(meta);
      await api.health();
      setConnected(true);
      setConnProblem('');
      const res = await api.listWorks();
      const list = res.works || [];
      setWorks(list);
      if (!selectedWorkID && list.length > 0) {
        setSelectedWorkID(list[0].ID);
      }
      setError('');
    } catch (err) {
      handleError(err);
    }
  }, [api, selectedWorkID, handleError]);

  const refreshWorkDetail = useCallback(
    async (workID: string) => {
      if (!api || !workID) return;
      try {
        const [workRes, statusRes, notifRes, convRes, taskRes, evtRes] = await Promise.all([
          api.getWork(workID),
          api.getWorkStatus(workID),
          api.getWorkNotifications(workID),
          api.listConversations(workID),
          api.listTasks(workID),
          api.listEvents(workID, 0, 50),
        ]);
        setFacts(workRes.facts || []);
        setStatus(statusRes);
        setNotifications(notifRes.notifications || []);
        const convList = convRes.conversations || [];
        setConversations(convList);
        setTasks(taskRes.tasks || []);
        const evts = evtRes.events || [];
        setEvents(evts);
        if (evts.length > 0) {
          lastCursorRef.current = Math.max(lastCursorRef.current, evts[evts.length - 1].cursor);
        }
        if (convList.length > 0 && !convList.some((c) => c.ID === selectedConvIDRef.current)) {
          setSelectedConvID(convList[0].ID);
        }
        setError('');
      } catch (err) {
        handleError(err);
      }
    },
    [api, handleError]
  );

  const refreshMessages = useCallback(
    async (convID: string) => {
      if (!api || !convID) return;
      try {
        const res = await api.listMessages(convID);
        setMessages(res.messages || []);
      } catch (err) {
        handleError(err);
      }
    },
    [api, handleError]
  );

  useEffect(() => {
    void refreshWorks();
  }, [refreshWorks]);

  useEffect(() => {
    if (!api || connected) return;
    const timer = window.setInterval(() => {
      void refreshWorks();
    }, 3000);
    return () => window.clearInterval(timer);
  }, [api, connected, refreshWorks]);

  useEffect(() => {
    if (!api || !connected || !selectedWorkID) return;
    lastCursorRef.current = 0;
    void refreshWorkDetail(selectedWorkID);
    void api.subscribeEvents(selectedWorkID, 0);
    const offEvent = api.onEvent((evt) => {
      lastCursorRef.current = Math.max(lastCursorRef.current, evt.cursor);
      setEvents((prev) =>
        prev.some((e) => e.cursor === evt.cursor) ? prev : [...prev.slice(-99), evt]
      );
      void refreshWorkDetail(selectedWorkID);
      if (selectedConvIDRef.current) {
        void refreshMessages(selectedConvIDRef.current);
      }
    });
    const offErr = api.onStreamError((msg) => handleError(msg));
    return () => {
      offEvent();
      offErr();
      void api.unsubscribeEvents();
    };
  }, [api, connected, selectedWorkID, refreshWorkDetail, refreshMessages, handleError]);

  useEffect(() => {
    if (connected && selectedConvID) {
      void refreshMessages(selectedConvID);
    } else {
      setMessages([]);
    }
  }, [connected, selectedConvID, refreshMessages]);

  useEffect(() => {
    messagesEndRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [messages.length]);

  // Auto-grow composer textarea cleanly up to 160px.
  useEffect(() => {
    const el = composerRef.current;
    if (!el) return;
    el.style.height = 'auto';
    el.style.height = `${Math.min(el.scrollHeight, 160)}px`;
  }, [prompt]);

  if (!api) {
    return (
      <div className="empty-state" style={{ padding: 24 }}>
        <h2>{t.preloadMissingTitle}</h2>
        <p>{t.preloadMissingDesc}</p>
        <div className="code-row">
          <span className="code-inline">cd desktop &amp;&amp; npm start</span>
        </div>
      </div>
    );
  }

  const daemonCommand = runtimeMeta?.repoRoot
    ? `cd "${runtimeMeta.repoRoot}" && go run ./cmd/workstave daemon`
    : 'go run ./cmd/workstave daemon';

  async function handleCopyDaemonCommand() {
    await api!.copyText(daemonCommand);
    setCopiedCmd(true);
    window.setTimeout(() => setCopiedCmd(false), 1800);
  }

  async function handlePickDir() {
    const dir = await api!.pickDirectory();
    if (dir) setNewWorkDir(dir);
  }

  async function handleCreateWork(e: React.FormEvent) {
    e.preventDefault();
    try {
      const created = await api!.createWork({
        id: newWorkID.trim() || undefined,
        harness: newWorkHarness,
        working_dir: newWorkDir.trim() || undefined,
      });
      // Immediately create the first Conversation so the user lands in a ready workspace.
      const defaultConvID = `${created.ID}--${t.defaultConversationName}`;
      const conv = await api!.createConversation(created.ID, defaultConvID);
      setNewWorkID('');
      setNewWorkDir('');
      setShowNewWork(false);
      setSelectedWorkID(created.ID);
      setSelectedConvID(conv.ID);
      await refreshWorks();
      await refreshWorkDetail(created.ID);
    } catch (err) {
      handleError(err);
    }
  }

  async function createNamedConversation(rawName: string) {
    if (!selectedWorkID) return;
    const clean = rawName.trim().replace(/[\\/]+/g, '-');
    const id = clean ? `${selectedWorkID}--${clean}` : undefined;
    try {
      const created = await api!.createConversation(selectedWorkID, id);
      setNewConvName('');
      setShowNewConv(false);
      setSelectedConvID(created.ID);
      await refreshWorkDetail(selectedWorkID);
    } catch (err) {
      handleError(err);
    }
  }

  async function submitMessage(overrideText?: string) {
    const text = (overrideText ?? prompt).trim();
    if (!selectedConvID || !text) return;
    if (overrideText === undefined) setPrompt('');
    try {
      await api!.sendMessage(selectedConvID, makeID('msg'), text);
      await refreshMessages(selectedConvID);
      if (selectedWorkID) await refreshWorkDetail(selectedWorkID);
    } catch (err) {
      handleError(err);
    }
  }

  async function handleTogglePause() {
    if (!selectedWorkID || !status) return;
    try {
      await api!.setPaused(selectedWorkID, !status.paused);
      await refreshWorkDetail(selectedWorkID);
    } catch (err) {
      handleError(err);
    }
  }

  const confirmedFacts = facts.filter((f) => f.Status === 'confirmed');
  const currentConvLabel = selectedConvID
    ? displayConversationName(selectedWorkID, selectedConvID)
    : '';
  const activeHere =
    status?.main_state === 'processing' && status.active_item?.conversation_id === selectedConvID;
  const queuedHere =
    status?.pending_items?.some((item) => item.conversation_id === selectedConvID) ?? false;

  const mainStateLabel = status
    ? status.main_state === 'idle'
      ? t.mainIdle
      : status.main_state === 'processing'
      ? t.mainProcessing
      : t.mainBlockedUnknown
    : '';

  const mainStateTone = status
    ? status.main_state === 'idle'
      ? 'ok'
      : status.main_state === 'processing'
      ? 'warn'
      : 'err'
    : '';

  const attentionCount = notifications.length;

  return (
    <div className={`workspace ${inspectorOpen ? '' : 'inspector-closed'}`}>
      <aside className="sidebar" aria-label={t.works}>
        <div className="brand-row">
          <h1 className="brand-title">{t.appName}</h1>
          <span className="conn-indicator" title={connected ? t.daemonConnected : t.daemonDisconnected}>
            <span className={`dot ${connected ? 'ok' : 'err'}`} />
            {connected ? t.daemonConnected : t.daemonDisconnected}
          </span>
        </div>

        <div className="nav-section">
          <div className="nav-header">
            <h2 className="section-label">{t.works}</h2>
            <button
              type="button"
              className="btn-icon"
              title={t.newWork}
              aria-label={t.newWork}
              disabled={!connected}
              onClick={() => setShowNewWork((v) => !v)}
            >
              <PlusIcon />
            </button>
          </div>

          {showNewWork && connected && (
            <form className="inline-form" onSubmit={(e) => void handleCreateWork(e)}>
              <div className="field-group">
                <span className="field-label">{t.workNameLabel}</span>
                <input
                  className="input"
                  placeholder={t.workIdPlaceholder}
                  value={newWorkID}
                  onChange={(e) => setNewWorkID(e.target.value)}
                  autoFocus
                />
              </div>
              <div className="field-group">
                <span className="field-label">{t.workDirLabel}</span>
                <div className="input-row">
                  <input
                    className="input"
                    placeholder={t.workDirPlaceholder}
                    value={newWorkDir}
                    onChange={(e) => setNewWorkDir(e.target.value)}
                  />
                  <button
                    type="button"
                    className="btn"
                    title={t.browseFolder}
                    aria-label={t.browseFolder}
                    onClick={() => void handlePickDir()}
                    style={{ padding: '4px 8px' }}
                  >
                    <FolderIcon />
                  </button>
                </div>
              </div>
              <div className="field-group">
                <span className="field-label">{t.assistantLabel}</span>
                <select
                  className="select"
                  value={newWorkHarness}
                  onChange={(e) => setNewWorkHarness(e.target.value)}
                >
                  <option value="claude-code">Claude Code</option>
                  <option value="codex">Codex</option>
                  <option value="pi">Pi</option>
                </select>
              </div>
              <div className="actions-row">
                <button type="submit" className="btn btn-primary">
                  {t.create}
                </button>
                <button type="button" className="btn" onClick={() => setShowNewWork(false)}>
                  {t.cancel}
                </button>
              </div>
            </form>
          )}

          {connected && works.length === 0 && !showNewWork && (
            <div className="meta-text" style={{ padding: '4px 8px' }}>
              {t.noWorksSidebar}
            </div>
          )}
          {works.map((w) => (
            <button
              key={w.ID}
              type="button"
              className={`nav-item ${w.ID === selectedWorkID ? 'active' : ''}`}
              onClick={() => {
                setSelectedWorkID(w.ID);
                setSelectedConvID('');
                setShowNewConv(false);
              }}
            >
              <span className="nav-item-title">{w.ID}</span>
              <span className="nav-item-meta">
                {formatHarnessName(w.MainHarness)} · {t.revisionPrefix}
                {w.Revision}
              </span>
            </button>
          ))}
        </div>

        {connected && selectedWorkID && (
          <div className="nav-section">
            <div className="nav-header">
              <h2 className="section-label">{t.conversations}</h2>
              <button
                type="button"
                className="btn-icon"
                title={t.newConversation}
                aria-label={t.newConversation}
                onClick={() => setShowNewConv((v) => !v)}
              >
                <PlusIcon />
              </button>
            </div>

            {showNewConv && (
              <form
                className="inline-form"
                onSubmit={(e) => {
                  e.preventDefault();
                  void createNamedConversation(newConvName);
                }}
              >
                <input
                  className="input"
                  placeholder={t.conversationNamePlaceholder}
                  value={newConvName}
                  onChange={(e) => setNewConvName(e.target.value)}
                  autoFocus
                />
                <div className="chip-row">
                  {t.conversationPresets.map((preset) => (
                    <button
                      key={preset}
                      type="button"
                      className="chip"
                      onClick={() => void createNamedConversation(preset)}
                    >
                      {preset}
                    </button>
                  ))}
                </div>
                <div className="actions-row">
                  <button type="submit" className="btn btn-primary">
                    {t.create}
                  </button>
                  <button type="button" className="btn" onClick={() => setShowNewConv(false)}>
                    {t.cancel}
                  </button>
                </div>
              </form>
            )}

            {conversations.length === 0 && !showNewConv && (
              <div className="meta-text" style={{ padding: '4px 8px' }}>
                {t.noConversations}
              </div>
            )}
            {conversations.map((c) => (
              <button
                key={c.ID}
                type="button"
                className={`nav-item ${c.ID === selectedConvID ? 'active' : ''}`}
                onClick={() => setSelectedConvID(c.ID)}
              >
                <span className="nav-item-title">
                  {displayConversationName(selectedWorkID, c.ID)}
                </span>
              </button>
            ))}
          </div>
        )}
      </aside>

      <main className="main-pane">
        <header className="topbar">
          <div className="topbar-title">
            <h1>
              {connected
                ? currentConvLabel || selectedWorkID || t.appName
                : t.appName}
            </h1>
            {selectedWorkID && connected && currentConvLabel && (
              <span className="meta-text mono topbar-work-id">{selectedWorkID}</span>
            )}
          </div>

          <div className="topbar-controls">
            {connected && status && (
              <>
                <span className={`status-pill ${mainStateTone}`}>
                  <span
                    className={`dot ${mainStateTone} ${
                      status.main_state === 'processing' ? 'pulse' : ''
                    }`}
                  />
                  {mainStateLabel}
                </span>
                {status.pending_count > 0 && (
                  <span className="status-pill">{t.queuedCount(status.pending_count)}</span>
                )}
                <button
                  type="button"
                  className={`btn ${status.paused ? 'btn-primary' : ''}`}
                  title={status.paused ? t.unpauseTooltip : t.pauseTooltip}
                  onClick={() => void handleTogglePause()}
                >
                  {status.paused ? <PlayIcon /> : <PauseIcon />}
                  {status.paused ? t.unpauseDispatch : t.pauseDispatch}
                </button>
              </>
            )}
            <button
              type="button"
              className="btn"
              onClick={() => void refreshWorks()}
              title={t.refresh}
              aria-label={t.refresh}
              style={{ padding: '4px 8px' }}
            >
              <RefreshIcon />
            </button>
            <button
              type="button"
              className="btn"
              onClick={toggleLocale}
              title="Switch language / 切换语言"
            >
              <GlobeIcon />
              {t.langToggle}
            </button>
            <button
              type="button"
              className={`btn ${inspectorOpen ? 'btn-active' : ''}`}
              onClick={() => setInspectorOpen((v) => !v)}
              title={t.toggleInspector}
              aria-label={t.toggleInspector}
              style={{ padding: '4px 8px' }}
            >
              <PanelRightIcon />
              {!inspectorOpen && attentionCount > 0 && (
                <span className="tab-count" style={{ background: 'var(--warn-soft)', color: 'var(--warn)' }}>
                  {attentionCount}
                </span>
              )}
            </button>
          </div>
        </header>

        {connected && status?.paused && (
          <div className="paused-strip">
            <span>{t.pausedBanner}</span>
            <button
              type="button"
              className="btn"
              onClick={() => void handleTogglePause()}
              style={{ minHeight: 26, fontSize: 12 }}
            >
              {t.unpauseDispatch}
            </button>
          </div>
        )}

        {connected && selectedConvID && confirmedFacts.length > 0 && (
          <div className="context-strip">
            <div className="context-strip-items">
              <LayersIcon />
              <span>{t.sharedContextActive(confirmedFacts.length)}</span>
              <span className="context-summary">
                · {confirmedFacts.slice(0, 3).map((f) => `${formatFactKey(locale, f.Key)}: ${f.Value}`).join(' · ')}
              </span>
            </div>
            <button
              type="button"
              className="btn-ghost"
              style={{ minHeight: 24, padding: '2px 8px', fontSize: 12 }}
              onClick={() => {
                setInspectorOpen(true);
                setInspectorTab('state');
              }}
            >
              {t.viewAllFacts}
            </button>
          </div>
        )}

        {error && (
          <div className="alert-strip" role="alert">
            <AlertIcon />
            <span>{error}</span>
          </div>
        )}

        <div className="thread-scroll">
          {!connected ? (
            <div className="empty-state">
              <h2>{t.daemonMissingTitle}</h2>
              <p>{connProblem === 'unreachable' ? t.daemonUnreachableDesc : t.daemonMissingDesc}</p>
              <div className="meta-text">{t.daemonStartHint}</div>
              <div className="code-row">
                <span className="code-inline">{daemonCommand}</span>
                <button
                  type="button"
                  className="btn"
                  onClick={() => void handleCopyDaemonCommand()}
                >
                  {copiedCmd ? <CheckIcon /> : <CopyIcon />}
                  {copiedCmd ? t.copied : t.copy}
                </button>
              </div>
              <div className="meta-text">{t.daemonAutoConnectHint}</div>
              {runtimeMeta && (
                <div className="meta-text">
                  {t.daemonDiscoveryPath}: <span className="mono">{runtimeMeta.runtimeFile}</span>
                </div>
              )}
              <div className="actions-row" style={{ marginTop: 4 }}>
                <button
                  type="button"
                  className="btn btn-primary"
                  onClick={() => void refreshWorks()}
                >
                  <RefreshIcon />
                  {t.retryConnect}
                </button>
              </div>
            </div>
          ) : works.length === 0 ? (
            <div className="empty-state">
              <h2>{t.noWorksTitle}</h2>
              <p>{t.noWorksDesc}</p>
              <div className="actions-row">
                <button
                  type="button"
                  className="btn btn-primary"
                  onClick={() => setShowNewWork(true)}
                >
                  <PlusIcon />
                  {t.createWorkButton}
                </button>
              </div>
            </div>
          ) : !selectedConvID ? (
            <div className="empty-state">
              <h2>{t.selectConversation}</h2>
              <p>{t.emptyConversationDesc}</p>
              <div className="chip-row">
                {t.conversationPresets.map((preset) => (
                  <button
                    key={preset}
                    type="button"
                    className="btn"
                    onClick={() => void createNamedConversation(preset)}
                  >
                    <PlusIcon />
                    {preset}
                  </button>
                ))}
              </div>
            </div>
          ) : messages.length === 0 ? (
            <div className="empty-state">
              <h2>{currentConvLabel || t.emptyConversationTitle}</h2>
              <p>{t.emptyConversationDesc}</p>
              <div className="starter-list">
                {t.starterPrompts.map((sample) => (
                  <button
                    key={sample}
                    type="button"
                    className="starter-btn"
                    onClick={() => {
                      setPrompt(sample);
                      composerRef.current?.focus();
                    }}
                  >
                    {sample}
                  </button>
                ))}
              </div>
            </div>
          ) : (
            <div className="thread-column">
              {messages.map((m) => (
                <article key={m.ID} className={`message-block ${m.Role}`}>
                  <div className="message-head">
                    <span className="message-role">
                      {m.Role === 'user' ? t.roleUser : t.roleMain}
                    </span>
                    {m.Role === 'user' && m.MailboxState !== 'completed' && (
                      <span>{t.mailboxState(m.MailboxState)}</span>
                    )}
                    {m.MailboxResult === 'failed' && (
                      <span style={{ color: 'var(--err)' }}>
                        {t.mailboxResultDetail(m.MailboxResultDetail || 'failed')}
                      </span>
                    )}
                    {m.MailboxResult === 'unknown' && (
                      <span style={{ color: 'var(--err)' }}>{t.mailboxState('unknown')}</span>
                    )}
                    {m.Role === 'assistant' &&
                      m.MailboxResult === 'completed' &&
                      m.MailboxResultDetail &&
                      m.MailboxResultDetail !== 'no_change_extracted' && (
                        <span>{t.mailboxResultDetail(m.MailboxResultDetail)}</span>
                      )}
                  </div>
                  <div className="message-body">{m.Body}</div>
                </article>
              ))}
              {(activeHere || queuedHere) && (
                <div className="live-progress">
                  <span className="dot warn pulse" />
                  <span>{activeHere ? t.thinkingHint : t.queuedHint}</span>
                </div>
              )}
              <div ref={messagesEndRef} />
            </div>
          )}
        </div>

        {connected && selectedConvID && (
          <form
            className="composer-wrap"
            onSubmit={(e) => {
              e.preventDefault();
              void submitMessage();
            }}
          >
            <div className="composer-box">
              <textarea
                ref={composerRef}
                className="composer-input"
                rows={1}
                placeholder={t.composerPlaceholder}
                value={prompt}
                onChange={(e) => setPrompt(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
                    e.preventDefault();
                    void submitMessage();
                  }
                }}
              />
              <button
                type="submit"
                className="btn btn-primary"
                disabled={!prompt.trim()}
                title={t.sendShortcut}
                aria-label={t.send}
              >
                <SendIcon />
                {t.send}
              </button>
            </div>
          </form>
        )}
      </main>

      {inspectorOpen && (
        <Inspector
          locale={locale}
          t={t}
          connected={connected}
          tab={inspectorTab}
          onTabChange={setInspectorTab}
          selectedWorkID={connected ? selectedWorkID : ''}
          facts={connected ? facts : []}
          notifications={connected ? notifications : []}
          tasks={connected ? tasks : []}
          events={connected ? events : []}
          onCreateTask={async (payload) => {
            if (!selectedWorkID) return;
            try {
              await api.createTask(selectedWorkID, payload);
              await refreshWorkDetail(selectedWorkID);
            } catch (err) {
              handleError(err);
            }
          }}
          onAcceptTask={async (taskID) => {
            try {
              await api.acceptTask(taskID);
              if (selectedWorkID) await refreshWorkDetail(selectedWorkID);
            } catch (err) {
              handleError(err);
            }
          }}
          onCancelTask={async (taskID) => {
            try {
              await api.cancelTask(taskID);
              if (selectedWorkID) await refreshWorkDetail(selectedWorkID);
            } catch (err) {
              handleError(err);
            }
          }}
          onReconcileTask={async (taskID, resolution, note) => {
            try {
              await api.reconcileTask(taskID, resolution, note);
              if (selectedWorkID) await refreshWorkDetail(selectedWorkID);
            } catch (err) {
              handleError(err);
            }
          }}
        />
      )}
    </div>
  );
}
