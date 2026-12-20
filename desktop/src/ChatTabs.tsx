import { useEffect, useRef } from 'react';
import type { Conversation } from './types';
import { displayConversationName, type Messages } from './i18n';
import { XIcon } from './icons';

export function ChatTabs({
  groups,
  setGroups,
  work,
  chat,
  conversations,
  visible,
  select,
  t,
  draft,
  unread,
}: {
  groups: Map<string, string[]>;
  setGroups: React.Dispatch<React.SetStateAction<Map<string, string[]>>>;
  work: string;
  chat: string;
  conversations: Conversation[];
  visible: boolean;
  select: (id: string) => void;
  t: Messages;
  draft: (id: string) => boolean;
  unread: Record<string, number>;
}) {
  const bar = useRef<HTMLDivElement>(null);
  const index = new Map(conversations.filter((c) => c.WorkID === work).map((c) => [c.ID, c]));
  const ids = (groups.get(work) || []).filter((id) => index.has(id));
  const valid = index.has(chat);
  useEffect(() => {
    if (!visible || !valid) return;
    setGroups((prev) => {
      const group = prev.get(work) || [];
      if (group.includes(chat)) return prev;
      return new Map(prev).set(work, [...group, chat]);
    });
  }, [work, chat, visible, valid]);
  useEffect(() => {
    bar.current
      ?.querySelector('[aria-current]')
      ?.scrollIntoView({ inline: 'nearest', block: 'nearest' });
  }, [chat, work, visible, ids.length]);
  if (!visible || ids.length < 2) return null;
  function close(id: string) {
    const rest = ids.filter((item) => item !== id);
    setGroups((prev) => new Map(prev).set(work, rest));
    if (id === chat) select(rest[Math.min(ids.indexOf(id), rest.length - 1)]);
  }
  return (
    <div ref={bar} className="chat-tabs" role="group" aria-label={t.openChats}>
      {ids.map((id, i) => {
        const title = displayConversationName(work, id, index.get(id)?.Title, t.defaultConversationName);
        return (
          <div key={id} className={id === chat ? 'current' : ''}>
            <button
              type="button"
              title={title}
              aria-current={id === chat ? 'page' : undefined}
              onClick={() => select(id)}
              onKeyDown={(event) => {
                if (event.key === 'Delete') {
                  event.preventDefault();
                  close(id);
                  return;
                }
                if (!['ArrowLeft', 'ArrowRight'].includes(event.key)) return;
                event.preventDefault();
                const next = (i + (event.key === 'ArrowLeft' ? -1 : 1) + ids.length) % ids.length;
                select(ids[next]);
                bar.current?.querySelectorAll<HTMLButtonElement>('button:first-child')[next]?.focus();
              }}
            >
              {draft(id) ? t.draft + ' · ' : ''}
              {title}
              {unread[id] ? ' · ' + unread[id] : ''}
            </button>
            <button type="button" aria-label={t.closeTab + ' ' + title} onClick={() => close(id)}>
              <XIcon size={12} />
            </button>
          </div>
        );
      })}
    </div>
  );
}
