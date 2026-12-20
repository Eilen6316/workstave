import { taskTemplates } from './taskTemplates';
import type { Locale } from './i18n';
import React, { useState } from 'react';
import { HarnessSelect, ModelSelect } from './HarnessSelect';
import { formatHarnessName, type Messages } from './i18n';
import type { Work, HarnessInfo } from './types';

export interface TaskFormProps {
  locale: Locale;
  t: Messages;
  selectedWork: Work;
  harnesses: HarnessInfo[];
  onClose: () => void;
  onCreateTask: (payload: {
    title: string;
    goal: string;
    harness: string;
    model?: string;
    acceptance_criteria?: string;
  }) => Promise<boolean>;
}

export function TaskForm({ locale, t, selectedWork, harnesses, onCreateTask, onClose }: TaskFormProps) {
  const [title, setTitle] = useState('');
  const [goal, setGoal] = useState('');
  const [criteria, setCriteria] = useState('');
  const [chosen, setHarness] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const harness =
    chosen ||
    selectedWork.WorkerHarnesses?.find((id) => harnesses.some((h) => h.id === id && h.installed)) ||
    selectedWork.MainHarness ||
    harnesses.find((h) => h.installed)?.id ||
    'codex';
  const [model, setModel] = useState('');

  async function submitTask(e: React.FormEvent) {
    e.preventDefault();
    const description = goal.trim();
    if (!description || submitting) return;
    setSubmitting(true);
    try {
      const created = await onCreateTask({
        title: title.trim() || Array.from(description.split(/\r?\n/)[0]).slice(0, 48).join(''),
        goal: description,
        acceptance_criteria: criteria.trim() || undefined,
        harness,
        model: model || undefined,
      });
      if (!created) return;
    } finally {
      setSubmitting(false);
    }
    onClose();
  }

  return (
    <form className="surface-card form-card" onSubmit={(e) => void submitTask(e)}>
      <fieldset className="task-templates" disabled={submitting}>
        <legend>{goal || criteria ? t.appendTemplate : t.templates}</legend>
        {taskTemplates(locale).map(([name, description, checks]) => (
          <button
            type="button"
            className="btn btn-sm"
            key={name}
            onClick={(e) => {
              if (!title && !goal) setTitle(name);
              setGoal([goal, description].filter(Boolean).join('\n'));
              setCriteria([criteria, checks].filter(Boolean).join(' '));
              const form = e.currentTarget.form!;
              form.querySelector('details')!.open = true;
              form.querySelector('textarea')?.focus();
            }}
          >
            {name}
          </button>
        ))}
      </fieldset>
      <textarea
        className="input task-goal"
        rows={3}
        aria-label={t.taskGoalPlaceholder}
        placeholder={t.taskGoalPlaceholder}
        value={goal}
        onChange={(e) => setGoal(e.target.value)}
        disabled={submitting}
        autoFocus
        required
      />
      <details className="advanced-options">
        <summary>
          {t.advanced} · {formatHarnessName(harness)}
        </summary>
        <input
          className="input"
          aria-label={t.taskTitlePlaceholder}
          placeholder={t.taskTitlePlaceholder}
          value={title}
          onChange={(e) => setTitle(e.target.value)}
        />
        <input
          className="input"
          aria-label={t.taskCriteriaPlaceholder}
          placeholder={t.taskCriteriaPlaceholder}
          value={criteria}
          onChange={(e) => setCriteria(e.target.value)}
        />
        <div className="form-row-2">
          <div className="field-group">
            <span className="field-label">{t.taskHarnessLabel}</span>
            <HarnessSelect
              value={harness}
              onChange={(next) => {
                setHarness(next);
                setModel('');
              }}
              harnesses={harnesses}
              notInstalledLabel={t.notInstalled}
              ariaLabel={t.taskHarnessLabel}
            />
          </div>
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
        </div>
      </details>
      <div className="actions-row">
        <button disabled={submitting || !goal.trim()} type="submit" className="btn btn-primary btn-sm">
          {t.create}
        </button>
        <button type="button" className="btn btn-sm" onClick={onClose}>
          {t.cancel}
        </button>
      </div>
    </form>
  );
}
