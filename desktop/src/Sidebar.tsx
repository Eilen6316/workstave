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
  selectedWork: Work | null;
  harnesses: HarnessInfo[];
  conversations: Conversation[];
  selectedConvID: string;
  mainView: 'chat' | 'topology';
  topology: WorkTopology | null;
  onSelectWork: (workID: string) => void;
  onOpenNewWorkModal: () => void;
  onCreateConversation: (name: string) => Promise<void>;
  onSelectConversation: (convID: string) => void;
  onOpenTopology: () => void;
  onRefresh: () => void;
  onToggleLocale: () => void;
}

export function Sidebar({
  t,
  connected,
  startingDaemon,
  works,
  selectedWork,
  harnesses,
  conversations,
  selectedConvID,
  mainView,
  topology,
  onSelectWork,
  onOpenNewWorkModal,
  onCreateConversation,
  onSelectConversation,
  onOpenTopology,
  onRefresh,
  onToggleLocale,
}: SidebarProps) {
  const [workMenuOpen, setWorkMenuOpen] = useState(false);
  const [showNewConv, setShowNewConv] = useState(false);
  const [newConvName, setNewConvName] = useState('');
  const switcherRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (!workMenuOpen) return;
    const onDown = (e: MouseEvent) => {
      if (switcherRef.current && !switcherRef.current.contains(e.target as Node)) {
        setWorkMenuOpen(false);
      }
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setWorkMenuOpen(false);
    };
    document.addEventListener('mousedown', onDown);
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('mousedown', onDown);
      document.removeEventListener('keydown', onKey);
    };
  }, [workMenuOpen]);

  const activeWorkModel =
    selectedWork?.MainModel ||
    harnesses.find((h) => h.id === selectedWork?.MainHarness)?.default_model ||
    '';

  return (
    <aside className="sidebar" aria-label={t.works}>
      {/* Top: Brand / Work Switcher (Apple / Claude / Linear style) */}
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
              <button
                type="button"
                className="btn-icon"
                title={t.newWork}
                aria-label={t.newWork}
                onClick={onOpenNewWorkModal}
              >
                <PlusIcon />
              </button>
            )}
          </div>
        )}

        {workMenuOpen && connected && (
          <div className="work-menu" role="listbox">
            <div className="work-menu-label">{t.works}</div>
            {works.map((w) => {
              const active = w.ID === selectedWork?.ID;
              return (
                <button
                  key={w.ID}
                  type="button"
                  role="option"
                  aria-selected={active}
                  className={`custom-select-option ${active ? 'active' : ''}`}
                  onClick={() => {
                    onSelectWork(w.ID);
                    setWorkMenuOpen(false);
                    setShowNewConv(false);
                  }}
                >
                  <HarnessIcon harness={w.MainHarness} size={15} />
                  <span className="custom-option-text">
                    <span>{w.ID}</span>
                    <span className="meta-text" style={{ fontSize: 11 }}>
                      {formatHarnessName(w.MainHarness)} · {t.revisionPrefix}
                      {w.Revision}
                    </span>
                  </span>
                </button>
              );
            })}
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

      {/* Primary Action: + New Conversation (ChatGPT / Claude signature) */}
      {connected && selectedWork && (
        <div className="sidebar-action">
          <button
            type="button"
            className="new-chat-btn"
            onClick={() => setShowNewConv((v) => !v)}
          >
            <PlusIcon />
            <span>{t.newConversation}</span>
          </button>

          {showNewConv && (
            <form
              className="inline-form"
              style={{ marginTop: 8 }}
              onSubmit={(e) => {
                e.preventDefault();
                void onCreateConversation(newConvName).then(() => {
                  setNewConvName('');
                  setShowNewConv(false);
                });
              }}
            >
              <input
                className="input"
                placeholder={t.conversationNamePlaceholder}
                value={newConvName}
                onChange={(e) => setNewConvName(e.target.value)}
                autoFocus
              />
              <div className="chip-row">
                {t.conversationPresets.map((preset) => (
                  <button
                    key={preset}
                    type="button"
                    className="chip"
                    onClick={() =>
                      void onCreateConversation(preset).then(() => {
                        setNewConvName('');
                        setShowNewConv(false);
                      })
                    }
                  >
                    {preset}
                  </button>
                ))}
              </div>
              <div className="actions-row">
                <button type="submit" className="btn btn-primary">
                  {t.create}
                </button>
                <button type="button" className="btn" onClick={() => setShowNewConv(false)}>
                  {t.cancel}
                </button>
              </div>
            </form>
          )}
        </div>
      )}

      {/* Middle Scrollable Navigation */}
      <div className="sidebar-scroll">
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
                return (
                  <button
                    key={c.ID}
                    type="button"
                    className={`nav-item ${active ? 'active' : ''}`}
                    onClick={() => onSelectConversation(c.ID)}
                  >
                    <span className="nav-item-title">
                      {displayConversationName(selectedWork.ID, c.ID)}
                    </span>
                  </button>
                );
              })}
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

      {/* Bottom Utility Footer: Connection + Refresh + Language */}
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
