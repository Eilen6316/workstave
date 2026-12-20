import { useState } from 'react';
import { HarnessIcon } from './HarnessSelect';
import { formatHarnessName, formatTokens, formatUSD, type Messages } from './i18n';
import type { WorkEvent, WorkUsageSummary } from './types';

interface InspectorUsageTabProps {
  t: Messages;
  usage: WorkUsageSummary | null;
  events: WorkEvent[];
}

export function InspectorUsageTab({ t, usage, events }: InspectorUsageTabProps) {
  const [showRawActivity, setShowRawActivity] = useState(false);

  return (
    <>
      <section className="inspector-group">
        <h2 className="section-label">{t.usageTotalTokens}</h2>
        {!usage || usage.total_runs === 0 ? (
          <div className="meta-text" style={{ paddingTop: 6 }}>
            {t.usageNoData}
          </div>
        ) : (
          <>
            <div className="usage-total">
              <div className="row-head">
                <span className="usage-big">
                  {usage.reported_runs > 0
                    ? `${formatTokens(usage.total_tokens)} tokens`
                    : t.usageUnreported}
                </span>
                {usage.has_cost && usage.cost_usd !== undefined && (
                  <span className="status-pill">
                    {t.usageReportedCost}: {formatUSD(usage.cost_usd)}
                  </span>
                )}
              </div>
              <div className="usage-grid meta-text">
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
              {usage.unreported_runs > 0 && (
                <div className="meta-text" style={{ color: 'var(--warn)' }}>
                  {t.usageUnreportedCount(usage.unreported_runs)}
                </div>
              )}
            </div>

            <h2 className="section-label" style={{ marginTop: 12 }}>
              {t.usageByHarness}
            </h2>
            {usage.by_harness.map((h) => {
              const pct =
                usage.total_tokens > 0
                  ? Math.max(4, Math.round((h.total_tokens / usage.total_tokens) * 100))
                  : 0;
              return (
                <div key={h.harness} className="fact-row">
                  <div className="row-head">
                    <span className="row-title harness-inline">
                      <HarnessIcon harness={h.harness} size={15} />
                      {formatHarnessName(h.harness)}
                    </span>
                    <span className="meta-text">
                      {h.reported_runs > 0
                        ? `${formatTokens(h.total_tokens)} tokens`
                        : t.usageUnreported}
                    </span>
                  </div>
                  {h.reported_runs > 0 && usage.total_tokens > 0 && (
                    <div className="usage-bar-track">
                      <div className="usage-bar-fill" style={{ width: `${pct}%` }} />
                    </div>
                  )}
                  <div className="meta-text">
                    {t.usageRuns(h.total_runs)}
                    {h.has_cost && h.cost_usd !== undefined ? ` · ${formatUSD(h.cost_usd)}` : ''}
                  </div>
                  {h.reported_runs > 0 && (
                    <div className="usage-grid meta-text" style={{ marginTop: 2 }}>
                      <span>
                        {t.usageInput}: <strong>{formatTokens(h.input_tokens)}</strong>
                      </span>
                      <span>
                        {t.usageOutput}: <strong>{formatTokens(h.output_tokens)}</strong>
                      </span>
                      <span>
                        {t.usageCacheRead}: <strong>{formatTokens(h.cache_read_tokens)}</strong>
                      </span>
                      <span>
                        {t.usageCacheWrite}: <strong>{formatTokens(h.cache_write_tokens)}</strong>
                      </span>
                    </div>
                  )}
                  {h.unreported_runs > 0 && (
                    <div className="meta-text" style={{ color: 'var(--warn)' }}>
                      {t.usageUnreportedCount(h.unreported_runs)}
                    </div>
                  )}
                </div>
              );
            })}
          </>
        )}
      </section>

      <section className="inspector-group">
        <div className="row-head">
          <h2 className="section-label">{t.rawActivityToggle}</h2>
          <button
            type="button"
            className="btn-ghost"
            style={{ minHeight: 24, padding: '2px 6px', fontSize: 12 }}
            onClick={() => setShowRawActivity((v) => !v)}
          >
            {showRawActivity ? t.hideDetails : `${events.length}`}
          </button>
        </div>
        {showRawActivity &&
          (events.length === 0 ? (
            <div className="meta-text">{t.noEvents}</div>
          ) : (
            events
              .slice()
              .reverse()
              .slice(0, 30)
              .map((evt) => (
                <div key={evt.cursor} className="event-row">
                  <div className="row-head">
                    <span className="mono" style={{ fontWeight: 500 }}>
                      {evt.event_type}
                    </span>
                    <span className="meta-text mono">#{evt.cursor}</span>
                  </div>
                  <div className="meta-text mono">
                    {[evt.conversation_id, evt.task_id, evt.run_id].filter(Boolean).join(' · ') ||
                      evt.work_id}
                  </div>
                </div>
              ))
          ))}
      </section>
    </>
  );
}
