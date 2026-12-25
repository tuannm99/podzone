#!/usr/bin/env python3
"""Takes one part of a running Docker dev away after the other while buyers order, and counts their orders.

    make dev                              in one terminal
    make break                            in another, about 9 minutes
    make break BREAK="postgres kafka-hangs"   only these
    make watch, then make break ALERTS=1      each part stays away until its alert fires, about 40 minutes

Buyers order in 1,000 shops all the time, 10 in each second, with 100 visits and 10 lists of a team. They try again
as people do. A part is killed as by a power cut, or it hangs: it is there and does not answer. Later it comes back.
At the end every payment that was confirmed must be one order. It fails when an order is lost or there twice, when a
buyer gave up, or when something did not go on by itself. With ALERTS=1 also when no alert named what was away.
"""

import json
import subprocess
import sys
import threading
import time
import urllib.request

PROJECT = "podzone-metap"
LOAD = PROJECT + "-break"
COMPOSE = ["docker", "compose", "-f", "deployments/docker/metap.yml", "--profile", "load"]
CALM = 6  # seconds without an error, after which all is well again
LONGEST = 90  # that long it may take

ALERT_WITHIN = 180  # seconds, for a part that stays away
PROMETHEUS = "http://localhost:9090/api/v1/alerts"

# What is away, its service, how, and for how many seconds. The last is what its alert says.
PARTS = [
    ("podzone", "podzone", "kill", 10, {"alertname": "ServiceDown", "service": "podzone"}),
    ("orders-worker", "podzone-orders", "kill", 10, {"alertname": "ServiceDown", "service": "podzone-orders"}),
    ("worker", "podzone-worker", "kill", 10, {"alertname": "ServiceDown", "service": "podzone-worker"}),
    ("checkout", "checkout", "kill", 10, {"alertname": "ServiceDown", "service": "checkout"}),
    ("storefront", "storefront", "kill", 10, {"alertname": "ServiceDown", "service": "storefront"}),
    ("pgbouncer", "pgbouncer", "kill", 10, {"name": "workspaces"}),
    ("pgbouncer-hangs", "pgbouncer", "pause", 15, {"name": "workspaces"}),
    ("postgres", "postgres", "kill", 10, {"name": "database"}),
    ("postgres-hangs", "postgres", "pause", 20, {"name": "database"}),
    ("kafka", "kafka", "kill", 15, {"name": "kafka"}),
    ("kafka-hangs", "kafka", "pause", 20, {"name": "kafka"}),
    ("valkey", "valkey", "kill", 15, {"name": "valkey"}),
    ("valkey-hangs", "valkey", "pause", 20, {"name": "valkey"}),
    ("storage", "seaweedfs", "kill", 15, {"name": "storage"}),
    ("tenant-manager", "tenant-manager", "kill", 15, {"alertname": "ServiceDown", "service": "tenant-manager"}),
]
KINDS = ("order", "pay", "visit", "list")


def docker(*args):
    return subprocess.run(["docker", *args], check=True, capture_output=True, text=True).stdout.strip()


def firing(about):
    """Whether an alert about this fires. about are some of its labels."""
    # Never through a proxy.
    with urllib.request.build_opener(urllib.request.ProxyHandler({})).open(PROMETHEUS, timeout=5) as answer:
        found = json.load(answer)["data"]["alerts"]
    return any(one["state"] == "firing" and about.items() <= one["labels"].items() for one in found)


def until(ready, longest):
    """How many seconds it took, or None."""
    started = time.time()
    while time.time() - started < longest:
        if ready():
            return time.time() - started
        time.sleep(1)
    return None


def container(service):
    found = docker(
        "ps", "-aq",
        "--filter", "label=com.docker.compose.project=" + PROJECT,
        "--filter", "label=com.docker.compose.service=" + service,
        "--filter", "label=com.docker.compose.oneoff=False",
    ).split()
    if not found:
        sys.exit(f"there is no container of {service}. Does `make dev` run?")
    return found


class Buyers:
    """What the load tool tells about each second."""

    def __init__(self):
        subprocess.run([*COMPOSE, "up", "-d", "--no-deps", "edge"], check=True)
        subprocess.run([*COMPOSE, "run", "-d", "--no-deps", "--build", "--name", LOAD, "load", "-steady", "10"], check=True)
        self.seconds, self.outcome = [], None
        self.lines = subprocess.Popen(["docker", "logs", "-f", LOAD], stdout=subprocess.PIPE, text=True)
        threading.Thread(target=self.read, daemon=True).start()

    def read(self):
        for line in self.lines.stdout:
            said = json.loads(line)
            if "outcome" in said:
                self.outcome = said["outcome"]
            else:
                self.seconds.append((time.time(), said["asked"]))

    def runs(self):
        if self.lines.poll() is not None:
            sys.exit("the load tool ended: " + docker("logs", "--tail", "3", LOAD))

    def calm(self, since, longest):
        """Waits for some seconds without an error, and tells when the last one was."""
        while True:
            self.runs()
            bad = [at for at, asked in self.seconds if at > since and any(one["failed"] for one in asked.values())]
            last = max(bad, default=since)
            if time.time() - max(last, since) > CALM + 1:
                return last - since
            if time.time() - since > longest:
                return None
            time.sleep(0.5)

    def between(self, start, end):
        total = {kind: {"ok": 0, "failed": 0, "slow": 0, "why": ""} for kind in KINDS}
        for at, asked in self.seconds:
            if start < at <= end:
                for kind, one in asked.items():
                    total[kind]["ok"] += one["ok"]
                    total[kind]["failed"] += one["failed"]
                    total[kind]["slow"] = max(total[kind]["slow"], one["slowMs"])
                    total[kind]["why"] = one.get("why") or total[kind]["why"]
        return total


def take_away(buyers, name, service, how, seconds, about, alerts):
    ids = container(service)
    started = time.time()
    docker(how, *ids)
    try:
        told = until(lambda: firing(about), ALERT_WITHIN) if alerts else time.sleep(seconds)
    finally:
        docker("start" if how == "kill" else "unpause", *ids)
    back = time.time()
    after = buyers.calm(back, LONGEST)
    seen = buyers.between(started, time.time())
    cells = [f"{seen[k]['failed']} of {seen[k]['ok'] + seen[k]['failed']}" for k in KINDS]
    slow = max(one["slow"] for one in seen.values()) / 1000
    print(f"{name:<16} {back - started:>5.0f} s  " + "".join(f"{c:>14}" for c in cells)
          + f"{slow:>9.1f} s  " + ("never" if after is None else f"{after:.0f} s after"), end="")
    fine = after is not None
    if alerts:
        gone = until(lambda: not firing(about), ALERT_WITHIN)
        fine = fine and told is not None and gone is not None
        print("   no alert" if told is None else f"   alert after {told:.0f} s, gone after"
              f"{' never' if gone is None else f' {time.time() - back:.0f} s'}", end="")
    print(flush=True)
    for kind in KINDS:
        if seen[kind]["why"]:
            print(f"    {kind}: {' '.join(seen[kind]['why'].split())}"[:170], file=sys.stderr)
    return fine, name, started


def main():
    wanted = sys.argv[1:]
    alerts = "--alerts" in wanted
    if alerts:
        wanted.remove("--alerts")
        firing({})  # Or it ends here, as nobody watches.
    unknown = set(wanted) - {part[0] for part in PARTS}
    if unknown:
        sys.exit("unknown: " + ", ".join(sorted(unknown)) + ". There are " + ", ".join(part[0] for part in PARTS))
    subprocess.run(["docker", "rm", "-f", LOAD], capture_output=True, check=False)
    buyers = Buyers()
    good, times = True, []
    try:
        while len(buyers.seconds) < 5:
            buyers.runs()
            time.sleep(0.5)
        if buyers.calm(time.time(), 60) is None:
            sys.exit("requests fail before anything is away")
        print(f"{'away':<16} {'for':>7}  " + "".join(f"{k + 's' if k != 'pay' else 'payments':>14}" for k in KINDS)
              + f"{'slowest':>11}  last error")
        for part in PARTS:
            if not wanted or part[0] in wanted:
                fine, name, at = take_away(buyers, *part, alerts)
                good = fine and good
                times.append((name, at))
        docker("kill", "-s", "INT", LOAD)
        code = int(docker("wait", LOAD))
        buyers.lines.wait()
        time.sleep(0.5)
    finally:
        subprocess.run(["docker", "rm", "-f", LOAD], capture_output=True, check=False)
    end = buyers.outcome
    print(f"\n{end['paid']} payments were confirmed. {len(end['lost'])} have no order and {len(end['twice'])} have two."
          f" {end['gaveUp']} buyers gave up. {end['noHistory']} orders have no history.")
    print("The longest from a payment to its order:")
    for i, (name, at) in enumerate(times):
        until = times[i + 1][1] if i + 1 < len(times) else time.time()
        print(f"  {name:<16}{max((late for paid, late in end['orders'] if at <= paid < until), default=0):>6.1f} s")
    if code or not good:
        sys.exit("something was lost or did not go on")


if __name__ == "__main__":
    main()
