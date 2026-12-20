import type { Locale, Messages } from './i18n';
import { InspectorStateTab } from './InspectorStateTab';
import { InspectorTasksTab } from './InspectorTasksTab';
import { InspectorUsageTab } from './InspectorUsageTab';
import type {
  HarnessInfo,
  Task,
  TaskDetail,
  TaskInputRef,
  Work,
  WorkEvent,
  WorkFact,
  WorkNotification,
  WorkUsageSummary,
} from './types';

export type InspectorTab = 'state' | 'tasks' | 'usage';

interface InspectorProps {
  locale: Locale;
  t: Messages;
  connected: boolean;
  tab: InspectorTab;
  onTabChange: (tab: InspectorTab) => void;
  onClose: () => void;
  selectedWork: Work | null;
  selectedWorkID: string;
  harnesses: HarnessInfo[];
  facts: WorkFact[];
  notifications: WorkNotification[];
  tasks: Task[];
  events: WorkEvent[];
  usage: WorkUsageSummary | null;
  onUpdateDelegationPolicy: (
    workerHarnesses: string[],
    delegationMode: 'auto' | 'manual',
    maxConcurrentWorkers?: number
  ) => Promise<void>;
  onUpsertFact: (payload: {
    kind: 'requirement' | 'decision';
    key: string;
    value: string;
    expected_revision: number;
  }) => Promise<void>;
  onLoadFactHistory: (kind: string, key: string) => Promise<WorkFact[]>;
  onCreateTask: (payload: {
    title: string;
    goal: string;
    harness: string;
    model?: string;
    acceptance_criteria?: string;
  }) => Promise<void>;
  onLoadTaskDetail: (taskID: string) => Promise<TaskDetail | null>;
  onApproveTask: (taskID: string, harness?: string, model?: string) => Promise<void>;
  onAcceptTask: (taskID: string) => Promise<void>;
  onCancelTask: (taskID: string) => Promise<void>;
  onDeleteTask: (taskID: string) => Promise<void>;
  onReconcileTask: (
    taskID: string,
    resolution: 'retry' | 'cancel' | 'pending_acceptance',
    note: string
  ) => Promise<void>;
  onRevalidateTask: (taskID: string, inputRefs: TaskInputRef[]) => Promise<void>;
}

export function Inspector({
  locale,
  t,
  connected,
  tab,
  onTabChange,
  onClose,
  selectedWork,
  selectedWorkID,
  harnesses,
  facts,
  notifications,
  tasks,
  events,
  usage,
  onUpdateDelegationPolicy,
  onUpsertFact,
  onLoadFactHistory,
  onCreateTask,
  onLoadTaskDetail,
  onApproveTask,
  onAcceptTask,
  onCancelTask,
  onDeleteTask,
  onReconcileTask,
  onRevalidateTask,
}: InspectorProps) {
  const confirmedFacts = facts.filter((f) => f.Status === 'confirmed');

  return (
    <aside className="inspector" aria-label={t.toggleInspector}>
      <div className="inspector-head">
        <div className="seg-tabs" role="tablist">
          <button
            role="tab"
            aria-selected={tab === 'state'}
            className={`seg-tab ${tab === 'state' ? 'active' : ''}`}
            onClick={() => onTabChange('state')}
          >
            <span>{t.tabState}</span>
            {confirmedFacts.length > 0 && <span className="seg-count">{confirmedFacts.length}</span>}
          </button>
          <button
            role="tab"
            aria-selected={tab === 'tasks'}
            className={`seg-tab ${tab === 'tasks' ? 'active' : ''}`}
            onClick={() => onTabChange('tasks')}
          >
            <span>{t.tabTasks}</span>
            {tasks.length > 0 && <span className="seg-count">{tasks.length}</span>}
          </button>
          <button
            role="tab"
            aria-selected={tab === 'usage'}
            className={`seg-tab ${tab === 'usage' ? 'active' : ''}`}
            onClick={() => onTabChange('usage')}
          >
            <span>{t.tabUsage}</span>
          </button>
        </div>
        <button
          type="button"
          className="btn-icon"
          title={t.closePanel}
          aria-label={t.closePanel}
          onClick={onClose}
        >
          <svg
            width="16"
            height="16"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="1.8"
            strokeLinecap="round"
          >
            <path d="M6 6l12 12M18 6L6 18" />
          </svg>
        </button>
      </div>

      <div className="inspector-body">
        {!connected ? (
          <div className="meta-text" style={{ paddingTop: 4 }}>
            {t.daemonOfflineInspector}
          </div>
        ) : (
          <>
            {notifications.length > 0 && (
              <section className="notif-banner" aria-label={t.needsAttention}>
                <div className="notif-title">
                  {t.needsAttention} ({notifications.length})
                </div>
                {notifications.map((n, idx) => (
                  <button
                    key={`${n.kind}-${n.task_id || n.run_id || idx}`}
                    type="button"
                    className="notif-item-btn"
                    onClick={() => {
                      if (n.task_id) onTabChange('tasks');
                    }}
                  >
                    <strong>{t.notificationKind(n.kind)}</strong> · {n.summary}
                  </button>
                ))}
              </section>
            )}

            {tab === 'state' && (
              <InspectorStateTab
                locale={locale}
                t={t}
                selectedWorkID={selectedWorkID}
                facts={facts}
                onUpsertFact={onUpsertFact}
                onLoadFactHistory={onLoadFactHistory}
              />
            )}

            {tab === 'tasks' && (
              <InspectorTasksTab
                t={t}
                selectedWork={selectedWork}
                selectedWorkID={selectedWorkID}
                harnesses={harnesses}
                confirmedFacts={confirmedFacts}
                tasks={tasks}
                onUpdateDelegationPolicy={onUpdateDelegationPolicy}
                onCreateTask={onCreateTask}
                onLoadTaskDetail={onLoadTaskDetail}
                onApproveTask={onApproveTask}
                onAcceptTask={onAcceptTask}
                onCancelTask={onCancelTask}
                onDeleteTask={onDeleteTask}
                onReconcileTask={onReconcileTask}
                onRevalidateTask={onRevalidateTask}
              />
            )}

            {tab === 'usage' && <InspectorUsageTab t={t} usage={usage} events={events} />}
          </>
        )}
      </div>
    </aside>
  );
}
