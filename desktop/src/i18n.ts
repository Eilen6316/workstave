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

export function formatTokens(n: number): string {
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(2)}M`;
  if (n >= 10_000) return `${(n / 1_000).toFixed(1)}k`;
  if (n >= 1_000) return `${(n / 1_000).toFixed(2)}k`;
  return String(n);
}

export function formatUSD(cost: number): string {
  if (cost < 0.01) return `$${cost.toFixed(4)}`;
  return `$${cost.toFixed(3)}`;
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

export function displayConversationName(
  workID: string,
  conversationID: string,
  title?: string,
  untitledFallback = 'New chat'
): string {
  if (title && title.trim()) {
    return title.trim();
  }
  const prefix = `${workID}--`;
  if (conversationID.startsWith(prefix) && conversationID.length > prefix.length) {
    return conversationID.slice(prefix.length);
  }
  if (/^c-[0-9a-f]{8,}$/i.test(conversationID)) {
    return untitledFallback;
  }
  return conversationID;
}

export interface Messages {
  flow: string;
  unknownDeps: string;
  onlyRunning: string;
  recentOutput: string;
  noOutput: string;
  timeline: string;
  allEvents: string;
  taskEvents: string;
  progress: string;
  waiting: string;
  otherState: string;
  deliveries: string;
  noArtifacts: string;
  partialData: string;
  readingResults: string;
  branchChanges: string;
  attentionCenter: string;
  blockedTasks: string;
  decisions: string;
  issues: string;
  failedHint: string;
  files: string;
  fileFail: string;
  pickFile: string;
  noDir: string;
  emptyFolder: string;
  unified: string;
  splitDiff: string;
  closeTab: string;
  openChats: string;
  resize: string;
  messageSearch: string;
  searchMessages: string;
  moreHits: string;
  searchFailed: string;
  favorite: string;
  unfavorite: string;
  pinProject: string;
  unpinProject: string;
  onlyFavorites: string;
  marksError: string;
  templates: string;
  appendTemplate: string;
  goalLabel: string;
  goalDraft: string;
  recommend: string;
  adopt: string;
  recentMatch: string;
  poolMatch: string;
  localMatch: string;
  resume: string;
  teamActivity: string;
  draft: string;
  clearDraft: string;
  draftWarning: string;
  commands: string;
  toggleTheme: string;
  setup: string;
  advanced: string;
  installHint: string;
  appName: string;
  langToggle: string;
  daemonConnected: string;
  daemonDisconnected: string;
  daemonOfflineInspector: string;
  retryConnect: string;
  refresh: string;
  copy: string;
  copyCode: string;
  copied: string;
  daemonMissingTitle: string;
  daemonMissingDesc: string;
  daemonUnreachableDesc: string;
  daemonStartButton: string;
  daemonStarting: string;
  daemonStartHint: string;
  daemonAutoConnectHint: string;
  daemonDiscoveryPath: string;
  showTerminalCommand: string;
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
  modelLabel: string;
  modelDefault: (name?: string) => string;
  notInstalled: string;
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
  welcomeGreeting: string;
  switchWork: string;
  close: string;
  closePanel: string;
  rename: string;
  archive: string;
  unarchive: string;
  deleteItem: string;
  moreActions: string;
  archivedLabel: (n: number) => string;
  confirmDeleteWorkTitle: (id: string) => string;
  confirmDeleteWorkDesc: string;
  confirmDeleteConvTitle: (title: string) => string;
  confirmDeleteConvDesc: string;
  convReferencedByFactsHint: string;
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
  streamingBadge: string;
  partialInterruptedBadge: string;
  switchHarnessSafeOnly: string;
  tabState: string;
  tabTasks: string;
  tabUsage: string;
  confirmedFacts: string;
  candidateFacts: string;
  addFact: string;
  editFact: string;
  save: string;
  factKeyPlaceholder: string;
  factValuePlaceholder: string;
  factHistory: string;
  noFacts: string;
  needsAttention: string;
  delegateTask: string;
  taskTitlePlaceholder: string;
  taskGoalPlaceholder: string;
  taskCriteriaPlaceholder: string;
  taskHarnessLabel: string;
  noTasks: string;
  accept: string;
  approveAndRun: string;
  awaitingApproval: string;
  delegationPolicyTitle: string;
  workerPoolLabel: string;
  workerPoolAuto: string;
  delegationModeAuto: string;
  delegationModeManual: string;
  maxConcurrentWorkersLabel: string;
  worktreeBranchLabel: string;
  workerEventLabel: string;
  navChats: string;
  navTasks: string;
  navMembers: string;
  navFacts: string;
  searchPlaceholder: string;
  chatInfoTitle: string;
  sharedNoticeTitle: string;
  typingIndicator: string;
  meLabel: string;
  sendHint: string;
  noSearchResults: string;
  activeMembers: string;
  emptyChatGuide: string;
  viewDiff: string;
  hideDiff: string;
  mergeToMain: string;
  merging: string;
  mergedNotice: (target: string, sha: string) => string;
  diffNoChanges: string;
  diffTruncated: string;
  commitsAheadLabel: (n: number) => string;
  uncommittedFilesLabel: (n: number) => string;
  consoleTitle: string;
  consoleAll: string;
  consoleEmpty: string;
  consoleClear: string;
  consoleShortcut: string;
  cancelTask: string;
  deleteTask: string;
  workerRunningHint: (elapsedSec: number) => string;
  revalidateTask: string;
  taskRunsLabel: string;
  taskArtifactsLabel: string;
  artifactVerified: string;
  artifactUnverified: string;
  usageTotalTokens: string;
  usageByHarness: string;
  usageInput: string;
  usageOutput: string;
  usageCacheRead: string;
  usageCacheWrite: string;
  usageRuns: (n: number) => string;
  usageUnreported: string;
  usageUnreportedCount: (n: number) => string;
  usageNoData: string;
  usageReportedCost: string;
  rawActivityToggle: string;
  viewChat: string;
  viewTopology: string;
  topoTitle: string;
  topoConversationsCol: string;
  topoMainCol: string;
  topoWorkersCol: string;
  topoLogicalSession: string;
  topoNativeBinding: string;
  topoUnbound: string;
  topoSharedStateNode: string;
  topoMessagesCount: (n: number) => string;
  topoJoinAfter: string;
  topoNoWorkers: string;
  topoOpenTaskPanel: string;
  reviewResult: string;
  recordChanged: string;
  reviewNote: string;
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
  flow: '任务流程',
  unknownDeps: '缺失或循环依赖',
  onlyRunning: '仅看执行中',
  recentOutput: '最近输出',
  noOutput: '尚未收到本次执行的输出',
  timeline: '最近执行记录',
  allEvents: '全部事件',
  taskEvents: '任务事件',
  progress: '任务进度',
  waiting: '等待中',
  otherState: '其他状态',
  deliveries: '成果汇总',
  noArtifacts: '未记录交付产物',
  partialData: '部分记录不可用，请刷新后核对',
  readingResults: '正在读取成果',
  branchChanges: '分支改动',
  attentionCenter: '异常与待办',
  blockedTasks: '依赖受阻',
  decisions: '待处理',
  issues: '异常',
  failedHint: '查看执行记录和文件改动，确认是否已有部分写入。',
  files: '项目文件',
  fileFail: '无法读取。仅支持项目内不超过 256 KiB 的 UTF-8 文本。',
  pickFile: '选择文件进行只读预览',
  noDir: '当前项目未设置工作目录',
  emptyFolder: '空目录',
  unified: '统一视图',
  splitDiff: '并排对比',
  closeTab: '关闭标签',
  openChats: '打开的对话',
  resize: '调整大小，双击重置',
  messageSearch: '跨项目搜索消息',
  searchMessages: '搜索',
  moreHits: '更多结果',
  searchFailed: '搜索失败，请检查本地服务版本或重试',
  favorite: '收藏项目',
  unfavorite: '取消收藏',
  pinProject: '置顶项目',
  unpinProject: '取消置顶',
  onlyFavorites: '仅看收藏',
  marksError: '偏好仅在本次运行中保留',
  templates: '任务模板',
  appendTemplate: '在现有内容后追加模板',
  goalLabel: '描述一下你想完成的事',
  goalDraft: '根据目标建议项目名。创建后目标会填入草稿，发送前可修改。',
  recommend: '推荐助手',
  adopt: '采用建议',
  recentMatch: '本项目有已验收的同类任务',
  poolMatch: '来自本项目已安装的协作助手',
  localMatch: '本机可用的项目助手',
  resume: '恢复上次工作',
  teamActivity: '实时协作',
  draft: '草稿',
  clearDraft: '清空草稿',
  draftWarning: '本地存储不可用，草稿只能保留在当前窗口。',
  commands: '命令面板',
  toggleTheme: '切换深浅主题',
  setup: '环境检查',
  advanced: '更多设置',
  installHint: '请先安装并配置 Claude Code、Codex 或 Pi，然后点击刷新。',
  appName: 'Workstave',
  langToggle: 'EN',
  daemonConnected: '已连接',
  daemonDisconnected: '未连接',
  daemonOfflineInspector: '启动本地后台服务后，这里会自动同步当前项目的共享共识、委派任务与活动记录。',
  retryConnect: '重新检测连接',
  refresh: '刷新',
  copy: '复制命令',
  copyCode: '复制',
  copied: '已复制',
  daemonMissingTitle: '启动本地后台服务即可开始',
  daemonMissingDesc:
    'Workstave 桌面端连接本地后台服务。关闭窗口不会中断后台任务，也不会丢失共享共识。',
  daemonUnreachableDesc: '检测到旧的连接文件，但本地服务 未响应。点击下方按钮重新启动即可。',
  daemonStartButton: '一键启动本地服务',
  daemonStarting: '正在启动本地服务…',
  daemonStartHint: '或手动在终端运行：',
  daemonAutoConnectHint: '启动完成后将自动进入工作区。',
  daemonDiscoveryPath: '连接文件位置',
  showTerminalCommand: '手动终端命令',
  preloadMissingTitle: '请在桌面端中打开',
  preloadMissingDesc: '当前处于普通浏览器标签页，无法使用安全本地桥接。请在 desktop 目录运行 npm start。',
  works: '项目',
  newWork: '新建项目',
  createWorkButton: '项目设置',
  create: '创建',
  cancel: '取消',
  workNameLabel: '项目名称',
  workIdPlaceholder: '例如：auth-refactor（留空自动生成）',
  workDirLabel: '本地目录',
  workDirPlaceholder: '选择或输入代码目录（可选）',
  browseFolder: '选择目录',
  assistantLabel: '主助手',
  modelLabel: '模型',
  modelDefault: (name) => (name ? `默认 (${name})` : '使用本地默认配置'),
  notInstalled: '未安装',
  noWorksTitle: '想让助手帮你做什么？',
  noWorksDesc: '直接在下方输入目标，发送后会自动创建项目和对话。需要指定代码目录时，先选择项目设置。',
  noWorksSidebar: '尚无项目',
  conversations: '对话',
  newConversation: '新建对话',
  conversationNamePlaceholder: '对话主题',
  conversationPresets: ['需求讨论', '技术设计', '开发实现', '验收复核'],
  defaultConversationName: '新对话',
  noConversations: '暂无对话',
  selectConversation: '开始一段新对话',
  emptyConversationTitle: '新对话',
  emptyConversationDesc:
    '每段对话只保留自己的聊天上下文，但自动共享同一项目下的已确认共识，无需重复解释背景。',
  welcomeGreeting: '今天要推进什么工作？',
  switchWork: '切换项目',
  close: '关闭',
  closePanel: '收起侧栏',
  rename: '重命名',
  archive: '归档',
  unarchive: '恢复',
  deleteItem: '彻底删除',
  moreActions: '更多操作',
  archivedLabel: (n) => `已归档 (${n})`,
  confirmDeleteWorkTitle: (id) => `彻底删除项目“${id}”？`,
  confirmDeleteWorkDesc:
    '将永久删除该项目在 Workstave 中的所有对话、共享共识、任务和运行记录。此操作不可恢复，但不会删除你电脑本地目录里的代码文件。',
  confirmDeleteConvTitle: (title) => `彻底删除对话“${title}”？`,
  confirmDeleteConvDesc:
    '将永久删除该对话的聊天记录且不可恢复。若该对话曾产生已确认的共享共识，系统会拒绝彻底删除以保留溯源，建议改用“归档”。',
  convReferencedByFactsHint:
    '该对话包含已确认共识的来源记录，为保留溯源已阻止彻底删除。请使用“归档”将其从列表隐藏。',
  starterPrompts: ['帮我把这个需求拆成可执行的步骤：', '请检查下面的代码并指出风险：', '帮我对比两个方案：'],
  sharedContextActive: (n) => `已自动加载 ${n} 项共享共识`,
  viewAllFacts: '查看',
  revisionPrefix: 'v',
  mainIdle: '就绪',
  mainProcessing: '处理中',
  mainBlockedUnknown: '结果待核对',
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
  streamingBadge: '实时生成中（临时预览）',
  partialInterruptedBadge: '未完成（运行中断，未作为最终答复保存）',
  switchHarnessSafeOnly: '助手空闲时可切换，现有对话和共识会保留',
  tabState: '共享共识',
  tabTasks: '委派任务',
  tabUsage: '用量',
  confirmedFacts: '已确认结论',
  candidateFacts: '待定讨论（未生效）',
  addFact: '添加共识',
  editFact: '修改',
  save: '保存',
  factKeyPlaceholder: '键名（如 auth_method）',
  factValuePlaceholder: '确认的内容（如 JWT）',
  factHistory: '修订历史',
  noFacts: '暂无已确认共识。对话中明确的要求会自动保存在这里，也可以手动添加或修订。',
  needsAttention: '需要你确认',
  delegateTask: '新建任务',
  taskTitlePlaceholder: '标题（可选，默认使用目标开头）',
  taskGoalPlaceholder: '你希望助手完成什么？',
  taskCriteriaPlaceholder: '验收标准（可选）',
  taskHarnessLabel: '执行助手',
  noTasks: '暂无后台委派任务。你可以把子任务交给 Codex、Claude Code 或 Pi 异步执行。',
  accept: '验收通过',
  approveAndRun: '批准并执行',
  awaitingApproval: '待你批准',
  delegationPolicyTitle: '助手分工设置',
  workerPoolLabel: '允许派发的助手（不选则由主助手自动决定）',
  workerPoolAuto: '自动选择',
  delegationModeAuto: '自动派发',
  delegationModeManual: '确认后再派发',
  maxConcurrentWorkersLabel: '同时执行的任务数',
  worktreeBranchLabel: '隔离分支',
  workerEventLabel: '任务已完成，等待主助手复核',
  navChats: '消息',
  navTasks: '任务',
  navMembers: '成员',
  navFacts: '共识',
  searchPlaceholder: '搜索当前项目对话或切换项目',
  chatInfoTitle: '聊天信息',
  sharedNoticeTitle: '群公告 · 共享共识',
  typingIndicator: '对方正在输入…',
  meLabel: '我',
  sendHint: 'Enter 发送 · Shift+Enter 换行',
  noSearchResults: '没有找到匹配的对话',
  activeMembers: '协作会话成员',
  emptyChatGuide: '在下方输入框直接发消息即可开始。所有对话自动共享当前工作区的共识与任务状态。',
  viewDiff: '查看改动',
  hideDiff: '收起改动',
  mergeToMain: '合并到主分支',
  merging: '合并中…',
  mergedNotice: (target, sha) => `已合并到 ${target} (${sha.slice(0, 8)})`,
  diffNoChanges: '该隔离分支暂无新增代码改动。',
  diffTruncated: '（Diff 过长，已截断显示前 64KB）',
  commitsAheadLabel: (n) => `领先 ${n} 个提交`,
  uncommittedFilesLabel: (n) => `${n} 个未提交文件`,
  consoleTitle: '执行终端',
  consoleAll: '全部',
  consoleEmpty: '暂无实时执行输出。当助手 运行工具、Shell 命令或分配任务时，这里会实时打印完整过程。',
  consoleClear: '清空',
  consoleShortcut: '执行终端 (Ctrl+`)',
  cancelTask: '请求取消',
  deleteTask: '删除',
  workerRunningHint: (s) => `后台执行中 · 已耗时 ${s}s`,
  revalidateTask: '更新至最新共识并重验',
  taskRunsLabel: '执行尝试',
  taskArtifactsLabel: '交付产物',
  artifactVerified: '已校验',
  artifactUnverified: '未校验',
  usageTotalTokens: '当前项目 Token 消耗',
  usageByHarness: '按助手统计',
  usageInput: '新输入',
  usageOutput: '输出',
  usageCacheRead: '缓存读取',
  usageCacheWrite: '缓存写入',
  usageRuns: (n) => `${n} 次运行`,
  usageUnreported: '未上报用量',
  usageUnreportedCount: (n) => `另有 ${n} 次运行未上报用量（不按 0 计）`,
  usageNoData: '当前项目尚无运行记录。开始对话或委派任务后，这里会实时统计各助手 的 Token 消耗。',
  usageReportedCost: '已上报费用',
  rawActivityToggle: '底层事件流 (SSE)',
  viewChat: '对话',
  viewTopology: '协作视图',
  topoTitle: '协作与会话拓扑',
  topoConversationsCol: '对话',
  topoMainCol: '主会话与共享共识',
  topoWorkersCol: '协作助手',
  topoLogicalSession: '逻辑会话',
  topoNativeBinding: '原生绑定',
  topoUnbound: '尚未启动原生会话',
  topoSharedStateNode: '权威共享共识',
  topoMessagesCount: (n) => `${n} 条消息`,
  topoJoinAfter: '等待前置任务',
  topoNoWorkers: '尚未委派子任务。委派给 Codex、Claude Code 或 Pi 后，对应的助手对话和任务依赖会实时显示在这里。',
  topoOpenTaskPanel: '前往委派任务',
  reviewResult: '核对执行结果',
  recordChanged: '执行记录有变化，请刷新并重新核对。',
  reviewNote: '请检查文件和进程，说明核对结果。重试可能重复写入。',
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
      task_awaiting_approval: '任务待批准派发',
      task_pending_acceptance: '任务待验收',
      task_needs_reconciliation: '任务结果未确认',
      task_needs_revalidation: '任务需重新核验',
      task_failed: '任务执行失败',
      main_run_unknown: '主助手运行未确认',
    }[k] || k),
};

const en: Messages = {
  flow: 'Task flow',
  unknownDeps: 'Missing or circular dependencies',
  onlyRunning: 'Running only',
  recentOutput: 'Recent output',
  noOutput: 'No output for this run yet',
  timeline: 'Recent activity',
  allEvents: 'All events',
  taskEvents: 'Task events',
  progress: 'Task progress',
  waiting: 'Waiting',
  otherState: 'Other states',
  deliveries: 'Delivery summary',
  noArtifacts: 'No artifacts recorded',
  partialData: 'Some records unavailable. Refresh to check again.',
  readingResults: 'Loading results',
  branchChanges: 'Branch changes',
  attentionCenter: 'Issues and reviews',
  blockedTasks: 'Blocked by dependencies',
  decisions: 'Review required',
  issues: 'Issues',
  failedHint: 'Check the run log and file changes for partial writes.',
  files: 'Project files',
  fileFail: 'Cannot preview. Choose UTF-8 text up to 256 KiB inside the project.',
  pickFile: 'Select a file for read-only preview',
  noDir: 'No project folder configured',
  emptyFolder: 'Empty folder',
  unified: 'Unified',
  splitDiff: 'Side by side',
  closeTab: 'Close tab',
  openChats: 'Open chats',
  resize: 'Resize, double-click to reset',
  messageSearch: 'Search messages across projects',
  searchMessages: 'Search',
  moreHits: 'More results',
  searchFailed: 'Search unavailable. Check the service version or retry.',
  favorite: 'Favorite project',
  unfavorite: 'Remove favorite',
  pinProject: 'Pin project',
  unpinProject: 'Unpin project',
  onlyFavorites: 'Favorites only',
  marksError: 'Preferences saved for this session only',
  templates: 'Task templates',
  appendTemplate: 'Append template to current draft',
  goalLabel: 'What would you like to accomplish?',
  goalDraft: 'Review the suggested name. Your goal opens as an editable draft and waits for you to send it.',
  recommend: 'Suggested assistant',
  adopt: 'Use suggestion',
  recentMatch: 'Accepted similar work in this project',
  poolMatch: 'Installed project worker',
  localMatch: 'Available local assistant',
  resume: 'Resume last workspace',
  teamActivity: 'Team activity',
  draft: 'Draft',
  clearDraft: 'Clear draft',
  draftWarning: 'Storage unavailable. Drafts are only kept in this window.',
  commands: 'Command palette',
  toggleTheme: 'Toggle theme',
  setup: 'Setup check',
  advanced: 'More settings',
  installHint: 'Set up Claude Code, Codex or Pi, then click Refresh.',
  appName: 'Workstave',
  langToggle: '中文',
  daemonConnected: 'Online',
  daemonDisconnected: 'Offline',
  daemonOfflineInspector:
    'Start the local service to view shared decisions, delegated tasks, and live activity.',
  retryConnect: 'Check Connection',
  refresh: 'Refresh',
  copy: 'Copy command',
  copyCode: 'Copy',
  copied: 'Copied',
  daemonMissingTitle: 'Start Local Service to Begin',
  daemonMissingDesc:
    'Workstave connects to a local background service. Closing this window never interrupts running tasks or loses shared state.',
  daemonUnreachableDesc:
    'A discovery file was found, but the local service did not respond. Click below to start it again.',
  daemonStartButton: 'Start Local Service',
  daemonStarting: 'Starting local service…',
  daemonStartHint: 'Or run manually in a terminal:',
  daemonAutoConnectHint: 'This window will open your workspace automatically once ready.',
  daemonDiscoveryPath: 'Discovery file',
  showTerminalCommand: 'Manual terminal command',
  preloadMissingTitle: 'Launch via Electron',
  preloadMissingDesc:
    'The Electron preload bridge is unavailable in a regular browser tab. Run npm start inside desktop/.',
  works: 'Projects',
  newWork: 'New Project',
  createWorkButton: 'Project settings',
  create: 'Create',
  cancel: 'Cancel',
  workNameLabel: 'Project name',
  workIdPlaceholder: 'e.g. auth-refactor (auto if empty)',
  workDirLabel: 'Working folder',
  workDirPlaceholder: 'Choose or type a local folder (optional)',
  browseFolder: 'Browse',
  assistantLabel: 'Main assistant',
  modelLabel: 'Model',
  modelDefault: (name) => (name ? `Default (${name})` : 'Default model'),
  notInstalled: 'Not installed',
  noWorksTitle: 'What would you like help with?',
  noWorksDesc: 'Send a message below to create a project and chat automatically. To choose a folder first, open project settings.',
  noWorksSidebar: 'No Projects yet',
  conversations: 'Chats',
  newConversation: 'New Chat',
  conversationNamePlaceholder: 'Topic',
  conversationPresets: ['requirements', 'design', 'implementation', 'review'],
  defaultConversationName: 'New chat',
  noConversations: 'No chats yet',
  selectConversation: 'Start a new chat',
  emptyConversationTitle: 'New chat',
  emptyConversationDesc:
    'Each chat keeps a clean, separate history while automatically sharing all confirmed decisions in this Project.',
  welcomeGreeting: 'What are we working on today?',
  switchWork: 'Switch Project',
  close: 'Close',
  closePanel: 'Close panel',
  rename: 'Rename',
  archive: 'Archive',
  unarchive: 'Restore',
  deleteItem: 'Delete permanently',
  moreActions: 'More actions',
  archivedLabel: (n) => `Archived (${n})`,
  confirmDeleteWorkTitle: (id) => `Delete Project "${id}" permanently?`,
  confirmDeleteWorkDesc:
    'This permanently removes all conversations, shared facts, tasks, and run records from Workstave. Local files in your workspace directory are never deleted.',
  confirmDeleteConvTitle: (title) => `Delete chat "${title}" permanently?`,
  confirmDeleteConvDesc:
    'This permanently removes the chat history and cannot be undone. If this chat is cited as provenance for confirmed facts, delete is blocked—use Archive instead.',
  convReferencedByFactsHint:
    'This chat is cited as provenance for confirmed Project facts and cannot be permanently deleted. Use Archive to hide it while keeping traceability.',
  starterPrompts: ['Break this goal into steps:', 'Review this code for risks:', 'Compare these two options:'],
  sharedContextActive: (n) => `${n} confirmed shared fact${n === 1 ? '' : 's'} active`,
  viewAllFacts: 'Inspect',
  revisionPrefix: 'v',
  mainIdle: 'Ready',
  mainProcessing: 'Thinking',
  mainBlockedUnknown: 'Check the result',
  queuedCount: (n) => `${n} queued`,
  pauseDispatch: 'Pause Queue',
  unpauseDispatch: 'Resume Queue',
  pausedBanner: 'New dispatch authorizations are paused. Already authorized runs continue to completion.',
  pauseTooltip: 'Blocks new dispatch authorizations without stopping already running work',
  unpauseTooltip: 'Allow new dispatch authorizations for this Project',
  toggleInspector: 'Shared State & Tasks',
  composerPlaceholder: 'Message the Main assistant… (Enter to send, Shift+Enter for newline)',
  composerDisabled: 'Select or create a conversation first',
  send: 'Send',
  sendShortcut: 'Enter to send',
  roleUser: 'You',
  roleMain: 'Main Assistant',
  thinkingHint: 'Main Assistant is reviewing shared state and responding…',
  queuedHint: 'Message accepted and waiting in the queue…',
  streamingBadge: 'Streaming preview',
  partialInterruptedBadge: 'Incomplete (interrupted before final reply)',
  switchHarnessSafeOnly: 'Switch assistants when idle without losing chats or decisions',
  tabState: 'Shared State',
  tabTasks: 'Tasks',
  tabUsage: 'Usage',
  confirmedFacts: 'Confirmed Decisions & Requirements',
  candidateFacts: 'Open Discussion (Unconfirmed)',
  addFact: 'Add Fact',
  editFact: 'Edit',
  save: 'Save',
  factKeyPlaceholder: 'Key (e.g. auth_method)',
  factValuePlaceholder: 'Confirmed value (e.g. JWT)',
  factHistory: 'History',
  noFacts: 'No shared facts yet. Clear decisions stated in chat appear here automatically, or you can add/edit directly.',
  needsAttention: 'Needs Your Attention',
  delegateTask: 'New Task',
  taskTitlePlaceholder: 'Title (optional, defaults to the start of your goal)',
  taskGoalPlaceholder: 'What should the assistant do?',
  taskCriteriaPlaceholder: 'Acceptance criteria (optional)',
  taskHarnessLabel: 'Assistant',
  noTasks: 'No delegated tasks yet. Delegate async work to Codex, Claude Code, or Pi.',
  accept: 'Accept Result',
  approveAndRun: 'Approve & Run',
  awaitingApproval: 'Awaiting Approval',
  delegationPolicyTitle: 'Team settings',
  workerPoolLabel: 'Available assistants (leave blank for automatic selection)',
  workerPoolAuto: 'Auto',
  delegationModeAuto: 'Auto dispatch',
  delegationModeManual: 'Confirm before running',
  maxConcurrentWorkersLabel: 'Simultaneous tasks',
  worktreeBranchLabel: 'Worktree',
  workerEventLabel: 'Task finished · Waiting for assistant review',
  navChats: 'Chats',
  navTasks: 'Tasks',
  navMembers: 'Members',
  navFacts: 'Shared',
  searchPlaceholder: 'Search chats here or switch projects',
  chatInfoTitle: 'Chat Info',
  sharedNoticeTitle: 'Shared Consensus',
  typingIndicator: 'Typing…',
  meLabel: 'Me',
  sendHint: 'Enter to send · Shift+Enter for new line',
  noSearchResults: 'No matching chats',
  activeMembers: 'Session Members',
  emptyChatGuide: 'Type a message below to start. All chats in this Project share confirmed facts and delegated tasks automatically.',
  viewDiff: 'View Diff',
  hideDiff: 'Hide Diff',
  mergeToMain: 'Merge to Main',
  merging: 'Merging…',
  mergedNotice: (target, sha) => `Merged into ${target} (${sha.slice(0, 8)})`,
  diffNoChanges: 'No code changes on this isolated branch yet.',
  diffTruncated: '(Diff truncated at 64KB)',
  commitsAheadLabel: (n) => `${n} commit${n === 1 ? '' : 's'} ahead`,
  uncommittedFilesLabel: (n) => `${n} uncommitted file${n === 1 ? '' : 's'}`,
  consoleTitle: 'Console',
  consoleAll: 'All',
  consoleEmpty: 'No live execution output yet. Commands, tool calls, and agent handoffs stream here in real time.',
  consoleClear: 'Clear',
  consoleShortcut: 'Live Console (Ctrl+`)',
  cancelTask: 'Request Cancel',
  deleteTask: 'Delete',
  workerRunningHint: (s) => `Running in background · ${s}s`,
  revalidateTask: 'Update Refs & Revalidate',
  taskRunsLabel: 'Execution Runs',
  taskArtifactsLabel: 'Artifacts',
  artifactVerified: 'Verified',
  artifactUnverified: 'Unverified',
  usageTotalTokens: 'Project token usage',
  usageByHarness: 'By assistant',
  usageInput: 'New Input',
  usageOutput: 'Output',
  usageCacheRead: 'Cache Read',
  usageCacheWrite: 'Cache Write',
  usageRuns: (n) => `${n} run${n === 1 ? '' : 's'}`,
  usageUnreported: 'Usage not reported',
  usageUnreportedCount: (n) => `${n} run${n === 1 ? '' : 's'} did not report usage (not counted as 0)`,
  usageNoData: 'No runs recorded yet. Token usage per assistant will appear here automatically.',
  usageReportedCost: 'Reported cost',
  rawActivityToggle: 'Raw Event Stream (SSE)',
  viewChat: 'Chat',
  viewTopology: 'Sessions',
  topoTitle: 'Collaboration & Sessions',
  topoConversationsCol: 'Chats',
  topoMainCol: 'Main Session & Shared State',
  topoWorkersCol: 'Helping assistants',
  topoLogicalSession: 'Logical Session',
  topoNativeBinding: 'Native Binding',
  topoUnbound: 'Not yet bound',
  topoSharedStateNode: 'Authoritative Shared State',
  topoMessagesCount: (n) => `${n} msg${n === 1 ? '' : 's'}`,
  topoJoinAfter: 'Waits on',
  topoNoWorkers:
    'Assigned tasks and their dependencies will appear here.',
  topoOpenTaskPanel: 'Delegate a Task',
  reviewResult: 'Review uncertain results',
  recordChanged: 'The execution record changed. Refresh and review it again.',
  reviewNote: 'Check files and processes, then record your findings. Retrying may repeat writes.',
  reconcileHint: 'We could not confirm the result. Check the files before deciding what to do.',
  reconcileRetry: 'Try again',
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
      task_awaiting_approval: 'Task awaiting dispatch approval',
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
