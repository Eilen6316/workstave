const { contextBridge, ipcRenderer } = require('electron');

async function request(method, apiPath, body) {
  const res = await ipcRenderer.invoke('workstave:request', { method, path: apiPath, body });
  if (res && res.ok === false) {
    throw new Error(res.error || 'Daemon request failed');
  }
  return res && 'data' in res ? res.data : res;
}

contextBridge.exposeInMainWorld('workstave', {
  searchMessages: (query, before) => request("POST", "/v1/messages/search", {query,before}),
  inspectProject: (workID, parts) => ipcRenderer.invoke("workstave:files", {workID, parts}),
  updates: action => ipcRenderer.invoke("workstave:updates", action),
  notifyTask: (state, zh) => ipcRenderer.invoke("workstave:notify", state, zh),
  getRuntimeMeta: () => ipcRenderer.invoke('workstave:runtime-meta'),
  startDaemon: () => ipcRenderer.invoke('workstave:start-daemon'),
  pickDirectory: () => ipcRenderer.invoke('workstave:pick-directory'),
  copyText: (text) => ipcRenderer.invoke('workstave:copy-text', text),
  health: () => request('GET', '/v1/health'),
  listHarnesses: () => request('GET', '/v1/harnesses'),
  listWorks: (includeArchived = false) =>
    request('GET', includeArchived ? '/v1/works?include_archived=1' : '/v1/works'),
  createWork: (payload) => request('POST', '/v1/works', payload),
  getWork: (workID) => request('GET', `/v1/works/${encodeURIComponent(workID)}`),
  archiveWork: (workID, archived) =>
    request('POST', `/v1/works/${encodeURIComponent(workID)}/archive`, { archived }),
  deleteWork: (workID) => request('DELETE', `/v1/works/${encodeURIComponent(workID)}`),
  switchWorkHarness: (workID, harness, model = '') =>
    request('POST', `/v1/works/${encodeURIComponent(workID)}/harness`, { harness, model }),
  updateWorkModel: (workID, model) =>
    request('POST', `/v1/works/${encodeURIComponent(workID)}/model`, { model }),
  updateDelegationPolicy: (workID, workerHarnesses, delegationMode, maxConcurrentWorkers) =>
    request('POST', `/v1/works/${encodeURIComponent(workID)}/delegation-policy`, {
      worker_harnesses: workerHarnesses,
      delegation_mode: delegationMode,
      ...(typeof maxConcurrentWorkers === 'number'
        ? { max_concurrent_workers: maxConcurrentWorkers }
        : {}),
    }),
  getWorkConsole: (workID) => request('GET', `/v1/works/${encodeURIComponent(workID)}/console`),
  getWorkStatus: (workID) => request('GET', `/v1/works/${encodeURIComponent(workID)}/status`),
  getWorkTopology: (workID) => request('GET', `/v1/works/${encodeURIComponent(workID)}/topology`),
  getWorkUsage: (workID) => request('GET', `/v1/works/${encodeURIComponent(workID)}/usage`),
  upsertWorkFact: (workID, payload) =>
    request('POST', `/v1/works/${encodeURIComponent(workID)}/facts`, payload),
  getWorkFactHistory: (workID, kind, key) =>
    request(
      'GET',
      `/v1/works/${encodeURIComponent(workID)}/facts/history?kind=${encodeURIComponent(
        kind
      )}&key=${encodeURIComponent(key)}`
    ),
  getWorkNotifications: (workID) => request('GET', `/v1/works/${encodeURIComponent(workID)}/notifications`),
  setPaused: (workID, paused) =>
    request('POST', `/v1/works/${encodeURIComponent(workID)}/${paused ? 'pause' : 'unpause'}`),
  listConversations: (workID, includeArchived = false) =>
    request(
      'GET',
      `/v1/works/${encodeURIComponent(workID)}/conversations${
        includeArchived ? '?include_archived=1' : ''
      }`
    ),
  createConversation: (workID, id) =>
    request('POST', `/v1/works/${encodeURIComponent(workID)}/conversations`, id ? { id } : {}),
  renameConversation: (conversationID, title) =>
    request('POST', `/v1/conversations/${encodeURIComponent(conversationID)}/title`, { title }),
  archiveConversation: (conversationID, archived) =>
    request('POST', `/v1/conversations/${encodeURIComponent(conversationID)}/archive`, { archived }),
  deleteConversation: (conversationID) =>
    request('DELETE', `/v1/conversations/${encodeURIComponent(conversationID)}`),
  listMessages: (conversationID, before) =>
    request('GET', `/v1/conversations/${encodeURIComponent(conversationID)}/messages?limit=100` +
      (before ? '&before=' + encodeURIComponent(before) : '')),
  sendMessage: (conversationID, messageID, body) =>
    request('POST', `/v1/conversations/${encodeURIComponent(conversationID)}/messages`, {
      message_id: messageID,
      body,
    }),
  listTasks: (workID) => request('GET', `/v1/works/${encodeURIComponent(workID)}/tasks`),
  getTaskDetail: (taskID) => request('GET', `/v1/tasks/${encodeURIComponent(taskID)}`),
  createTask: (workID, payload) =>
    request('POST', `/v1/works/${encodeURIComponent(workID)}/tasks`, payload),
  approveTask: (taskID, harness = '', model = '') =>
    request('POST', `/v1/tasks/${encodeURIComponent(taskID)}/approve`, { harness, model }),
  acceptTask: (taskID) => request('POST', `/v1/tasks/${encodeURIComponent(taskID)}/accept`),
  cancelTask: (taskID) => request('POST', `/v1/tasks/${encodeURIComponent(taskID)}/cancel`),
  deleteTask: (taskID) => request('DELETE', `/v1/tasks/${encodeURIComponent(taskID)}`),
  reconcileTask: (taskID, resolution, note) =>
    request('POST', `/v1/tasks/${encodeURIComponent(taskID)}/reconcile`, { resolution, note }),
  revalidateTask: (taskID, payload) =>
    request('POST', `/v1/tasks/${encodeURIComponent(taskID)}/revalidate`, payload),
  getTaskDiff: (taskID) => request('GET', `/v1/tasks/${encodeURIComponent(taskID)}/diff`),
  mergeTaskWorktree: (taskID, cleanupWorktree = true) =>
    request('POST', `/v1/tasks/${encodeURIComponent(taskID)}/merge`, {
      cleanup_worktree: cleanupWorktree,
    }),
  listEvents: (workID, after = 0, limit = 100) =>
    request('GET', `/v1/works/${encodeURIComponent(workID)}/events?after=${after}&limit=${limit}`),
  subscribeEvents: (workID, afterCursor = 0) =>
    ipcRenderer.invoke('workstave:stream:start', { workID, afterCursor }),
  unsubscribeEvents: () => ipcRenderer.invoke('workstave:stream:stop'),
  onEvent: (handler) => {
    const wrapped = (_evt, payload) => handler(payload);
    ipcRenderer.on('workstave:event', wrapped);
    return () => ipcRenderer.removeListener('workstave:event', wrapped);
  },
  onLive: (handler) => {
    const wrapped = (_evt, payload) => handler(payload);
    ipcRenderer.on('workstave:live', wrapped);
    return () => ipcRenderer.removeListener('workstave:live', wrapped);
  },
  onStreamReady: (handler) => {
    const wrapped = (_evt, id) => handler(id);
    ipcRenderer.on('workstave:stream-ready', wrapped);
    return () => ipcRenderer.removeListener('workstave:stream-ready', wrapped);
  },
  onStreamError: (handler) => {
    const wrapped = (_evt, msg) => handler(msg);
    ipcRenderer.on('workstave:stream-error', wrapped);
    return () => ipcRenderer.removeListener('workstave:stream-error', wrapped);
  },
});
