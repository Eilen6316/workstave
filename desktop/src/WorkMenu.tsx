import type { useProjectMarks } from './useProjectMarks';
import { useState } from 'react';
import { HarnessIcon } from './HarnessSelect';
import { ArchiveIcon, ChevronDownIcon, PlusIcon, TrashIcon } from './icons';
import type { Messages } from './i18n';
import type { Work } from './types';

export interface WorkMenuProps {
  marks: ReturnType<typeof useProjectMarks>;
  t: Messages;
  works: Work[];
  archivedWorks: Work[];
  selectedWork: Work | null;
  onSelectWork: (workID: string) => void;
  onOpenNewWorkModal: () => void;
  onArchiveWork: (workID: string, archived: boolean) => Promise<void>;
  onRequestDeleteWork: (work: Work) => void;
  onClose: () => void;
}
export function folderBase(dir: string): string {
  if (!dir) return '';
  const parts = dir.replace(/\\/g, '/').replace(/\/+$/, '').split('/');
  return parts[parts.length - 1] || dir;
}

export function WorkMenu({
  marks,
  t,
  works,
  archivedWorks,
  selectedWork,
  onSelectWork,
  onOpenNewWorkModal,
  onArchiveWork,
  onRequestDeleteWork,
  onClose,
}: WorkMenuProps) {
  const [favoritesOnly, setFavoritesOnly] = useState(false);
  const visible = favoritesOnly ? works.filter((w) => marks.favorites.has(w.ID)) : works;
  const [showArchivedWorks, setShowArchivedWorks] = useState(false);
  return (
    <div className="im-popover work-switcher-menu">
      <div className="im-popover-header">{t.works}</div>
      <label className="favorite-filter">
        <input
          type="checkbox"
          checked={favoritesOnly}
          onChange={(e) => setFavoritesOnly(e.target.checked)}
        />
        {t.onlyFavorites}
      </label>
      {marks.error && (
        <div className="meta-text" role="status">
          {t.marksError}
        </div>
      )}
      {favoritesOnly && !visible.length && <div className="im-popover-empty">{t.noSearchResults}</div>}
      {works.length === 0 && <div className="im-popover-empty">{t.noWorksSidebar}</div>}
      {visible.map((w) => (
        <div key={w.ID} className={`work-menu-row ${selectedWork?.ID === w.ID ? 'active' : ''}`}>
          <button
            type="button"
            className="work-menu-main"
            onClick={() => {
              onSelectWork(w.ID);
              onClose();
            }}
          >
            <HarnessIcon harness={w.MainHarness} size={14} />
            <span className="work-menu-info">
              <span className="work-menu-name">{w.ID}</span>
              {w.WorkingDir && <span className="work-menu-dir">{folderBase(w.WorkingDir)}</span>}
            </span>
          </button>
          <button
            className="mini-icon-btn mark-favorite"
            type="button"
            aria-pressed={marks.favorites.has(w.ID)}
            title={marks.favorites.has(w.ID) ? t.unfavorite : t.favorite}
            aria-label={(marks.favorites.has(w.ID) ? t.unfavorite : t.favorite) + ' ' + w.ID}
            onClick={() => marks.toggle('favorites', w.ID)}
          >
            {marks.favorites.has(w.ID) ? '★' : '☆'}
          </button>
          <button
            className="mini-icon-btn mark-pin"
            type="button"
            aria-pressed={marks.pins.has(w.ID)}
            title={marks.pins.has(w.ID) ? t.unpinProject : t.pinProject}
            aria-label={(marks.pins.has(w.ID) ? t.unpinProject : t.pinProject) + ' ' + w.ID}
            onClick={() => marks.toggle('pins', w.ID)}
          >
            ↑
          </button>
          <div className="work-menu-actions">
            <button
              type="button"
              className="mini-icon-btn"
              title={t.archive}
              onClick={() => {
                onClose();
                void onArchiveWork(w.ID, true);
              }}
            >
              <ArchiveIcon size={13} />
            </button>
            <button
              type="button"
              className="mini-icon-btn danger"
              title={t.deleteItem}
              onClick={() => {
                onClose();
                onRequestDeleteWork(w);
              }}
            >
              <TrashIcon size={13} />
            </button>
          </div>
        </div>
      ))}

      {!favoritesOnly && archivedWorks.length > 0 && (
        <div className="im-popover-section">
          <button
            type="button"
            className="im-popover-toggle"
            onClick={() => setShowArchivedWorks((v) => !v)}
          >
            <span>{t.archivedLabel(archivedWorks.length)}</span>
            <ChevronDownIcon size={13} />
          </button>
          {showArchivedWorks &&
            archivedWorks.map((w) => (
              <div key={w.ID} className="work-menu-row archived">
                <span className="work-menu-name">{w.ID}</span>
                <div className="work-menu-actions always-show">
                  <button
                    type="button"
                    className="mini-text-btn"
                    onClick={() => {
                      onClose();
                      void onArchiveWork(w.ID, false);
                    }}
                  >
                    {t.unarchive}
                  </button>
                  <button
                    type="button"
                    className="mini-icon-btn danger"
                    title={t.deleteItem}
                    onClick={() => {
                      onClose();
                      onRequestDeleteWork(w);
                    }}
                  >
                    <TrashIcon size={13} />
                  </button>
                </div>
              </div>
            ))}
        </div>
      )}

      <div className="im-popover-footer">
        <button
          type="button"
          className="im-popover-item accent"
          onClick={() => {
            onClose();
            onOpenNewWorkModal();
          }}
        >
          <PlusIcon size={15} />
          <span>{t.newWork}</span>
        </button>
      </div>
    </div>
  );
}
