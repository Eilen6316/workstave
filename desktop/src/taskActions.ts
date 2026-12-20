import type { ComponentProps } from 'react';
import type { TasksWorkspace } from './TasksWorkspace';
import type { WorkstaveAPI } from './types';

type Props = ComponentProps<typeof TasksWorkspace>;
type Actions = Pick<Props, Extract<keyof Props, `on${string}Task${string}`>>;

export function taskActions(
  api: WorkstaveAPI,
  workID: string,
  refresh: (id: string) => Promise<void>,
  report: (error: unknown) => void,
  clearError: () => void
): Actions {
  async function load<T>(request: Promise<T>) {
    try {
      return await request;
    } catch (err) {
      report(err);
      return null;
    }
  }

  async function update(request: Promise<unknown>) {
    try {
      await request;
      if (workID) await refresh(workID);
    } catch (err) {
      report(err);
    }
  }

  return {
    onCreateTask: async (payload) => {
      if (!workID) return false;
      clearError();
      const result = await load(api.createTask(workID, payload));
      if (!result) return false;
      await refresh(workID);
      return true;
    },
    onLoadTaskDetail: (id) => load(api.getTaskDetail(id)),
    onLoadTaskDiff: (id) => load(api.getTaskDiff(id)),
    onMergeTaskWorktree: async (id) => {
      const result = await load(api.mergeTaskWorktree(id, true));
      if (result && workID) await refresh(workID);
      return result;
    },
    onApproveTask: (id, harness, model) => update(api.approveTask(id, harness || '', model || '')),
    onAcceptTask: (id) => update(api.acceptTask(id)),
    onCancelTask: (id) => update(api.cancelTask(id)),
    onDeleteTask: (id) => update(api.deleteTask(id)),
    onReconcileTask: async (id, resolution, note) => {
      clearError();
      const result = await load(api.reconcileTask(id, resolution, note));
      if (!result) return false;
      await refresh(workID);
      return true;
    },
    onRevalidateTask: (id, refs) =>
      update(api.revalidateTask(id, { input_refs: refs, reset_to_pending: true })),
  };
}
