import { useCallback, useEffect, useRef, useState } from 'react';
import type { Messages } from './i18n';
import type { RuntimeMeta, HarnessInfo, Work } from './types';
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

export function useConnection(t: Messages) {
  const api = window.workstave;
  const [connected, setConnected] = useState(false);
  const [connProblem, setConnProblem] = useState<ConnectionProblem>('');
  const [startingDaemon, setStartingDaemon] = useState(false);
  const [showManualCmd, setShowManualCmd] = useState(false);
  const [runtimeMeta, setRuntimeMeta] = useState<RuntimeMeta | null>(null);
  const [copiedCmd, setCopiedCmd] = useState(false);
  const [error, setError] = useState('');

  const [harnesses, setHarnesses] = useState<HarnessInfo[]>([]);
  const [allWorks, setAllWorks] = useState<Work[]>([]);
  const [selectedWorkID, selectWork] = useState('');
  const currentWork = useRef('');
  const setSelectedWorkID = useCallback((id: string) => {
    currentWork.current = id;
    selectWork(id);
  }, []);
  const [selectedConvID, setSelectedConvID] = useState('');
  const autoStartAttemptedRef = useRef(false);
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

  const detection = useRef(0);
  const refreshWorks = useCallback(async () => {
    if (!api) return;
    try {
      const meta = await api.getRuntimeMeta();
      setRuntimeMeta(meta);
      await api.health();
      setConnected(true);
      setConnProblem('');
      const scan=++detection.current;
      const detected=api
        .listHarnesses()
        .then((h) => { if(scan===detection.current) setHarnesses(h.harnesses || []); })
        .catch(err => { if(scan===detection.current){setHarnesses([]);handleError(err);} });
      const res = await api.listWorks(true);
      const list = res.works || [];
      setAllWorks(list);
      const activeList = list.filter((w) => !w.ArchivedAt);
      if (activeList.length === 0) {
        setSelectedWorkID('');
        setSelectedConvID('');
      } else if (!activeList.some((w) => w.ID === currentWork.current)) {
        setSelectedWorkID(activeList[0].ID);
        setSelectedConvID('');
      }
      setError('');
      await detected;
    } catch (err) {
      handleError(err);
    }
  }, [api, setSelectedWorkID, handleError]);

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

  useEffect(() => {
    void refreshWorks();
  }, [refreshWorks]);

  useEffect(() => {
    if (!api || connected || startingDaemon || autoStartAttemptedRef.current) return;
    if ((connProblem === 'missing' || connProblem === 'unreachable') && runtimeMeta?.hasLocalBin) {
      autoStartAttemptedRef.current = true;
      void handleStartDaemon();
    }
  }, [api, connected, startingDaemon, connProblem, runtimeMeta, handleStartDaemon]);

  useEffect(() => {
    if (!api) return;
    if (connected) {
      const timer = window.setInterval(() => void api.health().catch(handleError), 15000);
      return () => window.clearInterval(timer);
    }
    const timer = window.setInterval(() => {
      void refreshWorks();
    }, 3000);
    return () => window.clearInterval(timer);
  }, [api, connected, refreshWorks, handleError]);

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

  return {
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
    clearError: () => setError(''),
    refreshWorks,
    handleStartDaemon,
    daemonCommand,
    handleCopyText,
    handleCopyDaemonCommand,
  };
}
