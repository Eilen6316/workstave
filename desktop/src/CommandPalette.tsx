import { useEffect, useRef, useState, useLayoutEffect } from 'react';
import type { Messages } from './i18n';
import type { NavSection } from './AppRail';
import { QuickResults, type QuickItem } from './QuickResults';

interface Props {
  t: Messages;
  navigate: (section: NavSection) => void;
  messages?: () => void;
  resume?: () => void;
  search?: () => void;
  create?: () => void;
  setup: () => void;
  toggleConsole: () => void;
  toggleTheme: () => void;
}

function PaletteDialog({ items, t, close }: { items: QuickItem[]; t: Messages; close: () => void }) {
  const ref = useRef<HTMLDialogElement>(null);
  useLayoutEffect(() => {
    const dialog = ref.current!;
    dialog.showModal();
    dialog.querySelector('input')?.focus();
    return () => dialog.close();
  }, []);
  return (
    <dialog
      className="command-palette"
      ref={ref}
      aria-label={t.commands}
      onCancel={close}
      onClick={(e) => {
        if (e.target === e.currentTarget) close();
      }}
    >
      <div className="command-content">
        <QuickResults
          showAll
          items={items}
          close={close}
          placeholder={t.commands}
          empty={t.noSearchResults}
        />
      </div>
    </dialog>
  );
}

export function CommandPalette({
  t,
  navigate,
  messages,
  resume,
  search,
  create,
  setup,
  toggleConsole,
  toggleTheme,
}: Props) {
  const [open, setOpen] = useState(false);
  const mod = navigator.platform.includes('Mac') ? '⌘' : 'Ctrl+';
  const actions: QuickItem[] = [];
  function add(id: string, label: string, run: (() => void) | undefined, key = '') {
    if (run) actions.push({ id, label, keywords: id, hint: key ? mod + key.toUpperCase() : '', run });
  }
  add('messages', t.messageSearch, messages, 'shift+f');
  add('search', t.searchPlaceholder, search, 'f');
  add('new chat', t.newConversation, create, 'n');
  add('chats', t.navChats, () => navigate('chats'), '1');
  add('tasks', t.navTasks, () => navigate('tasks'), '2');
  add('shared', t.navFacts, () => navigate('facts'), '3');
  add('members', t.navMembers, () => navigate('members'), '4');
  add('files', t.files, () => navigate('files'), '5');
  add('console', t.consoleTitle, toggleConsole, '`');
  add('theme', t.toggleTheme, toggleTheme);
  add('resume',t.resume,resume);
  add('setup', t.setup, setup);

  useEffect(() => {
    function keydown(e: KeyboardEvent) {
      if (e.defaultPrevented || e.isComposing || e.altKey || !(e.ctrlKey || e.metaKey))
        return;
      if (document.querySelector('dialog[open]:not(.command-palette), [role="dialog"]')) return;
      const key = (e.shiftKey ? 'shift+' : '') + e.key.toLowerCase();
      if (key === 'k') {
        e.preventDefault();
        if (!e.repeat) setOpen((value) => !value);
        return;
      }
      if (open) return;
      const action = actions.find((item) => item.hint === mod + key.toUpperCase());
      if (!action) return;
      e.preventDefault();
      if (!e.repeat) action.run();
    }
    window.addEventListener('keydown', keydown);
    return () => window.removeEventListener('keydown', keydown);
  });
  return (
    <>
      <button
        type="button"
        className="rail-btn command-launcher"
        title={t.commands + ' (' + mod + 'K)'}
        aria-label={t.commands}
        aria-haspopup="dialog"
        aria-keyshortcuts="Control+k Meta+k"
        onClick={() => setOpen(true)}
      >
        <span aria-hidden="true">⌘</span>
      </button>
      {open && <PaletteDialog items={actions} t={t} close={() => setOpen(false)} />}
    </>
  );
}
