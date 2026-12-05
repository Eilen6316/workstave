import React, { useCallback, useEffect, useRef, useState } from 'react';
import type {
  Conversation,
  Message,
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

export function App() {
  const api = window.workstave;
  const [connected, setConnected] = useState(false);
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
  const lastCursorRef = useRef(0);

  const [newWorkHarness, setNewWorkHarness] = useState('codex');
  const [prompt, setPrompt] = useState('');
  const [taskTitle, setTaskTitle] = useState('');
  const [taskGoal, setTaskGoal] = useState('');
  const [taskHarness, setTaskHarness] = useState('codex');

  const refreshWorks = useCallback(async () => {
    if (!api) return;
    try {
      await api.health();
      setConnected(true);
      const res = await api.listWorks();
      const list = res.works || [];
      setWorks(list);
      if (!selectedWorkID && list.length > 0) {
        setSelectedWorkID(list[0].ID);
      }
      setError('');
    } catch (err) {
      setConnected(false);
      setError(String(err instanceof Error ? err.message : err));
    }
  }, [api, selectedWorkID]);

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
        if (convList.length > 0 && !convList.some((c) => c.ID === selectedConvID)) {
          setSelectedConvID(convList[0].ID);
        }
        setError('');
      } catch (err) {
        setError(String(err instanceof Error ? err.message : err));
      }
    },
    [api, selectedConvID]
  );

  const refreshMessages = useCallback(
    async (convID: string) => {
      if (!api || !convID) return;
      try {
        const res = await api.listMessages(convID);
        setMessages(res.messages || []);
      } catch (err) {
        setError(String(err instanceof Error ? err.message : err));
      }
    },
    [api]
  );

  useEffect(() => {
    void refreshWorks();
  }, [refreshWorks]);

  useEffect(() => {
    if (!api || !selectedWorkID) return;
    lastCursorRef.current = 0;
    void refreshWorkDetail(selectedWorkID);
    void api.subscribeEvents(selectedWorkID, lastCursorRef.current);
    const offEvent = api.onEvent((evt) => {
      lastCursorRef.current = Math.max(lastCursorRef.current, evt.cursor);
      setEvents((prev) => (prev.some((e) => e.cursor === evt.cursor) ? prev : [...prev.slice(-99), evt]));
      void refreshWorkDetail(selectedWorkID);
      if (selectedConvID) {
        void refreshMessages(selectedConvID);
      }
    });
    const offErr = api.onStreamError((msg) => setError(`SSE stream: ${msg}`));
    return () => {
      offEvent();
      offErr();
      void api.unsubscribeEvents();
    };
  }, [api, selectedWorkID, selectedConvID, refreshWorkDetail, refreshMessages]);

  useEffect(() => {
    if (selectedConvID) {
      void refreshMessages(selectedConvID);
    } else {
      setMessages([]);
    }
  }, [selectedConvID, refreshMessages]);

  if (!api) {
    return (
      <div style={{ padding: 24 }}>
        <h2>Workstave Desktop</h2>
        <div className="error-banner">
          Electron preload bridge unavailable. Start Workstave via Electron with a running local Daemon (
          <code>workstave daemon</code>).
        </div>
      </div>
    );
  }

  async function handleCreateWork() {
    try {
      const created = await api!.createWork({ harness: newWorkHarness });
      setSelectedWorkID(created.ID);
      await refreshWorks();
    } catch (err) {
      setError(String(err instanceof Error ? err.message : err));
    }
  }

  async function handleCreateConversation() {
    if (!selectedWorkID) return;
    try {
      const created = await api!.createConversation(selectedWorkID);
      setSelectedConvID(created.ID);
      await refreshWorkDetail(selectedWorkID);
    } catch (err) {
      setError(String(err instanceof Error ? err.message : err));
    }
  }

  async function handleSendMessage(e: React.FormEvent) {
    e.preventDefault();
    if (!selectedConvID || !prompt.trim()) return;
    const text = prompt.trim();
    setPrompt('');
    try {
      await api!.sendMessage(selectedConvID, makeID('msg'), text);
      await refreshMessages(selectedConvID);
      if (selectedWorkID) await refreshWorkDetail(selectedWorkID);
    } catch (err) {
      setError(String(err instanceof Error ? err.message : err));
    }
  }

  async function handleTogglePause() {
    if (!selectedWorkID || !status) return;
    try {
      await api!.setPaused(selectedWorkID, !status.paused);
      await refreshWorkDetail(selectedWorkID);
    } catch (err) {
      setError(String(err instanceof Error ? err.message : err));
    }
  }

  async function handleCreateTask(e: React.FormEvent) {
    e.preventDefault();
    if (!selectedWorkID || !taskTitle.trim() || !taskGoal.trim()) return;
    try {
      await api!.createTask(selectedWorkID, {
        title: taskTitle.trim(),
        goal: taskGoal.trim(),
        harness: taskHarness,
      });
      setTaskTitle('');
      setTaskGoal('');
      await refreshWorkDetail(selectedWorkID);
    } catch (err) {
      setError(String(err instanceof Error ? err.message : err));
    }
  }

  return (
    <div className="layout">
      <aside className="sidebar">
        <div className="row" style={{ justifyContent: 'space-between' }}>
          <strong>Workstave</strong>
          <span className={`badge ${connected ? 'ok' : 'err'}`}>
            {connected ? 'Daemon Connected' : 'Disconnected'}
          </span>
        </div>
        <button className="secondary" onClick={() => void refreshWorks()}>
          Reconnect / Refresh
        </button>

        <div>
          <p className="section-title">Works</p>
          <div className="row" style={{ marginBottom: 6 }}>
            <select value={newWorkHarness} onChange={(e) => setNewWorkHarness(e.target.value)}>
              <option value="codex">codex</option>
              <option value="claude-code">claude-code</option>
              <option value="pi">pi</option>
            </select>
            <button onClick={() => void handleCreateWork()}>+ Work</button>
          </div>
          {works.map((w) => (
            <button
              key={w.ID}
              className={`list-item ${w.ID === selectedWorkID ? 'active' : ''}`}
              onClick={() => {
                setSelectedWorkID(w.ID);
                setSelectedConvID('');
              }}
            >
              <div>{w.ID}</div>
              <div className="muted">
                {w.MainHarness} · rev {w.Revision}
              </div>
            </button>
          ))}
        </div>

        {selectedWorkID && (
          <div>
            <div className="row" style={{ justifyContent: 'space-between', marginBottom: 6 }}>
              <p className="section-title" style={{ margin: 0 }}>
                Conversations
              </p>
              <button className="secondary" onClick={() => void handleCreateConversation()}>
                + New
              </button>
            </div>
            {conversations.map((c) => (
              <button
                key={c.ID}
                className={`list-item ${c.ID === selectedConvID ? 'active' : ''}`}
                onClick={() => setSelectedConvID(c.ID)}
              >
                {c.ID}
              </button>
            ))}
          </div>
        )}
      </aside>

      <main className="main-pane">
        <header className="pane-header">
          <div>
            <strong>{selectedConvID || 'Select or create a Conversation'}</strong>
            {selectedWorkID && <span className="muted"> · Work {selectedWorkID}</span>}
          </div>
          {status && (
            <div className="row">
              <span
                className={`badge ${
                  status.main_state === 'idle'
                    ? 'ok'
                    : status.main_state === 'processing'
                    ? 'warn'
                    : 'err'
                }`}
              >
                Main: {status.main_state}
              </span>
              <span className="badge">Queued: {status.pending_count}</span>
              <button className={status.paused ? '' : 'secondary'} onClick={() => void handleTogglePause()}>
                {status.paused ? 'Unpause Dispatch' : 'Pause Dispatch'}
              </button>
            </div>
          )}
        </header>

        {error && (
          <div style={{ padding: '8px 14px 0' }}>
            <div className="error-banner">{error}</div>
          </div>
        )}

        <div className="messages">
          {messages.map((m) => (
            <div key={m.ID} className={`msg ${m.Role}`}>
              <div className="msg-meta">
                <span>{m.Role}</span>
                <span>{m.MailboxState}</span>
                {m.MailboxResult && <span>result={m.MailboxResult}</span>}
                {m.MailboxResultDetail && <span>detail={m.MailboxResultDetail}</span>}
              </div>
              <div>{m.Body}</div>
            </div>
          ))}
        </div>

        <form className="composer" onSubmit={(e) => void handleSendMessage(e)}>
          <textarea
            placeholder={
              selectedConvID ? 'Send a message to this Conversation...' : 'Create or select a Conversation first'
            }
            value={prompt}
            onChange={(e) => setPrompt(e.target.value)}
            disabled={!selectedConvID}
          />
          <button type="submit" disabled={!selectedConvID || !prompt.trim()}>
            Send
          </button>
        </form>
      </main>

      <aside className="inspector">
        <div>
          <p className="section-title">Authoritative Work Facts ({facts.length})</p>
          {facts.length === 0 && <div className="muted">No facts recorded yet.</div>}
          {facts.map((f) => (
            <div key={`${f.Kind}-${f.Key}-${f.Revision}`} className="card" style={{ marginBottom: 6 }}>
              <div className="row" style={{ justifyContent: 'space-between' }}>
                <strong>
                  {f.Kind}/{f.Key}
                </strong>
                <span className={`badge ${f.Status === 'confirmed' ? 'ok' : 'warn'}`}>
                  {f.Status} v{f.Revision}
                </span>
              </div>
              <div>{f.Value}</div>
              <div className="muted">
                source={f.SourceMessageID} · basis={f.ConfirmationBasis}
              </div>
            </div>
          ))}
        </div>

        {notifications.length > 0 && (
          <div>
            <p className="section-title">Notifications ({notifications.length})</p>
            {notifications.map((n, idx) => (
              <div key={`${n.kind}-${n.task_id || n.run_id || idx}`} className="card" style={{ marginBottom: 6 }}>
                <span className="badge warn">{n.kind}</span>
                <div>{n.summary}</div>
              </div>
            ))}
          </div>
        )}

        <div>
          <p className="section-title">Tasks ({tasks.length})</p>
          {selectedWorkID && (
            <form className="card" style={{ marginBottom: 8 }} onSubmit={(e) => void handleCreateTask(e)}>
              <input
                placeholder="Task title"
                value={taskTitle}
                onChange={(e) => setTaskTitle(e.target.value)}
              />
              <input
                placeholder="Task goal"
                value={taskGoal}
                onChange={(e) => setTaskGoal(e.target.value)}
              />
              <div className="row">
                <select value={taskHarness} onChange={(e) => setTaskHarness(e.target.value)}>
                  <option value="codex">codex</option>
                  <option value="claude-code">claude-code</option>
                  <option value="pi">pi</option>
                </select>
                <button type="submit">Delegate Task</button>
              </div>
            </form>
          )}
          {tasks.map((t) => (
            <div key={t.id} className="card" style={{ marginBottom: 6 }}>
              <div className="row" style={{ justifyContent: 'space-between' }}>
                <strong>{t.title}</strong>
                <span className="badge">{t.state}</span>
              </div>
              <div className="muted">
                {t.id} · {t.harness}
                {t.needs_revalidation ? ' · needs_revalidation' : ''}
              </div>
              {t.result_summary && <div>{t.result_summary}</div>}
              <div className="row">
                {t.state === 'pending_acceptance' && (
                  <button
                    onClick={() =>
                      void api.acceptTask(t.id).then(() => refreshWorkDetail(selectedWorkID))
                    }
                  >
                    Accept
                  </button>
                )}
                {t.state === 'needs_reconciliation' && (
                  <>
                    <button
                      onClick={() =>
                        void api
                          .reconcileTask(t.id, 'retry', 'Reconciled from desktop')
                          .then(() => refreshWorkDetail(selectedWorkID))
                      }
                    >
                      Reconcile: Retry
                    </button>
                    <button
                      className="secondary"
                      onClick={() =>
                        void api
                          .reconcileTask(t.id, 'pending_acceptance', 'Verified externally')
                          .then(() => refreshWorkDetail(selectedWorkID))
                      }
                    >
                      Reconcile: Accept
                    </button>
                  </>
                )}
                {t.state !== 'completed' && t.state !== 'cancelled' && (
                  <button
                    className="danger"
                    onClick={() =>
                      void api.cancelTask(t.id).then(() => refreshWorkDetail(selectedWorkID))
                    }
                  >
                    Cancel
                  </button>
                )}
              </div>
            </div>
          ))}
        </div>

        <div>
          <p className="section-title">Live SSE Events ({events.length})</p>
          {events
            .slice()
            .reverse()
            .slice(0, 15)
            .map((e) => (
              <div key={e.cursor} className="muted" style={{ marginBottom: 4 }}>
                #{e.cursor} <strong>{e.event_type}</strong> {e.task_id || e.conversation_id || ''}
              </div>
            ))}
        </div>
      </aside>
    </div>
  );
}
