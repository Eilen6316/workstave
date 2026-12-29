import importlib.util
import json
import unittest
from unittest.mock import Mock

from workstave import Workstave


@unittest.skipUnless(importlib.util.find_spec("mcp"), "install the optional mcp extra")
class MCPTests(unittest.IsolatedAsyncioTestCase):
    async def test_only_read_scoped_metadata(self):
        from mcp.shared.memory import create_connected_server_and_client_session
        from workstave_mcp import create_server

        api = Mock(spec=Workstave)
        api.status.return_value = dict(paused=False, revision=2, controller_epoch=1, pending_count=0,
                                       unresolved_run_count=0, main_state="idle", task_counts={},
                                       pending_items=["excluded"])
        api.tasks.return_value = [dict(id="t", state="pending", approval_pending=True,
                                       needs_revalidation=False, cancel_requested=False,
                                       working_dir="excluded", goal="excluded")]
        api.events.return_value = [dict(cursor=10, event_type="task.created", created_at=123,
                                        task_id="t", payload="excluded")]
        async with create_connected_server_and_client_session(create_server(api, "selected")) as client:
            tools = (await client.list_tools()).tools
            self.assertEqual({t.name for t in tools},
                             {"workstave_status", "workstave_tasks", "workstave_events"})
            for tool in tools:
                self.assertTrue(tool.annotations.readOnlyHint)
                self.assertNotIn("work_id", tool.inputSchema["properties"])
                args = {"after": 9} if tool.name == "workstave_events" else {}
                result = await client.call_tool(tool.name, args)
                self.assertFalse(result.isError)
                self.assertNotIn("excluded", result.model_dump_json())
                data = json.loads(result.content[0].text)
                if tool.name == "workstave_status":
                    self.assertEqual(data["revision"], 2)
                elif tool.name == "workstave_tasks":
                    self.assertTrue(data["tasks"][0]["approval_pending"])
                else:
                    self.assertEqual(data["events"][0]["cursor"], 10)
        api.status.assert_called_once_with("selected")
        api.tasks.assert_called_once_with("selected")
        api.events.assert_called_once_with("selected", 9)
