import { HARNESS_OPTIONS, HarnessIcon } from './HarnessSelect';
import { formatHarnessName, type Messages } from './i18n';
import type { Work } from './types';

export interface DelegationSettingsProps {
  t: Messages;
  selectedWork: Work;
  onUpdateDelegationPolicy: (
    workerHarnesses: string[],
    delegationMode: 'auto' | 'manual',
    maxConcurrentWorkers?: number
  ) => Promise<void>;
}
export function DelegationSettings({
  t,
  selectedWork,
  onUpdateDelegationPolicy,
}: DelegationSettingsProps) {
  const effectiveWorkers =
    selectedWork.MaxConcurrentWorkers && selectedWork.MaxConcurrentWorkers > 0
      ? selectedWork.MaxConcurrentWorkers
      : 2;

  return (
    <details className="surface-card advanced-options">
      <summary>
        {t.delegationPolicyTitle} ·{' '}
        {selectedWork.DelegationMode === 'manual' ? t.delegationModeManual : t.delegationModeAuto}
      </summary>
      <div className="card-row">
        <div className="seg-group">
          <button
            type="button"
            className={`seg-btn ${(selectedWork.DelegationMode || 'auto') === 'auto' ? 'active' : ''}`}
            onClick={() =>
              void onUpdateDelegationPolicy(
                selectedWork.WorkerHarnesses || [],
                'auto',
                selectedWork.MaxConcurrentWorkers
              )
            }
          >
            {t.delegationModeAuto}
          </button>
          <button
            type="button"
            className={`seg-btn ${selectedWork.DelegationMode === 'manual' ? 'active' : ''}`}
            onClick={() =>
              void onUpdateDelegationPolicy(
                selectedWork.WorkerHarnesses || [],
                'manual',
                selectedWork.MaxConcurrentWorkers
              )
            }
          >
            {t.delegationModeManual}
          </button>
        </div>
      </div>

      <div className="policy-controls">
        <div className="policy-group">
          <span className="meta-text">{t.workerPoolLabel}</span>
          <div className="chip-row">
            <button
              type="button"
              className={`chip-btn ${
                !selectedWork.WorkerHarnesses || selectedWork.WorkerHarnesses.length === 0
                  ? 'active'
                  : ''
              }`}
              onClick={() =>
                void onUpdateDelegationPolicy(
                  [],
                  selectedWork.DelegationMode || 'auto',
                  selectedWork.MaxConcurrentWorkers
                )
              }
            >
              {t.workerPoolAuto}
            </button>
            {HARNESS_OPTIONS.map((h) => {
              const pool = selectedWork.WorkerHarnesses || [];
              const on = pool.includes(h);
              return (
                <button
                  key={h}
                  type="button"
                  className={`chip-btn ${on ? 'active' : ''}`}
                  onClick={() => {
                    const next = on ? pool.filter((x) => x !== h) : [...pool, h];
                    void onUpdateDelegationPolicy(
                      next,
                      selectedWork.DelegationMode || 'auto',
                      selectedWork.MaxConcurrentWorkers
                    );
                  }}
                >
                  <HarnessIcon harness={h} size={13} />
                  <span>{formatHarnessName(h)}</span>
                </button>
              );
            })}
          </div>
        </div>

        <div className="policy-group">
          <span className="meta-text">{t.maxConcurrentWorkersLabel}</span>
          <div className="seg-group">
            {[1, 2, 4, 8].map((cap) => (
              <button
                key={cap}
                type="button"
                className={`seg-btn ${effectiveWorkers === cap ? 'active' : ''}`}
                onClick={() =>
                  void onUpdateDelegationPolicy(
                    selectedWork.WorkerHarnesses || [],
                    selectedWork.DelegationMode || 'auto',
                    cap
                  )
                }
              >
                {cap}
              </button>
            ))}
          </div>
        </div>
      </div>
    </details>
  );
}
