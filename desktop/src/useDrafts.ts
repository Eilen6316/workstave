import { useEffect, useRef, useState } from 'react';

function draftKey(dir: string, work: string, chat: string) {
  return 'workstave.draft.' + JSON.stringify([dir, work, chat]);
}

function savedDrafts() {
  const drafts = new Map<string, string>();
  try {
    for (const key of Object.keys(localStorage)) {
      if (key.startsWith('workstave.draft.')) drafts.set(key, localStorage.getItem(key) || '');
    }
  } catch {
    // Storage may be disabled. Keep editing in memory.
  }
  return drafts;
}

export function useDrafts(dir: string, work: string, chat: string) {
  const [drafts] = useState(savedDrafts);
  const [, render] = useState(0);
  const [storageError, setStorageError] = useState(false);
  const key = draftKey(dir, work, chat);
  const pending = useRef(new Map<string, number>());
  const prompt = drafts.get(key) || '';

  function flush(id: string) {
    window.clearTimeout(pending.current.get(id));
    pending.current.delete(id);
    try {
      const value = drafts.get(id);
      if (value) localStorage.setItem(id, value);
      else localStorage.removeItem(id);
    } catch {
      setStorageError(true);
    }
  }

  useEffect(() => {
    const save = () => Array.from(pending.current.keys()).forEach(flush);
    window.addEventListener('pagehide', save);
    return () => {
      window.removeEventListener('pagehide', save);
      save();
    };
  }, []);

  function write(id: string, text: string) {
    if (text) drafts.set(id, text);
    else drafts.delete(id);
    window.clearTimeout(pending.current.get(id));
    if (text) pending.current.set(id, window.setTimeout(() => flush(id), 180));
    else flush(id);
    render(n => n + 1);
  }

  // A first send can create a project and then a chat before the message is accepted.
  // Move the draft with it, without clearing edits made while the request was in flight.
  function submission() {
    let source = key;
    return {
      move(project: string, conversation: string) {
        const next = draftKey(dir, project, conversation);
        if (next === source) return;
        const text = drafts.get(source);
        if (text && !drafts.has(next)) {
          write(next, text);
          write(source, '');
        }
        source = next;
      },
      accepted() {
        if (drafts.get(source) === prompt) write(source, '');
      },
    };
  }

  function discard(project: string, conversation?: string) {
    if (conversation) return write(draftKey(dir, project, conversation), '');
    const prefix = draftKey(dir, project, '').slice(0, -3);
    for (const id of drafts.keys()) if (id.startsWith(prefix)) write(id, '');
  }

  return {
    prompt, submission, discard, storageError,
    seedGoal: (project:string,conversation:string,goal:string) => {
      if (!goal) return;
      const id=draftKey(dir,project,conversation);
      write(id,[drafts.get(id),goal].filter(Boolean).join('\n'));
      flush(id);
    },
    setPrompt: (text: string) => write(key, text),
    hasDraft: (id: string) => drafts.has(draftKey(dir, work, id)),
  };
}
