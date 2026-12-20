import { useMemo, useState } from 'react';
import type { Task } from './types';
import type { Messages } from './i18n';

export function focusTask(id: string) {
  const node = document.getElementById('task-' + id);
  node?.focus({ preventScroll: true });
  node?.scrollIntoView({ block: 'center' });
}

// Rank each task after every prerequisite. Leave cycles and missing inputs unranked.
function layout(tasks: Task[]) {
  const index = new Map(tasks.map((task) => [task.id, task]));
  const children = new Map<string, string[]>();
  const degree = new Map<string, number>();
  for (const task of tasks) {
    degree.set(task.id, task.depends_on?.length || 0);
    for (const id of task.depends_on || []) {
      if (!children.has(id)) children.set(id, []);
      children.get(id)!.push(task.id);
    }
  }
  let layer = tasks.filter((task) => !degree.get(task.id));
  const points = new Map<string, { x: number; y: number }>();
  let column = 0,
    height = 0;
  while (layer.length) {
    const next: Task[] = [];
    height = Math.max(height, layer.length * 88);
    layer.forEach((task, i) => {
      points.set(task.id, { x: column * 216, y: i * 88 });
      for (const child of children.get(task.id) || []) {
        degree.set(child, degree.get(child)! - 1);
        if (!degree.get(child)) next.push(index.get(child)!);
      }
    });
    layer = next;
    column++;
  }
  return {
    points,
    index,
    width: column * 216,
    height,
    unresolved: tasks.filter((t) => !points.has(t.id)),
  };
}

export function TaskFlow({ tasks, t }: { tasks: Task[]; t: Messages }) {
  const [open, setOpen] = useState(tasks.length <= 12);
  const graph = useMemo(() => layout(open ? tasks : []), [tasks, open]);
  const { points, index, width, height, unresolved } = graph;
  const describe = (task: Task) =>
    [task.title, ...(task.depends_on || []).map((id) => index.get(id)?.title || id)].join(' ← ');
  return (
    <details
      className="surface-card task-flow"
      open={open}
      onToggle={(e) => setOpen(e.currentTarget.open)}
    >
      <summary>
        {t.flow} · {tasks.length}
      </summary>
      {open && (
        <>
          <div className="flow-scroll">
            <div className="flow-canvas" style={{ width, height }}>
              <svg width={width} height={height} aria-hidden="true">
                {Array.from(points, ([id, end]) =>
                  index.get(id)!.depends_on?.map((parent) => {
                    const start = points.get(parent)!;
                    const x = start.x + 174,
                      y = start.y + 38,
                      b = end.y + 38;
                    return (
                      <path
                        key={JSON.stringify([parent, id])}
                        d={`M${x} ${y} C${x + 22} ${y} ${end.x - 22} ${b} ${end.x - 3} ${b} m-5 -4 l5 4 -5 4`}
                      />
                    );
                  })
                )}
              </svg>
              {Array.from(points, ([id, { x, y }]) => {
                const task = index.get(id)!;
                const label =
                  task.approval_pending && ['pending', 'waiting_deps'].includes(task.state)
                    ? t.awaitingApproval
                    : t.taskState(task.state);
                return (
                  <button
                    key={id}
                    style={{ left: x, top: y }}
                    type="button"
                    data-state={task.state}
                    title={describe(task)}
                    aria-label={describe(task) + ' · ' + label}
                    onClick={() => focusTask(id)}
                  >
                    <strong>{task.title}</strong>
                    <span>{label}</span>
                  </button>
                );
              })}
            </div>
          </div>
          {unresolved.length > 0 && (
            <div className="flow-unresolved">
              <strong>{t.unknownDeps}</strong>
              {unresolved.map((task) => (
                <button
                  type="button"
                  className="drawer-link-btn"
                  key={task.id}
                  onClick={() => focusTask(task.id)}
                >
                  {describe(task)}
                </button>
              ))}
            </div>
          )}
        </>
      )}
    </details>
  );
}
