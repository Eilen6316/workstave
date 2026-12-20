import {useUpdates} from "./Updates";
import {TaskAlerts} from "./TaskAlerts";
import {useOptIn} from "./usePreferences";
import {useResume} from './useResume';
import { MessageSearch } from './MessageSearch';
import type { MessageHit } from './types';
import { ChatTabs } from './ChatTabs';
import { ProjectFiles } from './ProjectFiles';
import { attentionItems } from './attention';
import { CommandPalette } from './CommandPalette';
import { useDrafts } from './useDrafts';
import { SetupCheck } from './SetupCheck';
import { useProjectActions } from './useProjectActions';
import { useEffect, useRef, useState, useMemo } from 'react';
import type { Conversation, Work } from './types';
import { displayConversationName } from './i18n';
import { taskActions } from './taskActions';
import { usePreferences } from './usePreferences';
import { useConnection } from './useConnection';
import { useWorkStream } from './useWorkStream';
import { useUnread } from './useUnread';
import { useAgentSettings } from './useAgentSettings';
import { useConversationActions } from './useConversationActions';
import { AppRail, type NavSection } from './AppRail';
import { ChatInfoDrawer } from './ChatInfoDrawer';
import { ChatListPane } from './ChatListPane';
import { ChatStage } from './ChatStage';
import { ConfirmDialog } from './ConfirmDialog';
import { FactsWorkspace } from './FactsWorkspace';
import { LiveConsole } from './LiveConsole';
import { MembersView } from './MembersView';
import { TasksWorkspace } from './TasksWorkspace';
import { NewWorkModal } from './WorkModal';
function makeID(prefix: string): string {
  return `${prefix}-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`;
}

export function App() {
  const api = window.workstave;
  const alerts = useOptIn("workstave.taskAlerts");
  const { locale, theme, t, toggleTheme, toggleLocale } = usePreferences();
  const updates = useUpdates(locale === "zh-CN");
  const {
    runtimeMeta,
    connected,
    connProblem,
    startingDaemon,
    showManualCmd,
    setShowManualCmd,
    copiedCmd,
    error,
    harnesses,
    allWorks,
    selectedWorkID,
    setSelectedWorkID,
    selectedConvID,
    setSelectedConvID,
    handleError,
    clearError,
    refreshWorks,
    handleStartDaemon,
    daemonCommand,
    handleCopyText,
    handleCopyDaemonCommand,
  } = useConnection(t);
  const [consoleOpen, setConsoleOpen] = useState(false);
  const [activeNav, setActiveNav] = useState<NavSection>('chats');
  const [infoDrawerOpen, setInfoDrawerOpen] = useState(false);
  const [setupOpen, setSetupOpen] = useState(false);
  const [showNewWorkModal, setShowNewWorkModal] = useState(false);
  const [pendingDeleteWork, setPendingDeleteWork] = useState<Work | null>(null);
  const [pendingDeleteConv, setPendingDeleteConv] = useState<Conversation | null>(null);

  const [chosenAssistant, setNewWorkHarness] = useState('');
  const assistantKey = 'workstave.assistant.' + (runtimeMeta?.stateDir || '');
  const preferred = useMemo(() => {
    try { return localStorage.getItem(assistantKey) || ''; } catch { return ''; }
  }, [assistantKey]);
  const newWorkHarness = [chosenAssistant, preferred].find(id => harnesses.some(h => h.installed && h.id === id))
    || harnesses.find(h => h.installed)?.id || (harnesses.length ? '' : chosenAssistant || 'claude-code');
  const [sending, setSending] = useState(false);
  const [newWorkModel, setNewWorkModel] = useState('');
  useEffect(() => { setNewWorkModel(''); }, [newWorkHarness]);
  const { prompt, setPrompt, seedGoal, submission, hasDraft, discard, storageError } =
    useDrafts(runtimeMeta?.stateDir || '', selectedWorkID, selectedConvID);
  const composerRef = useRef<HTMLTextAreaElement | null>(null);
  const {
    reconnecting,
    facts,
    status,
    topology,
    usage,
    notifications,
    allConversations,
    messages,
    earlier,
    historyLoading,
    replies,
    clearReplies,
    consoleEntries,
    setConsoleEntries,
    tasks,
    events,
    refreshWorkDetail,
    refreshMessages,
  } = useWorkStream(connected, selectedWorkID, selectedConvID, setSelectedConvID, handleError);
  const { totalUnreadCount, unreadByConv } = useUnread(topology, selectedConvID, activeNav);
  const works = allWorks.filter((w) => !w.ArchivedAt);
  const archivedWorks = allWorks.filter((w) => !!w.ArchivedAt);
  const conversations = allConversations.filter((c) => !c.ArchivedAt);
  const archivedConversations = allConversations.filter((c) => !!c.ArchivedAt);
  const session=useResume(runtimeMeta ? runtimeMeta.stateDir || '' : undefined, works, conversations, {
    work:selectedWorkID,chat:selectedConvID,nav:activeNav,drawer:infoDrawerOpen,terminal:consoleOpen
  });
  const [restoring,setRestoring]=useState(false);
  async function resume(){
    const prior=session.previous;
    if(!api || !prior || restoring || !connected) return;
    setRestoring(true);
    try{
      const list=(await api.listConversations(prior.work)).conversations||[];
      const ids=list.filter(c=>c.WorkID===prior.work && !c.ArchivedAt).map(c=>c.ID);
      session.setGroups(old=>new Map(old).set(prior.work,prior.tabs.filter(id=>ids.includes(id))));
      setSelectedWorkID(prior.work);
      setSelectedConvID(ids.includes(prior.chat)?prior.chat:ids[0]||'');
      setActiveNav(prior.nav);
      setConsoleOpen(prior.terminal===true);
      setInfoDrawerOpen(prior.nav==='chats'&&prior.drawer===true);
      session.hide();
    }catch(err){handleError(err)}finally{setRestoring(false)}
  }
  const selectedWork = works.find((w) => w.ID === selectedWorkID) || null;
  const selectedConv = conversations.find((c) => c.ID === selectedConvID) || null;
  const confirmedFactCount = facts.filter((f) => f.Status === 'confirmed').length;
  const { handleUpdateWorkModel, handleSwitchWorkHarness, handleUpdateDelegationPolicy } =
    useAgentSettings(selectedWork, refreshWorks, refreshWorkDetail, clearReplies, handleError);
  const {
    createNewConversation,
    handleRenameConversation,
    handleArchiveConversation,
    handleDeleteConversation,
  } = useConversationActions(
    selectedWorkID,
    selectedConvID,
    setSelectedConvID,
    setActiveNav,
    refreshWorkDetail,
    handleError,
    composerRef
  );
  const { handleCreateWorkModal, handleTogglePause, handleArchiveWork, handleDeleteWork } =
    useProjectActions(
      selectedWorkID,
      status,
      setSelectedWorkID,
      setSelectedConvID,
      setActiveNav,
      refreshWorks,
      refreshWorkDetail,
      handleError,
      seedGoal,
      composerRef
    );
  const [nowMS, setNowMS] = useState(() => Date.now());
  const [searchOpen, openSearch] = useState(false);
  const [match, setMatch] = useState<MessageHit>();
  useEffect(() => {
    if (match && (match.Work !== selectedWorkID || match.Chat !== selectedConvID)) setMatch(undefined);
  }, [match, selectedWorkID, selectedConvID]);
  const [searchRequest, requestSearch] = useState(0);
  function navigate(nav: NavSection) {
    setActiveNav(nav);
    if (nav !== 'chats') setInfoDrawerOpen(false);
  }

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

  const actions = taskActions(api, selectedWorkID, refreshWorkDetail, handleError, clearError);
  async function submitMessage() {
    const text = prompt.trim();
    if (!connected || !text || sending) return;
    if (!selectedWorkID && !harnesses.some(h => h.id === newWorkHarness && h.installed)) {
      setSetupOpen(true);
      return;
    }
    clearError();
    const draft = submission();
    setSending(true);
    try {
      let workID = selectedWorkID;
      let convID = selectedConvID;
      if (!workID) {
        const created = await api!.createWork({
          harness: newWorkHarness,
          model: newWorkModel || undefined,
        });
        workID = created.ID;
        draft.move(workID, '');
        setSelectedWorkID(workID);
        await refreshWorks();
      }
      if (!convID) {
        const conv = await api!.createConversation(workID);
        convID = conv.ID;
        draft.move(workID, convID);
        setSelectedConvID(convID);
      }
      await api!.sendMessage(convID, makeID('msg'), text);
      draft.accepted();
      await Promise.all([refreshMessages(convID), refreshWorkDetail(workID, ['conversations', 'status', 'topology'])]);
    } catch (err) {
      handleError(err);
    } finally {
      setSending(false);
    }
  }

  const attention = useMemo(() => attentionItems(tasks), [tasks]);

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
      {reconnecting && <div className="stream-status" role="status">{locale === 'zh-CN' ? '正在恢复实时连接…' : 'Reconnecting to live updates…'}</div>}
      <AppRail
        onSetup={() => setSetupOpen(true)}
        t={t}
        connected={connected}
        startingDaemon={startingDaemon}
        theme={theme}
        activeNav={activeNav}
        totalUnreadCount={totalUnreadCount}
        attentionTaskCount={attention.length}
        confirmedFactCount={confirmedFactCount}
        hasRunningTask={hasRunningTask}
        consoleOpen={consoleOpen}
        onSelectNav={navigate}
        commands={
          <CommandPalette
            t={t}
            navigate={navigate}
            setup={() => setSetupOpen(true)}
            resume={connected && session.previous ? resume : undefined}
            messages={connected ? () => openSearch(true) : undefined}
            search={connected ? () => requestSearch(n => n + 1) : undefined}
            create={connected && selectedWork ? createNewConversation : undefined}
            toggleConsole={() => setConsoleOpen(v => !v)}
            toggleTheme={toggleTheme}
          />
        }
        onToggleConsole={() => setConsoleOpen((v) => !v)}
        onToggleTheme={toggleTheme}
        onRefresh={() => {
          void refreshWorks();
          void refreshWorkDetail(selectedWorkID);
          void refreshMessages(selectedConvID);
        }}
        onToggleLocale={toggleLocale}
      />

      <ChatListPane
        key={runtimeMeta?.stateDir || ''}
        stateDir={runtimeMeta?.stateDir || ''}
        onSearchMessages={() => openSearch(true)}
        searchRequest={searchRequest}
        t={t}
        connected={connected}
        works={works}
        archivedWorks={archivedWorks}
        selectedWork={selectedWork}
        conversations={conversations}
        archivedConversations={archivedConversations}
        selectedConvID={selectedConvID}
        streaming={new Set(replies.filter(reply => !reply.interrupted).map(reply => reply.chat))}
        hasDraft={hasDraft}
        unreadByConv={unreadByConv}
        status={status}
        topology={topology}
        onSelectWork={(id) => {
          setSelectedWorkID(id);
          setSelectedConvID('');
          clearReplies();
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
        {["available", "ready"].includes(updates.info.status) && (
          <div className="resume-row" role="status">
            <button className="drawer-link-btn" onClick={() => setSetupOpen(true)}>{updates.description} →</button>
          </div>
        )}
        {connected && session.previous && !session.dismissed && (
          <div className="resume-row">
            <button className="drawer-link-btn" disabled={restoring} onClick={()=>void resume()}>
              {t.resume} · {session.previous.work}
            </button>
            <button className="mini-icon-btn" aria-label={t.close} onClick={session.hide}>×</button>
          </div>
        )}
        {connected && selectedWorkID && <TaskAlerts key={selectedWorkID} work={selectedWorkID} tasks={tasks}
          enabled={alerts.enabled} zh={locale === "zh-CN"} t={t} open={()=>navigate("tasks")} />}
        <ChatTabs groups={session.groups} setGroups={session.setGroups} work={selectedWorkID} chat={selectedConvID} conversations={conversations}
          visible={connected && activeNav === "chats"} select={setSelectedConvID} t={t}
          draft={hasDraft} unread={unreadByConv} />
        {match && activeNav === 'chats' && match.Chat === selectedConvID && match.Work === selectedWorkID &&
          <div className="search-excerpt"><span>{match.Text}</span>
            <button className="btn btn-sm" onClick={() => setMatch(undefined)}>{t.close}</button>
          </div>}
        <div className="im-stage-main">
          {activeNav === 'chats' && (
            <ChatStage
              onSetup={() => setSetupOpen(true)}
              locale={locale}
              t={t}
              connected={connected}
              connProblem={connProblem}
              startingDaemon={startingDaemon}
              showManualCmd={showManualCmd}
              daemonCommand={daemonCommand}
              copiedCmd={copiedCmd}
              runtimeMeta={runtimeMeta}
              error={error || (storageError ? t.draftWarning : '')}
              works={works}
              selectedWork={selectedWork}
              selectedConvID={selectedConvID}
              currentConvLabel={currentConvLabel}
              status={status}
              facts={facts}
              notifications={notifications}
              tasks={tasks}
              messages={messages}
              historyLoading={historyLoading}
              earlier={earlier}
              replies={replies.filter(reply => reply.chat === selectedConvID)}
              harnesses={harnesses}
              activeHarness={activeHarness}
              newWorkHarness={newWorkHarness}
              newWorkModel={newWorkModel}
              sending={sending}
              prompt={prompt}
              nowMS={nowMS}
              hasRunningTask={hasRunningTask}
              consoleOpen={consoleOpen}
              infoDrawerOpen={infoDrawerOpen}
              composerRef={composerRef}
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
              onApproveTask={actions.onApproveTask}
              onAcceptTask={actions.onAcceptTask}
            />
          )}

          {activeNav === 'files' && <ProjectFiles key={selectedWorkID} work={selectedWork} t={t} />}
          {activeNav === 'tasks' && (
            <TasksWorkspace
              attention={attention}
              events={events}
              locale={locale}
              key={selectedWorkID}
              error={error}
              t={t}
              selectedWork={selectedWork}
              harnesses={harnesses}
              facts={facts}
              tasks={tasks}
              onUpdateDelegationPolicy={handleUpdateDelegationPolicy}
              {...actions}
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
              onAcceptTask={actions.onAcceptTask}
            />
          )}

          {connected && activeNav === 'chats' && infoDrawerOpen && selectedWork && (
            <ChatInfoDrawer
              status={status}
              locale={locale}
              t={t}
              selectedWork={selectedWork}
              facts={facts}
              tasks={tasks}
              notifications={notifications}
              topology={topology}
              usage={usage}
              events={events}
              replies={replies}
              nowMS={nowMS}
              entries={consoleEntries}
              onCancelTask={actions.onCancelTask}
              onLoadTaskDiff={actions.onLoadTaskDiff}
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
              onAcceptTask={actions.onAcceptTask}
              onApproveTask={actions.onApproveTask}
            />
          )}
        </div>

        {connected && consoleOpen && (
          <LiveConsole
            t={t}
            entries={consoleEntries}
            runningTasks={tasks.filter((tk) => tk.state === 'running')}
            onCancelTask={actions.onCancelTask}
            onClear={() => setConsoleEntries([])}
            onClose={() => setConsoleOpen(false)}
          />
        )}
      </div>

      {searchOpen && <MessageSearch t={t} close={() => openSearch(false)} choose={hit => {
        openSearch(false);
        setInfoDrawerOpen(false);
        setSelectedWorkID(hit.Work);
        setSelectedConvID(hit.Chat);
        setActiveNav('chats');
        setMatch(hit);
      }} />}
      {setupOpen && <SetupCheck updates={updates} alerts={alerts} t={t} locale={locale} connected={connected} starting={startingDaemon}
        defaultAssistant={newWorkHarness} choose={(id) => {
          setNewWorkHarness(id);
          setNewWorkModel('');
          localStorage.setItem(assistantKey,id);
        }}
        harnesses={harnesses} meta={runtimeMeta} folder={selectedWork?.WorkingDir}
        refresh={refreshWorks} start={handleStartDaemon} close={() => setSetupOpen(false)}
        configure={() => { setSetupOpen(false); setShowNewWorkModal(true); }} />}
      {showNewWorkModal && (
        <NewWorkModal
          initialAssistant={newWorkHarness}
          initialModel={newWorkModel}
          error={error}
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
          onConfirm={async () => {
            if (await handleDeleteWork(pendingDeleteWork.ID)) discard(pendingDeleteWork.ID);
          }}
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
          onConfirm={async () => {
            if (await handleDeleteConversation(pendingDeleteConv.ID)) discard(selectedWorkID, pendingDeleteConv.ID);
          }}
          onClose={() => setPendingDeleteConv(null)}
        />
      )}
    </div>
  );
}
