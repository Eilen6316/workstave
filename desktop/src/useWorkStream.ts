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
  const [messages, setMessages] = useState<Message[]>([]);
  const [liveDraft, setLiveDraft] = useState<LiveDraft | null>(null);
  const [consoleEntries, setConsoleEntries] = useState<LiveEvent[]>([]);
  const [tasks, setTasks] = useState<Task[]>([]);
  const [events, setEvents] = useState<WorkEvent[]>([]);
  const selectedConvIDRef = useRef('');
  selectedConvIDRef.current = selectedConvID;

  const workRequest = useRef(0);
  const messageRequest = useRef(0);
  const currentWork = useRef(selectedWorkID);
  currentWork.current = selectedWorkID;
  const refreshWorkDetail = useCallback(
    async (workID: string) => {
      if (!api || !workID || workID !== currentWork.current) return;
      const request = ++workRequest.current;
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
        if (request !== workRequest.current || currentWork.current !== workID) return;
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
        setMessages(res.messages || []);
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
    setEvents([]);
    if (!api || !connected || !selectedWorkID) return;
    void refreshWorkDetail(selectedWorkID);
    void api.subscribeEvents(selectedWorkID, 0).catch(handleError);
    const offEvent = api.onEvent((evt) => {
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
    setMessages([]);
    if (connected && selectedConvID) {
      void refreshMessages(selectedConvID);
    }
  }, [connected, selectedConvID, refreshMessages]);

  return {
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
