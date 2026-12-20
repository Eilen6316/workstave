import { ResizeHandle } from './ResizeHandle';
import type { LiveReply } from './liveReplies';
import { useState } from 'react';
import { TeamActivity } from './TeamActivity';
import {
  formatFactKey,
  formatTokens,
  formatUSD,
  type Locale,
  type Messages,
} from './i18n';
import { XIcon } from './icons';
import type {
  LiveEvent,
  TaskDiffSummary,
  Task,
  Work,
  WorkEvent,
  WorkFact,
  WorkNotification,
  WorkTopology,
  WorkQueueStatus,
  WorkUsageSummary,
} from './types';

interface ChatInfoDrawerProps {
  locale: Locale;
  t: Messages;
  selectedWork: Work;
  facts: WorkFact[];
  tasks: Task[];
  notifications: WorkNotification[];
  status: WorkQueueStatus | null;
  topology: WorkTopology | null;
  usage: WorkUsageSummary | null;
  events: WorkEvent[];
  onClose: () => void;
  onOpenFacts: () => void;
  onOpenTasks: () => void;
  onOpenMembers: () => void;
  replies: LiveReply[];
  entries: LiveEvent[];
  nowMS: number;
  onLoadTaskDiff: (id: string) => Promise<TaskDiffSummary | null>;
  onCancelTask: (id: string) => Promise<void>;
  onAcceptTask: (taskID: string) => Promise<void>;
  onApproveTask: (taskID: string, harness: string) => Promise<void>;
}

export function ChatInfoDrawer({
  locale,
  t,
  selectedWork,
  facts,
  tasks,
  notifications,
  status,
  topology,
  usage,
  events,
  onClose,
  onOpenFacts,
  onOpenTasks,
  onOpenMembers,
  replies,
  entries,
  nowMS,
  onLoadTaskDiff,
  onCancelTask,
  onAcceptTask,
  onApproveTask,
}: ChatInfoDrawerProps) {
  const [showEvents, setShowEvents] = useState(false);

  const confirmedFacts = facts.filter((f) => f.Status === 'confirmed');
  return (
    <aside className="im-info-drawer" aria-label={t.chatInfoTitle}>
      <ResizeHandle panel="drawer" label={t.chatInfoTitle + ' · ' + t.resize} />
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
        <TeamActivity
          key={selectedWork.ID}
          t={t}
          tasks={tasks}
          entries={entries}
          replies={replies}
          nowMS={nowMS}
          status={status}
          topology={topology}
          selectedWork={selectedWork}
          onOpenMembers={onOpenMembers}
          onOpenTasks={onOpenTasks}
          onAcceptTask={onAcceptTask}
          onApproveTask={onApproveTask}
          onCancelTask={onCancelTask}
          onLoadTaskDiff={onLoadTaskDiff}
        />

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
