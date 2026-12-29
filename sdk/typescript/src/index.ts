import type {
  ApproveTaskRequest, CancelTaskResult, Conversation, CreateTaskRequest,
  CreateWorkRequest, HarnessInfo, LiveEvent, MailboxItem, MailboxStatus,
  ReconcileTaskRequest, Task, TaskDetail, Work, WorkEvent, WorkFact, WorkQueueStatus,
} from "./types.js";
export type * from "./types.js";

export class WorkstaveError extends Error {
  readonly status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

export class ProcessingError extends Error {
  readonly answer: MailboxStatus;
  constructor(answer: MailboxStatus) {
    super("Message " + answer.item.MessageID + ": " + answer.item.Result + " " + answer.item.ResultDetail);
    this.answer = answer;
  }
}

function id(value: string): string {
  if (!value || value === "." || value === "..") throw new TypeError("Invalid resource ID");
  return encodeURIComponent(value);
}

function cursor(value: number): number {
  if (!Number.isSafeInteger(value) || value < 0) throw new RangeError("Invalid cursor");
  return value;
}

function delay(signal: AbortSignal): Promise<void> {
  signal.throwIfAborted();
  return new Promise((resolve, reject) => {
    const abort = () => { clearTimeout(timer); reject(signal.reason); };
    const timer = setTimeout(() => {
      signal.removeEventListener("abort", abort);
      resolve();
    }, 100);
    signal.addEventListener("abort", abort, { once: true });
  });
}

export class Workstave {
  readonly #origin: string;
  readonly #token: string;

  constructor(url: string, token: string) {
    const target = new URL(url);
    if (target.protocol !== "http:" || !["127.0.0.1", "localhost", "[::1]"].includes(target.hostname)
        || target.username || target.password || target.pathname !== "/" || target.search || target.hash) {
      throw new TypeError("Expected a local Workstave HTTP origin");
    }
    if (!token.trim() || /[\r\n]/.test(token)) throw new TypeError("Missing or invalid bearer token");
    this.#origin = target.origin;
    this.#token = token;
  }

  async #request(path: string, body?: unknown, signal?: AbortSignal, stream = false): Promise<Response> {
    const headers = new Headers({ Authorization: "Bearer " + this.#token });
    if (stream) headers.set("Accept", "text/event-stream");
    if (body !== undefined) headers.set("Content-Type", "application/json");
    const response = await fetch(this.#origin + "/v1/" + path, {
      method: body === undefined ? "GET" : "POST", headers, redirect: "error",
      body: body === undefined ? undefined : JSON.stringify(body),
      signal: signal ?? (stream ? undefined : AbortSignal.timeout(10_000)),
    });
    if (!response.ok) {
      const detail = await response.json().catch(() => null);
      throw new WorkstaveError(response.status, detail?.error ?? ("HTTP " + response.status));
    }
    return response;
  }

  async #json<T>(path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
    const response = await this.#request(path, body, signal);
    return response.json();
  }

  health() { return this.#json<{status: string}>("health"); }
  harnesses() { return this.#json<{harnesses: HarnessInfo[]}>("harnesses"); }
  createWork(options: CreateWorkRequest = {}) { return this.#json<Work>("works", options); }
  work(workID: string) {
    return this.#json<{work: Work; facts: WorkFact[] | null}>("works/" + id(workID));
  }
  status(workID: string) { return this.#json<WorkQueueStatus>("works/" + id(workID) + "/status"); }
  setPaused(workID: string, paused: boolean) {
    return this.#json<{work_id: string; paused: boolean}>("works/" + id(workID) + (paused ? "/pause" : "/unpause"), {});
  }
  createConversation(workID: string, conversationID?: string) {
    return this.#json<Conversation>("works/" + id(workID) + "/conversations", {id: conversationID});
  }
  send(conversationID: string, messageID: string, body: string, signal?: AbortSignal) {
    id(messageID);
    return this.#json<MailboxItem>("conversations/" + id(conversationID) + "/messages",
      {message_id: messageID, body}, signal);
  }
  mailbox(messageID: string, signal?: AbortSignal) {
    return this.#json<MailboxStatus>("mailbox/" + id(messageID), undefined, signal);
  }
  async waitMessage(messageID: string, signal = AbortSignal.timeout(60_000)): Promise<MailboxStatus> {
    for (;;) {
      const answer = await this.mailbox(messageID, signal);
      if (["completed", "unknown"].includes(answer.item.State)) {
        if (answer.item.Result !== "completed") throw new ProcessingError(answer);
        return answer;
      }
      await delay(signal);
    }
  }
  async ask(conversationID: string, messageID: string, body: string, signal = AbortSignal.timeout(60_000)) {
    const item = await this.send(conversationID, messageID, body, signal);
    return this.waitMessage(item.MessageID, signal);
  }
  createTask(workID: string, request: CreateTaskRequest) {
    return this.#json<{task: Task; created: boolean}>("works/" + id(workID) + "/tasks", request);
  }
  async tasks(workID: string) {
    const page = await this.#json<{tasks: Task[] | null}>("works/" + id(workID) + "/tasks");
    return page.tasks ?? [];
  }
  task(taskID: string, signal?: AbortSignal) {
    return this.#json<TaskDetail>("tasks/" + id(taskID), undefined, signal);
  }
  async waitTask(taskID: string, signal = AbortSignal.timeout(60_000)): Promise<TaskDetail> {
    for (;;) {
      const detail = await this.task(taskID, signal);
      const t = detail.task;
      if (t.state !== "running" && (t.approval_pending || t.needs_revalidation ||
          !["pending", "waiting_deps"].includes(t.state))) return detail;
      await delay(signal);
    }
  }
  approve(taskID: string, options: ApproveTaskRequest = {}) {
    return this.#json<Task>("tasks/" + id(taskID) + "/approve", options);
  }
  accept(taskID: string, epoch: number) {
    return this.#json<Task>("tasks/" + id(taskID) + "/accept", {controller_epoch: epoch});
  }
  cancel(taskID: string) {
    return this.#json<CancelTaskResult>("tasks/" + id(taskID) + "/cancel", {});
  }
  reconcile(taskID: string, resolution: ReconcileTaskRequest) {
    return this.#json<Task>("tasks/" + id(taskID) + "/reconcile", resolution);
  }
  async events(workID: string, after = 0) {
    const page = await this.#json<{events: WorkEvent[] | null}>("works/" + id(workID) + "/events?after=" + cursor(after));
    return page.events ?? [];
  }

  /** Checkpoint only a durable frame's cursor after processing it. */
  async *stream(workID: string, after = 0, signal?: AbortSignal): AsyncGenerator<WorkEvent | LiveEvent> {
    const response = await this.#request("works/" + id(workID) + "/events/stream?after=" + cursor(after),
      undefined, signal, true);
    if (!response.body) throw new Error("Missing SSE response body");
    const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
    let buffer = "";
    try {
      for (;;) {
        const {value, done} = await reader.read();
        if (done) return;
        buffer = (buffer + value).replaceAll("\r\n", "\n");
        let end: number;
        while ((end = buffer.indexOf("\n\n")) >= 0) {
          const lines = buffer.slice(0, end).split("\n");
          buffer = buffer.slice(end + 2);
          const data = lines.filter(line => line.startsWith("data:")).map(line => line.slice(5).trimStart());
          if (data.length) yield JSON.parse(data.join("\n"));
        }
      }
    } finally {
      await reader.cancel();
      reader.releaseLock();
    }
  }
}
