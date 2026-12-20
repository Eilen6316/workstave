import type { LiveEvent } from './types';

export interface LiveReply {
  key: string;
  work: string;
  chat: string;
  run?: string;
  task?: string;
  harness?: string;
  text: string;
  interrupted: boolean;
}

// Run IDs are scoped to the subscribed project. Older adapters can omit them.
export function applyFrames(previous: LiveReply[], frames: LiveEvent[]) {
  const replies = new Map(previous.map(reply => [reply.key, reply]));
  for (const frame of frames) {
    const { work_id: work, conversation_id: chat = '', run_id: run, task_id: task } = frame;
    const key = JSON.stringify([work, chat, run || null, run ? null : task || frame.message_id]);
    if (frame.event_type === 'live.delta' && frame.delta) {
      const existing = replies.get(key);
      replies.set(key, {
        key, work, chat, run, task: task || existing?.task, harness: frame.harness || existing?.harness,
        text: (existing?.text || '') + frame.delta, interrupted: false,
      });
    } else if (frame.event_type === 'live.clear') {
      // Terminal frames may only carry a run ID. Never clear an unrelated reply.
      const reply = replies.get(key) || (run && !chat && Array.from(replies.values()).find(
        item => item.work === work && item.run === run
      ));
      if (!reply) continue;
      if (frame.outcome === 'completed') replies.delete(reply.key);
      else replies.set(reply.key, { ...reply, interrupted:true });
    }
  }
  return [...replies.values()];
}
