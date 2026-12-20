import { useLayoutEffect, useRef, useState } from 'react';

const ranges = { list: [232, 390], drawer: [266, 424], console: [128, 420] } as const;
export function ResizeHandle({ panel, label }: { panel: keyof typeof ranges; label: string }) {
  const ref = useRef<HTMLDivElement>(null);
  const drag = useRef<{ initial: number; origin: number } | undefined>(undefined);
  const [low, high] = ranges[panel];
  const [value, setValue] = useState<number>(low);
  const vertical = panel !== 'console';
  const sign = panel === 'list' ? 1 : -1;
  const key = 'workstave.size.' + panel;
  const prop = '--preferred-' + panel;
  function resize(size: number | null, save = true) {
    const shell = ref.current?.closest<HTMLElement>('.im-shell');
    if (!shell) return;
    const next = size === null ? null : Math.round(Math.min(high, Math.max(low, size)));
    if (next === null) shell.style.removeProperty(prop);
    else shell.style.setProperty(prop, next + 'px');
    if (save)
      try {
        if (next === null) localStorage.removeItem(key);
        else localStorage.setItem(key, String(next));
      } catch {
        /* Continue in memory. */
      }
  }
  useLayoutEffect(() => {
    const pane = ref.current!.parentElement!;
    const observer = new ResizeObserver(([entry]) => {
      const box = entry.borderBoxSize[0];
      setValue(Math.round(vertical ? box.inlineSize : box.blockSize));
    });
    observer.observe(pane);
    try {
      const saved = localStorage.getItem(key);
      if (saved && Number.isFinite(Number(saved))) resize(Number(saved), false);
    } catch {
      /* Use the default CSS size. */
    }
    return () => observer.disconnect();
  }, [key, vertical]);
  return (
    <div
      className={'resize-handle resize-' + panel}
      ref={ref}
      title={label}
      aria-label={label}
      role="separator"
      tabIndex={0}
      aria-orientation={vertical ? 'vertical' : 'horizontal'}
      aria-valuenow={value}
      aria-valuemin={low}
      aria-valuemax={high}
      onDoubleClick={() => resize(null)}
      onPointerDown={(e) => {
        if (e.button !== 0) return;
        e.preventDefault();
        e.currentTarget.setPointerCapture(e.pointerId);
        drag.current = { initial: value, origin: vertical ? e.clientX : e.clientY };
      }}
      onPointerMove={(e) => {
        const start = drag.current;
        if (start && e.currentTarget.hasPointerCapture(e.pointerId))
          resize(start.initial + sign * ((vertical ? e.clientX : e.clientY) - start.origin), false);
      }}
      onLostPointerCapture={() => {
        if (!drag.current) return;
        drag.current = undefined;
        const pane = ref.current!.parentElement!;
        resize(vertical ? pane.offsetWidth : pane.offsetHeight);
      }}
      onKeyDown={(e) => {
        if (e.key === 'Enter') {
          e.preventDefault();
          resize(null);
          return;
        }
        const delta =
          e.key === (vertical ? 'ArrowLeft' : 'ArrowUp')
            ? -1
            : e.key === (vertical ? 'ArrowRight' : 'ArrowDown')
              ? 1
              : 0;
        if (delta) {
          e.preventDefault();
          const pane = e.currentTarget.parentElement!;
          resize((vertical ? pane.offsetWidth : pane.offsetHeight) + sign * delta * 16);
        }
      }}
    />
  );
}
