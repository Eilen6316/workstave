import React from 'react';
import { HarnessSelect, ModelSelect } from './HarnessSelect';
import type { Messages } from './i18n';
import { SendIcon } from './icons';
import type { HarnessInfo, Work, WorkQueueStatus } from './types';

interface ComposerBarProps {
  t: Messages;
  composerRef: React.RefObject<HTMLTextAreaElement | null>;
  prompt: string;
  onPromptChange: (value: string) => void;
  onSubmit: () => void;
  selectedWork: Work | null;
  status: WorkQueueStatus | null;
  harnesses: HarnessInfo[];
  newWorkHarness: string;
  newWorkModel: string;
  onChangeNewWorkHarness: (harness: string) => void;
  onChangeNewWorkModel: (model: string) => void;
  onSwitchWorkHarness: (harness: string) => void;
  onUpdateWorkModel: (model: string) => void;
}

export function ComposerBar({
  t,
  composerRef,
  prompt,
  onPromptChange,
  onSubmit,
  selectedWork,
  status,
  harnesses,
  newWorkHarness,
  newWorkModel,
  onChangeNewWorkHarness,
  onChangeNewWorkModel,
  onSwitchWorkHarness,
  onUpdateWorkModel,
}: ComposerBarProps) {
  return (
    <form
      className="composer-wrap"
      onSubmit={(e) => {
        e.preventDefault();
        onSubmit();
      }}
    >
      <div className="composer-box">
        <textarea
          ref={composerRef}
          className="composer-input"
          rows={1}
          placeholder={t.composerPlaceholder}
          value={prompt}
          onChange={(e) => onPromptChange(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
              e.preventDefault();
              onSubmit();
            }
          }}
        />
        <div className="composer-footer">
          <div className="composer-model-bar">
            {selectedWork ? (
              <>
                <HarnessSelect
                  value={selectedWork.MainHarness}
                  onChange={onSwitchWorkHarness}
                  harnesses={harnesses}
                  notInstalledLabel={t.notInstalled}
                  ariaLabel={t.assistantLabel}
                  title={t.switchHarnessSafeOnly}
                  disabled={status?.main_state !== 'idle'}
                  direction="up"
                  variant="ghost"
                />
                <span className="composer-sep" aria-hidden="true">
                  /
                </span>
                <ModelSelect
                  harness={selectedWork.MainHarness}
                  value={selectedWork.MainModel || ''}
                  onChange={onUpdateWorkModel}
                  harnesses={harnesses}
                  defaultLabel={t.modelDefault}
                  direction="up"
                  variant="ghost"
                  ariaLabel={t.modelLabel}
                />
              </>
            ) : (
              <>
                <HarnessSelect
                  value={newWorkHarness}
                  onChange={onChangeNewWorkHarness}
                  harnesses={harnesses}
                  notInstalledLabel={t.notInstalled}
                  ariaLabel={t.assistantLabel}
                  direction="up"
                  variant="ghost"
                />
                <span className="composer-sep" aria-hidden="true">
                  /
                </span>
                <ModelSelect
                  harness={newWorkHarness}
                  value={newWorkModel}
                  onChange={onChangeNewWorkModel}
                  harnesses={harnesses}
                  defaultLabel={t.modelDefault}
                  direction="up"
                  variant="ghost"
                  ariaLabel={t.modelLabel}
                />
              </>
            )}
          </div>

          <button
            type="submit"
            className="send-circle-btn"
            disabled={!prompt.trim()}
            title={t.sendShortcut}
            aria-label={t.send}
          >
            <SendIcon />
          </button>
        </div>
      </div>
    </form>
  );
}
