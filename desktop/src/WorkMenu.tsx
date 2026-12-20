import { useState } from 'react';
import { HarnessIcon } from './HarnessSelect';
import { ArchiveIcon, ChevronDownIcon, PlusIcon, TrashIcon } from './icons';
import type { Messages } from './i18n';
import type { Work } from './types';

export interface WorkMenuProps {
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
  const [showArchivedWorks, setShowArchivedWorks] = useState(false);
  return (
    <div className="im-popover work-switcher-menu">
      <div className="im-popover-header">{t.works}</div>
      {works.length === 0 && <div className="im-popover-empty">{t.noWorksSidebar}</div>}
      {works.map((w) => (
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

      {archivedWorks.length > 0 && (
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
