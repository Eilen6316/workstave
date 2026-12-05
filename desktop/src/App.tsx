import { useCallback, useEffect, useRef, useState } from 'react';
import { ConfirmDialog } from './ConfirmDialog';
import { HARNESS_OPTIONS, HarnessIcon, HarnessSelect, ModelSelect } from './HarnessSelect';
import {
  dictionaries,
  displayConversationName,
  formatHarnessName,
  formatTokens,
  initialLocale,
  saveLocale,
  type Locale,
} from './i18n';
import {
  AlertIcon,
  CheckIcon,
  CopyIcon,
  LayersIcon,
  PauseIcon,
  PlayIcon,
  PlusIcon,
  RefreshIcon,
  SendIcon,
} from './icons';
import { Inspector, type InspectorTab } from './Inspector';
import { LiveConsole } from './LiveConsole';
import { Markdown } from './Markdown';
import { Sidebar } from './Sidebar';
import { TopologyView } from './TopologyView';
import { NewWorkModal } from './WorkModal';
import type {
  Conversation,
  HarnessInfo,
  LiveEvent,
  Message,
  RuntimeMeta,
  Task,
  Work,
  WorkEvent,
  WorkFact,
  WorkNotification,
  WorkQueueStatus,
  WorkTopology,
  WorkUsageSummary,
} from './types';

function makeID(prefix: string): string {
  return `${prefix}-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`;
}

type ConnectionProblem = '' | 'missing' | 'unreachable';

interface LiveDraft {
  conversationId: string;
  messageId: string;
  runId: string;
  text: string;
  interrupted: boolean;
}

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
  const [startingDaemon, setStartingDaemon] = useState(false);
  const [showManualCmd, setShowManualCmd] = useState(false);
  const [runtimeMeta, setRuntimeMeta] = useState<RuntimeMeta | null>(null);
  const [copiedCmd, setCopiedCmd] = useState(false);
  const [error, setError] = useState('');

  const [harnesses, setHarnesses] = useState<HarnessInfo[]>([]);
  const [allWorks, setAllWorks] = useState<Work[]>([]);
  const [selectedWorkID, setSelectedWorkID] = useState('');
  const [facts, setFacts] = useState<WorkFact[]>([]);
  const [status, setStatus] = useState<WorkQueueStatus | null>(null);
  const [topology, setTopology] = useState<WorkTopology | null>(null);
  const [usage, setUsage] = useState<WorkUsageSummary | null>(null);
  const [notifications, setNotifications] = useState<WorkNotification[]>([]);
  const [allConversations, setAllConversations] = useState<Conversation[]>([]);
  const [selectedConvID, setSelectedConvID] = useState('');
  const [messages, setMessages] = useState<Message[]>([]);
  const [liveDraft, setLiveDraft] = useState<LiveDraft | null>(null);
  const [consoleEntries, setConsoleEntries] = useState<LiveEvent[]>([]);
  const [consoleOpen, setConsoleOpen] = useState(false);
  const [tasks, setTasks] = useState<Task[]>([]);
  const [events, setEvents] = useState<WorkEvent[]>([]);
  const [mainView, setMainView] = useState<'chat' | 'topology'>('chat');
  const [inspectorOpen, setInspectorOpen] = useState(false);
  const [inspectorTab, setInspectorTab] = useState<InspectorTab>('state');
  const [showNewWorkModal, setShowNewWorkModal] = useState(false);
  const [pendingDeleteWork, setPendingDeleteWork] = useState<Work | null>(null);
  const [pendingDeleteConv, setPendingDeleteConv] = useState<Conversation | null>(null);

  const [newWorkHarness, setNewWorkHarness] = useState('claude-code');
  const [newWorkModel, setNewWorkModel] = useState('');
  const [prompt, setPrompt] = useState('');
  const [nowMS, setNowMS] = useState(() => Date.now());

  const composerRef = useRef<HTMLTextAreaElement | null>(null);
  const selectedConvIDRef = useRef('');
  const autoStartAttemptedRef = useRef(false);
  const lastCursorRef = useRef(0);
  const messagesEndRef = useRef<HTMLDivElement | null>(null);

  selectedConvIDRef.current = selectedConvID;

  const toggleLocale = () => {
    const next: Locale = locale === 'zh-CN' ? 'en' : 'zh-CN';
    setLocale(next);
    saveLocale(next);
  };

  const handleError = useCallback(
    (err: unknown) => {
      const raw = String(err instanceof Error ? err.message : err);
      const parsed = classifyError(raw);
      if (parsed.problem) {
        setConnected(false);
        setConnProblem(parsed.problem);
        setError('');
      } else if (parsed.message.includes('referenced by Work facts')) {
        setError(t.convReferencedByFactsHint);
      } else {
        setError(parsed.message);
      }
    },
    [t.convReferencedByFactsHint]
  );

  const refreshWorks = useCallback(async () => {
    if (!api) return;
    try {
      const meta = await api.getRuntimeMeta();
      setRuntimeMeta(meta);
      await api.health();
      setConnected(true);
      setConnProblem('');
      void api
        .listHarnesses()
        .then((h) => setHarnesses(h.harnesses || []))
        .catch(() => {});
      const res = await api.listWorks(true);
      const list = res.works || [];
      setAllWorks(list);
      const activeList = list.filter((w) => !w.ArchivedAt);
      if (activeList.length === 0) {
        setSelectedWorkID('');
        setSelectedConvID('');
      } else if (!activeList.some((w) => w.ID === selectedWorkID)) {
        setSelectedWorkID(activeList[0].ID);
        setSelectedConvID('');
      }
      setError('');
    } catch (err) {
      handleError(err);
    }
  }, [api, selectedWorkID, handleError]);

  const handleStartDaemon = useCallback(async () => {
    if (!api || startingDaemon) return;
    setStartingDaemon(true);
    setError('');
    try {
      const res = await api.startDaemon();
      if (!res.ok) {
        setError(res.error || 'Failed to start local Daemon');
      } else {
        await refreshWorks();
      }
    } catch (err) {
      handleError(err);
    } finally {
      setStartingDaemon(false);
    }
  }, [api, startingDaemon, refreshWorks, handleError]);

  const refreshWorkDetail = useCallback(
    async (workID: string) => {
      if (!api || !workID) return;
      try {
        const [workRes, statusRes, topoRes, usageRes, notifRes, convRes, taskRes, evtRes, consoleRes] =
          await Promise.all([
            api.getWork(workID),
            api.getWorkStatus(workID),
            api.getWorkTopology(workID),
            api.getWorkUsage(workID),
            api.getWorkNotifications(workID),
            api.listConversations(workID, true),
            api.listTasks(workID),
            api.listEvents(workID, 0, 50),
            api.getWorkConsole(workID),
          ]);
        setFacts(workRes.facts || []);
        setStatus(statusRes);
        setTopology(topoRes);
        setUsage(usageRes);
        setNotifications(notifRes.notifications || []);
        const convList = convRes.conversations || [];
        setAllConversations(convList);
        setTasks(taskRes.tasks || []);
        const evts = evtRes.events || [];
        setEvents(evts);
        if (consoleRes?.entries) {
          setConsoleEntries(consoleRes.entries);
        }
        if (evts.length > 0) {
          lastCursorRef.current = Math.max(lastCursorRef.current, evts[evts.length - 1].cursor);
        }
        const activeConvs = convList.filter((c) => !c.ArchivedAt);
        if (activeConvs.length === 0) {
          setSelectedConvID('');
        } else if (!activeConvs.some((c) => c.ID === selectedConvIDRef.current)) {
          setSelectedConvID(activeConvs[0].ID);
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
    if (!api || connected || startingDaemon || autoStartAttemptedRef.current) return;
    if (connProblem === 'missing' && runtimeMeta?.hasLocalBin) {
      autoStartAttemptedRef.current = true;
      void handleStartDaemon();
    }
  }, [api, connected, startingDaemon, connProblem, runtimeMeta, handleStartDaemon]);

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
    const offLive = api.onLive((liveEvt: LiveEvent) => {
      if (liveEvt.work_id !== selectedWorkID) return;
      if (liveEvt.event_type === 'live.console') {
        setConsoleEntries((prev) => {
          if (liveEvt.seq && prev.some((e) => e.seq === liveEvt.seq)) return prev;
          return [...prev.slice(-199), liveEvt];
        });
        return;
      }
      if (liveEvt.event_type === 'live.delta' && liveEvt.delta) {
        setLiveDraft((prev) => {
          if (prev && prev.runId === (liveEvt.run_id || '')) {
            return { ...prev, text: prev.text + liveEvt.delta, interrupted: false };
          }
          return {
            conversationId: liveEvt.conversation_id || '',
            messageId: liveEvt.message_id || '',
            runId: liveEvt.run_id || '',
            text: liveEvt.delta || '',
            interrupted: false,
          };
        });
      } else if (liveEvt.event_type === 'live.clear') {
        if (liveEvt.outcome === 'completed') {
          setLiveDraft((prev) => (prev && prev.runId === (liveEvt.run_id || '') ? null : prev));
        } else {
          setLiveDraft((prev) =>
            prev && prev.runId === (liveEvt.run_id || '') && prev.text
              ? { ...prev, interrupted: true }
              : null
          );
        }
      }
    });
    const offErr = api.onStreamError((msg) => handleError(msg));
    return () => {
      offEvent();
      offLive();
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
  }, [messages.length, liveDraft?.text]);

  useEffect(() => {
    const el = composerRef.current;
    if (!el) return;
    el.style.height = 'auto';
    el.style.height = `${Math.min(el.scrollHeight, 160)}px`;
  }, [prompt]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.ctrlKey && e.key === '`') {
        e.preventDefault();
        setConsoleOpen((v) => !v);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);

  const hasRunningTask = tasks.some((tk) => tk.state === 'running');
  useEffect(() => {
    if (!hasRunningTask) return;
    setNowMS(Date.now());
    const timer = window.setInterval(() => {
      setNowMS(Date.now());
    }, 1000);
    return () => window.clearInterval(timer);
  }, [hasRunningTask]);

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

  async function handleCopyText(text: string) {
    await api!.copyText(text);
  }

  async function handleCopyDaemonCommand() {
    await handleCopyText(daemonCommand);
    setCopiedCmd(true);
    window.setTimeout(() => setCopiedCmd(false), 1800);
  }

  async function handleCreateWorkModal(payload: {
    id?: string;
    harness: string;
    model?: string;
    worker_harnesses?: string[];
    delegation_mode?: 'auto' | 'manual';
    working_dir?: string;
  }) {
    try {
      const created = await api!.createWork(payload);
      const conv = await api!.createConversation(created.ID);
      setSelectedWorkID(created.ID);
      setSelectedConvID(conv.ID);
      setMainView('chat');
      await refreshWorks();
      await refreshWorkDetail(created.ID);
      window.setTimeout(() => composerRef.current?.focus(), 60);
    } catch (err) {
      handleError(err);
    }
  }

  async function createNewConversation() {
    if (!selectedWorkID) return;
    try {
      const created = await api!.createConversation(selectedWorkID);
      setSelectedConvID(created.ID);
      setMainView('chat');
      await refreshWorkDetail(selectedWorkID);
      window.setTimeout(() => composerRef.current?.focus(), 60);
    } catch (err) {
      handleError(err);
    }
  }

  async function submitMessage(overrideText?: string) {
    const text = (overrideText ?? prompt).trim();
    if (!connected || !text) return;
    if (overrideText === undefined) setPrompt('');
    try {
      let workID = selectedWorkID;
      let convID = selectedConvID;
      if (!workID) {
        const created = await api!.createWork({
          harness: newWorkHarness,
          model: newWorkModel || undefined,
        });
        workID = created.ID;
        setSelectedWorkID(workID);
      }
      if (!convID) {
        const conv = await api!.createConversation(workID);
        convID = conv.ID;
        setSelectedConvID(convID);
      }
      await api!.sendMessage(convID, makeID('msg'), text);
      await refreshWorks();
      await refreshMessages(convID);
      await refreshWorkDetail(workID);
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

  async function handleUpdateWorkModel(model: string) {
    if (!selectedWorkID) return;
    try {
      await api!.updateWorkModel(selectedWorkID, model);
      await refreshWorks();
      await refreshWorkDetail(selectedWorkID);
    } catch (err) {
      handleError(err);
    }
  }

  async function handleSwitchWorkHarness(harness: string) {
    if (!selectedWorkID || !selectedWork || harness === selectedWork.MainHarness) return;
    try {
      await api!.switchWorkHarness(selectedWorkID, harness, '');
      setLiveDraft(null);
      await refreshWorks();
      await refreshWorkDetail(selectedWorkID);
    } catch (err) {
      handleError(err);
    }
  }

  async function handleUpdateDelegationPolicy(
    workerHarnesses: string[],
    delegationMode: 'auto' | 'manual'
  ) {
    if (!selectedWorkID) return;
    try {
      await api!.updateDelegationPolicy(selectedWorkID, workerHarnesses, delegationMode);
      await refreshWorks();
      await refreshWorkDetail(selectedWorkID);
    } catch (err) {
      handleError(err);
    }
  }

  async function handleApproveTask(taskID: string, harness?: string, model?: string) {
    try {
      await api!.approveTask(taskID, harness || '', model || '');
      if (selectedWorkID) await refreshWorkDetail(selectedWorkID);
    } catch (err) {
      handleError(err);
    }
  }

  function toggleInspectorTab(tab: InspectorTab) {
    if (inspectorOpen && inspectorTab === tab) {
      setInspectorOpen(false);
    } else {
      setInspectorTab(tab);
      setInspectorOpen(true);
    }
  }

  async function handleArchiveWork(workID: string, archived: boolean) {
    try {
      await api!.archiveWork(workID, archived);
      if (archived && workID === selectedWorkID) {
        setSelectedWorkID('');
        setSelectedConvID('');
        setLiveDraft(null);
      } else if (!archived) {
        setSelectedWorkID(workID);
      }
      await refreshWorks();
    } catch (err) {
      handleError(err);
    }
  }

  async function handleDeleteWork(workID: string) {
    try {
      await api!.deleteWork(workID);
      if (workID === selectedWorkID) {
        setSelectedWorkID('');
        setSelectedConvID('');
        setLiveDraft(null);
      }
      await refreshWorks();
    } catch (err) {
      handleError(err);
    }
  }

  async function handleRenameConversation(convID: string, title: string) {
    try {
      await api!.renameConversation(convID, title);
      if (selectedWorkID) await refreshWorkDetail(selectedWorkID);
    } catch (err) {
      handleError(err);
    }
  }

  async function handleArchiveConversation(convID: string, archived: boolean) {
    try {
      await api!.archiveConversation(convID, archived);
      if (archived && convID === selectedConvID) {
        setSelectedConvID('');
      } else if (!archived) {
        setSelectedConvID(convID);
        setMainView('chat');
      }
      if (selectedWorkID) await refreshWorkDetail(selectedWorkID);
    } catch (err) {
      handleError(err);
    }
  }

  async function handleDeleteConversation(convID: string) {
    try {
      await api!.deleteConversation(convID);
      if (convID === selectedConvID) {
        setSelectedConvID('');
      }
      if (selectedWorkID) await refreshWorkDetail(selectedWorkID);
    } catch (err) {
      handleError(err);
    }
  }

  const works = allWorks.filter((w) => !w.ArchivedAt);
  const archivedWorks = allWorks.filter((w) => !!w.ArchivedAt);
  const conversations = allConversations.filter((c) => !c.ArchivedAt);
  const archivedConversations = allConversations.filter((c) => !!c.ArchivedAt);
  const selectedWork = works.find((w) => w.ID === selectedWorkID) || null;
  const selectedConv = conversations.find((c) => c.ID === selectedConvID) || null;
  const confirmedFacts = facts.filter((f) => f.Status === 'confirmed');
  const currentConvLabel = selectedConvID
    ? displayConversationName(
        selectedWorkID,
        selectedConvID,
        selectedConv?.Title,
        t.defaultConversationName
      )
    : '';
  const activeHere =
    status?.main_state === 'processing' && status.active_item?.conversation_id === selectedConvID;
  const queuedHere =
    status?.pending_items?.some((item) => item.conversation_id === selectedConvID) ?? false;

  const activeHarness = selectedWork ? selectedWork.MainHarness : newWorkHarness;
  const showBusyPill =
    status && (status.main_state !== 'idle' || status.pending_count > 0 || status.paused);

  return (
    <div className={`workspace ${inspectorOpen ? '' : 'inspector-closed'}`}>
      <Sidebar
        t={t}
        connected={connected}
        startingDaemon={startingDaemon}
        works={works}
        archivedWorks={archivedWorks}
        selectedWork={selectedWork}
        harnesses={harnesses}
        conversations={conversations}
        archivedConversations={archivedConversations}
        selectedConvID={selectedConvID}
        mainView={mainView}
        topology={topology}
        onSelectWork={(id) => {
          setSelectedWorkID(id);
          setSelectedConvID('');
          setLiveDraft(null);
          setMainView('chat');
        }}
        onOpenNewWorkModal={() => setShowNewWorkModal(true)}
        onArchiveWork={handleArchiveWork}
        onRequestDeleteWork={(w) => setPendingDeleteWork(w)}
        onCreateConversation={createNewConversation}
        onSelectConversation={(cid) => {
          setSelectedConvID(cid);
          setMainView('chat');
        }}
        onRenameConversation={handleRenameConversation}
        onArchiveConversation={handleArchiveConversation}
        onRequestDeleteConversation={(c) => setPendingDeleteConv(c)}
        onOpenTopology={() => {
          setMainView('topology');
          setInspectorOpen(false);
        }}
        onRefresh={() => void refreshWorks()}
        onToggleLocale={toggleLocale}
      />

      <main className="main-pane">
        {/* Ultra-clean Apple / Claude-style topbar */}
        <header className="topbar">
          <div className="topbar-title">
            {!(connected && mainView === 'chat' && messages.length === 0) && (
              <h1>
                {connected
                  ? mainView === 'topology'
                    ? t.topoTitle
                    : currentConvLabel || selectedWorkID || t.appName
                  : t.appName}
              </h1>
            )}
            {connected && showBusyPill && status && (
              <span
                className={`status-pill ${
                  status.main_state === 'blocked_unknown'
                    ? 'err'
                    : status.main_state === 'processing' || status.paused
                    ? 'warn'
                    : ''
                }`}
              >
                {status.main_state === 'processing' && <span className="dot warn pulse" />}
                {status.main_state === 'blocked_unknown'
                  ? t.mainBlockedUnknown
                  : status.main_state === 'processing'
                  ? t.mainProcessing
                  : status.pending_count > 0
                  ? t.queuedCount(status.pending_count)
                  : t.pauseDispatch}
              </span>
            )}
          </div>

          {connected && selectedWorkID && (
            <div className="topbar-controls">
              <button
                type="button"
                className={`pill-btn ${consoleOpen ? 'pill-btn-active' : ''}`}
                title={t.consoleShortcut}
                onClick={() => setConsoleOpen((v) => !v)}
              >
                {hasRunningTask && <span className="dot warn pulse" />}
                <span>{t.consoleTitle}</span>
              </button>
              {status && (
                <button
                  type="button"
                  className={`pill-btn ${status.paused ? 'pill-btn-warn' : ''}`}
                  title={status.paused ? t.unpauseTooltip : t.pauseTooltip}
                  onClick={() => void handleTogglePause()}
                >
                  {status.paused ? <PlayIcon /> : <PauseIcon />}
                  <span>{status.paused ? t.unpauseDispatch : t.pauseDispatch}</span>
                </button>
              )}

              {!inspectorOpen && (
                <div className="pill-cluster" role="group" aria-label={t.toggleInspector}>
                  <button
                    type="button"
                    className="cluster-btn"
                    onClick={() => toggleInspectorTab('state')}
                  >
                    <span>{t.tabState}</span>
                    {confirmedFacts.length > 0 && (
                      <span className="cluster-badge">{confirmedFacts.length}</span>
                    )}
                  </button>
                  <button
                    type="button"
                    className="cluster-btn"
                    onClick={() => toggleInspectorTab('tasks')}
                  >
                    <span>{t.tabTasks}</span>
                    {notifications.length > 0 ? (
                      <span className="cluster-badge warn">{notifications.length}</span>
                    ) : tasks.length > 0 ? (
                      <span className="cluster-badge">{tasks.length}</span>
                    ) : null}
                  </button>
                  <button
                    type="button"
                    className="cluster-btn"
                    onClick={() => toggleInspectorTab('usage')}
                  >
                    <span className={usage && usage.total_tokens > 0 ? 'mono' : ''}>
                      {usage && usage.total_tokens > 0
                        ? formatTokens(usage.total_tokens)
                        : t.tabUsage}
                    </span>
                  </button>
                </div>
              )}
            </div>
          )}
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

        {error && (
          <div className="alert-strip" role="alert">
            <AlertIcon />
            <span>{error}</span>
          </div>
        )}

        {connected && mainView === 'topology' && topology ? (
          <TopologyView
            t={t}
            topology={topology}
            harnesses={harnesses}
            selectedConvID={selectedConvID}
            onSelectConversation={(cid) => {
              setSelectedConvID(cid);
              setMainView('chat');
            }}
            onOpenStateTab={() => {
              setInspectorOpen(true);
              setInspectorTab('state');
            }}
            onOpenTasksTab={() => {
              setInspectorOpen(true);
              setInspectorTab('tasks');
            }}
            onAcceptTask={async (taskID) => {
              try {
                await api.acceptTask(taskID);
                if (selectedWorkID) await refreshWorkDetail(selectedWorkID);
              } catch (err) {
                handleError(err);
              }
            }}
          />
        ) : (
          <div className="thread-scroll">
            {!connected ? (
              <div className="welcome-center">
                <h2 className="welcome-title">{t.daemonMissingTitle}</h2>
                <p className="welcome-sub">
                  {connProblem === 'unreachable' ? t.daemonUnreachableDesc : t.daemonMissingDesc}
                </p>
                <div className="actions-row" style={{ justifyContent: 'center', marginTop: 8 }}>
                  <button
                    type="button"
                    className="btn btn-primary"
                    disabled={startingDaemon}
                    onClick={() => void handleStartDaemon()}
                  >
                    <PlayIcon />
                    {startingDaemon ? t.daemonStarting : t.daemonStartButton}
                  </button>
                  <button
                    type="button"
                    className="btn"
                    disabled={startingDaemon}
                    onClick={() => void refreshWorks()}
                  >
                    <RefreshIcon />
                    {t.retryConnect}
                  </button>
                  <button
                    type="button"
                    className="btn btn-ghost"
                    onClick={() => setShowManualCmd((v) => !v)}
                  >
                    {t.showTerminalCommand}
                  </button>
                </div>
                {showManualCmd && (
                  <div style={{ width: '100%', textAlign: 'left', marginTop: 12 }}>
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
                    {runtimeMeta && (
                      <div className="meta-text" style={{ marginTop: 6 }}>
                        {t.daemonDiscoveryPath}: <span className="mono">{runtimeMeta.runtimeFile}</span>
                      </div>
                    )}
                  </div>
                )}
              </div>
            ) : works.length === 0 ? (
              <div className="welcome-center">
                <h2 className="welcome-title">{t.welcomeGreeting}</h2>
                <p className="welcome-sub">{t.noWorksDesc}</p>
                <div className="harness-picker" style={{ justifyContent: 'center' }}>
                  {HARNESS_OPTIONS.map((h) => (
                    <button
                      key={h}
                      type="button"
                      className={`harness-opt ${newWorkHarness === h ? 'active' : ''}`}
                      onClick={() => {
                        setNewWorkHarness(h);
                        setNewWorkModel('');
                      }}
                    >
                      <HarnessIcon harness={h} size={15} />
                      <span>{formatHarnessName(h)}</span>
                    </button>
                  ))}
                </div>
                <div className="starter-grid">
                  {t.starterPrompts.map((sample) => (
                    <button
                      key={sample}
                      type="button"
                      className="starter-card"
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
            ) : !selectedConvID ? (
              <div className="welcome-center">
                <h2 className="welcome-title">{t.welcomeGreeting}</h2>
                <p className="welcome-sub">{t.emptyConversationDesc}</p>
                <div className="actions-row" style={{ justifyContent: 'center' }}>
                  <button
                    type="button"
                    className="btn btn-primary"
                    onClick={() => void createNewConversation()}
                  >
                    <PlusIcon />
                    {t.newConversation}
                  </button>
                </div>
              </div>
            ) : messages.length === 0 ? (
              <div className="welcome-center">
                <h2 className="welcome-title">{currentConvLabel || t.welcomeGreeting}</h2>
                <p className="welcome-sub">{t.emptyConversationDesc}</p>
                {confirmedFacts.length > 0 && (
                  <button
                    type="button"
                    className="shared-whisper"
                    onClick={() => {
                      setInspectorTab('state');
                      setInspectorOpen(true);
                    }}
                  >
                    <LayersIcon />
                    <span>{t.sharedContextActive(confirmedFacts.length)}</span>
                  </button>
                )}
                <div className="starter-grid">
                  {t.starterPrompts.map((sample) => (
                    <button
                      key={sample}
                      type="button"
                      className="starter-card"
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
                {messages.map((m) =>
                  m.Role === 'user' ? (
                    <div key={m.ID} className="msg-user-row">
                      <div className="msg-user-bubble">{m.Body}</div>
                      {(m.MailboxState !== 'completed' ||
                        m.MailboxResult === 'failed' ||
                        m.MailboxResult === 'unknown') && (
                        <div className="msg-user-status">
                          {m.MailboxState !== 'completed' && (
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
                        </div>
                      )}
                    </div>
                  ) : (
                    <article key={m.ID} className="msg-assistant">
                      <div className="msg-assistant-head">
                        <HarnessIcon harness={activeHarness} size={14} />
                        <span className="msg-assistant-name">
                          {formatHarnessName(activeHarness)}
                        </span>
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
                        onCopy={(txt) => void handleCopyText(txt)}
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
                                    <span className="meta-text">
                                      · {formatHarnessName(task.harness)}
                                    </span>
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
                                {task.result_summary && (
                                  <div className="inline-task-result">
                                    <Markdown
                                      content={task.result_summary}
                                      copyLabel={t.copyCode}
                                      copiedLabel={t.copied}
                                      onCopy={(txt) => void handleCopyText(txt)}
                                    />
                                  </div>
                                )}
                                <div className="actions-row" style={{ marginTop: 4 }}>
                                  {awaiting && (
                                    <button
                                      type="button"
                                      className="btn btn-primary"
                                      style={{ minHeight: 28, fontSize: 12.5 }}
                                      onClick={() => void handleApproveTask(task.id, task.harness)}
                                    >
                                      {t.approveAndRun}
                                    </button>
                                  )}
                                  {task.state === 'running' && (
                                    <button
                                      type="button"
                                      className="btn"
                                      style={{ minHeight: 28, fontSize: 12 }}
                                      onClick={() => setConsoleOpen(true)}
                                    >
                                      {t.consoleTitle}
                                    </button>
                                  )}
                                  {task.state === 'pending_acceptance' && !task.needs_revalidation && (
                                    <button
                                      type="button"
                                      className="btn btn-primary"
                                      style={{ minHeight: 28, fontSize: 12.5 }}
                                      onClick={() =>
                                        void api.acceptTask(task.id).then(() => {
                                          if (selectedWorkID) void refreshWorkDetail(selectedWorkID);
                                        })
                                      }
                                    >
                                      {t.accept}
                                    </button>
                                  )}
                                  {task.state === 'needs_reconciliation' && (
                                    <button
                                      type="button"
                                      className="btn btn-primary"
                                      style={{ minHeight: 28, fontSize: 12.5 }}
                                      onClick={() =>
                                        void api
                                          .reconcileTask(task.id, 'retry', 'Retried from chat')
                                          .then(() => {
                                            if (selectedWorkID) void refreshWorkDetail(selectedWorkID);
                                          })
                                      }
                                    >
                                      {t.reconcileRetry}
                                    </button>
                                  )}
                                  <button
                                    type="button"
                                    className="btn btn-ghost"
                                    style={{ minHeight: 28, fontSize: 12, padding: '2px 8px' }}
                                    onClick={() => {
                                      setInspectorTab('tasks');
                                      setInspectorOpen(true);
                                    }}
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
                      onCopy={(txt) => void handleCopyText(txt)}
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
            )}
          </div>
        )}

        {/* ChatGPT / Claude-inspired floating pill composer */}
        {connected && mainView === 'chat' && (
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
              <div className="composer-footer">
                <div className="composer-model-bar">
                  {selectedWork ? (
                    <>
                      <HarnessSelect
                        value={selectedWork.MainHarness}
                        onChange={(h) => void handleSwitchWorkHarness(h)}
                        harnesses={harnesses}
                        notInstalledLabel={t.notInstalled}
                        ariaLabel={t.assistantLabel}
                        title={t.switchHarnessSafeOnly}
                        disabled={status?.main_state !== 'idle'}
                        direction="up"
                        variant="ghost"
                      />
                      <span className="composer-sep" aria-hidden="true">
                        /
                      </span>
                      <ModelSelect
                        harness={selectedWork.MainHarness}
                        value={selectedWork.MainModel || ''}
                        onChange={(m) => void handleUpdateWorkModel(m)}
                        harnesses={harnesses}
                        defaultLabel={t.modelDefault}
                        direction="up"
                        variant="ghost"
                        ariaLabel={t.modelLabel}
                      />
                    </>
                  ) : (
                    <>
                      <HarnessSelect
                        value={newWorkHarness}
                        onChange={(h) => {
                          setNewWorkHarness(h);
                          setNewWorkModel('');
                        }}
                        harnesses={harnesses}
                        notInstalledLabel={t.notInstalled}
                        ariaLabel={t.assistantLabel}
                        direction="up"
                        variant="ghost"
                      />
                      <span className="composer-sep" aria-hidden="true">
                        /
                      </span>
                      <ModelSelect
                        harness={newWorkHarness}
                        value={newWorkModel}
                        onChange={setNewWorkModel}
                        harnesses={harnesses}
                        defaultLabel={t.modelDefault}
                        direction="up"
                        variant="ghost"
                        ariaLabel={t.modelLabel}
                      />
                    </>
                  )}
                </div>

                <button
                  type="submit"
                  className="send-circle-btn"
                  disabled={!prompt.trim()}
                  title={t.sendShortcut}
                  aria-label={t.send}
                >
                  <SendIcon />
                </button>
              </div>
            </div>
          </form>
        )}

        {connected && consoleOpen && (
          <LiveConsole
            t={t}
            entries={consoleEntries}
            runningTasks={tasks.filter((tk) => tk.state === 'running')}
            onCancelTask={async (taskID) => {
              try {
                await api.cancelTask(taskID);
                if (selectedWorkID) await refreshWorkDetail(selectedWorkID);
              } catch (err) {
                handleError(err);
              }
            }}
            onClear={() => setConsoleEntries([])}
            onClose={() => setConsoleOpen(false)}
          />
        )}
      </main>

      {inspectorOpen && (
        <Inspector
          locale={locale}
          t={t}
          connected={connected}
          tab={inspectorTab}
          onTabChange={setInspectorTab}
          onClose={() => setInspectorOpen(false)}
          selectedWork={selectedWork}
          selectedWorkID={connected ? selectedWorkID : ''}
          harnesses={harnesses}
          facts={connected ? facts : []}
          notifications={connected ? notifications : []}
          tasks={connected ? tasks : []}
          events={connected ? events : []}
          usage={connected ? usage : null}
          onUpdateDelegationPolicy={handleUpdateDelegationPolicy}
          onUpsertFact={async (payload) => {
            if (!selectedWorkID) return;
            try {
              await api.upsertWorkFact(selectedWorkID, {
                ...payload,
                conversation_id: selectedConvID || undefined,
                status: 'confirmed',
              });
              await refreshWorkDetail(selectedWorkID);
              if (selectedConvID) await refreshMessages(selectedConvID);
            } catch (err) {
              handleError(err);
            }
          }}
          onLoadFactHistory={async (kind, key) => {
            if (!selectedWorkID) return [];
            try {
              const res = await api.getWorkFactHistory(selectedWorkID, kind, key);
              return res.history || [];
            } catch (err) {
              handleError(err);
              return [];
            }
          }}
          onCreateTask={async (payload) => {
            if (!selectedWorkID) return;
            try {
              await api.createTask(selectedWorkID, payload);
              await refreshWorkDetail(selectedWorkID);
            } catch (err) {
              handleError(err);
            }
          }}
          onLoadTaskDetail={async (taskID) => {
            try {
              return await api.getTaskDetail(taskID);
            } catch (err) {
              handleError(err);
              return null;
            }
          }}
          onApproveTask={handleApproveTask}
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
          onDeleteTask={async (taskID) => {
            try {
              await api.deleteTask(taskID);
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
          onRevalidateTask={async (taskID, inputRefs) => {
            try {
              await api.revalidateTask(taskID, { input_refs: inputRefs, reset_to_pending: true });
              if (selectedWorkID) await refreshWorkDetail(selectedWorkID);
            } catch (err) {
              handleError(err);
            }
          }}
        />
      )}

      {showNewWorkModal && (
        <NewWorkModal
          t={t}
          harnesses={harnesses}
          onPickDirectory={() => api.pickDirectory()}
          onSubmit={handleCreateWorkModal}
          onClose={() => setShowNewWorkModal(false)}
        />
      )}

      {pendingDeleteWork && (
        <ConfirmDialog
          title={t.confirmDeleteWorkTitle(pendingDeleteWork.ID)}
          description={t.confirmDeleteWorkDesc}
          confirmLabel={t.deleteItem}
          cancelLabel={t.cancel}
          secondaryActionLabel={!pendingDeleteWork.ArchivedAt ? t.archive : undefined}
          onSecondaryAction={
            !pendingDeleteWork.ArchivedAt
              ? () => handleArchiveWork(pendingDeleteWork.ID, true)
              : undefined
          }
          onConfirm={() => handleDeleteWork(pendingDeleteWork.ID)}
          onClose={() => setPendingDeleteWork(null)}
        />
      )}

      {pendingDeleteConv && (
        <ConfirmDialog
          title={t.confirmDeleteConvTitle(
            displayConversationName(
              selectedWorkID,
              pendingDeleteConv.ID,
              pendingDeleteConv.Title,
              t.defaultConversationName
            )
          )}
          description={t.confirmDeleteConvDesc}
          confirmLabel={t.deleteItem}
          cancelLabel={t.cancel}
          secondaryActionLabel={!pendingDeleteConv.ArchivedAt ? t.archive : undefined}
          onSecondaryAction={
            !pendingDeleteConv.ArchivedAt
              ? () => handleArchiveConversation(pendingDeleteConv.ID, true)
              : undefined
          }
          onConfirm={() => handleDeleteConversation(pendingDeleteConv.ID)}
          onClose={() => setPendingDeleteConv(null)}
        />
      )}
    </div>
  );
}
