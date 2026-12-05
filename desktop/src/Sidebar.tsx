import { useEffect, useRef, useState } from 'react';
import { HarnessIcon } from './HarnessSelect';
import { displayConversationName, formatHarnessName, type Messages } from './i18n';
import { GlobeIcon, LayersIcon, PlusIcon, RefreshIcon } from './icons';
import type { Conversation, HarnessInfo, Work, WorkTopology } from './types';

interface SidebarProps {
  t: Messages;
  connected: boolean;
  startingDaemon: boolean;
  works: Work[];
  archivedWorks: Work[];
  selectedWork: Work | null;
  harnesses: HarnessInfo[];
  conversations: Conversation[];
  archivedConversations: Conversation[];
  selectedConvID: string;
  mainView: 'chat' | 'topology';
  topology: WorkTopology | null;
  onSelectWork: (workID: string) => void;
  onOpenNewWorkModal: () => void;
  onArchiveWork: (workID: string, archived: boolean) => Promise<void>;
  onRequestDeleteWork: (work: Work) => void;
  onCreateConversation: () => Promise<void>;
  onSelectConversation: (convID: string) => void;
  onRenameConversation: (convID: string, title: string) => Promise<void>;
  onArchiveConversation: (convID: string, archived: boolean) => Promise<void>;
  onRequestDeleteConversation: (conv: Conversation) => void;
  onOpenTopology: () => void;
  onRefresh: () => void;
  onToggleLocale: () => void;
}

function DotsIcon() {
  return (
    <svg width="15" height="15" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
      <circle cx="5" cy="12" r="1.8" />
      <circle cx="12" cy="12" r="1.8" />
      <circle cx="19" cy="12" r="1.8" />
    </svg>
  );
}

export function Sidebar({
  t,
  connected,
  startingDaemon,
  works,
  archivedWorks,
  selectedWork,
  harnesses,
  conversations,
  archivedConversations,
  selectedConvID,
  mainView,
  topology,
  onSelectWork,
  onOpenNewWorkModal,
  onArchiveWork,
  onRequestDeleteWork,
  onCreateConversation,
  onSelectConversation,
  onRenameConversation,
  onArchiveConversation,
  onRequestDeleteConversation,
  onOpenTopology,
  onRefresh,
  onToggleLocale,
}: SidebarProps) {
  const [workMenuOpen, setWorkMenuOpen] = useState(false);
  const [showArchivedWorks, setShowArchivedWorks] = useState(false);
  const [showArchivedConvs, setShowArchivedConvs] = useState(false);
  const [openConvMenuID, setOpenConvMenuID] = useState('');
  const [renamingConvID, setRenamingConvID] = useState('');
  const [renameText, setRenameText] = useState('');

  const switcherRef = useRef<HTMLDivElement | null>(null);
  const convListRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!workMenuOpen && !openConvMenuID) return;
    const onDown = (e: MouseEvent) => {
      if (workMenuOpen && switcherRef.current && !switcherRef.current.contains(e.target as Node)) {
        setWorkMenuOpen(false);
      }
      if (openConvMenuID && convListRef.current && !convListRef.current.contains(e.target as Node)) {
        setOpenConvMenuID('');
      }
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setWorkMenuOpen(false);
        setOpenConvMenuID('');
        setRenamingConvID('');
      }
    };
    document.addEventListener('mousedown', onDown);
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('mousedown', onDown);
      document.removeEventListener('keydown', onKey);
    };
  }, [workMenuOpen, openConvMenuID]);

  const activeWorkModel =
    selectedWork?.MainModel ||
    harnesses.find((h) => h.id === selectedWork?.MainHarness)?.default_model ||
    '';

  async function commitRename(convID: string) {
    const trimmed = renameText.trim();
    setRenamingConvID('');
    if (trimmed) {
      await onRenameConversation(convID, trimmed);
    }
  }

  return (
    <aside className="sidebar" aria-label={t.works}>
      {/* Top: Brand / Work Switcher */}
      <div className="sidebar-top" ref={switcherRef}>
        {connected && selectedWork ? (
          <button
            type="button"
            className="work-switcher"
            aria-haspopup="listbox"
            aria-expanded={workMenuOpen}
            title={t.switchWork}
            onClick={() => setWorkMenuOpen((v) => !v)}
          >
            <div className="work-switcher-main">
              <HarnessIcon harness={selectedWork.MainHarness} size={17} />
              <div className="work-switcher-text">
                <span className="work-switcher-name">{selectedWork.ID}</span>
                <span className="work-switcher-sub">
                  {formatHarnessName(selectedWork.MainHarness)}
                  {activeWorkModel ? ` · ${activeWorkModel}` : ''}
                </span>
              </div>
            </div>
            <svg
              className={`select-chevron ${workMenuOpen ? 'open' : ''}`}
              width="14"
              height="14"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth="1.8"
              strokeLinecap="round"
              strokeLinejoin="round"
              aria-hidden="true"
            >
              <path d="M6 9l6 6 6-6" />
            </svg>
          </button>
        ) : (
          <div className="brand-header">
            <span className="brand-title">{t.appName}</span>
            {connected && (
              <div className="row-head" style={{ gap: 2 }}>
                {archivedWorks.length > 0 && (
                  <button
                    type="button"
                    className="btn-ghost"
                    style={{ fontSize: 12, padding: '3px 7px' }}
                    onClick={() => setWorkMenuOpen((v) => !v)}
                  >
                    {t.archivedLabel(archivedWorks.length)}
                  </button>
                )}
                <button
                  type="button"
                  className="btn-icon"
                  title={t.newWork}
                  aria-label={t.newWork}
                  onClick={onOpenNewWorkModal}
                >
                  <PlusIcon />
                </button>
              </div>
            )}
          </div>
        )}

        {workMenuOpen && connected && (
          <div className="work-menu" role="listbox">
            <div className="work-menu-label">{t.works}</div>
            {works.map((w) => {
              const active = w.ID === selectedWork?.ID;
              return (
                <div key={w.ID} className={`work-menu-row ${active ? 'active' : ''}`}>
                  <button
                    type="button"
                    role="option"
                    aria-selected={active}
                    className="work-menu-select"
                    onClick={() => {
                      onSelectWork(w.ID);
                      setWorkMenuOpen(false);
                    }}
                  >
                    <HarnessIcon harness={w.MainHarness} size={15} />
                    <span className="custom-option-text">
                      <span className="ellipsis">{w.ID}</span>
                      <span className="meta-text" style={{ fontSize: 11 }}>
                        {formatHarnessName(w.MainHarness)} · {t.revisionPrefix}
                        {w.Revision}
                      </span>
                    </span>
                  </button>
                  <div className="work-row-actions">
                    <button
                      type="button"
                      className="mini-action-btn"
                      title={t.archive}
                      onClick={(e) => {
                        e.stopPropagation();
                        setWorkMenuOpen(false);
                        void onArchiveWork(w.ID, true);
                      }}
                    >
                      {t.archive}
                    </button>
                    <button
                      type="button"
                      className="mini-action-btn danger"
                      title={t.deleteItem}
                      onClick={(e) => {
                        e.stopPropagation();
                        setWorkMenuOpen(false);
                        onRequestDeleteWork(w);
                      }}
                    >
                      ×
                    </button>
                  </div>
                </div>
              );
            })}

            {archivedWorks.length > 0 && (
              <>
                <div className="menu-divider" />
                <button
                  type="button"
                  className="archived-toggle-btn"
                  onClick={() => setShowArchivedWorks((v) => !v)}
                >
                  <span>{t.archivedLabel(archivedWorks.length)}</span>
                  <span>{showArchivedWorks ? '▾' : '▸'}</span>
                </button>
                {showArchivedWorks &&
                  archivedWorks.map((w) => (
                    <div key={w.ID} className="work-menu-row archived">
                      <div className="work-menu-select" style={{ cursor: 'default' }}>
                        <HarnessIcon harness={w.MainHarness} size={14} />
                        <span className="ellipsis meta-text">{w.ID}</span>
                      </div>
                      <div className="work-row-actions always">
                        <button
                          type="button"
                          className="mini-action-btn"
                          onClick={() => {
                            setWorkMenuOpen(false);
                            void onArchiveWork(w.ID, false);
                          }}
                        >
                          {t.unarchive}
                        </button>
                        <button
                          type="button"
                          className="mini-action-btn danger"
                          title={t.deleteItem}
                          onClick={() => {
                            setWorkMenuOpen(false);
                            onRequestDeleteWork(w);
                          }}
                        >
                          ×
                        </button>
                      </div>
                    </div>
                  ))}
              </>
            )}

            <div className="menu-divider" />
            <button
              type="button"
              className="custom-select-option"
              onClick={() => {
                setWorkMenuOpen(false);
                onOpenNewWorkModal();
              }}
            >
              <PlusIcon />
              <span>{t.newWork}</span>
            </button>
          </div>
        )}
      </div>

      {/* Primary Action: 1-click + New Chat */}
      {connected && selectedWork && (
        <div className="sidebar-action">
          <button
            type="button"
            className="new-chat-btn"
            onClick={() => void onCreateConversation()}
          >
            <PlusIcon />
            <span>{t.newConversation}</span>
          </button>
        </div>
      )}

      {/* Middle Scrollable Navigation */}
      <div className="sidebar-scroll" ref={convListRef}>
        {connected && selectedWork && (
          <>
            <div className="nav-section">
              <div className="nav-header">
                <span className="section-label">{t.conversations}</span>
              </div>
              {conversations.length === 0 && (
                <div className="meta-text" style={{ padding: '4px 10px' }}>
                  {t.noConversations}
                </div>
              )}
              {conversations.map((c) => {
                const active = c.ID === selectedConvID && mainView === 'chat';
                const label = displayConversationName(
                  selectedWork.ID,
                  c.ID,
                  c.Title,
                  t.defaultConversationName
                );
                const isRenaming = renamingConvID === c.ID;
                const menuOpen = openConvMenuID === c.ID;

                if (isRenaming) {
                  return (
                    <form
                      key={c.ID}
                      className="conv-rename-form"
                      onSubmit={(e) => {
                        e.preventDefault();
                        void commitRename(c.ID);
                      }}
                    >
                      <input
                        className="input"
                        style={{ padding: '5px 8px', fontSize: 13 }}
                        value={renameText}
                        onChange={(e) => setRenameText(e.target.value)}
                        onBlur={() => void commitRename(c.ID)}
                        autoFocus
                      />
                    </form>
                  );
                }

                return (
                  <div key={c.ID} className={`nav-row ${active ? 'active' : ''} ${menuOpen ? 'menu-open' : ''}`}>
                    <button
                      type="button"
                      className="nav-row-btn"
                      onClick={() => onSelectConversation(c.ID)}
                    >
                      <span className="nav-item-title">{label}</span>
                    </button>
                    <button
                      type="button"
                      className="nav-more-btn"
                      title={t.moreActions}
                      aria-label={t.moreActions}
                      onClick={(e) => {
                        e.stopPropagation();
                        setOpenConvMenuID(menuOpen ? '' : c.ID);
                      }}
                    >
                      <DotsIcon />
                    </button>

                    {menuOpen && (
                      <div className="row-popover" role="menu">
                        <button
                          type="button"
                          role="menuitem"
                          className="custom-select-option"
                          onClick={() => {
                            setOpenConvMenuID('');
                            setRenamingConvID(c.ID);
                            setRenameText(label);
                          }}
                        >
                          {t.rename}
                        </button>
                        <button
                          type="button"
                          role="menuitem"
                          className="custom-select-option"
                          onClick={() => {
                            setOpenConvMenuID('');
                            void onArchiveConversation(c.ID, true);
                          }}
                        >
                          {t.archive}
                        </button>
                        <div className="menu-divider" />
                        <button
                          type="button"
                          role="menuitem"
                          className="custom-select-option danger-text"
                          onClick={() => {
                            setOpenConvMenuID('');
                            onRequestDeleteConversation(c);
                          }}
                        >
                          {t.deleteItem}
                        </button>
                      </div>
                    )}
                  </div>
                );
              })}

              {archivedConversations.length > 0 && (
                <div style={{ marginTop: 6 }}>
                  <button
                    type="button"
                    className="archived-toggle-btn"
                    onClick={() => setShowArchivedConvs((v) => !v)}
                  >
                    <span>{t.archivedLabel(archivedConversations.length)}</span>
                    <span>{showArchivedConvs ? '▾' : '▸'}</span>
                  </button>
                  {showArchivedConvs &&
                    archivedConversations.map((c) => {
                      const label = displayConversationName(
                        selectedWork.ID,
                        c.ID,
                        c.Title,
                        t.defaultConversationName
                      );
                      return (
                        <div key={c.ID} className="archived-conv-row">
                          <span className="ellipsis meta-text" title={label}>
                            {label}
                          </span>
                          <div className="work-row-actions always">
                            <button
                              type="button"
                              className="mini-action-btn"
                              onClick={() => void onArchiveConversation(c.ID, false)}
                            >
                              {t.unarchive}
                            </button>
                            <button
                              type="button"
                              className="mini-action-btn danger"
                              title={t.deleteItem}
                              onClick={() => onRequestDeleteConversation(c)}
                            >
                              ×
                            </button>
                          </div>
                        </div>
                      );
                    })}
                </div>
              )}
            </div>

            <div className="nav-section" style={{ marginTop: 12 }}>
              <div className="nav-header">
                <span className="section-label">{t.viewTopology}</span>
              </div>
              <button
                type="button"
                className={`nav-item ${mainView === 'topology' ? 'active' : ''}`}
                onClick={onOpenTopology}
              >
                <span className="nav-item-title harness-inline">
                  <LayersIcon />
                  <span>{t.topoTitle}</span>
                </span>
                {topology && (
                  <span className="nav-item-meta">
                    {topology.conversations.length} · 1 Main · {topology.workers.length} Worker
                  </span>
                )}
              </button>
            </div>
          </>
        )}
      </div>

      {/* Bottom Utility Footer */}
      <div className="sidebar-footer">
        <span
          className="conn-indicator"
          title={connected ? t.daemonConnected : t.daemonDisconnected}
        >
          <span className={`dot ${connected ? 'ok' : startingDaemon ? 'warn pulse' : 'err'}`} />
          <span>{connected ? t.daemonConnected : t.daemonDisconnected}</span>
        </span>
        <div className="sidebar-footer-actions">
          <button
            type="button"
            className="btn-icon"
            title={t.refresh}
            aria-label={t.refresh}
            onClick={onRefresh}
          >
            <RefreshIcon />
          </button>
          <button
            type="button"
            className="btn-ghost lang-btn"
            title="Switch language / 切换语言"
            onClick={onToggleLocale}
          >
            <GlobeIcon />
            <span>{t.langToggle}</span>
          </button>
        </div>
      </div>
    </aside>
  );
}
