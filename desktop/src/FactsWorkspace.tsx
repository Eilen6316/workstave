import React, { useState } from 'react';
import { formatFactKey, type Locale, type Messages } from './i18n';
import { PlusIcon } from './icons';
import type { Work, WorkFact } from './types';

interface FactsWorkspaceProps {
  locale: Locale;
  t: Messages;
  selectedWork: Work | null;
  facts: WorkFact[];
  onUpsertFact: (payload: {
    kind: 'requirement' | 'decision';
    key: string;
    value: string;
    expected_revision: number;
  }) => Promise<void>;
  onLoadFactHistory: (kind: string, key: string) => Promise<WorkFact[]>;
}

export function FactsWorkspace({
  locale,
  t,
  selectedWork,
  facts,
  onUpsertFact,
  onLoadFactHistory,
}: FactsWorkspaceProps) {
  const [showAdd, setShowAdd] = useState(false);
  const [newKind, setNewKind] = useState<'requirement' | 'decision'>('requirement');
  const [newKey, setNewKey] = useState('');
  const [newVal, setNewVal] = useState('');
  const [editingKey, setEditingKey] = useState('');
  const [editingVal, setEditingVal] = useState('');
  const [histories, setHistories] = useState<Record<string, WorkFact[]>>({});

  if (!selectedWork) {
    return (
      <section className="im-panel-stage">
        <header className="im-chat-header">
          <h1 className="chat-header-title">{t.sharedNoticeTitle}</h1>
        </header>
        <div className="panel-scroll">
          <div className="meta-text">{t.noWorksSidebar}</div>
        </div>
      </section>
    );
  }

  const confirmed = facts.filter((f) => f.Status === 'confirmed');
  const candidates = facts.filter((f) => f.Status === 'candidate');

  async function submitNew(e: React.FormEvent) {
    e.preventDefault();
    if (!newKey.trim() || !newVal.trim()) return;
    const existing = facts.find((f) => f.Kind === newKind && f.Key === newKey.trim());
    await onUpsertFact({
      kind: newKind,
      key: newKey.trim(),
      value: newVal.trim(),
      expected_revision: existing ? existing.Revision : 0,
    });
    setNewKey('');
    setNewVal('');
    setShowAdd(false);
  }

  async function toggleHistory(kind: string, key: string) {
    const id = `${kind}/${key}`;
    if (histories[id]) {
      setHistories((prev) => {
        const next = { ...prev };
        delete next[id];
        return next;
      });
      return;
    }
    const hist = await onLoadFactHistory(kind, key);
    setHistories((prev) => ({ ...prev, [id]: hist }));
  }

  return (
    <section className="im-panel-stage">
      <header className="im-chat-header">
        <div className="chat-header-left">
          <h1 className="chat-header-title">{t.sharedNoticeTitle}</h1>
          <span className="chat-header-work-tag">
            {selectedWork.ID} · {t.revisionPrefix}
            {selectedWork.Revision}
          </span>
        </div>
        <div className="chat-header-actions">
          <button
            type="button"
            className="btn btn-primary btn-sm"
            onClick={() => setShowAdd((v) => !v)}
          >
            <PlusIcon size={14} />
            {t.addFact}
          </button>
        </div>
      </header>

      <div className="panel-scroll">
        <div className="panel-container">
          {showAdd && (
            <form className="surface-card form-card" onSubmit={(e) => void submitNew(e)}>
              <div className="form-row-2">
                <select
                  className="select"
                  value={newKind}
                  onChange={(e) => setNewKind(e.target.value as 'requirement' | 'decision')}
                >
                  <option value="requirement">{t.factKind('requirement')}</option>
                  <option value="decision">{t.factKind('decision')}</option>
                </select>
                <input
                  className="input"
                  placeholder={t.factKeyPlaceholder}
                  value={newKey}
                  onChange={(e) => setNewKey(e.target.value)}
                  required
                />
              </div>
              <input
                className="input"
                placeholder={t.factValuePlaceholder}
                value={newVal}
                onChange={(e) => setNewVal(e.target.value)}
                required
              />
              <div className="actions-row">
                <button type="submit" className="btn btn-primary btn-sm">
                  {t.save}
                </button>
                <button type="button" className="btn btn-sm" onClick={() => setShowAdd(false)}>
                  {t.cancel}
                </button>
              </div>
            </form>
          )}

          <h2 className="panel-section-title">
            {t.confirmedFacts} ({confirmed.length})
          </h2>
          {confirmed.length === 0 ? (
            <div className="surface-card empty-card">{t.noFacts}</div>
          ) : (
            <div className="card-stack">
              {confirmed.map((f) => {
                const id = `${f.Kind}/${f.Key}`;
                const editing = editingKey === id;
                const history = histories[id];
                return (
                  <article key={`${id}#${f.Revision}`} className="surface-card fact-card">
                    {editing ? (
                      <form
                        className="form-grid"
                        onSubmit={(e) => {
                          e.preventDefault();
                          void onUpsertFact({
                            kind: f.Kind as 'requirement' | 'decision',
                            key: f.Key,
                            value: editingVal.trim(),
                            expected_revision: f.Revision,
                          }).then(() => setEditingKey(''));
                        }}
                      >
                        <span className="field-label">
                          {t.factKind(f.Kind)} · {formatFactKey(locale, f.Key)}
                        </span>
                        <input
                          className="input"
                          value={editingVal}
                          onChange={(e) => setEditingVal(e.target.value)}
                          autoFocus
                          required
                        />
                        <div className="actions-row">
                          <button type="submit" className="btn btn-primary btn-sm">
                            {t.save}
                          </button>
                          <button
                            type="button"
                            className="btn btn-sm"
                            onClick={() => setEditingKey('')}
                          >
                            {t.cancel}
                          </button>
                        </div>
                      </form>
                    ) : (
                      <>
                        <div className="card-row">
                          <div className="fact-title-col">
                            <strong>{f.Value}</strong>
                            <span className="meta-text">
                              {t.factKind(f.Kind)} · {formatFactKey(locale, f.Key)}
                            </span>
                          </div>
                          <div className="actions-row">
                            <span className="im-pill ok">v{f.Revision}</span>
                            <button
                              type="button"
                              className="btn btn-ghost btn-sm"
                              onClick={() => {
                                setEditingKey(id);
                                setEditingVal(f.Value);
                              }}
                            >
                              {t.editFact}
                            </button>
                            <button
                              type="button"
                              className="btn btn-ghost btn-sm"
                              onClick={() => void toggleHistory(f.Kind, f.Key)}
                            >
                              {history ? t.hideDetails : t.factHistory}
                            </button>
                          </div>
                        </div>

                        {history && (
                          <div className="detail-inset">
                            {history.map((h) => (
                              <div key={h.Revision} className="meta-text">
                                <strong>v{h.Revision}</strong> ({h.Status}): {h.Value} ·{' '}
                                <span className="mono">{h.SourceMessageID}</span>
                              </div>
                            ))}
                          </div>
                        )}
                      </>
                    )}
                  </article>
                );
              })}
            </div>
          )}

          {candidates.length > 0 && (
            <>
              <h2 className="panel-section-title" style={{ marginTop: 18 }}>
                {t.candidateFacts} ({candidates.length})
              </h2>
              <div className="card-stack">
                {candidates.map((f) => (
                  <article key={`${f.Kind}/${f.Key}#${f.Revision}`} className="surface-card fact-card">
                    <div className="card-row">
                      <div className="fact-title-col">
                        <strong>{f.Value}</strong>
                        <span className="meta-text">
                          {t.factKind(f.Kind)} · {formatFactKey(locale, f.Key)}
                        </span>
                      </div>
                      <span className="im-pill warn">v{f.Revision}</span>
                    </div>
                  </article>
                ))}
              </div>
            </>
          )}
        </div>
      </div>
    </section>
  );
}
