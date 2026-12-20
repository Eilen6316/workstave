import { useEffect, useId, useRef, useState } from 'react';

export interface QuickItem {
  id: string;
  label: string;
  hint: string;
  keywords?: string;
  run: () => void;
}

export function QuickResults({
  items,
  placeholder,
  empty,
  close,
  showAll = false,
}: {
  items: QuickItem[];
  placeholder: string;
  empty: string;
  close: () => void;
  showAll?: boolean;
}) {
  const [query, setQuery] = useState('');
  const [cursor, setCursor] = useState(0);
  const id = useId();
  const input = useRef<HTMLInputElement>(null);
  const needle = query.trim().toLowerCase();
  const results = items.filter((item) =>
    [item.label, item.keywords].some((value) => value?.toLowerCase().includes(needle))
  );
  const active = Math.max(0, Math.min(cursor, results.length - 1));
  const visible = !!needle || showAll;
  useEffect(() => {
    if (visible) document.getElementById(id + active)?.scrollIntoView({ block: 'nearest' });
  }, [active, visible, query, id]);
  function choose(item: QuickItem) {
    close();
    item.run();
  }
  return (
    <>
      <div className="sidebar-search-row">
        <div className="list-search-box">
          <input
            autoFocus
            ref={input}
            className="list-search-input"
            role="combobox"
            placeholder={placeholder}
            aria-label={placeholder}
            aria-controls={id}
            aria-expanded={visible}
            aria-autocomplete="list"
            aria-activedescendant={visible && results.length ? id + active : undefined}
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
              setCursor(0);
            }}
            onKeyDown={(e) => {
              if (e.nativeEvent.isComposing) return;
              if (e.key === 'Escape') {
                e.preventDefault();
                e.stopPropagation();
                if (query) {
                  setQuery('');
                  setCursor(0);
                } else close();
              } else if (visible && results.length) {
                if (e.key === 'Enter') {
                  e.preventDefault();
                  choose(results[active]);
                }
                if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
                  e.preventDefault();
                  setCursor(
                    (active + (e.key === 'ArrowDown' ? 1 : -1) + results.length) % results.length
                  );
                }
              }
            }}
          />
          {query && (
            <button
              type="button"
              className="list-search-clear"
              aria-label={placeholder + ' ×'}
              onClick={() => {
                setQuery('');
                setCursor(0);
                input.current?.focus();
              }}
            >
              ×
            </button>
          )}
        </div>
      </div>
      {visible && (
        <div className="quick-results" id={id} role="listbox" aria-label={placeholder}>
          {!results.length && (
            <div className="list-empty-hint" role="status">
              {empty}
            </div>
          )}
          {results.map((item, i) => {
            const start = item.label.toLowerCase().indexOf(needle);
            const end = start + needle.length;
            return (
              <div
                role="option"
                key={item.id}
                id={id + i}
                aria-selected={active === i}
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => choose(item)}
              >
                <span>
                  {needle && start >= 0 ? (
                    <>
                      {item.label.slice(0, start)}
                      <mark>{item.label.slice(start, end)}</mark>
                      {item.label.slice(end)}
                    </>
                  ) : (
                    item.label
                  )}
                </span>
                <small>{item.hint}</small>
              </div>
            );
          })}
        </div>
      )}
    </>
  );
}
