export interface HarnessInfo {
  id: string;
  installed: boolean;
  default_model?: string;
  models: string[];
}

export interface Work {
  ID: string;
  MainSessionID: string;
  MainHarness: string;
  MainModel?: string;
  WorkerHarnesses?: string[];
  DelegationMode?: 'auto' | 'manual';
  MaxConcurrentWorkers?: number;
  WorkingDir: string;
  Revision: number;
  ControllerEpoch: number;
  CreatedAt: number;
  ArchivedAt?: number;
}

export interface WorkFact {
  Kind: string;
  Key: string;
  Value: string;
  Status: string;
  Revision: number;
  SourceMessageID: string;
  ConfirmationBasis: string;
}

export interface Conversation {
  ID: string;
  WorkID: string;
  Title?: string;
  CreatedAt: number;
  ArchivedAt?: number;
}

export interface Message {
  ID: string;
  WorkID: string;
  ConversationID: string;
  Role: 'user' | 'assistant';
  SourceKind?: 'user' | 'worker_event' | string;
  Body: string;
  ReplyTo: string;
  CreatedAt: number;
  MailboxState: string;
  MailboxResult: string;
  MailboxResultDetail: string;
}

export interface QueueItem {
  sequence: number;
  conversation_id: string;
  message_id: string;
  op_id: string;
  harness: string;
  state: string;
  accepted_at: number;
  started_at?: number;
  run_id?: string;
  dispatch?: string;
}

export interface WorkQueueStatus {
  work_id: string;
  revision: number;
  controller_epoch: number;
  main_harness: string;
  paused: boolean;
  max_concurrent_workers?: number;
  main_state: 'idle' | 'processing' | 'blocked_unknown';
  pending_count: number;
  unresolved_run_count: number;
  active_item?: QueueItem;
  pending_items: QueueItem[];
  task_counts: Record<string, number>;
}

export interface RunUsage {
  reported: boolean;
  model?: string;
  input_tokens: number;
  output_tokens: number;
  cache_read_tokens: number;
  cache_write_tokens: number;
  has_cost: boolean;
  cost_usd?: number;
}

export interface HarnessUsage {
  harness: string;
  total_runs: number;
  reported_runs: number;
  unreported_runs: number;
  input_tokens: number;
  output_tokens: number;
  cache_read_tokens: number;
  cache_write_tokens: number;
  total_tokens: number;
  has_cost: boolean;
  cost_usd?: number;
}

export interface WorkUsageSummary {
  work_id: string;
  total_runs: number;
  reported_runs: number;
  unreported_runs: number;
  input_tokens: number;
  output_tokens: number;
  cache_read_tokens: number;
  cache_write_tokens: number;
  total_tokens: number;
  has_cost: boolean;
  cost_usd?: number;
  by_harness: HarnessUsage[];
}

export interface TaskInputRef {
  kind: string;
  key: string;
  fact_revision: number;
}

export interface Task {
  id: string;
  work_id: string;
  op_id: string;
  title: string;
  goal: string;
  acceptance_criteria: string;
  harness: string;
  model?: string;
  working_dir: string;
  worktree_path?: string;
  worktree_branch?: string;
  worker_session_id: string;
  current_run_id?: string;
  state: string;
  needs_revalidation: boolean;
  cancel_requested: boolean;
  approval_pending?: boolean;
  controller_epoch: number;
  source_message_id?: string;
  result_summary?: string;
  updated_at?: number;
  depends_on: string[];
  input_refs?: TaskInputRef[];
  usage?: RunUsage;
  run_count?: number;
}

export interface TaskRunRecord {
  run_id: string;
  task_id: string;
  attempt: number;
  dispatch: string;
  outcome?: string;
  output_text?: string;
  started_at: number;
  ended_at?: number;
  usage: RunUsage;
}

export interface TaskArtifact {
  id: string;
  task_id: string;
  run_id: string;
  kind: string;
  location: string;
  version: string;
  retention: string;
  verified: boolean;
}

export interface TaskDetail {
  task: Task;
  dependency: { status: string; details?: string[] };
  artifacts: TaskArtifact[];
  runs: TaskRunRecord[];
}

export interface TaskDiffSummary {
  has_worktree: boolean;
  branch: string;
  target_branch: string;
  target_dirty: boolean;
  branch_head?: string;
  commits_ahead: number;
  commit_summaries?: string[];
  uncommitted_files?: string[];
  stat?: string;
  patch?: string;
  patch_truncated?: boolean;
  can_merge: boolean;
  merge_blocked_note?: string;
}

export interface TaskMergeResult {
  merged: boolean;
  branch: string;
  target_branch: string;
  merge_commit: string;
  worktree_removed: boolean;
}

export interface WorkNotification {
  kind: string;
  work_id: string;
  task_id?: string;
  run_id?: string;
  message_id?: string;
  summary: string;
  updated_at: number;
}

export interface ConversationNode {
  id: string;
  title?: string;
  message_count: number;
  pending_count: number;
  processing_count: number;
}

export interface MainSessionNode {
  session_id: string;
  harness: string;
  model?: string;
  active_native_id?: string;
  binding_count: number;
  run_count: number;
  usage: RunUsage;
}

export interface WorkerSessionNode {
  task_id: string;
  title: string;
  state: string;
  harness: string;
  model?: string;
  worker_session_id: string;
  active_native_id?: string;
  binding_count: number;
  current_run_id?: string;
  run_count: number;
  depends_on: string[];
  needs_revalidation: boolean;
  cancel_requested: boolean;
  result_summary?: string;
  usage: RunUsage;
}

export interface WorkTopology {
  work_id: string;
  revision: number;
  controller_epoch: number;
  paused: boolean;
  main_state: 'idle' | 'processing' | 'blocked_unknown';
  confirmed_facts: number;
  candidate_facts: number;
  main_session: MainSessionNode;
  conversations: ConversationNode[];
  workers: WorkerSessionNode[];
}

export interface LiveEvent {
  seq?: number;
  event_type: 'live.delta' | 'live.clear' | 'live.console';
  work_id: string;
  conversation_id?: string;
  message_id?: string;
  task_id?: string;
  task_title?: string;
  run_id?: string;
  role?: 'main' | 'worker';
  harness?: string;
  kind?: string;
  summary?: string;
  detail?: string;
  delta?: string;
  outcome?: string;
  timestamp?: number;
}

export interface WorkEvent {
  cursor: number;
  work_id: string;
  conversation_id?: string;
  task_id?: string;
  run_id?: string;
  event_type: string;
  payload: string;
  created_at: number;
}

export interface RuntimeMeta {
  stateDir: string;
  runtimeFile: string;
  repoRoot: string;
  hasLocalBin: boolean;
  gitVersion?: string | null;
  goVersion?: string | null;
  found: boolean;
}

export interface MessageHit { ID:string; Work:string; Chat:string; Title:string; Role:string; Time:number; Text:string; Offset:number }
export type UpdateAction = "read" | "check" | "open" | "install";
export interface UpdateInfo {
  status: "idle" | "checking" | "downloading" | "current" | "available" | "ready" | "error" | "none";
  native: boolean;
  version: string;
}

export interface WorkstaveAPI {
  searchMessages(query:string,before?:string):Promise<{hits:MessageHit[];more:boolean}>;
  inspectProject(workID:string, parts:string[]): Promise<{entries:{name:string;folder:boolean}[]}|{text:string}|null>;
  updates(action: UpdateAction): Promise<UpdateInfo>;
  notifyTask(state: string, zh: boolean): Promise<boolean>;
  getRuntimeMeta(): Promise<RuntimeMeta>;
  startDaemon(): Promise<{ ok: boolean; alreadyRunning?: boolean; error?: string }>;
  pickDirectory(): Promise<string | null>;
  copyText(text: string): Promise<boolean>;
  health(): Promise<{ status: string }>;
  listHarnesses(): Promise<{ harnesses: HarnessInfo[] }>;
  listWorks(includeArchived?: boolean): Promise<{ works: Work[] }>;
  createWork(payload: {
    id?: string;
    harness: string;
    model?: string;
    worker_harnesses?: string[];
    delegation_mode?: 'auto' | 'manual';
    working_dir?: string;
  }): Promise<Work>;
  getWork(workID: string): Promise<{ work: Work; facts: WorkFact[] }>;
  archiveWork(workID: string, archived: boolean): Promise<Work>;
  deleteWork(workID: string): Promise<{ work_id: string; deleted: boolean }>;
  switchWorkHarness(workID: string, harness: string, model?: string): Promise<Work>;
  updateWorkModel(workID: string, model: string): Promise<Work>;
  updateDelegationPolicy(
    workID: string,
    workerHarnesses: string[],
    delegationMode: 'auto' | 'manual',
    maxConcurrentWorkers?: number
  ): Promise<Work>;
  getWorkConsole(workID: string): Promise<{ work_id: string; entries: LiveEvent[] }>;
  getWorkStatus(workID: string): Promise<WorkQueueStatus>;
  getWorkTopology(workID: string): Promise<WorkTopology>;
  getWorkUsage(workID: string): Promise<WorkUsageSummary>;
  upsertWorkFact(
    workID: string,
    payload: {
      conversation_id?: string;
      kind: 'requirement' | 'decision';
      key: string;
      value: string;
      status?: 'confirmed' | 'candidate';
      expected_revision: number;
    }
  ): Promise<WorkFact>;
  getWorkFactHistory(
    workID: string,
    kind: string,
    key: string
  ): Promise<{ work_id: string; kind: string; key: string; history: WorkFact[] }>;
  getWorkNotifications(workID: string): Promise<{ work_id: string; notifications: WorkNotification[] }>;
  setPaused(workID: string, paused: boolean): Promise<{ work_id: string; paused: boolean }>;
  listConversations(
    workID: string,
    includeArchived?: boolean
  ): Promise<{ work_id: string; conversations: Conversation[] }>;
  createConversation(workID: string, id?: string): Promise<Conversation>;
  renameConversation(conversationID: string, title: string): Promise<Conversation>;
  archiveConversation(conversationID: string, archived: boolean): Promise<Conversation>;
  deleteConversation(conversationID: string): Promise<{ conversation_id: string; deleted: boolean }>;
  listMessages(conversationID: string, before?: string): Promise<{ conversation_id: string; messages: Message[]; has_more?: boolean }>;
  sendMessage(conversationID: string, messageID: string, body: string): Promise<unknown>;
  listTasks(workID: string): Promise<{ work_id: string; tasks: Task[] }>;
  getTaskDetail(taskID: string): Promise<TaskDetail>;
  createTask(
    workID: string,
    payload: {
      title: string;
      goal: string;
      harness: string;
      model?: string;
      acceptance_criteria?: string;
    }
  ): Promise<{ task: Task; created: boolean }>;
  approveTask(taskID: string, harness?: string, model?: string): Promise<Task>;
  acceptTask(taskID: string): Promise<Task>;
  cancelTask(taskID: string): Promise<{ task: Task; signal_sent: boolean }>;
  deleteTask(taskID: string): Promise<{ task_id: string; deleted: boolean }>;
  reconcileTask(taskID: string, resolution: 'retry' | 'cancel' | 'pending_acceptance', note: string): Promise<Task>;
  revalidateTask(
    taskID: string,
    payload: { input_refs: TaskInputRef[]; reset_to_pending: boolean }
  ): Promise<Task>;
  getTaskDiff(taskID: string): Promise<TaskDiffSummary>;
  mergeTaskWorktree(taskID: string, cleanupWorktree?: boolean): Promise<TaskMergeResult>;
  listEvents(workID: string, after?: number, limit?: number): Promise<{ work_id: string; events: WorkEvent[] }>;
  subscribeEvents(workID: string, afterCursor?: number): Promise<{ subscribed: boolean }>;
  unsubscribeEvents(): Promise<{ subscribed: boolean }>;
  onEvent(handler: (evt: WorkEvent) => void): () => void;
  onLive(handler: (evt: LiveEvent) => void): () => void;
  onStreamReady(handler: (id: string) => void): () => void;
  onStreamError(handler: (msg: { workID: string; message: string }) => void): () => void;
}

declare global {
  interface Window {
    workstave?: WorkstaveAPI;
  }
}
