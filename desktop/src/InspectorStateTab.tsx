import React, { useState } from 'react';
import { formatFactKey, type Locale, type Messages } from './i18n';
import { PlusIcon } from './icons';
import type { WorkFact } from './types';

interface InspectorStateTabProps {
  locale: Locale;
  t: Messages;
  selectedWorkID: string;
  facts: WorkFact[];
  onUpsertFact: (payload: {
    kind: 'requirement' | 'decision';
    key: string;
    value: string;
    expected_revision: number;
  }) => Promise<void>;
  onLoadFactHistory: (kind: string, key: string) => Promise<WorkFact[]>;
}

export function InspectorStateTab({
  locale,
  t,
  selectedWorkID,
  facts,
  onUpsertFact,
  onLoadFactHistory,
}: InspectorStateTabProps) {
  const [showAddFact, setShowAddFact] = useState(false);
  const [newFactKind, setNewFactKind] = useState<'requirement' | 'decision'>('requirement');
  const [newFactKey, setNewFactKey] = useState('');
  const [newFactValue, setNewFactValue] = useState('');
  const [editingKey, setEditingKey] = useState('');
  const [editingValue, setEditingValue] = useState('');
  const [factHistories, setFactHistories] = useState<Record<string, WorkFact[]>>({});

  const confirmedFacts = facts.filter((f) => f.Status === 'confirmed');
  const candidateFacts = facts.filter((f) => f.Status === 'candidate');

  async function submitNewFact(e: React.FormEvent) {
    e.preventDefault();
    if (!newFactKey.trim() || !newFactValue.trim()) return;
    const existing = facts.find((f) => f.Kind === newFactKind && f.Key === newFactKey.trim());
    await onUpsertFact({
      kind: newFactKind,
      key: newFactKey.trim(),
      value: newFactValue.trim(),
      expected_revision: existing ? existing.Revision : 0,
    });
    setNewFactKey('');
    setNewFactValue('');
    setShowAddFact(false);
  }

  async function toggleHistory(kind: string, key: string) {
    const id = `${kind}/${key}`;
    if (factHistories[id]) {
      setFactHistories((prev) => {
        const next = { ...prev };
        delete next[id];
        return next;
      });
      return;
    }
    const hist = await onLoadFactHistory(kind, key);
    setFactHistories((prev) => ({ ...prev, [id]: hist }));
  }

  return (
    <>
      <section className="inspector-group">
        <div className="row-head" style={{ marginBottom: 4 }}>
          <h2 className="section-label">{t.confirmedFacts}</h2>
          {selectedWorkID && (
            <button
              type="button"
              className="btn"
              style={{ minHeight: 28, padding: '2px 8px', fontSize: 12 }}
              onClick={() => setShowAddFact((v) => !v)}
            >
              <PlusIcon />
              {t.addFact}
            </button>
          )}
        </div>

        {showAddFact && selectedWorkID && (
          <form className="inline-form" onSubmit={(e) => void submitNewFact(e)}>
            <select
              className="select"
              value={newFactKind}
              onChange={(e) => setNewFactKind(e.target.value as 'requirement' | 'decision')}
            >
              <option value="requirement">{t.factKind('requirement')}</option>
              <option value="decision">{t.factKind('decision')}</option>
            </select>
            <input
              className="input"
              placeholder={t.factKeyPlaceholder}
              value={newFactKey}
              onChange={(e) => setNewFactKey(e.target.value)}
              required
            />
            <input
              className="input"
              placeholder={t.factValuePlaceholder}
              value={newFactValue}
              onChange={(e) => setNewFactValue(e.target.value)}
              required
            />
            <div className="actions-row">
              <button type="submit" className="btn btn-primary">
                {t.save}
              </button>
              <button type="button" className="btn" onClick={() => setShowAddFact(false)}>
                {t.cancel}
              </button>
            </div>
          </form>
        )}

        {confirmedFacts.length === 0 && (
          <div className="meta-text" style={{ paddingTop: 6 }}>
            {t.noFacts}
          </div>
        )}
        {confirmedFacts.map((f) => {
          const id = `${f.Kind}/${f.Key}`;
          const isEditing = editingKey === id;
          const history = factHistories[id];
          return (
            <div key={`${id}#${f.Revision}`} className="fact-row">
              {isEditing ? (
                <form
                  className="inline-form"
                  onSubmit={(e) => {
                    e.preventDefault();
                    void onUpsertFact({
                      kind: f.Kind as 'requirement' | 'decision',
                      key: f.Key,
                      value: editingValue.trim(),
                      expected_revision: f.Revision,
                    }).then(() => setEditingKey(''));
                  }}
                >
                  <span className="field-label">
                    {t.factKind(f.Kind)} · {formatFactKey(locale, f.Key)}
                  </span>
                  <input
                    className="input"
                    value={editingValue}
                    onChange={(e) => setEditingValue(e.target.value)}
                    autoFocus
                    required
                  />
                  <div className="actions-row">
                    <button type="submit" className="btn btn-primary">
                      {t.save}
                    </button>
                    <button type="button" className="btn" onClick={() => setEditingKey('')}>
                      {t.cancel}
                    </button>
                  </div>
                </form>
              ) : (
                <>
                  <div className="row-head">
                    <span className="row-title">{f.Value}</span>
                    <button
                      type="button"
                      className="status-pill ok"
                      style={{ border: 'none', cursor: 'pointer' }}
                      title={t.factHistory}
                      onClick={() => void toggleHistory(f.Kind, f.Key)}
                    >
                      v{f.Revision}
                    </button>
                  </div>
                  <div className="row-head">
                    <span className="meta-text">
                      {t.factKind(f.Kind)} · {formatFactKey(locale, f.Key)}
                    </span>
                    <div className="row-hover-actions">
                      <button
                        type="button"
                        className="btn-ghost"
                        style={{ minHeight: 24, padding: '2px 6px', fontSize: 12 }}
                        onClick={() => {
                          setEditingKey(id);
                          setEditingValue(f.Value);
                        }}
                      >
                        {t.editFact}
                      </button>
                      <button
                        type="button"
                        className="btn-ghost"
                        style={{ minHeight: 24, padding: '2px 6px', fontSize: 12 }}
                        onClick={() => void toggleHistory(f.Kind, f.Key)}
                      >
                        {history ? t.hideDetails : t.factHistory}
                      </button>
                    </div>
                  </div>
                  {history && (
                    <div className="sub-detail">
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
            </div>
          );
        })}
      </section>

      {candidateFacts.length > 0 && (
        <section className="inspector-group">
          <h2 className="section-label">{t.candidateFacts}</h2>
          {candidateFacts.map((f) => (
            <div key={`${f.Kind}/${f.Key}#${f.Revision}`} className="fact-row">
              <div className="row-head">
                <span className="row-title">{f.Value}</span>
                <span className="status-pill warn">v{f.Revision}</span>
              </div>
              <div className="meta-text">
                {t.factKind(f.Kind)} · {formatFactKey(locale, f.Key)}
              </div>
            </div>
          ))}
        </section>
      )}
    </>
  );
}
