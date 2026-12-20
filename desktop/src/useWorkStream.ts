import { useCallback, useEffect, useRef, useState } from 'react';
import type { LiveDraft } from './ChatStage';
import type {
  Conversation,
  LiveEvent,
  Message,
  Task,
  WorkEvent,
  WorkFact,
  WorkNotification,
  WorkQueueStatus,
  WorkTopology,
  WorkUsageSummary,
} from './types';

export function useWorkStream(
  connected: boolean,
  selectedWorkID: string,
  selectedConvID: string,
  setSelectedConvID: (id: string) => void,
  handleError: (err: unknown) => void
) {
  const api = window.workstave;
  const [facts, setFacts] = useState<WorkFact[]>([]);
  const [status, setStatus] = useState<WorkQueueStatus | null>(null);
  const [topology, setTopology] = useState<WorkTopology | null>(null);
  const [usage, setUsage] = useState<WorkUsageSummary | null>(null);
  const [notifications, setNotifications] = useState<WorkNotification[]>([]);
  const [allConversations, setAllConversations] = useState<Conversation[]>([]);
  const [thread, setThread] = useState<{id: string; messages: Message[]}>();
  const messages = thread?.id === selectedConvID ? thread.messages : [];
  const [liveDraft, setLiveDraft] = useState<LiveDraft | null>(null);
  const [consoleEntries, setConsoleEntries] = useState<LiveEvent[]>([]);
  const [tasks, setTasks] = useState<Task[]>([]);
  const [events, setEvents] = useState<WorkEvent[]>([]);
  const selectedConvIDRef = useRef('');
  selectedConvIDRef.current = selectedConvID;

  const history = useRef(new Map<string, WorkEvent[]>());
  const [reconnecting, setReconnecting] = useState(false);
  const workRequest = useRef(0);
  const messageRequest = useRef(0);
  const currentWork = useRef(selectedWorkID);
  currentWork.current = selectedWorkID;
  const refreshWorkDetail = useCallback(
    async (workID: string) => {
      if (!api || !workID || workID !== currentWork.current) return;
      const request = ++workRequest.current;
      try {
        const [workRes, statusRes, topoRes, usageRes, notifRes, convRes, taskRes, consoleRes] =
          await Promise.all([
            api.getWork(workID),
            api.getWorkStatus(workID),
            api.getWorkTopology(workID),
            api.getWorkUsage(workID),
            api.getWorkNotifications(workID),
            api.listConversations(workID, true),
            api.listTasks(workID),
            api.getWorkConsole(workID),
          ]);
        if (request !== workRequest.current || currentWork.current !== workID) return;
        setFacts(workRes.facts || []);
        setStatus(statusRes);
        setTopology(topoRes);
        setUsage(usageRes);
        setNotifications(notifRes.notifications || []);
        const convList = convRes.conversations || [];
        setAllConversations(convList);
        setTasks(taskRes.tasks || []);
        if (consoleRes?.entries) {
          setConsoleEntries(consoleRes.entries);
        }
        const activeConvs = convList.filter((c) => !c.ArchivedAt);
        if (activeConvs.length === 0) {
          setSelectedConvID('');
        } else if (!activeConvs.some((c) => c.ID === selectedConvIDRef.current)) {
          setSelectedConvID(activeConvs[0].ID);
        }
      } catch (err) {
        if (request === workRequest.current && workID === currentWork.current) handleError(err);
      }
    },
    [api, handleError]
  );

  const refreshMessages = useCallback(
    async (convID: string) => {
      if (!api || !convID || convID !== selectedConvIDRef.current) return;
      const request = ++messageRequest.current;
      try {
        const res = await api.listMessages(convID);
        if (request !== messageRequest.current || selectedConvIDRef.current !== convID) return;
        setThread({ id: convID, messages: res.messages || [] });
      } catch (err) {
        if (request === messageRequest.current && convID === selectedConvIDRef.current) handleError(err);
      }
    },
    [api, handleError]
  );

  useEffect(() => {
    setConsoleEntries([]);
    setLiveDraft(null);
    setAllConversations([]);
    setTasks([]);
    setStatus(null);
    setTopology(null);
    setUsage(null);
    setNotifications([]);
    setFacts([]);
    setReconnecting(false);
    setEvents(history.current.get(selectedWorkID) || []);
    if (!api || !connected || !selectedWorkID) return;
    let closed = false;
    let delay = 500;
    let retry: number | undefined;
    let refresh: number | undefined;
    function sync() {
      refresh = undefined;
      void refreshWorkDetail(selectedWorkID);
      if (selectedConvIDRef.current) void refreshMessages(selectedConvIDRef.current);
    }
    function reconnect() {
      if (closed || retry !== undefined) return;
      setReconnecting(true);
      setLiveDraft(null);
      retry = window.setTimeout(async () => {
        retry = undefined;
        try {
          await api!.health();
          if (closed) return;
          sync();
          subscribe();
        } catch (err) {
          if (closed) return;
          handleError(err);
          reconnect();
        }
      }, delay);
      delay = Math.min(delay * 2, 15000);
    }
    function subscribe() {
      void api!.subscribeEvents(selectedWorkID, history.current.get(selectedWorkID)?.at(-1)?.cursor || 0).catch(reconnect);
    }
    const offEvent = api.onEvent((evt) => {
      if (evt.work_id !== selectedWorkID || evt.cursor <= (history.current.get(selectedWorkID)?.at(-1)?.cursor || 0)) return;
      const recent = [...(history.current.get(selectedWorkID) || []).slice(-99), evt];
      history.current.set(selectedWorkID, recent);
      delay = 500;
      setReconnecting(false);
      setEvents(recent);
      if (refresh === undefined) refresh = window.setTimeout(sync, 100);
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
    const offErr = api.onStreamError(({workID}) => {
      if (workID === selectedWorkID) reconnect();
    });
    const offReady = api.onStreamReady(id => {
      if (id === selectedWorkID) setReconnecting(false);
    });
    void refreshWorkDetail(selectedWorkID);
    subscribe();
    return () => {
      closed = true;
      window.clearTimeout(refresh);
      window.clearTimeout(retry);
      offReady();
      offEvent();
      offLive();
      offErr();
      void api.unsubscribeEvents();
    };
  }, [api, connected, selectedWorkID, refreshWorkDetail, refreshMessages, handleError]);

  useEffect(() => {
    setThread(undefined);
    if (connected && selectedConvID) {
      void refreshMessages(selectedConvID);
    }
  }, [connected, selectedConvID, refreshMessages]);

  return {
    reconnecting,
    facts,
    status,
    topology,
    usage,
    notifications,
    allConversations,
    messages,
    liveDraft,
    setLiveDraft,
    consoleEntries,
    setConsoleEntries,
    tasks,
    events,
    refreshWorkDetail,
    refreshMessages,
  };
}
