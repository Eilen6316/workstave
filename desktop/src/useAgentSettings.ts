import type { Work } from './types';

export function useAgentSettings(
  selectedWork: Work | null,
  refreshWorks: () => Promise<void>,
  refreshWorkDetail: (id: string) => Promise<void>,
  setLiveDraft: (draft: null) => void,
  handleError: (err: unknown) => void
) {
  const api = window.workstave;
  const selectedWorkID = selectedWork?.ID;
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

  return { handleUpdateWorkModel, handleSwitchWorkHarness, handleUpdateDelegationPolicy };
}
