"""Run only under the host in examples/sdk."""
import asyncio
import json
import os
from contextlib import closing

from workstave import Workstave, WorkstaveError

api = Workstave(os.environ["WORKSTAVE_URL"], os.environ["WORKSTAVE_TOKEN"])
assert api.health()["status"] == "ok"
try:
    api.work("absent")
except WorkstaveError as err:
    assert err.status == 404
else:
    raise AssertionError("expected 404")

w = api.create_work(harness="planner", worker_harnesses=["checker"],
                    delegation_mode="manual", working_dir=os.environ["WORKSTAVE_PROJECT"])["ID"]
c = api.create_conversation(w)["ID"]
api.set_paused(w, True)
assert api.status(w)["paused"]
item = api.send(c, "m", "Check the header")
assert item["State"] == "pending"
api.set_paused(w, False)
answer = api.ask(c, "m", "Check the header")
assert answer["item"]["OpID"] == item["OpID"]
assert answer["reply"]["Body"] == "proposed"
proposal, = api.tasks(w)
assert api.wait_task(proposal["id"])["task"]["approval_pending"]
api.approve(proposal["id"])
task = api.wait_task(proposal["id"])["task"]
assert task["state"] == "pending_acceptance"
assert task["result_summary"] == "id,name"
assert api.accept(task["id"], task["controller_epoch"])["state"] == "completed"
events = api.events(w)
assert len(events) > 1
with closing(api.stream(w, after=events[0]["cursor"], idle_timeout=5)) as stream:
    assert next(stream) == events[1]


async def check_mcp():
    from mcp.shared.memory import create_connected_server_and_client_session
    from workstave_mcp import create_server

    async with create_connected_server_and_client_session(create_server(api, w)) as client:
        for name in ("status", "tasks", "events"):
            result = await client.call_tool("workstave_" + name, {})
            assert not result.isError, result
            data = json.loads(result.content[0].text)
            if name == "status":
                assert data["paused"] is False
            elif name == "tasks":
                assert data["tasks"][0]["state"] == "completed"
                assert "working_dir" not in data["tasks"][0]
            else:
                assert data["events"][0]["cursor"] == events[0]["cursor"]
                assert "payload" not in data["events"][0]


if os.environ.get("WORKSTAVE_MCP_TEST") == "1":
    asyncio.run(check_mcp())
