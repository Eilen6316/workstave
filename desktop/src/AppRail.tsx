import type { Messages } from './i18n';
import {
  ChatIcon,
  FolderIcon,
  GlobeIcon,
  MoonIcon,
  PinNoteIcon,
  RefreshIcon,
  SunIcon,
  TasksIcon,
  TerminalIcon,
  UsersIcon,
} from './icons';

export type NavSection = 'chats' | 'tasks' | 'facts' | 'members' | 'files';

interface AppRailProps {
  commands: React.ReactNode;
  t: Messages;
  connected: boolean;
  startingDaemon: boolean;
  theme: 'light' | 'dark';
  activeNav: NavSection;
  totalUnreadCount: number;
  attentionTaskCount: number;
  confirmedFactCount: number;
  hasRunningTask: boolean;
  consoleOpen: boolean;
  onSelectNav: (nav: NavSection) => void;
  onSetup: () => void;
  onToggleConsole: () => void;
  onToggleTheme: () => void;
  onRefresh: () => void;
  onToggleLocale: () => void;
}

export function AppRail({
  commands,
  t,
  connected,
  startingDaemon,
  theme,
  activeNav,
  totalUnreadCount,
  attentionTaskCount,
  confirmedFactCount,
  hasRunningTask,
  consoleOpen,
  onSelectNav,
  onSetup,
  onToggleConsole,
  onToggleTheme,
  onRefresh,
  onToggleLocale,
}: AppRailProps) {
  return (
    <nav className="im-rail" aria-label={t.appName}>
      <div className="rail-top">
        <button
          type="button"
          className="rail-brand-avatar"
          title={t.setup}
          aria-label={t.setup}
          onClick={onSetup}
        >
          <span>W</span>
          <span
            className={`rail-status-dot ${connected ? 'online' : startingDaemon ? 'busy' : 'offline'}`}
          />
        </button>

        <div className="rail-nav-list">
          <button
            type="button"
            className={`rail-btn ${activeNav === 'chats' ? 'active' : ''}`}
            aria-current={activeNav === 'chats' ? 'page' : undefined}
            title={t.navChats}
            aria-label={t.navChats}
            onClick={() => onSelectNav('chats')}
          >
            <ChatIcon size={20} />
            {totalUnreadCount > 0 && (
              <span className="rail-badge primary">
                {totalUnreadCount > 99 ? '99+' : totalUnreadCount}
              </span>
            )}
          </button>

          <button
            type="button"
            className={`rail-btn ${activeNav === 'tasks' ? 'active' : ''}`}
            aria-current={activeNav === 'tasks' ? 'page' : undefined}
            title={t.navTasks}
            aria-label={t.navTasks}
            onClick={() => onSelectNav('tasks')}
          >
            <TasksIcon size={20} />
            {attentionTaskCount > 0 && (
              <span className="rail-badge danger">
                {attentionTaskCount > 99 ? '99+' : attentionTaskCount}
              </span>
            )}
          </button>

          <button
            type="button"
            className={`rail-btn ${activeNav === 'facts' ? 'active' : ''}`}
            aria-current={activeNav === 'facts' ? 'page' : undefined}
            title={t.navFacts}
            aria-label={t.navFacts}
            onClick={() => onSelectNav('facts')}
          >
            <PinNoteIcon size={20} />
            {confirmedFactCount > 0 && <span className="rail-badge neutral">{confirmedFactCount}</span>}
          </button>

          <button
            type="button"
            className={`rail-btn ${activeNav === 'members' ? 'active' : ''}`}
            aria-current={activeNav === 'members' ? 'page' : undefined}
            title={t.navMembers}
            aria-label={t.navMembers}
            onClick={() => onSelectNav('members')}
          >
            <UsersIcon size={20} />
          </button>
          <button
            type="button"
            className={`rail-btn ${activeNav === 'files' ? 'active' : ''}`}
            aria-current={activeNav === 'files' ? 'page' : undefined}
            title={t.files}
            aria-label={t.files}
            onClick={() => onSelectNav('files')}
          >
            <FolderIcon size={20} />
          </button>
        </div>
      </div>

      <div className="rail-bottom">
        {commands}
        <button
          type="button"
          className={`rail-btn ${consoleOpen ? 'active' : ''}`}
          title={t.consoleShortcut}
          aria-label={t.consoleTitle}
          onClick={onToggleConsole}
        >
          <TerminalIcon size={19} />
          {hasRunningTask && <span className="rail-live-dot" />}
        </button>

        <button
          type="button"
          className="rail-btn"
          title={theme === 'dark' ? 'Light mode' : 'Dark mode'}
          aria-label={theme === 'dark' ? 'Light mode' : 'Dark mode'}
          onClick={onToggleTheme}
        >
          {theme === 'dark' ? <SunIcon size={18} /> : <MoonIcon size={18} />}
        </button>

        <button
          type="button"
          className="rail-btn"
          title={t.refresh}
          aria-label={t.refresh}
          onClick={onRefresh}
        >
          <RefreshIcon size={18} />
        </button>

        <button
          type="button"
          className="rail-btn rail-lang-btn"
          title={t.langToggle}
          aria-label={t.langToggle}
          onClick={onToggleLocale}
        >
          <GlobeIcon size={16} />
          <span>{t.langToggle}</span>
        </button>
      </div>
    </nav>
  );
}
