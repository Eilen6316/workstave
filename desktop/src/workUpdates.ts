import type { WorkEvent } from './types';

export const resources = [
  'status',
  'topology',
  'usage',
  'tasks',
  'notifications',
  'facts',
  'conversations',
  'console',
] as const;
export type Resource = (typeof resources)[number];

export function affected(event: WorkEvent): Resource[] {
  const name = event.event_type;
  if (name.startsWith('task.')) return ['status', 'tasks', 'notifications', 'topology', 'usage'];
  if (name.startsWith('conversation.')) return ['conversations', 'topology'];
  if (name.startsWith('fact.') || name.startsWith('work_fact.')) return ['facts', 'topology', 'tasks'];
  if (name === 'mailbox.processing') return ['status', 'topology'];
  if (name === 'mailbox.accepted') return ['status', 'topology', 'facts', 'conversations'];
  if (name.startsWith('usage.')) return ['usage'];
  // Unknown kernel transitions can affect several resources.
  return [...resources];
}
