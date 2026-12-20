import type { Task, Work, HarnessInfo } from './types';

const topics = [
  /tests?|coverage|测试|覆盖/i,
  /review|audit|审查|审计/i,
  /docs?|readme|documentation|文档|说明/i,
  /fix|bug|修复|缺陷/i,
  /css|layout|ui\b|界面|布局/i,
];
export function recommend(goal: string, work: Work, harnesses: HarnessInfo[], history: Task[]) {
  const pool = work.WorkerHarnesses || [];
  const installed = new Set(harnesses.filter((h) => h.installed).map((h) => h.id));
  const candidates = [...new Set(pool.length ? pool : [work.MainHarness, ...installed])].filter((id) =>
    installed.has(id)
  );
  if (!candidates.length) return null;
  const topic = topics.find((pattern) => pattern.test(goal));
  const score = new Map(candidates.map((id) => [id, 0]));
  if (topic)
    for (const task of history) {
      if (
        task.state !== 'completed' ||
        task.needs_revalidation ||
        !score.has(task.harness) ||
        task.work_id !== work.ID
      )
        continue;
      if (topic.test(task.title + ' ' + task.goal))
        score.set(task.harness, score.get(task.harness)! + 1);
    }
  const id = candidates.sort((a, b) => score.get(b)! - score.get(a)!)[0];
  return {
    id,
    reason: score.get(id) ? 'recentMatch' : pool.length ? 'poolMatch' : 'localMatch',
  } as const;
}
