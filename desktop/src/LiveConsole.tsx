import { ResizeHandle } from './ResizeHandle';
import { useEffect, useRef, useState } from 'react';
import { HarnessIcon } from './HarnessSelect';
import { formatHarnessName, type Messages } from './i18n';
import type { LiveEvent, Task } from './types';

interface LiveConsoleProps {
  t: Messages;
  entries: LiveEvent[];
  runningTasks: Task[];
  onCancelTask: (taskID: string) => Promise<void>;
  onClear: () => void;
  onClose: () => void;
}

function formatTime(ms?: number): string {
  if (!ms) return '';
  const d = new Date(ms);
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

export function LiveConsole({
  t,
  entries,
  runningTasks,
  onCancelTask,
  onClear,
  onClose,
}: LiveConsoleProps) {
  const [filter, setFilter] = useState<string>('all');
  const endRef = useRef<HTMLDivElement | null>(null);

  const filtered = entries.filter((e) => {
    if (filter === 'all') return true;
    if (filter === 'main') return e.role === 'main';
    return e.harness === filter;
  });

  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: 'auto' });
  }, [filtered.length]);

  const seenHarnesses = Array.from(
    new Set(entries.map((e) => e.harness).filter((h): h is string => !!h))
  );

  return (
    <section className="console-drawer" aria-label={t.consoleTitle}>
      <ResizeHandle panel="console" label={t.consoleTitle + ' · ' + t.resize} />
      <div className="console-head">
        <div className="console-tabs">
          <span className="console-title-label">{t.consoleTitle}</span>
          <button
            type="button"
            className={`console-filter ${filter === 'all' ? 'active' : ''}`}
            onClick={() => setFilter('all')}
          >
            {t.consoleAll} ({entries.length})
          </button>
          <button
            type="button"
            className={`console-filter ${filter === 'main' ? 'active' : ''}`}
            onClick={() => setFilter('main')}
          >
            {t.roleMain}
          </button>
          {seenHarnesses.map((h) => (
            <button
              key={h}
              type="button"
              className={`console-filter ${filter === h ? 'active' : ''}`}
              onClick={() => setFilter(h)}
            >
              <HarnessIcon harness={h} size={13} />
              <span>{formatHarnessName(h)}</span>
            </button>
          ))}
        </div>

        <div className="console-actions">
          {runningTasks.map((tk) => (
            <button
              key={tk.id}
              type="button"
              className="console-stop-btn"
              onClick={() => void onCancelTask(tk.id)}
            >
              <span className="dot warn pulse" />
              <span>
                {formatHarnessName(tk.harness)}: {t.cancelTask}
              </span>
            </button>
          ))}
          <button type="button" className="console-head-btn" onClick={onClear}>
            {t.consoleClear}
          </button>
          <button
            type="button"
            className="console-head-btn"
            aria-label={t.close}
            onClick={onClose}
          >
            ✕
          </button>
        </div>
      </div>

      <div className="console-body">
        {filtered.length === 0 ? (
          <div className="console-empty">{t.consoleEmpty}</div>
        ) : (
          filtered.map((evt, idx) => (
            <div key={evt.seq || `${evt.timestamp}-${idx}`} className={`console-line kind-${evt.kind || 'status'}`}>
              <div className="console-line-head">
                <span className="console-time">{formatTime(evt.timestamp)}</span>
                <span className={`console-tag ${evt.role === 'worker' ? 'worker' : 'main'}`}>
                  {evt.role === 'worker' ? 'WORKER' : 'MAIN'}
                  {evt.harness ? ` · ${formatHarnessName(evt.harness)}` : ''}
                </span>
                {evt.task_title && <span className="console-task">{evt.task_title}</span>}
                {evt.summary && <span className="console-summary">{evt.summary}</span>}
              </div>
              {evt.detail && <pre className="console-detail">{evt.detail}</pre>}
            </div>
          ))
        )}
        <div ref={endRef} />
      </div>
    </section>
  );
}
