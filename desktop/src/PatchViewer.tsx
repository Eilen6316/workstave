import { useMemo, useState } from 'react';
import type { Messages } from './i18n';

type Line = { text: string; left?: number; right?: number; kind: 'add' | 'del' | 'context' | 'hunk' };
function parse(text: string) {
  let left = 0,
    right = 0,
    inHunk = false;
  const lines: Line[] = [];
  for (const value of text.split('\n')) {
    const hit = value.match(/^@@ -(\d+)(?:,\d+)? \+(\d+)/);
    if (hit) {
      left = Number(hit[1]);
      right = Number(hit[2]);
      inHunk = true;
      lines.push({ text: value, kind: 'hunk' });
    } else if (inHunk && value.startsWith('+')) lines.push({ right: right++, kind: 'add', text: value });
    else if (inHunk && value.startsWith('-')) lines.push({ left: left++, kind: 'del', text: value });
    else if (inHunk && value.startsWith(' '))
      lines.push({ left: left++, right: right++, kind: 'context', text: value });
    else if (value) lines.push({ text: value, kind: 'context' });
  }
  return lines;
}

function pair(lines: Line[]) {
  const rows: [Line?, Line?][] = [];
  for (let i = 0; i < lines.length; ) {
    const line = lines[i];
    if (line.kind !== 'del' && line.kind !== 'add') {
      rows.push([line, line]);
      i++;
      continue;
    }
    const minus: Line[] = [],
      plus: Line[] = [];
    while (lines[i]?.kind === 'del') minus.push(lines[i++]);
    while (lines[i]?.kind === 'add') plus.push(lines[i++]);
    for (let j = 0; j < Math.max(minus.length, plus.length); j++) rows.push([minus[j], plus[j]]);
  }
  return rows;
}

export function PatchViewer({ patch, t }: { patch: string; t: Messages }) {
  const [split, set] = useState(false);
  const files = useMemo(
    () =>
      patch
        .replace(/\n$/, '')
        .split(/(?=^diff --git )/m)
        .map((part) => {
          const lines = parse(part);
          const header = lines[0]?.text || '';
          const name = header.startsWith('diff --git ') ? header.split(' b/').at(-1) : t.viewDiff;
          return {
            name,
            lines,
            rows: pair(lines),
            adds: lines.filter((l) => l.kind === 'add').length,
            dels: lines.filter((l) => l.kind === 'del').length,
          };
        }),
    [patch, t]
  );
  return (
    <div className="patch-view">
      <div className="seg-group">
        {[false, true].map((v) => (
          <button
            key={String(v)}
            type="button"
            className={'seg-btn ' + (v === split ? 'active' : '')}
            aria-pressed={v === split}
            onClick={() => set(v)}
          >
            {v ? t.splitDiff : t.unified}
          </button>
        ))}
      </div>
      {files.map(({ name, lines, rows, adds, dels }, index) => (
        <details key={index} open={index === 0}>
          <summary>
            {name} <span className="diff-add">+{adds}</span> <span className="diff-del">−{dels}</span>
          </summary>
          <div className="patch-scroll mono" tabIndex={0}>
            {split
              ? rows.map(([a, b], i) => (
                  <div className="patch-pair" key={i}>
                    <div className={'diff-' + a?.kind}>
                      <small>{a?.left}</small>
                      {a?.text}
                    </div>
                    <div className={'diff-' + b?.kind}>
                      <small>{b?.right}</small>
                      {b?.text}
                    </div>
                  </div>
                ))
              : lines.map((line, i) => (
                  <div key={i} className={'diff-' + line.kind}>
                    <small>{line.left}</small>
                    <small>{line.right}</small>
                    {line.text}
                  </div>
                ))}
          </div>
        </details>
      ))}
    </div>
  );
}
