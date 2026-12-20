import type { RefObject } from 'react';
import type { NavSection } from './AppRail';
import type { WorkQueueStatus } from './types';

export function useProjectActions(
  selectedWorkID: string,
  status: WorkQueueStatus | null,
  setSelectedWorkID: (id: string) => void,
  setSelectedConvID: (id: string) => void,
  setActiveNav: (nav: NavSection) => void,
  refreshWorks: () => Promise<void>,
  refreshWorkDetail: (id: string) => Promise<void>,
  handleError: (err: unknown) => void,
  seedGoal: (project: string, chat: string, goal: string) => void,
  composerRef: RefObject<HTMLTextAreaElement | null>
) {
  const api = window.workstave;
  async function handleCreateWorkModal(
    payload: {
      id?: string;
      harness: string;
      model?: string;
      worker_harnesses?: string[];
      delegation_mode?: 'auto' | 'manual';
      working_dir?: string;
    },
    goal: string
  ) {
    let created;
    try {
      created = await api!.createWork(payload);
    } catch (err) {
      handleError(err);
      return false;
    }
    setSelectedWorkID(created.ID);
    await refreshWorks();
    setSelectedConvID('');
    setActiveNav('chats');
    try {
      const conv = await api!.createConversation(created.ID);
      seedGoal(created.ID, conv.ID, goal);
      setSelectedConvID(conv.ID);
      await refreshWorkDetail(created.ID);
      window.setTimeout(() => composerRef.current?.focus(), 60);
    } catch (err) {
      seedGoal(created.ID, '', goal);
      handleError(err);
    }
    return true;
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

  async function handleArchiveWork(workID: string, archived: boolean) {
    try {
      await api!.archiveWork(workID, archived);
      if (archived && workID === selectedWorkID) {
        setSelectedWorkID('');
        setSelectedConvID('');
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
      }
      await refreshWorks();
      return true;
    } catch (err) {
      handleError(err);
      return false;
    }
  }

  return { handleCreateWorkModal, handleTogglePause, handleArchiveWork, handleDeleteWork };
}
