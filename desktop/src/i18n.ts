export type Locale = 'zh-CN' | 'en';

const STORAGE_KEY = 'workstave.locale';

export function initialLocale(): Locale {
  try {
    const saved = window.localStorage.getItem(STORAGE_KEY);
    if (saved === 'zh-CN' || saved === 'en') return saved;
  } catch {
    // ignore storage errors
  }
  if (typeof navigator !== 'undefined' && navigator.language.toLowerCase().startsWith('zh')) {
    return 'zh-CN';
  }
  return 'en';
}

export function saveLocale(locale: Locale): void {
  try {
    window.localStorage.setItem(STORAGE_KEY, locale);
  } catch {
    // ignore storage errors
  }
}

export function formatFactKey(locale: Locale, key: string): string {
  const known: Record<string, { zh: string; en: string }> = {
    auth_method: { zh: '认证方式', en: 'Auth method' },
    access_token_ttl: { zh: '令牌有效期', en: 'Access token lifetime' },
    export_format: { zh: '导出格式', en: 'Export format' },
  };
  if (known[key]) {
    return locale === 'zh-CN' ? known[key].zh : known[key].en;
  }
  return key.replace(/[_-]+/g, ' ');
}

export function formatHarnessName(id: string): string {
  switch (id) {
    case 'claude-code':
      return 'Claude Code';
    case 'codex':
      return 'Codex';
    case 'pi':
      return 'Pi';
    default:
      return id;
  }
}

export function displayConversationName(workID: string, conversationID: string): string {
  const prefix = `${workID}--`;
  if (conversationID.startsWith(prefix) && conversationID.length > prefix.length) {
    return conversationID.slice(prefix.length);
  }
  return conversationID;
}

export interface Messages {
  appName: string;
  langToggle: string;
  daemonConnected: string;
  daemonDisconnected: string;
  daemonOfflineInspector: string;
  retryConnect: string;
  refresh: string;
  copy: string;
  copied: string;
  daemonMissingTitle: string;
  daemonMissingDesc: string;
  daemonUnreachableDesc: string;
  daemonStartHint: string;
  daemonAutoConnectHint: string;
  daemonDiscoveryPath: string;
  preloadMissingTitle: string;
  preloadMissingDesc: string;
  works: string;
  newWork: string;
  createWorkButton: string;
  create: string;
  cancel: string;
  workNameLabel: string;
  workIdPlaceholder: string;
  workDirLabel: string;
  workDirPlaceholder: string;
  browseFolder: string;
  assistantLabel: string;
  noWorksTitle: string;
  noWorksDesc: string;
  noWorksSidebar: string;
  conversations: string;
  newConversation: string;
  conversationNamePlaceholder: string;
  conversationPresets: string[];
  defaultConversationName: string;
  noConversations: string;
  selectConversation: string;
  emptyConversationTitle: string;
  emptyConversationDesc: string;
  starterPrompts: string[];
  sharedContextActive: (count: number) => string;
  viewAllFacts: string;
  revisionPrefix: string;
  mainIdle: string;
  mainProcessing: string;
  mainBlockedUnknown: string;
  queuedCount: (n: number) => string;
  pauseDispatch: string;
  unpauseDispatch: string;
  pausedBanner: string;
  pauseTooltip: string;
  unpauseTooltip: string;
  toggleInspector: string;
  composerPlaceholder: string;
  composerDisabled: string;
  send: string;
  sendShortcut: string;
  roleUser: string;
  roleMain: string;
  thinkingHint: string;
  queuedHint: string;
  tabState: string;
  tabTasks: string;
  tabActivity: string;
  confirmedFacts: string;
  candidateFacts: string;
  noFacts: string;
  needsAttention: string;
  delegateTask: string;
  taskTitlePlaceholder: string;
  taskGoalPlaceholder: string;
  taskCriteriaPlaceholder: string;
  taskHarnessLabel: string;
  noTasks: string;
  accept: string;
  cancelTask: string;
  reconcileHint: string;
  reconcileRetry: string;
  reconcileAccept: string;
  reconcileCancel: string;
  needsRevalidation: string;
  cancelRequestedNote: string;
  dependsOn: string;
  noEvents: string;
  traceability: string;
  hideDetails: string;
  sourceLabel: string;
  basisLabel: string;
  mailboxState: (state: string) => string;
  mailboxResultDetail: (detail: string) => string;
  taskState: (state: string) => string;
  factKind: (kind: string) => string;
  notificationKind: (kind: string) => string;
}

const zh: Messages = {
  appName: 'Workstave',
  langToggle: 'EN',
  daemonConnected: '已连接',
  daemonDisconnected: '未连接',
  daemonOfflineInspector: '启动本地后台服务后，这里会自动同步当前项目的共享共识、委派任务与活动记录。',
  retryConnect: '重新检测连接',
  refresh: '刷新',
  copy: '复制命令',
  copied: '已复制',
  daemonMissingTitle: '先启动本地后台服务',
  daemonMissingDesc:
    'Workstave 桌面端只负责展示与交互，真正的会话、共享状态和后台任务由本地 Daemon 持久持有——关闭窗口也不会中断正在执行的工作。',
  daemonUnreachableDesc: '检测到旧的连接文件，但本地 Daemon 未响应。重新运行启动命令即可恢复。',
  daemonStartHint: '在终端中运行以下命令启动 Daemon：',
  daemonAutoConnectHint: '启动后页面会在 3 秒内自动连接，无需刷新。',
  daemonDiscoveryPath: '连接文件位置',
  preloadMissingTitle: '请在桌面端中打开',
  preloadMissingDesc: '当前处于普通浏览器标签页，无法使用安全本地桥接。请在 desktop 目录运行 npm start。',
  works: '项目',
  newWork: '新建项目',
  createWorkButton: '新建第一个项目',
  create: '创建',
  cancel: '取消',
  workNameLabel: '项目名称',
  workIdPlaceholder: '例如：auth-refactor（留空自动生成）',
  workDirLabel: '本地目录',
  workDirPlaceholder: '选择或输入代码目录（可选）',
  browseFolder: '选择目录',
  assistantLabel: '主助手',
  noWorksTitle: '从一个项目开始',
  noWorksDesc:
    '一个项目可包含多个独立对话（如“需求讨论”“开发实现”）。你在任一对话中确认的结论都会自动共享给其他对话，无需来回复制聊天记录。',
  noWorksSidebar: '尚无项目',
  conversations: '独立对话',
  newConversation: '新建对话',
  conversationNamePlaceholder: '对话主题，如：需求讨论',
  conversationPresets: ['需求讨论', '技术设计', '开发实现', '验收复核'],
  defaultConversationName: '综合讨论',
  noConversations: '暂无对话',
  selectConversation: '选择或新建一个对话',
  emptyConversationTitle: '开始独立对话',
  emptyConversationDesc:
    '本对话拥有独立的历史记录，同时自动读取右侧“共享共识”中已确认的要求与决策。',
  starterPrompts: [
    '认证服务必须使用 JWT，访问令牌有效期设为 30 分钟。',
    '基于当前已确认的共识，列出接下来最关键的 3 个实现步骤。',
    '汇总目前这个项目已经确认了哪些要求和决策？',
  ],
  sharedContextActive: (n) => `已自动加载 ${n} 项共享共识`,
  viewAllFacts: '查看',
  revisionPrefix: 'v',
  mainIdle: '就绪',
  mainProcessing: '处理中',
  mainBlockedUnknown: '待核对 (Unknown)',
  queuedCount: (n) => `${n} 条排队`,
  pauseDispatch: '暂停派发',
  unpauseDispatch: '恢复派发',
  pausedBanner: '已暂停派发新任务与新对话处理；此前已经开始执行的运行会继续完成。',
  pauseTooltip: '仅阻止后续新的派发授权，不中断已授权运行的任务',
  unpauseTooltip: '恢复为该项目授出新的派发权限',
  toggleInspector: '共享共识与任务',
  composerPlaceholder: '发送消息给主助手…（Enter 发送，Shift+Enter 换行）',
  composerDisabled: '请先选择或新建一个对话',
  send: '发送',
  sendShortcut: 'Enter 发送',
  roleUser: '你',
  roleMain: '主助手',
  thinkingHint: '主助手正在结合共享共识思考并处理…',
  queuedHint: '消息已受理，正在排队等待主助手处理…',
  tabState: '共享共识',
  tabTasks: '委派任务',
  tabActivity: '活动流',
  confirmedFacts: '已确认结论',
  candidateFacts: '待定讨论（未生效）',
  noFacts: '暂无已确认共识。当你在对话中明确提出要求或决策时，系统会自动提炼并版本化保存在这里。',
  needsAttention: '需要你确认',
  delegateTask: '新建任务',
  taskTitlePlaceholder: '要交给助手完成的任务标题',
  taskGoalPlaceholder: '具体目标与边界说明',
  taskCriteriaPlaceholder: '验收标准（可选）',
  taskHarnessLabel: '执行助手',
  noTasks: '暂无后台委派任务。你可以把子任务交给 Codex、Claude Code 或 Pi 异步执行。',
  accept: '验收通过',
  cancelTask: '请求取消',
  reconcileHint: '上次执行未收到结束信号。请核对本地文件或结果后再决定下一步：',
  reconcileRetry: '重新执行',
  reconcileAccept: '标记待验收',
  reconcileCancel: '取消任务',
  needsRevalidation: '关联共识已更新，需重新核验',
  cancelRequestedNote: '已发送取消请求，等待进程实际停止',
  dependsOn: '前置依赖',
  noEvents: '暂无持久化事件记录。',
  traceability: '溯源',
  hideDetails: '收起',
  sourceLabel: '来源消息',
  basisLabel: '确认依据',
  mailboxState: (s) =>
    ({
      pending: '已受理 · 排队中',
      processing: '正在处理',
      completed: '已处理',
      unknown: '结果未确认 · 待核对',
    }[s] || s),
  mailboxResultDetail: (d) =>
    ({
      clarification_requested: '需要进一步澄清',
      no_change_extracted: '未产生共识变更',
      explicit_requirement_not_extracted: '未提取到明确要求',
      stale_work_state: '共识版本已更新，本次提案已拒绝',
      invalid_main_response: '回复结构无效，未修改状态',
      harness_run_failed: '助手运行失败',
      terminal_outcome_unobserved: '未观察到结束信号',
    }[d] || d),
  taskState: (s) =>
    ({
      pending: '待执行',
      waiting_deps: '等待前置任务',
      running: '执行中',
      pending_acceptance: '待你验收',
      completed: '已完成',
      failed: '执行失败',
      cancelled: '已取消',
      needs_reconciliation: '结果未确认',
    }[s] || s),
  factKind: (k) => ({ requirement: '要求', decision: '决策' }[k] || k),
  notificationKind: (k) =>
    ({
      task_pending_acceptance: '任务待验收',
      task_needs_reconciliation: '任务结果未确认',
      task_needs_revalidation: '任务需重新核验',
      task_failed: '任务执行失败',
      main_run_unknown: '主助手运行未确认',
    }[k] || k),
};

const en: Messages = {
  appName: 'Workstave',
  langToggle: '中文',
  daemonConnected: 'Online',
  daemonDisconnected: 'Offline',
  daemonOfflineInspector:
    'Start the local Daemon to view shared decisions, delegated tasks, and live activity.',
  retryConnect: 'Check Connection',
  refresh: 'Refresh',
  copy: 'Copy command',
  copied: 'Copied',
  daemonMissingTitle: 'Start the Local Daemon',
  daemonMissingDesc:
    'The desktop app is a thin window over the local Workstave Daemon. Closing this window never stops running tasks or loses shared state.',
  daemonUnreachableDesc:
    'A discovery file was found, but the local Daemon did not respond. Start it again to reconnect.',
  daemonStartHint: 'Run this command in your terminal:',
  daemonAutoConnectHint: 'This window reconnects automatically within 3 seconds once ready.',
  daemonDiscoveryPath: 'Discovery file',
  preloadMissingTitle: 'Launch via Electron',
  preloadMissingDesc:
    'The Electron preload bridge is unavailable in a regular browser tab. Run npm start inside desktop/.',
  works: 'Works',
  newWork: 'New Work',
  createWorkButton: 'Create Your First Work',
  create: 'Create',
  cancel: 'Cancel',
  workNameLabel: 'Work name',
  workIdPlaceholder: 'e.g. auth-refactor (auto if empty)',
  workDirLabel: 'Working folder',
  workDirPlaceholder: 'Choose or type a local folder (optional)',
  browseFolder: 'Browse',
  assistantLabel: 'Main assistant',
  noWorksTitle: 'Start with a Work',
  noWorksDesc:
    'A Work groups multiple independent conversations (like Requirements and Implementation) while automatically sharing confirmed decisions and tasks.',
  noWorksSidebar: 'No Works yet',
  conversations: 'Conversations',
  newConversation: 'New Conversation',
  conversationNamePlaceholder: 'Topic name, e.g. design',
  conversationPresets: ['requirements', 'design', 'implementation', 'review'],
  defaultConversationName: 'general',
  noConversations: 'No conversations',
  selectConversation: 'Select or start a conversation',
  emptyConversationTitle: 'Independent Conversation',
  emptyConversationDesc:
    'Messages here keep a clean, separate history while automatically inheriting all confirmed facts from this Work.',
  starterPrompts: [
    'The authentication service must use JWT with a 30-minute access token lifetime.',
    'Based on the confirmed facts, outline the top 3 implementation steps.',
    'Summarize all confirmed requirements and decisions in this Work so far.',
  ],
  sharedContextActive: (n) => `${n} confirmed shared fact${n === 1 ? '' : 's'} active`,
  viewAllFacts: 'Inspect',
  revisionPrefix: 'v',
  mainIdle: 'Ready',
  mainProcessing: 'Thinking',
  mainBlockedUnknown: 'Needs Check (Unknown)',
  queuedCount: (n) => `${n} queued`,
  pauseDispatch: 'Pause Queue',
  unpauseDispatch: 'Resume Queue',
  pausedBanner: 'New dispatch authorizations are paused. Already authorized runs continue to completion.',
  pauseTooltip: 'Blocks new dispatch authorizations without stopping already running work',
  unpauseTooltip: 'Allow new dispatch authorizations for this Work',
  toggleInspector: 'Shared State & Tasks',
  composerPlaceholder: 'Message the Main assistant… (Enter to send, Shift+Enter for newline)',
  composerDisabled: 'Select or create a conversation first',
  send: 'Send',
  sendShortcut: 'Enter to send',
  roleUser: 'You',
  roleMain: 'Main Assistant',
  thinkingHint: 'Main Assistant is reviewing shared state and responding…',
  queuedHint: 'Message accepted and waiting in the queue…',
  tabState: 'Shared State',
  tabTasks: 'Tasks',
  tabActivity: 'Activity',
  confirmedFacts: 'Confirmed Decisions & Requirements',
  candidateFacts: 'Open Discussion (Unconfirmed)',
  noFacts: 'No shared facts yet. Clear requirements and decisions stated in any conversation are captured here with versions.',
  needsAttention: 'Needs Your Attention',
  delegateTask: 'New Task',
  taskTitlePlaceholder: 'Short task title',
  taskGoalPlaceholder: 'Concrete goal and scope',
  taskCriteriaPlaceholder: 'Acceptance criteria (optional)',
  taskHarnessLabel: 'Worker assistant',
  noTasks: 'No delegated tasks yet. Delegate async work to Codex, Claude Code, or Pi.',
  accept: 'Accept Result',
  cancelTask: 'Request Cancel',
  reconcileHint: 'Previous run ended without a terminal event. Verify real files/changes before choosing:',
  reconcileRetry: 'Retry Run',
  reconcileAccept: 'Mark Pending Accept',
  reconcileCancel: 'Cancel Task',
  needsRevalidation: 'Referenced fact changed · Revalidation needed',
  cancelRequestedNote: 'Cancel requested (awaiting observed stop)',
  dependsOn: 'Depends on',
  noEvents: 'No persisted events yet.',
  traceability: 'Source',
  hideDetails: 'Hide',
  sourceLabel: 'Message',
  basisLabel: 'Basis',
  mailboxState: (s) =>
    ({
      pending: 'Accepted · Queued',
      processing: 'Processing',
      completed: 'Processed',
      unknown: 'Unconfirmed · Needs Check',
    }[s] || s),
  mailboxResultDetail: (d) =>
    ({
      clarification_requested: 'Clarification requested',
      no_change_extracted: 'No state change',
      explicit_requirement_not_extracted: 'Requirement not extracted',
      stale_work_state: 'Rejected: shared state changed concurrently',
      invalid_main_response: 'Invalid structured reply (state unchanged)',
      harness_run_failed: 'Assistant run failed',
      terminal_outcome_unobserved: 'Terminal outcome unobserved',
    }[d] || d),
  taskState: (s) =>
    ({
      pending: 'Queued',
      waiting_deps: 'Waiting on Dependency',
      running: 'Running',
      pending_acceptance: 'Ready for Review',
      completed: 'Accepted',
      failed: 'Failed',
      cancelled: 'Cancelled',
      needs_reconciliation: 'Needs Check',
    }[s] || s),
  factKind: (k) => ({ requirement: 'Requirement', decision: 'Decision' }[k] || k),
  notificationKind: (k) =>
    ({
      task_pending_acceptance: 'Task ready for acceptance',
      task_needs_reconciliation: 'Task outcome unconfirmed',
      task_needs_revalidation: 'Task needs revalidation',
      task_failed: 'Task failed',
      main_run_unknown: 'Main Run unconfirmed',
    }[k] || k),
};

export const dictionaries: Record<Locale, Messages> = {
  'zh-CN': zh,
  en,
};
