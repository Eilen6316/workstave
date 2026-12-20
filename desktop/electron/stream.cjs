// Each subscription owns one HTTP request. The renderer owns the last applied
// cursor, so an event queued for a closed view cannot advance the next subscription.
async function readStream({ info, workID, afterCursor, signal, emit, idleMs = 45000 }) {
  const idle = new AbortController();
  const headers = { Authorization: 'Bearer ' + info.token, Accept: 'text/event-stream' };
  if (afterCursor > 0) headers['Last-Event-ID'] = String(afterCursor);
  const url = info.url + '/v1/works/' + encodeURIComponent(workID) + '/events/stream';
  let timer;
  function heartbeat() {
    clearTimeout(timer);
    timer = setTimeout(() => idle.abort(), idleMs);
  }
  heartbeat();
  try {
    const response = await fetch(url, {
      headers,
      signal: AbortSignal.any([signal, idle.signal]),
    });
    if (!response.ok || !response.body) throw new Error('Event stream HTTP ' + response.status);
    emit('stream-ready', workID);
    const decoder = new TextDecoder();
    let buffer = '';
    let cursor = afterCursor;
    for await (const chunk of response.body) {
      if (signal.aborted) return;
      heartbeat();
      buffer += decoder.decode(chunk, { stream: true });
      const frames = buffer.split(/\r?\n\r?\n/);
      buffer = frames.pop();
      for (const frame of frames) {
        const lines = frame.split(/\r?\n/);
        const data = lines.filter(line => line.startsWith('data:')).map(line => line.slice(5));
        if (!data.length) continue;
        const evt = JSON.parse(data.join('\n'));
        if (evt.work_id !== workID) throw new Error('Unexpected event project');
        if (['live.delta', 'live.console', 'live.clear'].includes(evt.event_type)) {
          emit('live', evt);
        } else {
          if (!Number.isSafeInteger(evt.cursor) || evt.cursor < 1) throw new Error('Invalid event cursor');
          if (evt.cursor <= cursor) continue;
          emit('event', evt);
          cursor = evt.cursor;
        }
      }
    }
    if (!signal.aborted) throw new Error('Event stream closed');
  } finally {
    clearTimeout(timer);
  }
}

module.exports = { readStream };
