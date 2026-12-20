import { useState, useEffect } from 'react';
import type { Work } from './types';
import type { Messages } from './i18n';
import { FolderIcon } from './icons';

interface TreeProps {
  work: string;
  t: Messages;
  path: string[];
  select: (path: string[]) => void;
  selected: string;
}
function Directory(props: TreeProps) {
  const { work, t, path, select, selected } = props;
  const [list, setList] = useState<{ name: string; folder: boolean }[] | null>();
  const id = JSON.stringify(path);
  useEffect(() => {
    let live = true;
    if (!window.workstave) return;
    window.workstave
      .inspectProject(work, JSON.parse(id))
      .then((res) => {
        if (live) setList(res && 'entries' in res ? res.entries : null);
      })
      .catch(() => {
        if (live) setList(null);
      });
    return () => {
      live = false;
    };
  }, [work, id]);
  if (!list) return <span className="meta-text">{list === null ? t.fileFail : '…'}</span>;
  if (!list.length) return <span className="meta-text">{t.emptyFolder}</span>;
  return (
    <ul>
      {list.map(({ name, folder }) => {
        const next = [...path, name];
        return (
          <li key={name}>
            {folder ? (
              <Branch {...props} path={next} />
            ) : (
              <button
                type="button"
                aria-pressed={selected === JSON.stringify(next)}
                onClick={() => select(next)}
              >
                {name}
              </button>
            )}
          </li>
        );
      })}
    </ul>
  );
}
function Branch(props: TreeProps) {
  const [open, set] = useState(false);
  return (
    <>
      <button type="button" aria-expanded={open} onClick={() => set(!open)}>
        <FolderIcon size={14} /> {props.path.at(-1)}
      </button>
      {open && <Directory {...props} />}
    </>
  );
}
export function ProjectFiles({ work, t }: { work: Work | null; t: Messages }) {
  const [path, setPath] = useState<string[]>([]);
  const [text, setText] = useState<string | null>();
  const [rev, refresh] = useState(0);
  const id = work?.ID;
  useEffect(() => {
    if (!id || !path.length) return;
    let live = true;
    if (!window.workstave) return;
    window.workstave
      .inspectProject(id, path)
      .then((res) => {
        if (live) setText(res && 'text' in res ? res.text : null);
      })
      .catch(() => {
        if (live) setText(null);
      });
    return () => {
      live = false;
    };
  }, [id, path, rev]);
  return (
    <section className="im-panel-stage">
      <header className="im-chat-header">
        <h1 className="chat-header-title">
          {t.files} · {id}
        </h1>
        <button
          type="button"
          className="btn btn-sm"
          onClick={() => {
            setText(undefined);
            refresh((v) => v + 1);
          }}
        >
          {t.refresh}
        </button>
      </header>
      {!work?.WorkingDir ? (
        <p className="list-empty-hint">{t.noDir}</p>
      ) : (
        <div className="file-layout">
          <div className="file-tree">
            <Directory
              key={rev}
              work={work.ID}
              t={t}
              path={[]}
              selected={JSON.stringify(path)}
              select={(p) => {
                setText(undefined);
                setPath(p);
              }}
            />
          </div>
          <div className="file-preview">
            {!path.length ? (
              <p className="list-empty-hint">{t.pickFile}</p>
            ) : (
              <>
                <strong>{path.join('/')}</strong>
                {text === null ? (
                  <p role="alert">{t.fileFail}</p>
                ) : (
                  <pre className="mono">{text ?? '…'}</pre>
                )}
              </>
            )}
          </div>
        </div>
      )}
    </section>
  );
}
