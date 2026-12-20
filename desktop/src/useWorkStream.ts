import { useHistory } from './useHistory';
import { affected, resources, type Resource } from './workUpdates';
import { useCallback, useEffect, useRef, useState } from 'react';
import { applyFrames, type LiveReply } from './liveReplies';
import type {
  Conversation,
  LiveEvent,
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
  const { messages, earlier, historyLoading, refreshMessages } = useHistory(
    connected,
    selectedWorkID,
    selectedConvID,
    handleError
  );
  const [replies, setReplies] = useState<LiveReply[]>([]);
  const [consoleEntries, setConsoleEntries] = useState<LiveEvent[]>([]);
  const [tasks, setTasks] = useState<Task[]>([]);
  const [events, setEvents] = useState<WorkEvent[]>([]);
  const selectedConvIDRef = useRef('');
  selectedConvIDRef.current = selectedConvID;

  const history = useRef(new Map<string, WorkEvent[]>());
  const [reconnecting, setReconnecting] = useState(false);
  const requests = useRef(new Map<Resource, number>());
  const currentWork = useRef(selectedWorkID);
  currentWork.current = selectedWorkID;
  const refreshWorkDetail = useCallback(
    async (workID: string, parts: readonly Resource[] = resources) => {
      if (!api || !workID || workID !== currentWork.current) return;
      await Promise.all(
        parts.map(async (part) => {
          const revision = (requests.current.get(part) || 0) + 1;
          requests.current.set(part, revision);
          const current = () =>
            currentWork.current === workID && requests.current.get(part) === revision;
          async function load<T>(request: Promise<T>, apply: (data: T) => void) {
            const value = await request;
            if (current()) apply(value);
          }
          try {
            switch (part) {
              case 'facts':
                await load(api.getWork(workID), (res) => setFacts(res.facts || []));
                break;
              case 'status':
                await load(api.getWorkStatus(workID), setStatus);
                break;
              case 'topology':
                await load(api.getWorkTopology(workID), setTopology);
                break;
              case 'usage':
                await load(api.getWorkUsage(workID), setUsage);
                break;
              case 'notifications':
                await load(api.getWorkNotifications(workID), (res) =>
                  setNotifications(res.notifications || [])
                );
                break;
              case 'tasks':
                await load(api.listTasks(workID), (res) => setTasks(res.tasks || []));
                break;
              case 'console':
                await load(api.getWorkConsole(workID), (res) => {
                  if (res.entries) setConsoleEntries(res.entries);
                });
                break;
              case 'conversations':
                await load(api.listConversations(workID, true), (res) => {
                  const list = res.conversations || [];
                  setAllConversations(list);
                  const active = list.filter((c) => !c.ArchivedAt);
                  if (!active.some((c) => c.ID === selectedConvIDRef.current))
                    setSelectedConvID(active[0]?.ID || '');
                });
                break;
            }
          } catch (err) {
            if (current()) handleError(err);
          }
        })
      );
    },
    [api, handleError, setSelectedConvID]
  );

  useEffect(() => {
    setConsoleEntries([]);
    setReplies([]);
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
    const changed = new Set<Resource>();
    const chats = new Set<string>();
    function sync(full = false) {
      window.clearTimeout(refresh);
      refresh = undefined;
      void refreshWorkDetail(selectedWorkID, full ? resources : Array.from(changed));
      const id = selectedConvIDRef.current;
      if (id && (full || chats.has(id) || chats.has('*'))) void refreshMessages(id);
      changed.clear();
      chats.clear();
    }
    let frame = 0;
    let queue: LiveEvent[] = [];
    function flush() {
      frame = 0;
      const batch = queue;
      queue = [];
      setReplies((previous) => applyFrames(previous, batch));
    }
    function reconnect() {
      if (closed || retry !== undefined) return;
      setReconnecting(true);
      window.cancelAnimationFrame(frame);
      flush();
      setReplies((previous) => previous.map((reply) => ({ ...reply, interrupted: true })));
      retry = window.setTimeout(async () => {
        retry = undefined;
        try {
          await api!.health();
          if (closed) return;
          sync(true);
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
      void api!
        .subscribeEvents(selectedWorkID, history.current.get(selectedWorkID)?.at(-1)?.cursor || 0)
        .catch(reconnect);
    }
    const offEvent = api.onEvent((evt) => {
      if (
        evt.work_id !== selectedWorkID ||
        evt.cursor <= (history.current.get(selectedWorkID)?.at(-1)?.cursor || 0)
      )
        return;
      const recent = [...(history.current.get(selectedWorkID) || []).slice(-99), evt];
      history.current.set(selectedWorkID, recent);
      delay = 500;
      setReconnecting(false);
      setEvents(recent);
      const parts = affected(evt);
      for (const part of parts) changed.add(part);
      if (evt.conversation_id) chats.add(evt.conversation_id);
      else if (parts.length === resources.length || evt.event_type.startsWith('mailbox.'))
        chats.add('*');
      if (refresh === undefined) refresh = window.setTimeout(() => sync(), 100);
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
      queue.push(liveEvt);
      if (!frame) frame = window.requestAnimationFrame(flush);
    });
    const offErr = api.onStreamError(({ workID }) => {
      if (workID === selectedWorkID) reconnect();
    });
    const offReady = api.onStreamReady((id) => {
      if (id === selectedWorkID) setReconnecting(false);
    });
    void refreshWorkDetail(selectedWorkID);
    subscribe();
    return () => {
      closed = true;
      window.cancelAnimationFrame(frame);
      window.clearTimeout(refresh);
      window.clearTimeout(retry);
      offReady();
      offEvent();
      offLive();
      offErr();
      void api.unsubscribeEvents();
    };
  }, [api, connected, selectedWorkID, refreshWorkDetail, refreshMessages, handleError]);

  return {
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
    replies: replies.filter((reply) => reply.work === selectedWorkID),
    clearReplies: () => setReplies([]),
    consoleEntries,
    setConsoleEntries,
    tasks,
    events,
    refreshWorkDetail,
    refreshMessages,
  };
}
