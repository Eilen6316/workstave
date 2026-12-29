import assert from "node:assert/strict";
import { Workstave, WorkstaveError } from "./dist/index.js";

const { WORKSTAVE_URL, WORKSTAVE_TOKEN, WORKSTAVE_PROJECT } = process.env;
const api = new Workstave(WORKSTAVE_URL, WORKSTAVE_TOKEN);
assert.equal((await api.health()).status, "ok");
await assert.rejects(api.work("absent"), e => e instanceof WorkstaveError && e.status === 404);
const w = await api.createWork({
  harness: "planner", worker_harnesses: ["checker"],
  delegation_mode: "manual", working_dir: WORKSTAVE_PROJECT,
});
const c = await api.createConversation(w.ID);
await api.setPaused(w.ID, true);
assert.equal((await api.status(w.ID)).paused, true);
const item = await api.send(c.ID, "m", "Check the header");
assert.equal(item.State, "pending");
await api.setPaused(w.ID, false);
const answer = await api.ask(c.ID, "m", "Check the header");
assert.equal(answer.item.OpID, item.OpID);
assert.equal(answer.reply.Body, "proposed");
const [proposal] = await api.tasks(w.ID);
assert.equal((await api.waitTask(proposal.id)).task.approval_pending, true);
await api.approve(proposal.id);
const { task } = await api.waitTask(proposal.id);
assert.equal(task.state, "pending_acceptance");
assert.equal(task.result_summary, "id,name");
assert.equal((await api.accept(task.id, task.controller_epoch)).state, "completed");
const events = await api.events(w.ID);
assert.ok(events.length > 1);
const stream = api.stream(w.ID, events[0].cursor, AbortSignal.timeout(5_000));
try {
  assert.deepEqual((await stream.next()).value, events[1]);
} finally {
  await stream.return();
}
