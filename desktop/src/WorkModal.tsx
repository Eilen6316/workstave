import React, { useEffect, useState } from 'react';
import { HARNESS_OPTIONS, HarnessIcon, ModelSelect } from './HarnessSelect';
import { formatHarnessName, type Messages } from './i18n';
import { FolderIcon } from './icons';
import type { HarnessInfo } from './types';

interface NewWorkModalProps {
  t: Messages;
  error: string;
  initialAssistant: string;
  initialModel: string;
  harnesses: HarnessInfo[];
  onPickDirectory: () => Promise<string | null>;
  onSubmit: (
    payload: {
      id?: string;
      harness: string;
      model?: string;
      worker_harnesses?: string[];
      delegation_mode?: 'auto' | 'manual';
      working_dir?: string;
    },
    goal: string
  ) => Promise<boolean>;
  onClose: () => void;
}

export function NewWorkModal({
  t,
  error,
  initialAssistant,
  initialModel,
  harnesses,
  onPickDirectory,
  onSubmit,
  onClose,
}: NewWorkModalProps) {
  const [goal, setGoal] = useState('');
  const [name, setWorkID] = useState<string>();
  const suggestion = goal
    .trim()
    .replace(/^(?:请)?(?:帮我|为我)?(?:创建|新建|做|开发)(?:一个)?/u, '')
    .replace(/^(?:please )?(?:build|make|create|start) (?:an? )?/i, '')
    .split(/[。！？,，.!?\n]/)[0]
    .replace(/[^\p{L}\p{N}]+/gu, ' ')
    .trim()
    .split(/\s+/)
    .slice(0, 6)
    .join('-');
  const workID = name ?? Array.from(suggestion).slice(0, 32).join('').replace(/-$/, '');
  const [dir, setDir] = useState('');
  const [choice, setHarness] = useState('');
  const harness = choice || initialAssistant;
  const available = harnesses.some((h) => h.id === harness && h.installed);
  const [model, setModel] = useState(initialModel);
  const [workerHarnesses, setWorkerHarnesses] = useState<string[]>([]);
  const [delegationMode, setDelegationMode] = useState<'auto' | 'manual'>('auto');
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, [onClose]);

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    if (submitting || !available) return;
    setSubmitting(true);
    try {
      const created = await onSubmit(
        {
          id: workID.trim() || undefined,
          harness,
          model: model || undefined,
          worker_harnesses: workerHarnesses,
          delegation_mode: delegationMode,
          working_dir: dir.trim() || undefined,
        },
        goal.trim()
      );
      if (created) onClose();
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div
      className="modal-backdrop"
      role="dialog"
      aria-modal="true"
      aria-label={t.newWork}
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <form className="modal-sheet" onSubmit={(e) => void handleSubmit(e)}>
        <div className="modal-head">
          <h2>{t.newWork}</h2>
          <button type="button" className="btn-icon" aria-label={t.close} onClick={onClose}>
            ✕
          </button>
        </div>

        <div className="modal-body">
          {!available && harnesses.length > 0 && <p role="status">{t.installHint}</p>}
          {error && <p role="alert">{error}</p>}
          <label className="field-group">
            <span className="field-label">{t.goalLabel}</span>
            <textarea
              className="input project-goal"
              rows={3}
              value={goal}
              disabled={submitting}
              onChange={(e) => setGoal(e.target.value)}
              autoFocus
            />
            <small className="meta-text">{t.goalDraft}</small>
          </label>
          <div className="field-group">
            <span className="field-label">{t.assistantLabel}</span>
            <div className="harness-cards">
              {HARNESS_OPTIONS.map((opt) => {
                const info = harnesses.find((h) => h.id === opt);
                const active = harness === opt;
                return (
                  <button
                    key={opt}
                    type="button"
                    disabled={!info?.installed}
                    className={`harness-card ${active ? 'active' : ''}`}
                    onClick={() => {
                      setHarness(opt);
                      setModel('');
                    }}
                  >
                    <HarnessIcon harness={opt} size={18} />
                    <span className="harness-card-name">{formatHarnessName(opt)}</span>
                    <span className="meta-text mono" style={{ fontSize: 11 }}>
                      {info && !info.installed ? t.notInstalled : info?.default_model || 'default'}
                    </span>
                  </button>
                );
              })}
            </div>
          </div>

          <div className="field-group">
            <span className="field-label">{t.workNameLabel}</span>
            <input
              className="input"
              placeholder={t.workIdPlaceholder}
              value={workID}
              onChange={(e) => setWorkID(e.target.value)}
            />
          </div>

          <div className="field-group">
            <span className="field-label">{t.workDirLabel}</span>
            <div className="input-row">
              <input
                className="input"
                placeholder={t.workDirPlaceholder}
                value={dir}
                onChange={(e) => setDir(e.target.value)}
              />
              <button
                type="button"
                className="btn"
                onClick={async () => {
                  const picked = await onPickDirectory();
                  if (picked) setDir(picked);
                }}
              >
                <FolderIcon />
                {t.browseFolder}
              </button>
            </div>
          </div>
          <details className="advanced-options">
            <summary>
              {t.advanced} · {delegationMode === 'auto' ? t.delegationModeAuto : t.delegationModeManual}
            </summary>
            <div className="field-group">
              <span className="field-label">{t.modelLabel}</span>
              <ModelSelect
                harness={harness}
                value={model}
                onChange={setModel}
                harnesses={harnesses}
                defaultLabel={t.modelDefault}
                ariaLabel={t.modelLabel}
              />
            </div>

            <div className="field-group">
              <div className="row-head">
                <span className="field-label">{t.workerPoolLabel}</span>
                <div className="seg-mini">
                  <button
                    type="button"
                    className={`seg-mini-btn ${delegationMode === 'auto' ? 'active' : ''}`}
                    onClick={() => setDelegationMode('auto')}
                  >
                    {t.delegationModeAuto}
                  </button>
                  <button
                    type="button"
                    className={`seg-mini-btn ${delegationMode === 'manual' ? 'active' : ''}`}
                    onClick={() => setDelegationMode('manual')}
                  >
                    {t.delegationModeManual}
                  </button>
                </div>
              </div>
              <div className="chip-row">
                <button
                  type="button"
                  className={`policy-chip ${workerHarnesses.length === 0 ? 'active' : ''}`}
                  onClick={() => setWorkerHarnesses([])}
                >
                  {t.workerPoolAuto}
                </button>
                {HARNESS_OPTIONS.map((opt) => {
                  const on = workerHarnesses.includes(opt);
                  return (
                    <button
                      key={opt}
                      type="button"
                      className={`policy-chip ${on ? 'active' : ''}`}
                      onClick={() =>
                        setWorkerHarnesses((prev) =>
                          prev.includes(opt) ? prev.filter((x) => x !== opt) : [...prev, opt]
                        )
                      }
                    >
                      <HarnessIcon harness={opt} size={13} />
                      <span>{formatHarnessName(opt)}</span>
                    </button>
                  );
                })}
              </div>
            </div>
          </details>
        </div>

        <div className="modal-foot">
          <button type="button" className="btn" onClick={onClose}>
            {t.cancel}
          </button>
          <button type="submit" className="btn btn-primary" disabled={submitting || !available}>
            {t.create}
          </button>
        </div>
      </form>
    </div>
  );
}
