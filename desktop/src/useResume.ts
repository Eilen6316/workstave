import { useMemo, useState, useEffect } from 'react';
import type { NavSection } from './AppRail';
import type { Work, Conversation } from './types';

type Snapshot = {
  work: string;
  chat: string;
  nav: NavSection;
  drawer: boolean;
  terminal: boolean;
  tabs: string[];
};
function read(key: string): Snapshot | null {
  try {
    const data = JSON.parse(localStorage.getItem(key) || 'null');
    if (
      !data ||
      typeof data.work !== 'string' ||
      typeof data.chat !== 'string' ||
      !['chats', 'tasks', 'facts', 'members', 'files'].includes(data.nav) ||
      !Array.isArray(data.tabs) ||
      !data.tabs.every((id: unknown) => typeof id === 'string')
    )
      return null;
    return data;
  } catch {
    return null;
  }
}
export function useResume(
  dir: string | undefined,
  works: Work[],
  conversations: Conversation[],
  current: Omit<Snapshot, 'tabs'>
) {
  const key = 'workstave.resume.' + JSON.stringify(dir || '');
  const previous = useMemo(() => read(key), [key]);
  const [groups, setGroups] = useState(new Map<string, string[]>());
  const [dismissed, dismiss] = useState(false);
  const { work, chat, nav, drawer, terminal } = current;
  const valid =
    works.some((w) => w.ID === work) &&
    (!chat || conversations.some((c) => c.ID === chat && c.WorkID === work));
  const snapshot = useMemo(
    () => JSON.stringify({ work, chat, nav, drawer, terminal, tabs: groups.get(work) || [] }),
    [work, chat, nav, drawer, terminal, groups]
  );
  useEffect(() => {
    if (!valid || dir === undefined) return;
    function save() {
      try {
        localStorage.setItem(key, snapshot);
      } catch {
        /* The workspace remains usable without persistence. */
      }
    }
    window.addEventListener('pagehide', save);
    return () => window.removeEventListener('pagehide', save);
  }, [key, snapshot, valid, dir]);
  const available = previous && works.some((w) => w.ID === previous.work) ? previous : null;
  return { previous: available, groups, setGroups, dismissed, hide: () => dismiss(true) };
}
