import { createContext, type RefObject, useLayoutEffect, useRef, useState, type ReactNode } from 'react';

export const Viewport = createContext<RefObject<HTMLDivElement | null> | null>(null);

interface ReadingPosition {
  top: number;
  seen: number;
}

const positions = new Map<string, ReadingPosition>();

export function Transcript({
  room,
  count,
  label,
  earlier,
  earlierLabel,
  children,
}: {
  room: string;
  count: number;
  label: string;
  earlier?: () => Promise<void>;
  earlierLabel: string;
  children: ReactNode;
}) {
  const [ready, setReady] = useState(false);
  useLayoutEffect(() => setReady(true), []);
  const viewport = useRef<HTMLDivElement>(null);
  const content = useRef<HTMLDivElement>(null);
  const [reading, setReading] = useState(() => positions.get(room));
  const following = useRef(!reading);
  const initialized = useRef(false);

  const [loading, setLoading] = useState(false);
  const prepend = useRef<{ height: number; top: number; count: number } | null>(null);
  async function loadOlder() {
    const node = viewport.current;
    if (!node || !earlier || loading) return;
    setLoading(true);
    prepend.current = { height: node.scrollHeight, top: node.scrollTop, count };
    try {
      await earlier();
    } finally {
      setLoading(false);
    }
  }

  useLayoutEffect(() => {
    const saved = prepend.current;
    const node = viewport.current;
    if (!node || !saved || loading) return;
    prepend.current = null;
    if (count <= saved.count) return;
    following.current = false;
    node.scrollTop = saved.top + node.scrollHeight - saved.height;
    const next = { top: node.scrollTop, seen: (reading?.seen ?? saved.count) + count - saved.count };
    positions.set(room, next);
    setReading(next);
  }, [count, loading, room, reading]);

  function latest() {
    following.current = true;
    positions.delete(room);
    setReading(undefined);
    const node = viewport.current;
    if (node) node.scrollTop = node.scrollHeight;
  }

  useLayoutEffect(() => {
    if (!ready || !count || initialized.current) return;
    initialized.current = true;
    const node = viewport.current!;
    if (reading) node.scrollTop = reading.top;
    else latest();
  }, [ready, count, reading]);

  useLayoutEffect(() => {
    const node = viewport.current!;
    const observer = new ResizeObserver(() => {
      if (following.current && initialized.current) node.scrollTop = node.scrollHeight;
    });
    observer.observe(content.current!, { box: 'border-box' });
    observer.observe(node);
    return () => observer.disconnect();
  }, []);

  return (
    <>
      <div
        className="nx-transcript"
        ref={viewport}
        onScroll={(event) => {
          if (!initialized.current) return;
          const node = event.currentTarget;
          if (node.scrollHeight - node.clientHeight - node.scrollTop < 36) {
            if (!following.current) latest();
            return;
          }
          following.current = false;
          const previous = positions.get(room);
          const next = { top: node.scrollTop, seen: previous?.seen ?? count };
          positions.set(room, next);
          if (!previous) setReading(next);
        }}
      >
        <div className="nx-transcript-inner" ref={content}>
          {earlier && (
            <button
              className="btn btn-sm history-more"
              aria-busy={loading}
              disabled={loading}
              onClick={() => void loadOlder()}
            >
              {earlierLabel}
            </button>
          )}
          <Viewport.Provider value={viewport}>{ready && children}</Viewport.Provider>
        </div>
      </div>
      {ready && reading && count > 0 && (
        <button type="button" className="nx-jump btn" onClick={latest}>
          ↓ {label}
          {count > reading.seen && ' · +' + (count - reading.seen)}
        </button>
      )}
    </>
  );
}
