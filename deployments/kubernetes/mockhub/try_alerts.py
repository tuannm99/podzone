#!/usr/bin/env python3
"""Sends two alerts through Alertmanager, and checks what arrives in mockhub, which plays Telegram, Slack, the mail server and
the SMS provider. Fails when a channel has nothing, has it twice, or has what it should not.

    make alerts-try        in Docker dev, about a minute. The first time also builds mockhub, which takes long

In staging try.yml runs it by the clock, with these settings:

    ALERTMANAGERS   host:port, more than one with commas. The first name that exists is taken, with all its addresses
    MOCKHUB_URL     the REST API of mockhub
    MOCKHUB_TOKEN   its admin token

One alert is critical and goes to all four. The other is a warning, and must not send an SMS.
"""

import json
import os
import socket
import subprocess
import sys
import time
import urllib.error
import urllib.request

ALERTMANAGERS, MOCKHUB = os.environ.get("ALERTMANAGERS"), os.environ.get("MOCKHUB_URL", "http://localhost:8053")
COMPOSE = ["docker", "compose", "-f", "deployments/docker/metap.yml", "--profile", "watch", "--profile", "mockhub"]
WITHIN = 60  # seconds. Alertmanager waits 30 for more of a warning
TWICE = 20  # seconds. A second Alertmanager waits 15 for the first one, and then tells it too if it heard nothing
CHANNELS = ("telegram", "slack", "mail", "sms")


def ask(url, body=None):
    request = urllib.request.Request(url, headers={"content-type": "application/json"})
    if body is not None:
        request.data = json.dumps(body).encode()
    if url.startswith(MOCKHUB) and os.environ.get("MOCKHUB_TOKEN"):
        request.add_header("authorization", "Bearer " + os.environ["MOCKHUB_TOKEN"])
    # Never through a proxy.
    with urllib.request.build_opener(urllib.request.ProxyHandler({})).open(request, timeout=5) as answer:
        text = answer.read()
    return json.loads(text) if text else None


def alertmanagers():
    """Each one, as Prometheus tells them all. A name with several addresses is that of several copies."""
    if not ALERTMANAGERS:
        return ["http://localhost:9093"]
    for name in ALERTMANAGERS.split(","):
        host, port = name.strip().rsplit(":", 1)
        try:
            return sorted({f"http://{found[4][0]}:{port}" for found in socket.getaddrinfo(host, port, socket.AF_INET, socket.SOCK_STREAM)})
        except socket.gaierror:
            continue
    sys.exit(f"nobody has a name of {ALERTMANAGERS}")


def answers(url):
    """Waits, as it may have just started."""
    for _ in range(20):
        try:
            with urllib.request.build_opener(urllib.request.ProxyHandler({})).open(url, timeout=5):
                return
        except (urllib.error.URLError, ConnectionError, TimeoutError) as error:
            last = error
            time.sleep(1)
    sys.exit(f"{url} does not answer: {last}")


def arrived(*parts):
    """How many messages with all of these in it each channel has."""
    asked = ask(MOCKHUB + "/v1/http/requests?limit=500")["data"]
    has = {name: [one for one in asked if path in one["url"]] for name, path in (("telegram", "/sendMessage"), ("slack", "/slack"))}
    has |= {name: ask(f"{MOCKHUB}/v1/{name}/messages?limit=100")["data"] for name in ("mail", "sms")}
    return {name: sum(all(part in json.dumps(one) for part in parts) for one in has[name]) for name in CHANNELS}


def main():
    if not ALERTMANAGERS:
        subprocess.run([*COMPOSE, "up", "-d", "--wait", "--no-deps", "mockhub", "alertmanager"], check=True)
    mark = str(int(time.time()))
    wanted = {"critical": dict.fromkeys(CHANNELS, 1), "warning": dict.fromkeys(CHANNELS, 1) | {"sms": 0}}
    copies = alertmanagers()
    for one in [MOCKHUB + "/health", *(copy + "/api/v2/status" for copy in copies)]:
        answers(one)
    now, ends = (time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(time.time() + later)) for later in (0, 120))
    for copy in copies:
        ask(copy + "/api/v2/alerts", [
            {"labels": {"alertname": f"Try{severity}{mark}", "severity": severity, "namespace": "try", "service": "none"},
             "annotations": {"summary": f'This is a "try": it\'s #1, {severity} {mark}.'}, "startsAt": now, "endsAt": ends}
            for severity in wanted])
    started, seen = time.time(), {}
    while time.time() - started < WITHIN:
        seen = {severity: arrived(f"{severity} {mark}") for severity in wanted}
        if seen == wanted:
            break
        time.sleep(1)
    if len(copies) > 1:
        time.sleep(TWICE)
        seen = {severity: arrived(f"{severity} {mark}") for severity in wanted}
    for severity, channels in wanted.items():
        for channel, want in channels.items():
            got = seen[severity][channel]
            print(f"{'ok  ' if got == want else 'FAIL'} {severity}: {channel} has {('nothing', 'it')[got] if got < 2 else f'it {got} times'}")
    links = arrived(mark, "/d/logs/logs?from=")
    links = all(links[name] for name in ("telegram", "slack", "mail"))
    print(f"{'ok  ' if links else 'FAIL'} the messages lead to the logs")
    if seen != wanted or not links:
        sys.exit("see the log of Alertmanager")
    print("All arrived." if ALERTMANAGERS else "Messages: http://localhost:8686")


if __name__ == "__main__":
    main()
