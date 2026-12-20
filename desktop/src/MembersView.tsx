import { HarnessIcon } from './HarnessSelect';
import {
  displayConversationName,
  formatHarnessName,
  formatTokens,
  formatUSD,
  type Messages,
} from './i18n';
import type { Work, WorkTopology, WorkUsageSummary } from './types';

interface MembersViewProps {
  t: Messages;
  selectedWork: Work | null;
  topology: WorkTopology | null;
  usage: WorkUsageSummary | null;
  selectedConvID: string;
  onSelectConversation: (convID: string) => void;
  onOpenTasks: () => void;
  onAcceptTask: (taskID: string) => Promise<void>;
}

function shortID(id: string): string {
  if (!id) return '';
  if (id.length <= 16) return id;
  return `${id.slice(0, 8)}…${id.slice(-4)}`;
}

export function MembersView({
  t,
  selectedWork,
  topology,
  usage,
  selectedConvID,
  onSelectConversation,
  onOpenTasks,
  onAcceptTask,
}: MembersViewProps) {
  if (!selectedWork || !topology) {
    return (
      <section className="im-panel-stage">
        <header className="im-chat-header">
          <h1 className="chat-header-title">{t.activeMembers}</h1>
        </header>
        <div className="panel-scroll">
          <div className="meta-text">{t.noWorksSidebar}</div>
        </div>
      </section>
    );
  }

  return (
    <section className="im-panel-stage">
      <header className="im-chat-header">
        <div className="chat-header-left">
          <h1 className="chat-header-title">{t.activeMembers}</h1>
          <span className="chat-header-work-tag">{selectedWork.ID}</span>
        </div>
      </header>

      <div className="panel-scroll">
        <div className="panel-container">
          {/* Logical Main Session Card */}
          <h2 className="panel-section-title">{t.topoMainCol}</h2>
          <div className="surface-card member-detail-card">
            <div className="member-detail-head">
              <div className={`im-avatar agent lg ${topology.main_session.harness}`}>
                <HarnessIcon harness={topology.main_session.harness} size={22} />
              </div>
              <div className="member-detail-info">
                <strong>
                  {formatHarnessName(topology.main_session.harness)}
                  {topology.main_session.model ? ` · ${topology.main_session.model}` : ''}
                </strong>
                <div className="meta-text mono">
                  {t.topoLogicalSession}: {shortID(topology.main_session.session_id)} ·{' '}
                  {t.topoNativeBinding}:{' '}
                  {topology.main_session.active_native_id
                    ? shortID(topology.main_session.active_native_id)
                    : t.topoUnbound}
                </div>
              </div>
              <span
                className={`im-pill ${
                  topology.main_state === 'blocked_unknown'
                    ? 'err'
                    : topology.main_state === 'processing'
                    ? 'warn'
                    : 'ok'
                }`}
              >
                {topology.main_state === 'blocked_unknown'
                  ? t.mainBlockedUnknown
                  : topology.main_state === 'processing'
                  ? t.mainProcessing
                  : t.mainIdle}
              </span>
            </div>
            <div className="member-detail-foot">
              <span className="meta-text">
                {t.revisionPrefix}
                {topology.revision} · epoch {topology.controller_epoch} ·{' '}
                {t.confirmedFacts}: {topology.confirmed_facts}
              </span>
              {topology.main_session.binding_count > 1 && (
                <span className="im-pill neutral">
                  {topology.main_session.binding_count} bindings
                </span>
              )}
            </div>
          </div>

          {/* Conversations Directory */}
          <h2 className="panel-section-title" style={{ marginTop: 18 }}>
            {t.topoConversationsCol} ({topology.conversations.length})
          </h2>
          <div className="member-list-grid">
            {topology.conversations.map((c) => {
              const title = displayConversationName(
                topology.work_id,
                c.id,
                c.title,
                t.defaultConversationName
              );
              return (
                <button
                  key={c.id}
                  type="button"
                  className={`surface-card clickable-card ${c.id === selectedConvID ? 'active' : ''}`}
                  onClick={() => onSelectConversation(c.id)}
                >
                  <div className="card-row">
                    <strong>{title}</strong>
                    <span className="meta-text">{t.topoMessagesCount(c.message_count)}</span>
                  </div>
                  <div className="meta-text mono">{shortID(c.id)}</div>
                </button>
              );
            })}
          </div>

          {/* Worker Sessions */}
          <div className="card-row" style={{ marginTop: 18, marginBottom: 8 }}>
            <h2 className="panel-section-title" style={{ margin: 0 }}>
              {t.topoWorkersCol} ({topology.workers.length})
            </h2>
            <button type="button" className="drawer-link-btn" onClick={onOpenTasks}>
              {t.topoOpenTaskPanel} ›
            </button>
          </div>
          {topology.workers.length === 0 ? (
            <div className="surface-card empty-card">{t.topoNoWorkers}</div>
          ) : (
            <div className="card-stack">
              {topology.workers.map((w) => (
                <div key={w.task_id} className="surface-card member-detail-card">
                  <div className="member-detail-head">
                    <div className={`im-avatar agent ${w.harness}`}>
                      <HarnessIcon harness={w.harness} size={18} />
                    </div>
                    <div className="member-detail-info">
                      <strong>{w.title}</strong>
                      <div className="meta-text mono">
                        {formatHarnessName(w.harness)}
                        {w.model ? ` (${w.model})` : ''} · {shortID(w.worker_session_id)}
                      </div>
                    </div>
                    <span
                      className={`im-pill ${
                        w.state === 'completed'
                          ? 'ok'
                          : w.state === 'failed' || w.state === 'needs_reconciliation'
                          ? 'err'
                          : w.state === 'running' || w.state === 'pending_acceptance'
                          ? 'warn'
                          : 'neutral'
                      }`}
                    >
                      {t.taskState(w.state)}
                    </span>
                  </div>
                  {w.depends_on.length > 0 && (
                    <div className="meta-text">
                      {t.topoJoinAfter}: <span className="mono">{w.depends_on.join(', ')}</span>
                    </div>
                  )}
                  {w.state === 'pending_acceptance' && !w.needs_revalidation && (
                    <div className="actions-row">
                      <button
                        type="button"
                        className="btn btn-primary btn-sm"
                        onClick={() => void onAcceptTask(w.task_id)}
                      >
                        {t.accept}
                      </button>
                    </div>
                  )}
                </div>
              ))}
            </div>
          )}

          {/* Usage Breakdown by Harness */}
          {usage && usage.total_runs > 0 && (
            <>
              <h2 className="panel-section-title" style={{ marginTop: 18 }}>
                {t.usageByHarness}
              </h2>
              <div className="member-list-grid">
                {usage.by_harness.map((h) => (
                  <div key={h.harness} className="surface-card">
                    <div className="card-row">
                      <span className="task-title-group">
                        <HarnessIcon harness={h.harness} size={15} />
                        <strong>{formatHarnessName(h.harness)}</strong>
                      </span>
                      <span className="mono">
                        {h.reported_runs > 0
                          ? `${formatTokens(h.total_tokens)} tok`
                          : t.usageUnreported}
                      </span>
                    </div>
                    <div className="meta-text">
                      {t.usageRuns(h.total_runs)}
                      {h.has_cost && h.cost_usd !== undefined ? ` · ${formatUSD(h.cost_usd)}` : ''}
                    </div>
                  </div>
                ))}
              </div>
            </>
          )}
        </div>
      </div>
    </section>
  );
}
