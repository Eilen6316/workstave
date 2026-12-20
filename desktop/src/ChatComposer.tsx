import { useLayoutEffect, type RefObject } from 'react';
import { HarnessSelect, ModelSelect } from './HarnessSelect';
import { ArrowUpIcon, TasksIcon, XIcon } from './icons';
import type { Messages } from './i18n';
import type { HarnessInfo, Work, WorkQueueStatus } from './types';

export interface ChatComposerProps {
  t: Messages;
  selectedWork: Work | null;
  status: WorkQueueStatus | null;
  harnesses: HarnessInfo[];
  newWorkHarness: string;
  newWorkModel: string;
  sending: boolean;
  prompt: string;
  composerRef: RefObject<HTMLTextAreaElement | null>;
  onSwitchWorkHarness: (h: string) => void;
  onChangeNewWorkHarness: (h: string) => void;
  onPromptChange: (val: string) => void;
  onSubmitMessage: () => void;
  onUpdateWorkModel: (m: string) => void;
  onChangeNewWorkModel: (m: string) => void;
  onOpenTasksView: () => void;
}
export function ChatComposer({
  t,
  selectedWork,
  status,
  harnesses,
  newWorkHarness,
  newWorkModel,
  sending,
  prompt,
  composerRef,
  onSwitchWorkHarness,
  onChangeNewWorkHarness,
  onPromptChange,
  onSubmitMessage,
  onUpdateWorkModel,
  onChangeNewWorkModel,
  onOpenTasksView,
}: ChatComposerProps) {
  useLayoutEffect(() => {
    const el = composerRef.current;
    if (!el) return;
    el.style.height = 'auto';
    el.style.height = `${Math.min(el.scrollHeight, 150)}px`;
  }, [composerRef, prompt]);

  useLayoutEffect(() => {
    const fade = composerRef.current?.closest('.nx-composer-fade');
    const stage = fade?.parentElement;
    if (!fade || !stage) return;
    const observer = new ResizeObserver(() => {
      stage.style.setProperty(
        '--composer-height',
        Math.ceil(fade.getBoundingClientRect().height) + 'px'
      );
    });
    observer.observe(fade);
    return () => {
      observer.disconnect();
      stage.style.removeProperty('--composer-height');
    };
  }, [composerRef]);
  return (
    <div className="nx-composer-fade">
      <form
        className="nx-composer"
        onSubmit={(e) => {
          e.preventDefault();
          onSubmitMessage();
        }}
      >
        <div className="nx-composer-bar">
          <div className="nx-composer-left">
            {selectedWork ? (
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
            ) : (
              <HarnessSelect
                value={newWorkHarness}
                onChange={onChangeNewWorkHarness}
                harnesses={harnesses}
                notInstalledLabel={t.notInstalled}
                ariaLabel={t.assistantLabel}
                direction="up"
                variant="ghost"
              />
            )}
          </div>

          <textarea
            ref={composerRef}
            className="nx-composer-input"
            rows={1}
            placeholder={t.composerPlaceholder}
            value={prompt}
            onChange={(e) => onPromptChange(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
                e.preventDefault();
                onSubmitMessage();
              }
            }}
          />

          <div className="nx-composer-right">
            {prompt && (
              <button
                className="nx-composer-icon-btn"
                type="button"
                title={t.clearDraft}
                aria-label={t.clearDraft}
                onClick={() => onPromptChange('')}
              >
                <XIcon size={14} />
              </button>
            )}
            {selectedWork ? (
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
            ) : (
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
            )}

            {selectedWork && (
              <button
                type="button"
                className="nx-composer-icon-btn"
                title={t.delegateTask}
                aria-label={t.delegateTask}
                onClick={onOpenTasksView}
              >
                <TasksIcon size={16} />
              </button>
            )}

            <button
              type="submit"
              className="nx-send-btn"
              data-ready={prompt.trim() ? '' : undefined}
              disabled={sending || !prompt.trim()}
              title={t.sendShortcut}
              aria-label={t.send}
            >
              <ArrowUpIcon size={16} />
            </button>
          </div>
        </div>
      </form>
    </div>
  );
}
