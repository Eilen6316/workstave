import { useLayoutEffect, useRef, useState } from 'react';
import type { Messages } from './i18n';
import type { MessageHit } from './types';

export function MessageSearch({
  t,
  close,
  choose,
}: {
  t: Messages;
  close: () => void;
  choose: (hit: MessageHit) => void;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [query, setQuery] = useState('');
  const [hits, setHits] = useState<MessageHit[]>();
  const [busy, setBusy] = useState(false);
  const [more, setMore] = useState(false);
  const [error, setError] = useState(false);
  const seq = useRef(0);
  useLayoutEffect(() => {
    const el = dialog.current!;
    el.showModal();
    el.querySelector('input')?.focus();
    return () => {
      seq.current++;
      el.close();
    };
  }, []);
  async function search(before?: string) {
    if (!window.workstave || !query.trim() || busy) return;
    const turn = ++seq.current;
    setBusy(true);
    setError(false);
    try {
      const page = await window.workstave.searchMessages(query.trim(), before);
      if (turn !== seq.current) return;
      setHits((old) => (before ? [...(old || []), ...page.hits] : page.hits));
      setMore(page.more);
    } catch {
      if (turn === seq.current) setError(true);
    } finally {
      if (turn === seq.current) setBusy(false);
    }
  }
  return (
    <dialog
      className="command-palette message-search"
      ref={dialog}
      aria-label={t.messageSearch}
      onCancel={close}
    >
      <div className="card-row">
        <strong>{t.messageSearch}</strong>
        <button className="btn btn-sm" onClick={close}>
          {t.close}
        </button>
      </div>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          void search();
        }}
      >
        <input
          className="input"
          aria-label={t.messageSearch}
          value={query}
          maxLength={128}
          onChange={(e) => {
            ++seq.current;
            setQuery(e.target.value);
            setHits(undefined);
            setMore(false);
            setBusy(false);
            setError(false);
          }}
        />
        <button className="btn btn-primary" disabled={busy || !query.trim()}>
          {t.searchMessages}
        </button>
      </form>
      <div className="hit-list" aria-busy={busy}>
        {error && <p role="alert">{t.searchFailed}</p>}
        {busy && <span role="status">…</span>}
        {hits?.length === 0 && <p>{t.noSearchResults}</p>}
        {hits?.map((hit) => {
          const chars = Array.from(hit.Text);
          const end = hit.Offset + Array.from(query.trim()).length;
          return (
            <button type="button" key={hit.ID} onClick={() => choose(hit)}>
              <small>
                {hit.Work} / {hit.Title || hit.Chat} · {hit.Role} · {new Date(hit.Time).toLocaleString()}
              </small>
              <span>
                {chars.slice(0, hit.Offset).join('')}
                <mark>{chars.slice(hit.Offset, end).join('')}</mark>
                {chars.slice(end).join('')}
              </span>
            </button>
          );
        })}
        {more && (
          <button disabled={busy} onClick={() => void search(hits?.at(-1)?.ID)}>
            {t.moreHits}
          </button>
        )}
      </div>
    </dialog>
  );
}
