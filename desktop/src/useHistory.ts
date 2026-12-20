import { useCallback, useEffect, useRef, useState } from 'react';
import type { Message } from './types';

type Page = { messages: Message[]; more: boolean };
const empty: Page = { messages: [], more: false };

function merge(old: Page, items: Message[], more: boolean, before?: string): Page {
  if (before) {
    if (old.messages[0]?.ID !== before) return old;
    return { messages: items.concat(old.messages), more };
  }
  const overlap = more && items.length ? old.messages.findIndex((m) => m.ID === items[0].ID) : -1;
  const previous = new Map(old.messages.slice(-100).map((m) => [m.ID, m]));
  const latest = items.map((item) => {
    const cached = previous.get(item.ID);
    return cached && JSON.stringify(cached) === JSON.stringify(item) ? cached : item;
  });
  if (overlap < 0) return { messages: latest, more };
  return { messages: old.messages.slice(0, overlap).concat(latest), more: old.more };
}

export function useHistory(
  connected: boolean,
  work: string,
  chat: string,
  report: (err: unknown) => void
) {
  const api = window.workstave;
  const cache = useRef(new Map<string, Page>());
  const room = JSON.stringify([work, chat]);
  const current = useRef(room);
  current.current = room;
  const [, render] = useState(0);
  const page = cache.current.get(room) || empty;
  const pending = useRef(new Map<string, Promise<void>>());
  const dirty = useRef(new Set<string>());

  // Multiple events in flight require at most one trailing read per room.
  const request = useCallback(
    (id: string, before?: string): Promise<void> => {
      const key = JSON.stringify([work, id]);
      if (!api || !id || key !== current.current) return Promise.resolve();
      const token = JSON.stringify([key, before]);
      const active = pending.current.get(token);
      if (active) {
        if (!before) dirty.current.add(token);
        return active;
      }
      const initial = !before && !cache.current.has(key);
      const run = async () => {
        do {
          dirty.current.delete(token);
          const result = await api.listMessages(id, before);
          if (key !== current.current) break;
          const pages = cache.current;
          const next = merge(pages.get(key) || empty, result.messages || [], !!result.has_more, before);
          pages.delete(key);
          pages.set(key, next);
          if (pages.size > 8) pages.delete(pages.keys().next().value!);
          render((n) => n + 1);
        } while (dirty.current.has(token));
      };
      const promise = run()
        .catch((err) => {
          if (key === current.current) report(err);
        })
        .finally(() => {
          pending.current.delete(token);
          if (initial && key === current.current) render(n => n + 1);
          dirty.current.delete(token);
        });
      pending.current.set(token, promise);
      if (initial) render(n => n + 1);
      return promise;
    },
    [work, api, report]
  );

  useEffect(() => {
    if (connected && chat) void request(chat);
  }, [connected, chat, request]);

  return {
    historyLoading: !cache.current.has(room) && pending.current.has(JSON.stringify([room, undefined])),
    messages: page.messages,
    refreshMessages: request,
    earlier: page.more && page.messages.length ? () => request(chat, page.messages[0].ID) : undefined,
  };
}
