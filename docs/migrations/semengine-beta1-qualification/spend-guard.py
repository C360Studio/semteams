#!/usr/bin/env python3
"""Local proxy that keeps one Gemini run under a spending limit (#494).

The backend's model calls go through it. A call is forwarded only if the money
already spent, plus the most every running call could cost, plus the most this
call could cost, stays under the limit. Otherwise it waits for a running call to
finish; with none running, it is refused with HTTP 402, which the backend does
not retry, and every later call is refused too.

Cost comes from the usage in each response. Output is total_tokens minus
prompt_tokens, because completion_tokens seems to leave out billed thinking. If
the first calls show no thinking at all, the count cannot be trusted and the
guard stops the run. Input that a response reports as cached is charged at the
cached price; before a call, all its input is held at the full price. Bodies and
keys are never logged.
"""
import argparse
import json
import threading
import time
import urllib.error
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

# USD per token: input, output, cached input. configs/flow-bootstrap.json, 2026-12-31.
PRICES = {"gemini-helium": (1.5e-6, 7.5e-6, 0.075e-6), "gemini-4-neon": (3e-6, 15e-6, 0.15e-6)}
DEFAULT_MAX_OUTPUT = 65536  # Google's default when a request sets no max_tokens
THINKING_CHECK_CALLS = 3

p = argparse.ArgumentParser()
p.add_argument("--port", type=int, required=True)
p.add_argument("--log", required=True)
p.add_argument("--limit", type=float, required=True, help="USD")
p.add_argument("--max-calls", type=int, default=60)
p.add_argument("--max-seconds", type=float, default=1200, help="from the first call")
p.add_argument("--upstream", default="https://generativelanguage.googleapis.com/v1beta/openai")
p.add_argument("--no-thinking-check", action="store_true", help="for the mock LLM only")
args = p.parse_args()

lock = threading.Condition()
state = {"spent": 0.0, "held": 0.0, "running": 0, "calls": 0, "ok": 0, "thinking": 0, "first": None, "stop": ""}


def log(**row):
    with open(args.log, "a") as f:
        f.write(json.dumps({"at": time.strftime("%H:%M:%SZ", time.gmtime()), **row}) + "\n")


def admit(worst):
    """Return "" once the call may go, or the reason it is refused."""
    with lock:
        while True:
            state["first"] = state["first"] or time.time()
            if not state["stop"]:
                if state["calls"] >= args.max_calls:
                    state["stop"] = "call limit"
                elif time.time() - state["first"] > args.max_seconds:
                    state["stop"] = "time limit"
                elif not args.no_thinking_check and state["ok"] >= THINKING_CHECK_CALLS and state["thinking"] == 0:
                    state["stop"] = "no thinking tokens reported, so the cost cannot be counted"
                elif state["spent"] + state["held"] + worst > args.limit and not state["running"]:
                    state["stop"] = "spending limit"
            if state["stop"]:
                return state["stop"]
            if state["spent"] + state["held"] + worst <= args.limit:
                state["held"] += worst
                state["running"] += 1
                state["calls"] += 1
                return ""
            lock.wait(5)


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def reply(self, status, body):
        try:
            self.send_response(status)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
            return True
        except OSError:
            return False  # the backend gave up, for example at its 180 s timeout

    def do_POST(self):
        arrived = time.time()
        body = self.rfile.read(int(self.headers.get("Content-Length", 0)))
        try:
            req = json.loads(body)
            price_in, price_out, price_cached = PRICES[req["model"]]
        except (ValueError, KeyError, TypeError):
            log(refused="unreadable request or unpriced model")
            self.reply(402, b'{"error":{"message":"spend guard: unreadable request or unpriced model"}}')
            return
        # 3 bytes a token is low for English and JSON, so the input is counted high.
        worst = len(body) / 3 * price_in + (req.get("max_tokens") or DEFAULT_MAX_OUTPUT) * price_out
        refused = admit(worst)
        if refused:
            log(refused=refused, spent=round(state["spent"], 4))
            self.reply(402, json.dumps({"error": {"message": "spend guard: " + refused}}).encode())
            return

        started = time.time()
        row = {"model": req["model"], "max_tokens": req.get("max_tokens"), "waited_s": round(started - arrived, 1)}
        cost, thinking, ok = worst, 0, False  # an unknown outcome costs the most it could
        status, data = 502, b'{"error":{"message":"spend guard: upstream failed"}}'
        try:
            up = urllib.request.Request(args.upstream + self.path, body, {
                "Content-Type": "application/json", "Authorization": self.headers.get("Authorization", "")})
            with urllib.request.urlopen(up, timeout=900) as r:
                status, data = r.status, r.read()
            parsed = json.loads(data)
            u = parsed["usage"]
            out = max(u["total_tokens"] - u["prompt_tokens"], u["completion_tokens"])
            thinking = out - u["completion_tokens"]
            cached = (u.get("prompt_tokens_details") or {}).get("cached_tokens", 0)
            cost = (u["prompt_tokens"] - cached) * price_in + cached * price_cached + out * price_out
            ok = True
            row.update(usage=u, finish=[c.get("finish_reason") for c in parsed.get("choices", [])])
        except urllib.error.HTTPError as e:
            status, data, cost = e.code, e.read(), 0.0  # Google does not bill 4xx and 5xx
        except Exception as e:  # noqa: BLE001 - any other failure keeps the worst-case cost
            row["error"] = type(e).__name__
        with lock:
            state["held"] -= worst
            state["running"] -= 1
            state["spent"] += cost
            state["ok"] += ok
            state["thinking"] += thinking
            row.update(status=status, seconds=round(time.time() - started, 1), thinking=thinking,
                       cost=round(cost, 5), spent=round(state["spent"], 4), call=state["calls"])
            lock.notify_all()
        row["delivered"] = self.reply(status, data)
        log(**row)


ThreadingHTTPServer(("127.0.0.1", args.port), Handler).serve_forever()
