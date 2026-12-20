import { useProjectMarks } from './useProjectMarks';
import { ResizeHandle } from './ResizeHandle';
import { QuickResults } from './QuickResults';
import { useEffect, useRef, useState } from 'react';
import { WorkMenu, folderBase, type WorkMenuProps } from './WorkMenu';
import { displayConversationName, formatHarnessName } from './i18n';
import {
  ArchiveIcon,
  ChevronDownIcon,
  EditIcon,
  FolderIcon,
  MoreIcon,
  PlusIcon,
  SearchIcon,
  TrashIcon,
} from './icons';
import type { Conversation, WorkQueueStatus, WorkTopology } from './types';

interface ChatListPaneProps extends Omit<WorkMenuProps, 'onClose' | 'marks'> {
  stateDir: string;
  onSearchMessages: () => void;
  searchRequest: number;
  connected: boolean;
  conversations: Conversation[];
  archivedConversations: Conversation[];
  selectedConvID: string;
  streaming: Set<string>;
  hasDraft: (id: string) => boolean;
  unreadByConv: Record<string, number>;
  status: WorkQueueStatus | null;
  topology: WorkTopology | null;
  onCreateConversation: () => Promise<void>;
  onSelectConversation: (convID: string) => void;
  onRenameConversation: (convID: string, title: string) => Promise<void>;
  onArchiveConversation: (convID: string, archived: boolean) => Promise<void>;
  onRequestDeleteConversation: (conv: Conversation) => void;
}

const AVATAR_TONES = [
  { bg: 'oklch(0.68 0.14 250)', fg: '#ffffff' },
  { bg: 'oklch(0.66 0.14 160)', fg: '#ffffff' },
  { bg: 'oklch(0.72 0.14 55)', fg: '#ffffff' },
  { bg: 'oklch(0.64 0.14 300)', fg: '#ffffff' },
  { bg: 'oklch(0.65 0.13 200)', fg: '#ffffff' },
  { bg: 'oklch(0.68 0.14 15)', fg: '#ffffff' },
];

function avatarToneFor(seed: string) {
  let h = 0;
  for (let i = 0; i < seed.length; i++) {
    h = (h * 31 + seed.charCodeAt(i)) >>> 0;
  }
  return AVATAR_TONES[h % AVATAR_TONES.length];
}

function avatarChar(label: string): string {
  const s = label.trim();
  if (!s) return 'W';
  return Array.from(s)[0].toUpperCase();
}

export function ChatListPane({
  onSearchMessages,
  searchRequest,
  t,
  connected,
  stateDir,
  works: projects,
  archivedWorks,
  selectedWork,
  conversations,
  archivedConversations,
  selectedConvID,
  streaming,
  hasDraft,
  unreadByConv,
  status,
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
}: ChatListPaneProps) {
  const marks = useProjectMarks(stateDir,projects);
  const {works,tiles}=marks;
  const [searchOpen, setSearchOpen] = useState(false);
  const [workMenuOpen, setWorkMenuOpen] = useState(false);
  const [plusMenuOpen, setPlusMenuOpen] = useState(false);
  const [convMenuID, setConvMenuID] = useState('');
  const [renamingConvID, setRenamingConvID] = useState('');
  const [renameDraft, setRenameDraft] = useState('');
  const [chatsCollapsed, setChatsCollapsed] = useState(false);
  const [showArchivedConvs, setShowArchivedConvs] = useState(false);

  const paneRef = useRef<HTMLDivElement | null>(null);
  useEffect(() => {
    if (!searchRequest) return;
    setPlusMenuOpen(false);
    setWorkMenuOpen(false);
    setConvMenuID('');
    setSearchOpen(true);
    paneRef.current?.querySelector<HTMLInputElement>('.list-search-input')?.select();
  }, [searchRequest]);

  const searchButton = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    const onDocClick = (e: MouseEvent) => {
      if (paneRef.current && !paneRef.current.contains(e.target as Node)) {
        setPlusMenuOpen(false);
        setWorkMenuOpen(false);
        setConvMenuID('');
      }
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setPlusMenuOpen(false);
        setWorkMenuOpen(false);
        setConvMenuID('');
        setRenamingConvID('');
        if (searchOpen && !e.isComposing) setSearchOpen(false);
      }
    };
    document.addEventListener('mousedown', onDocClick);
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('mousedown', onDocClick);
      document.removeEventListener('keydown', onKey);
    };
  }, [searchOpen]);

  const msgCountByConv = new Map<string, number>();
  for (const c of topology?.conversations || []) {
    msgCountByConv.set(c.id, c.message_count);
  }



  async function commitRename(convID: string) {
    const trimmed = renameDraft.trim();
    setRenamingConvID('');
    if (!trimmed) return;
    await onRenameConversation(convID, trimmed);
  }

  const workTone = avatarToneFor(selectedWork?.ID || 'workstave');

  return (
    <aside className="im-list-pane" ref={paneRef} aria-label={t.conversations}>
      <ResizeHandle panel="list" label={t.conversations + ' · ' + t.resize} />
      {/* Cumora-style borderless 56px top row: circular Work avatar left, circular ring buttons right */}
      <div className="sidebar-head">
        <div className="sidebar-work-anchor">
          <button
            type="button"
            className="sidebar-self-btn"
            disabled={!connected}
            title={selectedWork ? `${selectedWork.ID} · ${t.switchWork}` : t.works}
            onClick={() => {
              setPlusMenuOpen(false);
              setConvMenuID('');
              setWorkMenuOpen((v) => !v);
            }}
          >
            <span
              className="sidebar-self-avatar"
              style={{ backgroundColor: workTone.bg, color: workTone.fg }}
            >
              {avatarChar(selectedWork?.ID || 'W')}
            </span>
            <span className="sidebar-self-label">
              {selectedWork ? selectedWork.ID : t.noWorksSidebar}
            </span>
            <ChevronDownIcon size={13} className="sidebar-self-chev" />
          </button>

          {workMenuOpen && (
            <WorkMenu
              marks={marks}
              t={t}
              works={works}
              archivedWorks={archivedWorks}
              selectedWork={selectedWork}
              onSelectWork={onSelectWork}
              onOpenNewWorkModal={onOpenNewWorkModal}
              onArchiveWork={onArchiveWork}
              onRequestDeleteWork={onRequestDeleteWork}
              onClose={() => setWorkMenuOpen(false)}
            />
          )}
        </div>

        <div className="sidebar-head-actions">
          <button
            type="button"
            className={`sidebar-ring-btn ${searchOpen ? 'active' : ''}`}
            disabled={!connected}
            title={t.searchPlaceholder}
            aria-label={t.searchPlaceholder}
            ref={searchButton}
            aria-expanded={searchOpen}
            onClick={() => setSearchOpen(v => !v)}
          >
            <SearchIcon size={15} />
          </button>

          <div className="list-plus-wrap">
            <button
              type="button"
              className="sidebar-ring-btn"
              disabled={!connected}
              title={t.newConversation}
              aria-label={t.newConversation}
              onClick={() => {
                setWorkMenuOpen(false);
                setConvMenuID('');
                setPlusMenuOpen((v) => !v);
              }}
            >
              <PlusIcon size={16} />
            </button>

            {plusMenuOpen && (
              <div className="im-popover align-right">
                {selectedWork && (
                  <button
                    type="button"
                    className="im-popover-item"
                    onClick={() => {
                      setPlusMenuOpen(false);
                      void onCreateConversation();
                    }}
                  >
                    <PlusIcon size={15} />
                    <span>{t.newConversation}</span>
                  </button>
                )}
                <button
                  type="button"
                  className="im-popover-item"
                  onClick={() => {
                    setPlusMenuOpen(false);
                    onOpenNewWorkModal();
                  }}
                >
                  <FolderIcon size={15} />
                  <span>{t.newWork}</span>
                </button>
              </div>
            )}
          </div>
        </div>
      </div>

      {/* On-demand Search Pill (hidden at rest for airy Cumora cleanliness) */}
      {searchOpen && <button type="button" className="drawer-link-btn search-all"
        onClick={() => { setSearchOpen(false); onSearchMessages(); }}>{t.messageSearch} ›</button>}
      {searchOpen && (
        <QuickResults
          placeholder={t.searchPlaceholder}
          empty={t.noSearchResults}
          close={() => { setSearchOpen(false); searchButton.current?.focus(); }}
          items={[
            ...conversations.map(c => ({
              id: 'chat-' + c.ID,
              label: displayConversationName(selectedWork?.ID || '', c.ID, c.Title, t.defaultConversationName),
              keywords: c.ID,
              hint: t.conversations,
              run: () => onSelectConversation(c.ID),
            })),
            ...works.map(w => ({
              id: 'work-' + w.ID,
              label: w.ID,
              keywords: w.WorkingDir,
              hint: t.works,
              run: () => onSelectWork(w.ID),
            })),
          ]}
        />
      )}

      {/* Cumora-style Pinned Quick-Switch Circular Tiles when multiple Works exist */}
      {connected && works.length > 1 && (
        <div className="nx-tiles">
          {tiles.map((w) => {
            const tone = avatarToneFor(w.ID);
            const active = selectedWork?.ID === w.ID;
            return (
              <button
                key={w.ID}
                type="button"
                className={`nx-tile ${active ? 'active' : ''}`}
                title={`${w.ID} (${formatHarnessName(w.MainHarness)})`}
                onClick={() => onSelectWork(w.ID)}
              >
                <span className={`nx-tile-face ${active ? 'ring-live' : ''}`}>
                  <span
                    className="nx-tile-avatar"
                    style={{ backgroundColor: tone.bg, color: tone.fg }}
                  >
                    {avatarChar(w.ID)}
                  </span>
                </span>
                <span className="nx-tile-name">{marks.pins.has(w.ID) ? '↑ ' : marks.favorites.has(w.ID) ? '★ ' : ''}{w.ID}</span>
              </button>
            );
          })}
        </div>
      )}

      {/* Borderless Collapsible Conversation List */}
      <div className="chat-list-scroll">
        {!connected ? (
          <div className="list-empty-hint">{t.daemonDisconnected}</div>
        ) : !selectedWork ? (
          <div className="list-empty-hint">
            <p>{t.noWorksSidebar}</p>
            <button type="button" className="btn btn-primary" onClick={onOpenNewWorkModal}>
              <PlusIcon size={15} />
              {t.createWorkButton}
            </button>
          </div>
        ) : (
          <>
            <button
              type="button"
              className="nx-group-toggle"
              data-collapsed={chatsCollapsed ? '' : undefined}
              onClick={() => setChatsCollapsed((v) => !v)}
            >
              <ChevronDownIcon size={12} className="nx-group-chev" />
              <span>{t.conversations}</span>
            </button>

            {!chatsCollapsed &&
              (conversations.length === 0 ? (
                <div className="list-empty-hint">
                  <p>{t.noConversations}</p>
                    <button
                      type="button"
                      className="btn btn-primary btn-sm"
                      onClick={() => void onCreateConversation()}
                    >
                      <PlusIcon size={14} />
                      {t.newConversation}
                    </button>
                </div>
              ) : (
                conversations.map((c) => {
                  const label = displayConversationName(
                    selectedWork.ID,
                    c.ID,
                    c.Title,
                    t.defaultConversationName
                  );
                  const active = c.ID === selectedConvID;
                  const isProcessing = streaming.has(c.ID) ||
                    status?.main_state === 'processing' &&
                    status.active_item?.conversation_id === c.ID;
                  const isQueued =
                    status?.pending_items?.some((item) => item.conversation_id === c.ID) ?? false;
                  const count = msgCountByConv.get(c.ID) ?? 0;
                  const unread = unreadByConv[c.ID] ?? 0;
                  const tone = avatarToneFor(c.ID);
                  const isRenaming = renamingConvID === c.ID;

                  return (
                    <div
                      key={c.ID}
                      className={`chat-row ${active ? 'active' : ''} ${unread > 0 ? 'unread' : ''}`}
                      tabIndex={isRenaming ? -1 : 0}
                      onKeyDown={(event) => {
                        if (isRenaming || event.target !== event.currentTarget) return;
                        if (event.key === 'Enter' || event.key === ' ') {
                          event.preventDefault();
                          onSelectConversation(c.ID);
                        }
                      }}
                      onClick={() => {
                        if (!isRenaming) onSelectConversation(c.ID);
                      }}
                    >
                      <div
                        className={`chat-row-avatar ${isProcessing ? 'ring-live' : ''}`}
                        style={{ backgroundColor: tone.bg, color: tone.fg }}
                      >
                        <span>{avatarChar(label)}</span>
                        {isQueued && !isProcessing && <span className="avatar-dot queued" />}
                      </div>

                      <div className="chat-row-body">
                        <div className="chat-row-top">
                          {isRenaming ? (
                            <input
                              className="chat-rename-input"
                              value={renameDraft}
                              autoFocus
                              onClick={(e) => e.stopPropagation()}
                              onChange={(e) => setRenameDraft(e.target.value)}
                              onBlur={() => void commitRename(c.ID)}
                              onKeyDown={(e) => {
                                if (e.key === 'Enter') {
                                  e.preventDefault();
                                  void commitRename(c.ID);
                                } else if (e.key === 'Escape') {
                                  setRenamingConvID('');
                                }
                              }}
                            />
                          ) : (
                            <span className="chat-row-title">{hasDraft(c.ID) && <span className="draft-badge">{t.draft} · </span>}{label}</span>
                          )}
                          <span className="chat-row-meta mono">
                            {isProcessing
                              ? t.typingIndicator
                              : count > 0
                              ? t.topoMessagesCount(count)
                              : ''}
                          </span>
                        </div>

                        <div className="chat-row-sub-row">
                          <span className="chat-row-sub">
                            {isProcessing
                              ? t.mainProcessing
                              : isQueued
                              ? t.queuedHint
                              : `${formatHarnessName(selectedWork.MainHarness)} · ${
                                  folderBase(selectedWork.WorkingDir) || selectedWork.ID
                                }`}
                          </span>
                          {unread > 0 && (
                            <span className="unread-pill">{unread > 99 ? '99+' : unread}</span>
                          )}
                        </div>
                      </div>

                      {!isRenaming && (
                        <div className="chat-row-more-wrap" onClick={(e) => e.stopPropagation()}>
                          <button
                            type="button"
                            className="chat-row-more"
                            title={t.moreActions}
                            aria-label={t.moreActions}
                            onClick={() => setConvMenuID((prev) => (prev === c.ID ? '' : c.ID))}
                          >
                            <MoreIcon size={15} />
                          </button>

                          {convMenuID === c.ID && (
                            <div className="im-popover align-right">
                              <button
                                type="button"
                                className="im-popover-item"
                                onClick={() => {
                                  setConvMenuID('');
                                  setRenamingConvID(c.ID);
                                  setRenameDraft(label);
                                }}
                              >
                                <EditIcon size={14} />
                                <span>{t.rename}</span>
                              </button>
                              <button
                                type="button"
                                className="im-popover-item"
                                onClick={() => {
                                  setConvMenuID('');
                                  void onArchiveConversation(c.ID, true);
                                }}
                              >
                                <ArchiveIcon size={14} />
                                <span>{t.archive}</span>
                              </button>
                              <button
                                type="button"
                                className="im-popover-item danger"
                                onClick={() => {
                                  setConvMenuID('');
                                  onRequestDeleteConversation(c);
                                }}
                              >
                                <TrashIcon size={14} />
                                <span>{t.deleteItem}</span>
                              </button>
                            </div>
                          )}
                        </div>
                      )}
                    </div>
                  );
                })
              ))}

            {archivedConversations.length > 0 && (
              <div className="archived-drawer">
                <button
                  type="button"
                  className="nx-group-toggle"
                  data-collapsed={!showArchivedConvs ? '' : undefined}
                  onClick={() => setShowArchivedConvs((v) => !v)}
                >
                  <ChevronDownIcon size={12} className="nx-group-chev" />
                  <span>{t.archivedLabel(archivedConversations.length)}</span>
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
                      <div key={c.ID} className="archived-row">
                        <span className="archived-row-name">{label}</span>
                        <div className="archived-row-actions">
                          <button
                            type="button"
                            className="mini-text-btn"
                            onClick={() => void onArchiveConversation(c.ID, false)}
                          >
                            {t.unarchive}
                          </button>
                          <button
                            type="button"
                            className="mini-icon-btn danger"
                            title={t.deleteItem}
                            onClick={() => onRequestDeleteConversation(c)}
                          >
                            <TrashIcon size={13} />
                          </button>
                        </div>
                      </div>
                    );
                  })}
              </div>
            )}
          </>
        )}
      </div>
    </aside>
  );
}
