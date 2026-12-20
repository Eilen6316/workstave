import { useState } from 'react';
import { HarnessIcon } from './HarnessSelect';
import {
  formatFactKey,
  formatHarnessName,
  formatTokens,
  formatUSD,
  type Locale,
  type Messages,
} from './i18n';
import { XIcon } from './icons';
import type {
  Task,
  Work,
  WorkEvent,
  WorkFact,
  WorkNotification,
  WorkTopology,
  WorkUsageSummary,
} from './types';

interface ChatInfoDrawerProps {
  locale: Locale;
  t: Messages;
  selectedWork: Work;
  facts: WorkFact[];
  tasks: Task[];
  notifications: WorkNotification[];
  topology: WorkTopology | null;
  usage: WorkUsageSummary | null;
  events: WorkEvent[];
  onClose: () => void;
  onOpenFacts: () => void;
  onOpenTasks: () => void;
  onOpenMembers: () => void;
  onAcceptTask: (taskID: string) => void;
  onApproveTask: (taskID: string, harness: string) => void;
}

export function ChatInfoDrawer({
  locale,
  t,
  selectedWork,
  facts,
  tasks,
  notifications,
  topology,
  usage,
  events,
  onClose,
  onOpenFacts,
  onOpenTasks,
  onOpenMembers,
  onAcceptTask,
  onApproveTask,
}: ChatInfoDrawerProps) {
  const [showEvents, setShowEvents] = useState(false);

  const confirmedFacts = facts.filter((f) => f.Status === 'confirmed');
  const activeTasks = tasks.filter((tk) => tk.state !== 'completed' && tk.state !== 'cancelled');

  return (
    <aside className="im-info-drawer" aria-label={t.chatInfoTitle}>
      <div className="drawer-head">
        <h2>{t.chatInfoTitle}</h2>
        <button
          type="button"
          className="header-icon-btn"
          title={t.closePanel}
          aria-label={t.closePanel}
          onClick={onClose}
        >
          <XIcon size={16} />
        </button>
      </div>

      <div className="drawer-body">
        {/* Members Avatar Grid (Classic WeChat / QQ Group Info Pattern) */}
        <section className="drawer-section">
          <div className="drawer-section-head">
            <span>{t.activeMembers}</span>
            <button type="button" className="drawer-link-btn" onClick={onOpenMembers}>
              {t.navMembers} ›
            </button>
          </div>
          <div className="member-grid">
            <button type="button" className="member-tile" onClick={onOpenMembers}>
              <span className={`im-avatar agent ${selectedWork.MainHarness}`}>
                <HarnessIcon harness={selectedWork.MainHarness} size={18} />
              </span>
              <span className="member-name">{formatHarnessName(selectedWork.MainHarness)}</span>
              <span className="member-role">{t.roleMain}</span>
            </button>

            {(topology?.workers || []).slice(0, 5).map((w) => (
              <button key={w.task_id} type="button" className="member-tile" onClick={onOpenTasks}>
                <span className={`im-avatar agent ${w.harness}`}>
                  <HarnessIcon harness={w.harness} size={18} />
                </span>
                <span className="member-name">{w.title}</span>
                <span className="member-role">{formatHarnessName(w.harness)}</span>
              </button>
            ))}
          </div>
        </section>

        {/* Attention Banner */}
        {notifications.length > 0 && (
          <section className="drawer-section">
            <div className="drawer-section-head">
              <span className="err-text">
                {t.needsAttention} ({notifications.length})
              </span>
            </div>
            <div className="drawer-stack">
              {notifications.map((n, i) => (
                <button
                  key={`${n.kind}-${n.task_id || i}`}
                  type="button"
                  className="drawer-alert-item"
                  onClick={onOpenTasks}
                >
                  <strong>{t.notificationKind(n.kind)}</strong>
                  <span>{n.summary}</span>
                </button>
              ))}
            </div>
          </section>
        )}

        {/* Group Announcement · Shared Consensus */}
        <section className="drawer-section">
          <div className="drawer-section-head">
            <span>
              {t.sharedNoticeTitle} ({confirmedFacts.length})
            </span>
            <button type="button" className="drawer-link-btn" onClick={onOpenFacts}>
              {t.viewAllFacts} ›
            </button>
          </div>
          {confirmedFacts.length === 0 ? (
            <div className="meta-text">{t.noFacts}</div>
          ) : (
            <div className="drawer-stack">
              {confirmedFacts.slice(0, 5).map((f) => (
                <div key={`${f.Kind}/${f.Key}#${f.Revision}`} className="drawer-fact-item">
                  <div className="drawer-fact-top">
                    <span className="drawer-fact-key">{formatFactKey(locale, f.Key)}</span>
                    <span className="im-pill ok">v{f.Revision}</span>
                  </div>
                  <div className="drawer-fact-val">{f.Value}</div>
                </div>
              ))}
            </div>
          )}
        </section>

        {/* Active Tasks Quick View */}
        <section className="drawer-section">
          <div className="drawer-section-head">
            <span>
              {t.tabTasks} ({tasks.length})
            </span>
            <button type="button" className="drawer-link-btn" onClick={onOpenTasks}>
              {t.navTasks} ›
            </button>
          </div>
          {activeTasks.length === 0 ? (
            <div className="meta-text">{t.noTasks}</div>
          ) : (
            <div className="drawer-stack">
              {activeTasks.slice(0, 4).map((tk) => {
                const awaiting =
                  !!tk.approval_pending && (tk.state === 'pending' || tk.state === 'waiting_deps');
                return (
                  <div key={tk.id} className="drawer-task-item">
                    <div className="drawer-fact-top">
                      <span className="drawer-fact-val">{tk.title}</span>
                      <span className="im-pill neutral">
                        {awaiting ? t.awaitingApproval : t.taskState(tk.state)}
                      </span>
                    </div>
                    <div className="drawer-task-foot">
                      <span className="meta-text">{formatHarnessName(tk.harness)}</span>
                      {awaiting && (
                        <button
                          type="button"
                          className="mini-action-btn primary"
                          onClick={() => onApproveTask(tk.id, tk.harness)}
                        >
                          {t.approveAndRun}
                        </button>
                      )}
                      {tk.state === 'pending_acceptance' && !tk.needs_revalidation && (
                        <button
                          type="button"
                          className="mini-action-btn primary"
                          onClick={() => onAcceptTask(tk.id)}
                        >
                          {t.accept}
                        </button>
                      )}
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </section>

        {/* Work Metadata & Token Usage */}
        <section className="drawer-section">
          <div className="drawer-section-head">
            <span>{t.usageTotalTokens}</span>
            {usage && usage.has_cost && usage.cost_usd !== undefined && (
              <span className="mono meta-text">{formatUSD(usage.cost_usd)}</span>
            )}
          </div>
          {!usage || usage.total_runs === 0 ? (
            <div className="meta-text">{t.usageNoData}</div>
          ) : (
            <div className="drawer-usage-box">
              <div className="drawer-usage-total">
                {usage.reported_runs > 0
                  ? `${formatTokens(usage.total_tokens)} tokens`
                  : t.usageUnreported}
              </div>
              <div className="drawer-usage-grid">
                <span>
                  {t.usageInput}: <strong>{formatTokens(usage.input_tokens)}</strong>
                </span>
                <span>
                  {t.usageOutput}: <strong>{formatTokens(usage.output_tokens)}</strong>
                </span>
                <span>
                  {t.usageCacheRead}: <strong>{formatTokens(usage.cache_read_tokens)}</strong>
                </span>
                <span>
                  {t.usageCacheWrite}: <strong>{formatTokens(usage.cache_write_tokens)}</strong>
                </span>
              </div>
            </div>
          )}

          {selectedWork.WorkingDir && (
            <div className="drawer-dir-row">
              <span className="meta-text">{t.workDirLabel}</span>
              <span className="mono drawer-dir-val" title={selectedWork.WorkingDir}>
                {selectedWork.WorkingDir}
              </span>
            </div>
          )}
        </section>

        {/* Collapsible Audit Events */}
        <section className="drawer-section">
          <div className="drawer-section-head">
            <span>{t.rawActivityToggle}</span>
            <button
              type="button"
              className="drawer-link-btn"
              onClick={() => setShowEvents((v) => !v)}
            >
              {showEvents ? t.hideDetails : `${events.length}`}
            </button>
          </div>
          {showEvents && (
            <div className="drawer-stack">
              {events.length === 0 ? (
                <div className="meta-text">{t.noEvents}</div>
              ) : (
                events
                  .slice()
                  .reverse()
                  .slice(0, 25)
                  .map((evt) => (
                    <div key={evt.cursor} className="drawer-event-row">
                      <span className="mono">{evt.event_type}</span>
                      <span className="meta-text mono">#{evt.cursor}</span>
                    </div>
                  ))
              )}
            </div>
          )}
        </section>
      </div>
    </aside>
  );
}
