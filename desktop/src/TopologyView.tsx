import { HarnessIcon } from './HarnessSelect';
import {
  displayConversationName,
  formatHarnessName,
  formatTokens,
  formatUSD,
  type Messages,
} from './i18n';
import type { HarnessInfo, RunUsage, WorkTopology } from './types';

interface TopologyViewProps {
  t: Messages;
  topology: WorkTopology;
  harnesses: HarnessInfo[];
  selectedConvID: string;
  onSelectConversation: (convID: string) => void;
  onOpenStateTab: () => void;
  onOpenTasksTab: () => void;
  onAcceptTask: (taskID: string) => Promise<void>;
}

function shortID(id?: string): string {
  if (!id) return '';
  if (id.length <= 16) return id;
  return `${id.slice(0, 8)}…${id.slice(-6)}`;
}

function usageSummaryText(u: RunUsage, runCount: number, t: Messages): string {
  if (runCount === 0) return t.usageRuns(0);
  if (!u.reported) return `${t.usageRuns(runCount)} · ${t.usageUnreported}`;
  const total = u.input_tokens + u.output_tokens + u.cache_read_tokens + u.cache_write_tokens;
  const cost = u.has_cost && u.cost_usd ? ` (${formatUSD(u.cost_usd)})` : '';
  return `${t.usageRuns(runCount)} · ${formatTokens(total)} tokens${cost}`;
}

function workerTone(state: string, needsReval: boolean): string {
  if (state === 'completed') return 'ok';
  if (state === 'failed' || state === 'needs_reconciliation') return 'err';
  if (state === 'running' || state === 'pending_acceptance' || needsReval) return 'warn';
  return '';
}

export function TopologyView({
  t,
  topology,
  harnesses,
  selectedConvID,
  onSelectConversation,
  onOpenStateTab,
  onOpenTasksTab,
  onAcceptTask,
}: TopologyViewProps) {
  const main = topology.main_session;
  const mainModel =
    main.model ||
    main.usage.model ||
    harnesses.find((h) => h.id === main.harness)?.default_model ||
    '';

  const mainStateTone =
    topology.main_state === 'idle'
      ? 'ok'
      : topology.main_state === 'processing'
      ? 'warn'
      : 'err';
  const mainStateLabel =
    topology.main_state === 'idle'
      ? t.mainIdle
      : topology.main_state === 'processing'
      ? t.mainProcessing
      : t.mainBlockedUnknown;

  const taskTitleByID = new Map(topology.workers.map((w) => [w.task_id, w.title]));

  return (
    <div className="topo-scroll">
      <div className="topo-canvas">
        {/* Column 1: Independent Conversations */}
        <section className="topo-col">
          <div className="topo-col-head">
            <h2 className="section-label">{t.topoConversationsCol}</h2>
            <span className="tab-count">{topology.conversations.length}</span>
          </div>
          {topology.conversations.length === 0 ? (
            <div className="meta-text">{t.noConversations}</div>
          ) : (
            <div className="topo-stack">
              {topology.conversations.map((c) => {
                const active = c.id === selectedConvID;
                return (
                  <button
                    key={c.id}
                    type="button"
                    className={`topo-node topo-node-clickable ${active ? 'active' : ''}`}
                    onClick={() => onSelectConversation(c.id)}
                  >
                    <div className="row-head">
                      <span className="row-title">
                        {displayConversationName(
                          topology.work_id,
                          c.id,
                          c.title,
                          t.defaultConversationName
                        )}
                      </span>
                      {c.processing_count > 0 ? (
                        <span className="status-pill warn">
                          <span className="dot warn pulse" />
                          {t.mainProcessing}
                        </span>
                      ) : c.pending_count > 0 ? (
                        <span className="status-pill">{t.queuedCount(c.pending_count)}</span>
                      ) : null}
                    </div>
                    <div className="meta-text">{t.topoMessagesCount(c.message_count)}</div>
                  </button>
                );
              })}
            </div>
          )}
        </section>

        {/* Flow Arrow 1 */}
        <div className="topo-arrow" aria-hidden="true">
          <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
            <path d="M4 12h16M14 6l6 6-6 6" />
          </svg>
        </div>

        {/* Column 2: Logical Main Session + Shared State */}
        <section className="topo-col">
          <div className="topo-col-head">
            <h2 className="section-label">{t.topoMainCol}</h2>
          </div>

          <div className="topo-stack">
            <div className="topo-node topo-node-main">
              <div className="row-head">
                <span className="row-title harness-inline">
                  <HarnessIcon harness={main.harness} size={17} />
                  <span>{formatHarnessName(main.harness)}</span>
                </span>
                <span className={`status-pill ${mainStateTone}`}>
                  <span
                    className={`dot ${mainStateTone} ${
                      topology.main_state === 'processing' ? 'pulse' : ''
                    }`}
                  />
                  {mainStateLabel}
                </span>
              </div>

              {mainModel && <div className="meta-text mono">{mainModel}</div>}

              <div className="topo-kv-list">
                <div className="topo-kv">
                  <span className="meta-text">{t.topoLogicalSession}</span>
                  <span className="mono" title={main.session_id}>
                    {shortID(main.session_id)}
                  </span>
                </div>
                <div className="topo-kv">
                  <span className="meta-text">{t.topoNativeBinding}</span>
                  <span className="mono" title={main.active_native_id || ''}>
                    {main.active_native_id ? shortID(main.active_native_id) : t.topoUnbound}
                    {main.binding_count > 1 ? ` (×${main.binding_count})` : ''}
                  </span>
                </div>
              </div>

              <div className="meta-text" style={{ marginTop: 4 }}>
                {usageSummaryText(main.usage, main.run_count, t)}
              </div>
            </div>

            <div className="topo-vert-connector" aria-hidden="true" />

            <button
              type="button"
              className="topo-node topo-node-clickable"
              onClick={onOpenStateTab}
            >
              <div className="row-head">
                <span className="row-title">{t.topoSharedStateNode}</span>
                <span className="status-pill ok">
                  {t.revisionPrefix}
                  {topology.revision}
                </span>
              </div>
              <div className="meta-text">
                {t.confirmedFacts}: <strong>{topology.confirmed_facts}</strong>
                {topology.candidate_facts > 0 && (
                  <>
                    {' '}
                    · {t.candidateFacts}: <strong>{topology.candidate_facts}</strong>
                  </>
                )}
              </div>
            </button>
          </div>
        </section>

        {/* Flow Arrow 2 */}
        <div className="topo-arrow" aria-hidden="true">
          <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
            <path d="M4 12h16M14 6l6 6-6 6" />
          </svg>
        </div>

        {/* Column 3: Delegated Cross-Harness Worker Sessions */}
        <section className="topo-col">
          <div className="topo-col-head">
            <h2 className="section-label">{t.topoWorkersCol}</h2>
            <span className="tab-count">{topology.workers.length}</span>
          </div>

          {topology.workers.length === 0 ? (
            <div className="topo-empty">
              <p className="meta-text" style={{ margin: 0, lineHeight: 1.6 }}>
                {t.topoNoWorkers}
              </p>
              <button
                type="button"
                className="btn"
                style={{ alignSelf: 'flex-start' }}
                onClick={onOpenTasksTab}
              >
                {t.topoOpenTaskPanel}
              </button>
            </div>
          ) : (
            <div className="topo-stack">
              {topology.workers.map((w) => {
                const wModel =
                  w.model ||
                  w.usage.model ||
                  harnesses.find((h) => h.id === w.harness)?.default_model ||
                  '';
                const tone = workerTone(w.state, w.needs_revalidation);
                return (
                  <div key={w.task_id} className="topo-node">
                    <div className="row-head">
                      <span className="row-title">{w.title}</span>
                      <span className={`status-pill ${tone}`}>
                        {w.state === 'running' && <span className="dot warn pulse" />}
                        {t.taskState(w.state)}
                      </span>
                    </div>

                    <div className="row-head">
                      <span className="meta-text harness-inline">
                        <HarnessIcon harness={w.harness} size={14} />
                        <span>{formatHarnessName(w.harness)}</span>
                        {wModel && <span className="mono">· {wModel}</span>}
                      </span>
                    </div>

                    {w.depends_on.length > 0 && (
                      <div className="topo-join-pill">
                        <span>← {t.topoJoinAfter}:</span>
                        <strong>
                          {w.depends_on.map((dep) => taskTitleByID.get(dep) || dep).join(', ')}
                        </strong>
                      </div>
                    )}

                    <div className="topo-kv-list">
                      <div className="topo-kv">
                        <span className="meta-text">{t.topoLogicalSession}</span>
                        <span className="mono" title={w.worker_session_id}>
                          {shortID(w.worker_session_id)}
                        </span>
                      </div>
                      <div className="topo-kv">
                        <span className="meta-text">{t.topoNativeBinding}</span>
                        <span className="mono" title={w.active_native_id || ''}>
                          {w.active_native_id ? shortID(w.active_native_id) : t.topoUnbound}
                        </span>
                      </div>
                    </div>

                    <div className="meta-text" style={{ marginTop: 2 }}>
                      {usageSummaryText(w.usage, w.run_count, t)}
                    </div>

                    {w.state === 'pending_acceptance' && !w.needs_revalidation && (
                      <div className="actions-row">
                        <button
                          type="button"
                          className="btn btn-primary"
                          onClick={() => void onAcceptTask(w.task_id)}
                        >
                          {t.accept}
                        </button>
                      </div>
                    )}
                    {(w.state === 'needs_reconciliation' || w.needs_revalidation) && (
                      <div className="actions-row">
                        <button type="button" className="btn" onClick={onOpenTasksTab}>
                          {t.topoOpenTaskPanel}
                        </button>
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
          )}
        </section>
      </div>
    </div>
  );
}
