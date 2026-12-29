import io
import json
import unittest
from contextlib import contextmanager
from pathlib import Path
from unittest.mock import patch

from workstave import ProcessingError, Workstave, WorkstaveError

EXAMPLES = Path(__file__).resolve().parents[2] / "protocol" / "examples"


class ClientTests(unittest.TestCase):
    def setUp(self):
        self.client = Workstave("http://127.0.0.1:9000", "local")

    def test_protocol_example(self):
        steps = json.loads((EXAMPLES / "http-flow.json").read_text(encoding="utf-8"))

        @contextmanager
        def replay(path, body=None, *, timeout=None, stream=False):
            if stream:
                self.assertEqual(path, "works/w-export/events/stream?after=9")
                yield io.BytesIO((EXAMPLES / "events.sse").read_bytes())
                return
            step = steps.pop(0)
            self.assertEqual("/v1/" + path, step["path"])
            self.assertEqual("GET" if body is None else "POST", step["method"])
            self.assertEqual(body, step.get("body"))
            yield io.BytesIO(json.dumps(step["response"]).encode())

        api = self.client
        with patch.object(api, "_response", replay):
            self.assertEqual(api.health()["status"], "ok")
            w = api.create_work(**steps[0]["body"])["ID"]
            c = api.create_conversation(w, steps[0]["body"]["id"])
            answer = api.ask(c["ID"], **steps[0]["body"])
            self.assertEqual(answer["reply"]["ReplyTo"], answer["item"]["MessageID"])
            self.assertEqual(api.work(w)["facts"][0]["Value"], "CSV")
            task, = api.tasks(w)
            api.approve(task["id"])
            ready = api.wait_task(task["id"])["task"]
            self.assertEqual(api.accept(task["id"], ready["controller_epoch"])["state"], "completed")
            self.assertEqual(steps, [])
            frames = list(api.stream(w, after=9))
            self.assertEqual([x.get("cursor") for x in frames], [10, None, 12, 15])
            self.assertEqual(frames[1]["delta"], "实际表头")

    def test_unsuccessful_message(self):
        for state, result in (("completed", "failed"), ("unknown", "unknown")):
            item = dict(State=state, Result=result, ResultDetail="detail", MessageID="m")
            with patch.object(self.client, "mailbox", return_value={"item": item}) as read:
                with self.assertRaises(ProcessingError) as caught:
                    self.client.wait_message("m")
                self.assertEqual(caught.exception.answer["item"], item)
                read.assert_called_once()

    def test_timeout_only_stops_wait(self):
        with patch.object(self.client, "_json") as request:
            with self.assertRaises(TimeoutError):
                self.client.wait_message("m", timeout=0)
            request.assert_not_called()

    def test_boundaries(self):
        for url in ("http://example.org", "http://user@localhost", "http://localhost/subpath"):
            with self.assertRaises(ValueError):
                Workstave(url, "local")
        with self.assertRaises(ValueError):
            self.client.work("..")
        with self.assertRaises(ValueError):
            self.client.events("w", -1)

    @patch("http.client.HTTPConnection")
    def test_transport(self, connect):
        conn = connect.return_value
        response = conn.getresponse.return_value.__enter__.return_value
        response.status = 401
        response.read.return_value = b'{"error":"refused"}'
        with self.assertRaises(WorkstaveError) as caught:
            self.client.mailbox("m#?x")
        self.assertEqual(caught.exception.status, 401)
        self.assertEqual(str(caught.exception), "refused")
        conn.request.assert_called_once_with(
            "GET", "/v1/mailbox/m%23%3Fx", None, {"Authorization": "Bearer local"})
        conn.close.assert_called_once()
