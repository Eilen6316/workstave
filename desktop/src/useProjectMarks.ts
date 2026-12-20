import { useState } from 'react';
import type { Work } from './types';

type Kind = 'favorites' | 'pins';
type Marks = Record<Kind, string[]>;

function read(key: string): Marks {
  try {
    const data = JSON.parse(localStorage.getItem(key) || 'null');
    const ids = (value: unknown) =>
      Array.isArray(value) ? value.filter((v) => typeof v === 'string') : [];
    return { favorites: ids(data?.favorites), pins: ids(data?.pins) };
  } catch {
    return { favorites: [], pins: [] };
  }
}

export function useProjectMarks(dir: string, projects: Work[]) {
  const key = 'workstave.projects.' + JSON.stringify(dir);
  const [settings, set] = useState(() => read(key));
  const [error, setError] = useState(false);
  function toggle(kind: Kind, id: string) {
    const old = settings[kind];
    const next = { ...settings, [kind]: old.includes(id) ? old.filter((v) => v !== id) : [id, ...old] };
    set(next);
    try {
      localStorage.setItem(key, JSON.stringify(next));
      setError(false);
    } catch {
      setError(true);
    }
  }
  const pins = new Map(settings.pins.map((id, i) => [id, i]));
  const favorites = new Set(settings.favorites);
  const rank = (w: Work) => pins.get(w.ID) ?? pins.size + Number(!favorites.has(w.ID));
  const works = [...projects].sort((a, b) => rank(a) - rank(b));
  const tiles = works.slice(0, Math.max(4, works.filter((w) => pins.has(w.ID)).length));
  return { works, tiles, pins, favorites, toggle, error };
}
