"""Optional read-only MCP server bound to one host-selected Work."""
from typing import Any

from anyio import to_thread
from mcp.server.fastmcp import FastMCP
from mcp.types import ToolAnnotations

from workstave import Workstave


def create_server(client: Workstave, work_id: str) -> FastMCP:
    """Construct a server without opening a socket or starting a process."""
    if not work_id or work_id in (".", ".."):
        raise ValueError("Expected a Work ID")
    server = FastMCP("Workstave")
    read = ToolAnnotations(readOnlyHint=True, destructiveHint=False, openWorldHint=False)

    @server.tool(annotations=read)
    async def workstave_status() -> dict[str, Any]:
        """Read dispatch status and counts for the selected Work."""
        status = await to_thread.run_sync(client.status, work_id)
        keys = ("paused", "revision", "controller_epoch", "pending_count",
                "unresolved_run_count", "main_state", "task_counts")
        return {key: status[key] for key in keys}

    @server.tool(annotations=read)
    async def workstave_tasks() -> dict[str, Any]:
        """Read task IDs, states and review flags without task content or paths."""
        tasks = await to_thread.run_sync(client.tasks, work_id)
        keys = ("id", "state", "approval_pending", "needs_revalidation", "cancel_requested")
        return {"tasks": [{key: t[key] for key in keys} for t in tasks]}

    @server.tool(annotations=read)
    async def workstave_events(after: int = 0) -> dict[str, Any]:
        """Read a page of durable event metadata after a non-negative cursor."""
        events = await to_thread.run_sync(client.events, work_id, after)
        keys = ("cursor", "event_type", "created_at", "task_id")
        return {"events": [{key: e[key] for key in keys if key in e} for e in events]}

    return server
