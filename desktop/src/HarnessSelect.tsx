import { useEffect, useRef, useState } from 'react';
import { formatHarnessName } from './i18n';
import type { HarnessInfo } from './types';

export const HARNESS_OPTIONS = ['claude-code', 'codex', 'pi'] as const;

export function HarnessIcon({ harness, size = 18 }: { harness: string; size?: number }) {
  switch (harness) {
    case 'claude-code':
      return (
        <span className="harness-icon claude" aria-hidden="true">
          <svg
            width={size}
            height={size}
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="1.75"
            strokeLinecap="round"
          >
            <path d="M12 3v18M3 12h18M5.64 5.64l12.72 12.72M18.36 5.64L5.64 18.36" />
          </svg>
        </span>
      );
    case 'codex':
      return (
        <span className="harness-icon codex" aria-hidden="true">
          <svg
            width={size}
            height={size}
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="1.65"
            strokeLinecap="round"
            strokeLinejoin="round"
          >
            <polygon points="12 2.75 19.75 7.25 19.75 16.75 12 21.25 4.25 16.75 4.25 7.25" />
            <path d="M9.5 10l2 2-2 2M13.5 14h2" />
          </svg>
        </span>
      );
    case 'pi':
      return (
        <span className="harness-icon pi" aria-hidden="true">
          <svg
            width={size}
            height={size}
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="1.75"
            strokeLinecap="round"
            strokeLinejoin="round"
          >
            <path d="M4.5 7.5h15" />
            <path d="M9 7.5v9.5c0 1-.6 2-1.5 2.2" />
            <path d="M15.5 7.5v8.5c0 1.6.7 2.5 2 2.5.6 0 1-.2 1.3-.5" />
          </svg>
        </span>
      );
    default:
      return (
        <span className="harness-icon" aria-hidden="true">
          <svg
            width={size}
            height={size}
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="1.6"
          >
            <circle cx="12" cy="12" r="8" />
          </svg>
        </span>
      );
  }
}

interface HarnessSelectProps {
  value: string;
  onChange: (harness: string) => void;
  harnesses?: HarnessInfo[];
  notInstalledLabel?: string;
  ariaLabel?: string;
}

export function HarnessSelect({
  value,
  onChange,
  harnesses = [],
  notInstalledLabel = 'Not installed',
  ariaLabel,
}: HarnessSelectProps) {
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement | null>(null);

  const infoMap = new Map(harnesses.map((h) => [h.id, h]));
  const selectedInfo = infoMap.get(value);

  useEffect(() => {
    if (!open) return;
    const onPointerDown = (e: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false);
    };
    document.addEventListener('mousedown', onPointerDown);
    document.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('mousedown', onPointerDown);
      document.removeEventListener('keydown', onKeyDown);
    };
  }, [open]);

  return (
    <div ref={rootRef} className="harness-select">
      <button
        type="button"
        className="harness-select-trigger"
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-label={ariaLabel}
        onClick={() => setOpen((v) => !v)}
      >
        <span className="harness-select-value">
          <HarnessIcon harness={value} size={16} />
          <span>{formatHarnessName(value)}</span>
          {selectedInfo?.default_model && (
            <span className="meta-text mono" style={{ fontSize: 11 }}>
              {selectedInfo.default_model}
            </span>
          )}
        </span>
        <svg
          className={`harness-select-chevron ${open ? 'open' : ''}`}
          width="14"
          height="14"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          strokeWidth="1.75"
          strokeLinecap="round"
          strokeLinejoin="round"
          aria-hidden="true"
        >
          <path d="M6 9l6 6 6-6" />
        </svg>
      </button>

      {open && (
        <div className="harness-select-menu" role="listbox">
          {HARNESS_OPTIONS.map((opt) => {
            const active = opt === value;
            const info = infoMap.get(opt);
            return (
              <button
                key={opt}
                type="button"
                role="option"
                aria-selected={active}
                className={`harness-select-option ${active ? 'active' : ''}`}
                onClick={() => {
                  onChange(opt);
                  setOpen(false);
                }}
              >
                <HarnessIcon harness={opt} size={16} />
                <span className="harness-option-text">
                  <span>{formatHarnessName(opt)}</span>
                  <span className="meta-text mono" style={{ fontSize: 11 }}>
                    {info && !info.installed
                      ? notInstalledLabel
                      : info?.default_model || ''}
                  </span>
                </span>
                {active && (
                  <svg
                    width="14"
                    height="14"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    strokeWidth="2"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                    aria-hidden="true"
                  >
                    <path d="M5 13l4 4L19 7" />
                  </svg>
                )}
              </button>
            );
          })}
        </div>
      )}
    </div>
  );
}

interface ModelSelectProps {
  harness: string;
  value: string;
  onChange: (model: string) => void;
  harnesses: HarnessInfo[];
  defaultLabel: (defaultModel?: string) => string;
  compact?: boolean;
  ariaLabel?: string;
}

export function ModelSelect({
  harness,
  value,
  onChange,
  harnesses,
  defaultLabel,
  compact = false,
  ariaLabel,
}: ModelSelectProps) {
  const info = harnesses.find((h) => h.id === harness);
  const options = info?.models || [];
  const allOptions = value && !options.includes(value) ? [value, ...options] : options;

  return (
    <select
      className={compact ? 'model-select-compact' : 'select'}
      aria-label={ariaLabel}
      value={value}
      onChange={(e) => onChange(e.target.value)}
    >
      <option value="">{defaultLabel(info?.default_model)}</option>
      {allOptions.map((m) => (
        <option key={m} value={m}>
          {m}
        </option>
      ))}
    </select>
  );
}
