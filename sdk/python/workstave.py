"""Synchronous, dependency-free Workstave v1 client. All calls use loopback HTTP."""
import http.client
import json
import time
from contextlib import contextmanager
from urllib.parse import quote, urlsplit


class WorkstaveError(Exception):
    def __init__(self, status, message):
        super().__init__(message)
        self.status = status


class ProcessingError(Exception):
    def __init__(self, answer):
        self.answer = answer
        item = answer["item"]
        super().__init__(f"{item['MessageID']}: {item['Result']} {item['ResultDetail']}")


def _id(value):
    if not value or value in (".", ".."):
        raise ValueError("Invalid resource ID")
    return quote(value, safe="")


def _cursor(value):
    if type(value) is not int or value < 0:
        raise ValueError("Invalid event cursor")
    return str(value)


def _remaining(deadline):
    left = deadline - time.monotonic()
    if left <= 0:
        raise TimeoutError("Workstave wait timed out")
    return left


class Workstave:
    def __init__(self, url: str, token: str, timeout: float = 10):
        target = urlsplit(url)
        if (target.scheme != "http" or target.hostname not in ("localhost", "127.0.0.1", "::1")
                or target.username is not None or target.password is not None
                or target.query or target.fragment or target.path not in ("", "/")):
            raise ValueError("Expected a local Workstave HTTP origin")
        if not token.strip() or "\r" in token or "\n" in token:
            raise ValueError("Missing or invalid bearer token")
        self._host = target.hostname
        self._port = target.port
        self._token = token
        self.timeout = timeout

    @contextmanager
    def _response(self, path, body=None, *, timeout=None, stream=False):
        # No proxy or redirect handling. The token stays on the configured origin.
        conn = http.client.HTTPConnection(self._host, self._port,
                                          timeout=self.timeout if timeout is None else timeout)
        headers = {"Authorization": "Bearer " + self._token}
        if stream:
            headers["Accept"] = "text/event-stream"
        if body is not None:
            headers["Content-Type"] = "application/json"
        try:
            conn.request("GET" if body is None else "POST", "/v1/" + path,
                         None if body is None else json.dumps(body).encode(), headers)
            with conn.getresponse() as response:
                if not 200 <= response.status < 300:
                    try:
                        detail = json.load(response).get("error", response.reason)
                    except (ValueError, AttributeError):
                        detail = response.reason
                    raise WorkstaveError(response.status, detail)
                yield response
        finally:
            conn.close()

    def _json(self, path, body=None, *, timeout=None):
        with self._response(path, body, timeout=timeout) as response:
            return json.load(response)

    def health(self):
        return self._json("health")

    def harnesses(self):
        return self._json("harnesses")

    def create_work(self, **options):
        return self._json("works", options)

    def work(self, work_id):
        return self._json(f"works/{_id(work_id)}")

    def status(self, work_id):
        return self._json(f"works/{_id(work_id)}/status")

    def set_paused(self, work_id, paused):
        action = "pause" if paused else "unpause"
        return self._json(f"works/{_id(work_id)}/{action}", {})

    def create_conversation(self, work_id, conversation_id=None):
        payload = {} if conversation_id is None else {"id": conversation_id}
        return self._json(f"works/{_id(work_id)}/conversations", payload)

    def send(self, conversation_id, message_id, body, *, timeout=None):
        _id(message_id)
        return self._json(f"conversations/{_id(conversation_id)}/messages",
                          {"message_id": message_id, "body": body}, timeout=timeout)

    def mailbox(self, message_id, *, timeout=None):
        return self._json(f"mailbox/{_id(message_id)}", timeout=timeout)

    def wait_message(self, message_id, timeout=60):
        deadline = time.monotonic() + timeout
        while True:
            answer = self.mailbox(message_id, timeout=min(self.timeout, _remaining(deadline)))
            if answer["item"]["State"] in ("completed", "unknown"):
                if answer["item"]["Result"] != "completed":
                    raise ProcessingError(answer)
                return answer
            time.sleep(min(0.1, _remaining(deadline)))

    def ask(self, conversation_id, message_id, body, timeout=60):
        deadline = time.monotonic() + timeout
        item = self.send(conversation_id, message_id, body, timeout=min(self.timeout, _remaining(deadline)))
        return self.wait_message(item["MessageID"], _remaining(deadline))

    def create_task(self, work_id, **options):
        return self._json(f"works/{_id(work_id)}/tasks", options)

    def tasks(self, work_id):
        return self._json(f"works/{_id(work_id)}/tasks")["tasks"] or []

    def task(self, task_id, *, timeout=None):
        return self._json(f"tasks/{_id(task_id)}", timeout=timeout)

    def wait_task(self, task_id, timeout=60):
        deadline = time.monotonic() + timeout
        while True:
            detail = self.task(task_id, timeout=min(self.timeout, _remaining(deadline)))
            item = detail["task"]
            if item["state"] != "running" and (
                item["approval_pending"] or item["needs_revalidation"]
                or item["state"] not in ("pending", "waiting_deps")
            ):
                return detail
            time.sleep(min(0.1, _remaining(deadline)))

    def approve(self, task_id, **options):
        return self._json(f"tasks/{_id(task_id)}/approve", options)

    def accept(self, task_id, epoch):
        return self._json(f"tasks/{_id(task_id)}/accept", {"controller_epoch": epoch})

    def cancel(self, task_id):
        return self._json(f"tasks/{_id(task_id)}/cancel", {})

    def reconcile(self, task_id, resolution, note, epoch):
        return self._json(f"tasks/{_id(task_id)}/reconcile",
                          {"resolution": resolution, "note": note, "controller_epoch": epoch})

    def events(self, work_id, after=0):
        return self._json(f"works/{_id(work_id)}/events?after={_cursor(after)}")["events"] or []

    def stream(self, work_id, after=0, idle_timeout=45):
        """Yield live and durable frames. Close the iterator when stopping early."""
        path = f"works/{_id(work_id)}/events/stream?after={_cursor(after)}"
        with self._response(path, stream=True, timeout=idle_timeout) as response:
            data = []
            for raw in response:
                line = raw.decode("utf-8").rstrip("\r\n")
                if line.startswith("data:"):
                    data.append(line[5:].lstrip())
                elif not line and data:
                    yield json.loads("\n".join(data))
                    data.clear()
