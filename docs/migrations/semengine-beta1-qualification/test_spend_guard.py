"""Tests for spend-guard.py against a fake local upstream. No network, no key.
Run: python3 docs/migrations/semengine-beta1-qualification/test_spend_guard.py"""
import http.client
import json
import os
import socket
import subprocess
import sys
import tempfile
import threading
import time
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

GUARD = os.path.join(os.path.dirname(os.path.abspath(__file__)), "spend-guard.py")


class Upstream(BaseHTTPRequestHandler):
    usage, status, delay, hits, active, peak = None, 200, 0, 0, 0, 0
    lock = threading.Lock()

    def log_message(self, *_):
        pass

    def do_POST(self):
        cls = Upstream
        with cls.lock:
            cls.hits += 1
            cls.active += 1
            cls.peak = max(cls.peak, cls.active)
        self.rfile.read(int(self.headers["Content-Length"]))
        time.sleep(cls.delay)
        with cls.lock:
            cls.active -= 1
        body = json.dumps({"choices": [{"finish_reason": "stop"}], "usage": cls.usage}).encode()
        self.send_response(cls.status)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


class GuardTest(unittest.TestCase):
    def setUp(self):
        Upstream.status, Upstream.delay, Upstream.hits, Upstream.peak = 200, 0, 0, 0
        # 1,000 in, 100 visible and 900 thinking tokens out: 0.0015 + 0.0075 = 0.009 USD on helium.
        Upstream.usage = {"prompt_tokens": 1000, "completion_tokens": 100, "total_tokens": 2000}
        self.up = ThreadingHTTPServer(("127.0.0.1", 0), Upstream)
        threading.Thread(target=self.up.serve_forever, daemon=True).start()
        self.dir = tempfile.TemporaryDirectory()

    def tearDown(self):
        self.proc.kill()
        self.proc.wait()
        self.up.shutdown()
        self.up.server_close()
        self.dir.cleanup()

    def guard(self, limit, *extra):
        with socket.socket() as s:
            s.bind(("127.0.0.1", 0))
            self.port = s.getsockname()[1]
        self.log = os.path.join(self.dir.name, "log")
        self.proc = subprocess.Popen([sys.executable, GUARD, "--port", str(self.port), "--log", self.log,
                                      "--limit", str(limit), "--upstream",
                                      "http://127.0.0.1:%d" % self.up.server_port, *extra])
        for _ in range(100):
            try:
                socket.create_connection(("127.0.0.1", self.port)).close()
                return
            except OSError:
                time.sleep(0.05)
        self.fail("guard did not start")

    def call(self, model="gemini-helium", max_tokens=1000):
        c = http.client.HTTPConnection("127.0.0.1", self.port, timeout=30)
        req = {"model": model, "messages": []}
        if max_tokens:
            req["max_tokens"] = max_tokens
        c.request("POST", "/chat/completions", json.dumps(req), {"Authorization": "Bearer sekret"})
        r = c.getresponse()
        return r.status, r.read().decode()

    def rows(self):
        time.sleep(0.3)  # the guard writes its line just after it answers
        with open(self.log) as f:
            text = f.read()
        self.assertNotIn("sekret", text)
        return [json.loads(line) for line in text.splitlines()]

    def test_thinking_is_charged_and_the_limit_refuses(self):
        self.guard(0.02)  # each call may cost at most about 0.0076
        self.assertEqual([self.call()[0] for _ in range(3)], [200, 200, 402])
        self.assertEqual(Upstream.hits, 2)
        rows = self.rows()
        self.assertAlmostEqual(rows[1]["spent"], 0.018, places=4)
        self.assertEqual(rows[0]["thinking"], 900)
        self.assertEqual(rows[2]["refused"], "spending limit")

    def test_cached_input_is_charged_at_its_own_price(self):
        Upstream.usage = {"prompt_tokens": 100000, "completion_tokens": 100, "total_tokens": 100200,
                          "prompt_tokens_details": {"cached_tokens": 80000}}
        self.guard(1)
        self.call()  # 20,000 x 1.5e-6 + 80,000 x 0.075e-6 + 200 x 7.5e-6 = 0.03 + 0.006 + 0.0015
        self.assertAlmostEqual(self.rows()[0]["cost"], 0.0375, places=5)

    def test_no_max_tokens_is_held_at_googles_default(self):
        self.guard(0.49)  # 65,536 x 7.5e-6 = 0.4915
        self.assertEqual(self.call(max_tokens=None)[0], 402)
        self.assertEqual(Upstream.hits, 0)

    def test_running_calls_count_at_their_worst(self):
        Upstream.delay = 0.3
        self.guard(0.05)
        done = []
        ts = [threading.Thread(target=lambda: done.append(self.call(max_tokens=4000)[0])) for _ in range(3)]
        [t.start() for t in ts]
        [t.join() for t in ts]
        self.assertEqual(Upstream.peak, 1)  # two at 0.03 each would pass 0.05
        self.assertEqual(sorted(done), [200, 200, 200])

    def test_unpriced_model_is_refused(self):
        self.guard(1)
        self.assertEqual(self.call(model="gemini-other")[0], 402)
        self.assertEqual(Upstream.hits, 0)

    def test_missing_thinking_stops_the_run(self):
        Upstream.usage = {"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15}
        self.guard(1)
        self.assertEqual([self.call()[0] for _ in range(4)], [200, 200, 200, 402])

    def test_provider_error_is_free_and_a_missing_usage_costs_the_most(self):
        Upstream.status = 429
        self.guard(1)
        self.assertEqual(self.call()[0], 429)
        Upstream.status, Upstream.usage = 200, None
        self.call()
        rows = self.rows()
        self.assertEqual(rows[0]["cost"], 0)
        self.assertGreaterEqual(rows[1]["cost"], 0.0075)

    def test_call_and_time_limits(self):
        self.guard(1, "--max-calls", "1")
        self.assertEqual([self.call()[0], self.call()[0]], [200, 402])
        self.proc.kill()
        self.proc.wait()
        self.guard(1, "--max-seconds", "0.2")
        self.assertEqual(self.call()[0], 200)
        time.sleep(0.3)
        self.assertEqual(self.call()[0], 402)


if __name__ == "__main__":
    unittest.main()
