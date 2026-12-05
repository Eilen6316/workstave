export interface Work {
  ID: string;
  MainSessionID: string;
  MainHarness: string;
  WorkingDir: string;
  Revision: number;
  ControllerEpoch: number;
  CreatedAt: number;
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
  CreatedAt: number;
}

export interface Message {
  ID: string;
  WorkID: string;
  ConversationID: string;
  Role: 'user' | 'assistant';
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
  main_state: 'idle' | 'processing' | 'blocked_unknown';
  pending_count: number;
  unresolved_run_count: number;
  active_item?: QueueItem;
  pending_items: QueueItem[];
  task_counts: Record<string, number>;
}

export interface Task {
  id: string;
  work_id: string;
  op_id: string;
  title: string;
  goal: string;
  acceptance_criteria: string;
  harness: string;
  working_dir: string;
  worker_session_id: string;
  current_run_id?: string;
  state: string;
  needs_revalidation: boolean;
  cancel_requested: boolean;
  controller_epoch: number;
  result_summary?: string;
  depends_on: string[];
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
  found: boolean;
}

export interface WorkstaveAPI {
  getRuntimeMeta(): Promise<RuntimeMeta>;
  pickDirectory(): Promise<string | null>;
  copyText(text: string): Promise<boolean>;
  health(): Promise<{ status: string }>;
  listWorks(): Promise<{ works: Work[] }>;
  createWork(payload: { id?: string; harness: string; working_dir?: string }): Promise<Work>;
  getWork(workID: string): Promise<{ work: Work; facts: WorkFact[] }>;
  getWorkStatus(workID: string): Promise<WorkQueueStatus>;
  getWorkNotifications(workID: string): Promise<{ work_id: string; notifications: WorkNotification[] }>;
  setPaused(workID: string, paused: boolean): Promise<{ work_id: string; paused: boolean }>;
  listConversations(workID: string): Promise<{ work_id: string; conversations: Conversation[] }>;
  createConversation(workID: string, id?: string): Promise<Conversation>;
  listMessages(conversationID: string): Promise<{ conversation_id: string; messages: Message[] }>;
  sendMessage(conversationID: string, messageID: string, body: string): Promise<unknown>;
  listTasks(workID: string): Promise<{ work_id: string; tasks: Task[] }>;
  createTask(
    workID: string,
    payload: { title: string; goal: string; harness: string; acceptance_criteria?: string }
  ): Promise<{ task: Task; created: boolean }>;
  acceptTask(taskID: string): Promise<Task>;
  cancelTask(taskID: string): Promise<{ task: Task; signal_sent: boolean }>;
  reconcileTask(taskID: string, resolution: 'retry' | 'cancel' | 'pending_acceptance', note: string): Promise<Task>;
  listEvents(workID: string, after?: number, limit?: number): Promise<{ work_id: string; events: WorkEvent[] }>;
  subscribeEvents(workID: string, afterCursor?: number): Promise<{ subscribed: boolean }>;
  unsubscribeEvents(): Promise<{ subscribed: boolean }>;
  onEvent(handler: (evt: WorkEvent) => void): () => void;
  onStreamError(handler: (msg: string) => void): () => void;
}

declare global {
  interface Window {
    workstave?: WorkstaveAPI;
  }
}
