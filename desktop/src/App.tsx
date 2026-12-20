import { useCallback, useEffect, useRef, useState } from 'react';
import { AppRail, type NavSection } from './AppRail';
import { ChatInfoDrawer } from './ChatInfoDrawer';
import { ChatListPane } from './ChatListPane';
import { ChatStage, type LiveDraft } from './ChatStage';
import { ConfirmDialog } from './ConfirmDialog';
import { FactsWorkspace } from './FactsWorkspace';
import {
  dictionaries,
  displayConversationName,
  initialLocale,
  saveLocale,
  type Locale,
} from './i18n';
import { LiveConsole } from './LiveConsole';
import { MembersView } from './MembersView';
import { TasksWorkspace } from './TasksWorkspace';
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
  const [theme, setTheme] = useState<'light' | 'dark'>(() =>
    typeof document !== 'undefined' && document.documentElement.classList.contains('dark')
      ? 'dark'
      : 'light'
  );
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

  const [activeNav, setActiveNav] = useState<NavSection>('chats');
  const [infoDrawerOpen, setInfoDrawerOpen] = useState(false);
  const [showNewWorkModal, setShowNewWorkModal] = useState(false);
  const [pendingDeleteWork, setPendingDeleteWork] = useState<Work | null>(null);
  const [pendingDeleteConv, setPendingDeleteConv] = useState<Conversation | null>(null);

  const [newWorkHarness, setNewWorkHarness] = useState('claude-code');
  const [newWorkModel, setNewWorkModel] = useState('');
  const [prompt, setPrompt] = useState('');
  const [nowMS, setNowMS] = useState(() => Date.now());
  const [seenCounts, setSeenCounts] = useState<Record<string, number>>(() => {
    try {
      const raw = window.localStorage.getItem('workstave.seenCounts');
      return raw ? (JSON.parse(raw) as Record<string, number>) : {};
    } catch {
      return {};
    }
  });

  const composerRef = useRef<HTMLTextAreaElement | null>(null);
  const selectedConvIDRef = useRef('');
  const activeNavRef = useRef<NavSection>('chats');
  const autoStartAttemptedRef = useRef(false);
  const lastCursorRef = useRef(0);
  const messagesEndRef = useRef<HTMLDivElement | null>(null);

  selectedConvIDRef.current = selectedConvID;
  activeNavRef.current = activeNav;

  const toggleLocale = () => {
    const next: Locale = locale === 'zh-CN' ? 'en' : 'zh-CN';
    setLocale(next);
    saveLocale(next);
  };

  const toggleTheme = () => {
    setTheme((prev) => {
      const next = prev === 'dark' ? 'light' : 'dark';
      document.documentElement.classList.toggle('dark', next === 'dark');
      try {
        window.localStorage.setItem('workstave.theme', next);
      } catch {
        // ignore storage errors
      }
      return next;
    });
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
  }, [messages.length, liveDraft?.text, activeNav]);

  useEffect(() => {
    const el = composerRef.current;
    if (!el) return;
    el.style.height = 'auto';
    el.style.height = `${Math.min(el.scrollHeight, 150)}px`;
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
    const timer = window.setInterval(() => setNowMS(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, [hasRunningTask]);

  if (!api) {
    return (
      <div className="im-center-card" style={{ margin: '80px auto' }}>
        <h2>{t.preloadMissingTitle}</h2>
        <p>{t.preloadMissingDesc}</p>
        <code>cd desktop &amp;&amp; npm start</code>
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
      setActiveNav('chats');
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
      setActiveNav('chats');
      await refreshWorkDetail(selectedWorkID);
      window.setTimeout(() => composerRef.current?.focus(), 60);
    } catch (err) {
      handleError(err);
    }
  }

  async function submitMessage() {
    const text = prompt.trim();
    if (!connected || !text) return;
    setPrompt('');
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
    delegationMode: 'auto' | 'manual',
    maxConcurrentWorkers?: number
  ) {
    if (!selectedWorkID) return;
    try {
      await api!.updateDelegationPolicy(
        selectedWorkID,
        workerHarnesses,
        delegationMode,
        maxConcurrentWorkers
      );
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
        setActiveNav('chats');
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

  useEffect(() => {
    if (!topology) return;
    setSeenCounts((prev) => {
      let changed = false;
      const next = { ...prev };
      for (const c of topology.conversations || []) {
        const isViewing = activeNavRef.current === 'chats' && selectedConvIDRef.current === c.id;
        if (!(c.id in next)) {
          // Initialize existing conversations on first discovery without false unread badges.
          next[c.id] = c.message_count;
          changed = true;
        } else if (isViewing && next[c.id] < c.message_count) {
          next[c.id] = c.message_count;
          changed = true;
        }
      }
      if (!changed) return prev;
      try {
        window.localStorage.setItem('workstave.seenCounts', JSON.stringify(next));
      } catch {
        // ignore storage errors
      }
      return next;
    });
  }, [topology, selectedConvID, activeNav]);

  const works = allWorks.filter((w) => !w.ArchivedAt);
  const archivedWorks = allWorks.filter((w) => !!w.ArchivedAt);
  const conversations = allConversations.filter((c) => !c.ArchivedAt);
  const archivedConversations = allConversations.filter((c) => !!c.ArchivedAt);
  const selectedWork = works.find((w) => w.ID === selectedWorkID) || null;
  const selectedConv = conversations.find((c) => c.ID === selectedConvID) || null;
  const confirmedFactCount = facts.filter((f) => f.Status === 'confirmed').length;
  const unreadByConv: Record<string, number> = {};
  let totalUnreadCount = 0;
  for (const c of topology?.conversations || []) {
    if (activeNav === 'chats' && selectedConvID === c.id) continue;
    const seen = seenCounts[c.id];
    if (typeof seen === 'number' && c.message_count > seen) {
      const delta = c.message_count - seen;
      unreadByConv[c.id] = delta;
      totalUnreadCount += delta;
    }
  }
  const attentionTaskCount = tasks.filter(
    (tk) =>
      tk.state === 'pending_acceptance' ||
      tk.state === 'needs_reconciliation' ||
      (!!tk.approval_pending && (tk.state === 'pending' || tk.state === 'waiting_deps'))
  ).length;

  const currentConvLabel = selectedConvID
    ? displayConversationName(
        selectedWorkID,
        selectedConvID,
        selectedConv?.Title,
        t.defaultConversationName
      )
    : '';
  const activeHarness = selectedWork ? selectedWork.MainHarness : newWorkHarness;

  return (
    <div className="im-shell">
      <AppRail
        t={t}
        connected={connected}
        startingDaemon={startingDaemon}
        theme={theme}
        activeNav={activeNav}
        totalUnreadCount={totalUnreadCount}
        attentionTaskCount={attentionTaskCount}
        confirmedFactCount={confirmedFactCount}
        hasRunningTask={hasRunningTask}
        consoleOpen={consoleOpen}
        onSelectNav={(nav) => {
          setActiveNav(nav);
          if (nav !== 'chats') setInfoDrawerOpen(false);
        }}
        onToggleConsole={() => setConsoleOpen((v) => !v)}
        onToggleTheme={toggleTheme}
        onRefresh={() => void refreshWorks()}
        onToggleLocale={toggleLocale}
      />

      <ChatListPane
        t={t}
        connected={connected}
        works={works}
        archivedWorks={archivedWorks}
        selectedWork={selectedWork}
        conversations={conversations}
        archivedConversations={archivedConversations}
        selectedConvID={selectedConvID}
        unreadByConv={unreadByConv}
        status={status}
        topology={topology}
        onSelectWork={(id) => {
          setSelectedWorkID(id);
          setSelectedConvID('');
          setLiveDraft(null);
          setActiveNav('chats');
        }}
        onOpenNewWorkModal={() => setShowNewWorkModal(true)}
        onArchiveWork={handleArchiveWork}
        onRequestDeleteWork={(w) => setPendingDeleteWork(w)}
        onCreateConversation={createNewConversation}
        onSelectConversation={(cid) => {
          setSelectedConvID(cid);
          setActiveNav('chats');
        }}
        onRenameConversation={handleRenameConversation}
        onArchiveConversation={handleArchiveConversation}
        onRequestDeleteConversation={(c) => setPendingDeleteConv(c)}
      />

      <div className="im-stage-column">
        <div className="im-stage-main">
          {activeNav === 'chats' && (
            <ChatStage
              locale={locale}
              t={t}
              connected={connected}
              connProblem={connProblem}
              startingDaemon={startingDaemon}
              showManualCmd={showManualCmd}
              daemonCommand={daemonCommand}
              copiedCmd={copiedCmd}
              runtimeMeta={runtimeMeta}
              error={error}
              works={works}
              selectedWork={selectedWork}
              selectedConvID={selectedConvID}
              currentConvLabel={currentConvLabel}
              status={status}
              facts={facts}
              notifications={notifications}
              tasks={tasks}
              messages={messages}
              liveDraft={liveDraft}
              harnesses={harnesses}
              activeHarness={activeHarness}
              newWorkHarness={newWorkHarness}
              newWorkModel={newWorkModel}
              prompt={prompt}
              nowMS={nowMS}
              hasRunningTask={hasRunningTask}
              consoleOpen={consoleOpen}
              infoDrawerOpen={infoDrawerOpen}
              composerRef={composerRef}
              messagesEndRef={messagesEndRef}
              onStartDaemon={() => void handleStartDaemon()}
              onRefresh={() => void refreshWorks()}
              onToggleManualCmd={() => setShowManualCmd((v) => !v)}
              onCopyDaemonCommand={() => void handleCopyDaemonCommand()}
              onCopyText={(txt) => void handleCopyText(txt)}
              onTogglePause={() => void handleTogglePause()}
              onToggleConsole={() => setConsoleOpen((v) => !v)}
              onToggleInfoDrawer={() => setInfoDrawerOpen((v) => !v)}
              onCreateConversation={() => void createNewConversation()}
              onOpenNewWorkModal={() => setShowNewWorkModal(true)}
              onOpenFactsView={() => setActiveNav('facts')}
              onOpenTasksView={() => setActiveNav('tasks')}
              onPromptChange={setPrompt}
              onSubmitMessage={() => void submitMessage()}
              onSwitchWorkHarness={(h) => void handleSwitchWorkHarness(h)}
              onUpdateWorkModel={(m) => void handleUpdateWorkModel(m)}
              onChangeNewWorkHarness={(h) => {
                setNewWorkHarness(h);
                setNewWorkModel('');
              }}
              onChangeNewWorkModel={setNewWorkModel}
              onApproveTask={(tid, h) => void handleApproveTask(tid, h)}
              onAcceptTask={(tid) =>
                void api
                  .acceptTask(tid)
                  .then(() => {
                    if (selectedWorkID) return refreshWorkDetail(selectedWorkID);
                  })
                  .catch(handleError)
              }
              onReconcileRetry={(tid) =>
                void api
                  .reconcileTask(tid, 'retry', 'Retried from chat')
                  .then(() => {
                    if (selectedWorkID) return refreshWorkDetail(selectedWorkID);
                  })
                  .catch(handleError)
              }
            />
          )}

          {activeNav === 'tasks' && (
            <TasksWorkspace
              t={t}
              selectedWork={selectedWork}
              harnesses={harnesses}
              facts={facts}
              tasks={tasks}
              onUpdateDelegationPolicy={handleUpdateDelegationPolicy}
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
              onLoadTaskDiff={async (taskID) => {
                try {
                  return await api.getTaskDiff(taskID);
                } catch (err) {
                  handleError(err);
                  return null;
                }
              }}
              onMergeTaskWorktree={async (taskID) => {
                try {
                  const res = await api.mergeTaskWorktree(taskID, true);
                  if (selectedWorkID) await refreshWorkDetail(selectedWorkID);
                  return res;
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
                  await api.revalidateTask(taskID, {
                    input_refs: inputRefs,
                    reset_to_pending: true,
                  });
                  if (selectedWorkID) await refreshWorkDetail(selectedWorkID);
                } catch (err) {
                  handleError(err);
                }
              }}
            />
          )}

          {activeNav === 'facts' && (
            <FactsWorkspace
              locale={locale}
              t={t}
              selectedWork={selectedWork}
              facts={facts}
              onUpsertFact={async (payload) => {
                if (!selectedWorkID) return;
                try {
                  await api.upsertWorkFact(selectedWorkID, {
                    ...payload,
                    conversation_id: selectedConvID || undefined,
                    status: 'confirmed',
                  });
                  await refreshWorkDetail(selectedWorkID);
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
            />
          )}

          {activeNav === 'members' && (
            <MembersView
              t={t}
              selectedWork={selectedWork}
              topology={topology}
              usage={usage}
              selectedConvID={selectedConvID}
              onSelectConversation={(cid) => {
                setSelectedConvID(cid);
                setActiveNav('chats');
              }}
              onOpenTasks={() => setActiveNav('tasks')}
              onAcceptTask={async (taskID) => {
                try {
                  await api.acceptTask(taskID);
                  if (selectedWorkID) await refreshWorkDetail(selectedWorkID);
                } catch (err) {
                  handleError(err);
                }
              }}
            />
          )}

          {connected && activeNav === 'chats' && infoDrawerOpen && selectedWork && (
            <ChatInfoDrawer
              locale={locale}
              t={t}
              selectedWork={selectedWork}
              facts={facts}
              tasks={tasks}
              notifications={notifications}
              topology={topology}
              usage={usage}
              events={events}
              onClose={() => setInfoDrawerOpen(false)}
              onOpenFacts={() => {
                setInfoDrawerOpen(false);
                setActiveNav('facts');
              }}
              onOpenTasks={() => {
                setInfoDrawerOpen(false);
                setActiveNav('tasks');
              }}
              onOpenMembers={() => {
                setInfoDrawerOpen(false);
                setActiveNav('members');
              }}
              onAcceptTask={(tid) =>
                void api
                  .acceptTask(tid)
                  .then(() => {
                    if (selectedWorkID) return refreshWorkDetail(selectedWorkID);
                  })
                  .catch(handleError)
              }
              onApproveTask={(tid, h) => void handleApproveTask(tid, h)}
            />
          )}
        </div>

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
      </div>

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
          secondaryActionLabel={pendingDeleteWork.ArchivedAt ? undefined : t.archive}
          onSecondaryAction={
            pendingDeleteWork.ArchivedAt
              ? undefined
              : () => handleArchiveWork(pendingDeleteWork.ID, true)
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
          secondaryActionLabel={pendingDeleteConv.ArchivedAt ? undefined : t.archive}
          onSecondaryAction={
            pendingDeleteConv.ArchivedAt
              ? undefined
              : () => handleArchiveConversation(pendingDeleteConv.ID, true)
          }
          onConfirm={() => handleDeleteConversation(pendingDeleteConv.ID)}
          onClose={() => setPendingDeleteConv(null)}
        />
      )}
    </div>
  );
}
