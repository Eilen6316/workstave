import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { ProcessingError, Workstave, WorkstaveError } from "./dist/index.js";

const fixture = name => readFileSync(new URL("../../protocol/examples/" + name, import.meta.url), "utf8");
const origin = "http://127.0.0.1:9000";
const client = new Workstave(origin, "local");

test("the protocol example and a fragmented SSE stream", async t => {
  const steps = JSON.parse(fixture("http-flow.json"));
  t.mock.method(globalThis, "fetch", async (url, options) => {
    const { pathname, search } = new URL(url);
    assert.equal(options.headers.get("Authorization"), "Bearer local");
    assert.equal(options.redirect, "error");
    if (pathname.endsWith("/stream")) {
      assert.equal(search, "?after=9");
      assert.equal(options.headers.get("Accept"), "text/event-stream");
      const bytes = Buffer.from(fixture("events.sse").replaceAll("\n", "\r\n"));
      return new Response(new ReadableStream({
        start(controller) {
          for (const b of bytes) controller.enqueue(Uint8Array.of(b));
          controller.close();
        },
      }));
    }
    const step = steps.shift();
    assert.equal(pathname, step.path);
    assert.equal(options.method, step.method);
    assert.deepEqual(options.body && JSON.parse(options.body), step.body);
    return Response.json(step.response, { status: step.status });
  });
  assert.equal((await client.health()).status, "ok");
  const w = await client.createWork(steps[0].body);
  const c = await client.createConversation(w.ID, steps[0].body.id);
  const answer = await client.ask(c.ID, steps[0].body.message_id, steps[0].body.body);
  assert.equal(answer.reply.ReplyTo, answer.item.MessageID);
  assert.equal((await client.work(w.ID)).facts[0].Value, "CSV");
  const [task] = await client.tasks(w.ID);
  await client.approve(task.id);
  const ready = await client.waitTask(task.id);
  assert.equal((await client.accept(task.id, ready.task.controller_epoch)).state, "completed");
  assert.equal(steps.length, 0);
  const frames = await Array.fromAsync(client.stream(w.ID, 9));
  assert.deepEqual(frames.map(x => x.cursor), [10, undefined, 12, 15]);
  assert.equal(frames[1].delta, "实际表头");
});

test("an unresolved or failed operation never returns success", async t => {
  for (const result of ["unknown", "failed"]) {
    const item = { MessageID: "m", State: result === "unknown" ? result : "completed", Result: result };
    t.mock.method(globalThis, "fetch", async () => Response.json({ item }));
    await assert.rejects(client.waitMessage("m"), e =>
      e instanceof ProcessingError && e.answer.item.Result === result);
  }
});

test("aborting a wait does not send or cancel work", async t => {
  const control = new AbortController();
  const request = t.mock.method(globalThis, "fetch", async (url, options) => {
    assert.equal(options.method, "GET");
    assert.ok(url.endsWith("/mailbox/m%23%3Fx"));
    control.abort();
    return Response.json({ item: { State: "pending" } });
  });
  await assert.rejects(client.waitMessage("m#?x", control.signal), { name: "AbortError" });
  assert.equal(request.mock.callCount(), 1);
});

test("reject invalid targets and surface HTTP errors", async t => {
  for (const url of ["http://example.org", origin + "/path", "http://user@localhost"]) {
    assert.throws(() => new Workstave(url, "local"), TypeError);
  }
  assert.throws(() => client.work(".."), TypeError);
  await assert.rejects(client.events("w", -1), RangeError);
  t.mock.method(globalThis, "fetch", async () => Response.json({ error: "refused" }, { status: 401 }));
  await assert.rejects(client.health(), e =>
    e instanceof WorkstaveError && e.status === 401 && e.message === "refused");
});
