import type { RefObject } from 'react';
import type { NavSection } from './AppRail';

export function useConversationActions(
  selectedWorkID: string,
  selectedConvID: string,
  setSelectedConvID: (id: string) => void,
  setActiveNav: (nav: NavSection) => void,
  refreshWorkDetail: (id: string) => Promise<void>,
  handleError: (err: unknown) => void,
  composerRef: RefObject<HTMLTextAreaElement | null>
) {
  const api = window.workstave;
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
      return true;
    } catch (err) {
      handleError(err);
      return false;
    }
  }

  return {
    createNewConversation,
    handleRenameConversation,
    handleArchiveConversation,
    handleDeleteConversation,
  };
}
