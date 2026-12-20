import { useEffect, useState } from 'react';
import type { NavSection } from './AppRail';
import type { WorkTopology } from './types';

export function useUnread(topology: WorkTopology | null, selectedConvID: string, activeNav: NavSection) {
  const [seenCounts, setSeenCounts] = useState<Record<string, number>>(() => {
    try {
      const raw = window.localStorage.getItem('workstave.seenCounts');
      return raw ? (JSON.parse(raw) as Record<string, number>) : {};
    } catch {
      return {};
    }
  });

  useEffect(() => {
    if (!topology) return;
    setSeenCounts((prev) => {
      let changed = false;
      const next = { ...prev };
      for (const c of topology.conversations || []) {
        const isViewing = activeNav === 'chats' && selectedConvID === c.id;
        if (!(c.id in next)) {
          // Initialize existing conversations on first discovery without false unread badges.
          next[c.id] = c.message_count;
          changed = true;
        } else if (isViewing && next[c.id] < c.message_count) {
          next[c.id] = c.message_count;
          changed = true;
        }
      }
      if (!changed) return prev;
      try {
        window.localStorage.setItem('workstave.seenCounts', JSON.stringify(next));
      } catch {
        // ignore storage errors
      }
      return next;
    });
  }, [topology, selectedConvID, activeNav]);

  const unreadByConv: Record<string, number> = {};
  let totalUnreadCount = 0;
  for (const c of topology?.conversations || []) {
    if (activeNav === 'chats' && selectedConvID === c.id) continue;
    const seen = seenCounts[c.id];
    if (typeof seen === 'number' && c.message_count > seen) {
      const delta = c.message_count - seen;
      unreadByConv[c.id] = delta;
      totalUnreadCount += delta;
    }
  }

  return { totalUnreadCount, unreadByConv };
}
