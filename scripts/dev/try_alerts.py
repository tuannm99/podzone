#!/usr/bin/env python3
"""Sends two alerts through the Alertmanager of Docker dev, and checks what arrives in mockhub, which plays Telegram, Slack,
the mail server and the SMS provider. Nothing leaves this computer. http://localhost:8686 shows the messages.

    make alerts-try        about a minute. The first time also builds mockhub, which takes long

One alert is critical and goes to all four. The other is a warning, and must not send an SMS.
"""

import json
import subprocess
import sys
import time
import urllib.error
import urllib.request

ALERTMANAGER, MOCKHUB = "http://localhost:9093", "http://localhost:8053"
COMPOSE = ["docker", "compose", "-f", "deployments/docker/metap.yml", "--profile", "watch", "--profile", "mockhub"]
WITHIN = 60  # seconds. Alertmanager waits 30 for more of a warning
# What Telegram and Slack answer. Alertmanager sends again and again without it.
STUBS = {
    "telegram": {"path": {"type": "regex", "value": "/bot[^/]+/sendMessage"}},
    "slack": {"path": {"type": "exact", "value": "/slack"}},
}
SENT = {"ok": True, "result": {"message_id": 1, "date": 0, "chat": {"id": 1, "type": "private"}}}


def ask(url, body=None):
    request = urllib.request.Request(url, headers={"content-type": "application/json"})
    if body is not None:
        request.data = json.dumps(body).encode()
    # Never through a proxy.
    with urllib.request.build_opener(urllib.request.ProxyHandler({})).open(request, timeout=5) as answer:
        text = answer.read()
    return json.loads(text) if text else None


def stubs():
    there = {stub.get("name") for stub in ask(MOCKHUB + "/v1/stubs")["data"]}
    for name, request in STUBS.items():
        if name not in there:
            answer = {"status": 200, "headers": {"content-type": "application/json"}, "body": json.dumps(SENT)}
            ask(MOCKHUB + "/v1/stubs", {"name": name, "request": {"method": "POST", **request}, "responses": [answer]})


def arrived(mark):
    """The channels that have a message with this in it."""
    asked = ask(MOCKHUB + "/v1/http/requests?limit=500")["data"]
    has = {name for name, part in (("telegram", "/sendMessage"), ("slack", "/slack"))
           if any(part in one["url"] and mark in json.dumps(one) for one in asked)}
    for name in ("mail", "sms"):
        if mark in json.dumps(ask(f"{MOCKHUB}/v1/{name}/messages?limit=100")):
            has.add(name)
    return has


def main():
    subprocess.run([*COMPOSE, "up", "-d", "--wait", "--no-deps", "mockhub", "alertmanager"], check=True)
    stubs()
    mark = str(int(time.time()))
    wanted = {"critical": {"telegram", "slack", "mail", "sms"}, "warning": {"telegram", "slack", "mail"}}
    for _ in range(20):
        try:
            ask(ALERTMANAGER + "/api/v2/status")
            break
        except (urllib.error.URLError, ConnectionError):
            time.sleep(1)
    now, ends = (time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(time.time() + later)) for later in (0, 120))
    ask(ALERTMANAGER + "/api/v2/alerts", [
        {"labels": {"alertname": f"Try{severity}{mark}", "severity": severity, "namespace": "dev", "service": "none"},
         "annotations": {"summary": f'This is a "try": it\'s #1, {severity} {mark}.'}, "startsAt": now, "endsAt": ends}
        for severity in wanted])
    started, seen = time.time(), {}
    while time.time() - started < WITHIN:
        seen = {severity: arrived(f"{severity} {mark}") for severity in wanted}
        if seen == wanted:
            break
        time.sleep(1)
    for severity, channels in wanted.items():
        for channel in ("telegram", "slack", "mail", "sms"):
            got, want = channel in seen[severity], channel in channels
            print(f"{'ok  ' if got == want else 'FAIL'} {severity}: {channel} {'has it' if got else 'has nothing'}")
    links = arrived("/d/logs/logs?from=") >= {"telegram", "slack", "mail"}
    print(f"{'ok  ' if links else 'FAIL'} the messages lead to the logs")
    if seen != wanted or not links:
        sys.exit("see: docker logs podzone-metap-alertmanager-1")
    print("Messages: http://localhost:8686")


if __name__ == "__main__":
    main()
