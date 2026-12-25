#!/usr/bin/env python3
"""Shows whether the stack takes 500 orders a second for five minutes, or where it stops.

    make orders-target                         on a computer with 16 CPUs or more, about 20 minutes
    make orders-target TARGET="--rate 1000 --minutes 10"
    make orders-target TARGET="--rate 60 --minutes 0.5 --small"    on a laptop, only to see that it works

It starts a stack of its own, so stop `make dev` first. Then orders come in the same number each second, however long the
answers take: a minute each at 20, 40, 60 and 80 % of the rate, then the whole rate for five minutes. It stops at the first
step that is not kept up. A step is kept up when

- each order and each payment got an answer, and 99 of 100 buyers had both within 2 seconds;
- each payment is exactly one order, at most a minute later;
- the queue at the end is no more than 5 seconds of orders.

The result is on the screen and in tmp/orders-target. The stack stays, so that a second run needs no setup:
`make orders-target TARGET=--clean` removes it with its data.
"""

import argparse
import datetime
import http.client
import json
import os
import pathlib
import platform
import shutil
import socket
import subprocess
import sys
import urllib.parse

PROJECT = "podzone-orders-target"
FILES = ["-f", "deployments/docker/metap.yml", "-f", "deployments/docker/metap/target.yml"]
SERVICES = ["podzone", "podzone-orders", "podzone-worker", "checkout", "edge", "valkey", "kafka", "mailpit"]
OUT = pathlib.Path("tmp/orders-target")
SHARES = (0.2, 0.4, 0.6, 0.8)
FULL = 0.9  # of its limit. A program that uses more is what stops the others


class Docker(http.client.HTTPConnection):
    """The API of Docker, which has the CPU time of a container. The command only has a rounded share."""

    def __init__(self):
        super().__init__("docker", timeout=20)

    def connect(self):
        address = urllib.parse.urlparse(os.environ.get("DOCKER_HOST", "unix:///var/run/docker.sock"))
        if address.scheme != "unix":
            sys.exit("DOCKER_HOST must be a socket of this computer")
        self.sock = socket.socket(socket.AF_UNIX)
        self.sock.connect(address.path)

    def ask(self, path):
        self.request("GET", path)
        return json.load(self.getresponse())


def cpus(text):
    """How many CPUs a list such as 0-11,14 has."""
    ends = [part.split("-") for part in text.split(",")]
    return sum(int(part[-1]) - int(part[0]) + 1 for part in ends)


def containers(project):
    wanted = urllib.parse.quote(json.dumps({"label": ["com.docker.compose.project=" + project]}))
    return Docker().ask("/containers/json?filters=" + wanted)


def used():
    """The seconds of CPU of each program, all copies together, and the CPUs that they may use."""
    total, limit = {}, {}
    for one in containers(PROJECT):
        name = one["Labels"]["com.docker.compose.service"]
        stats = Docker().ask(f"/containers/{one['Id']}/stats?stream=false&one-shot=true")
        host = Docker().ask(f"/containers/{one['Id']}/json")["HostConfig"]
        total[name] = total.get(name, 0) + stats["cpu_stats"]["cpu_usage"]["total_usage"] / 1e9
        limit[name] = limit.get(name, 0) + (host["NanoCpus"] / 1e9 or cpus(host["CpusetCpus"] or "0"))
    return total, limit


def check(args):
    if containers("podzone-metap"):
        sys.exit("`make dev` runs, and would take from what is measured. Stop it first: make dev-down")
    have = os.cpu_count()
    if args.small:
        return
    if have < 16:
        sys.exit(f"this computer has {have} CPUs, and 500 orders a second need 16. --small only tries the script")
    root = Docker().ask("/info")["DockerRootDir"]
    free = shutil.disk_usage(root if os.path.exists(root) else "/").free / 1e9
    if free < 60:
        sys.exit(f"there are {free:.0f} GB free for Docker, and it needs 60")


def compose(args, *command, **options):
    env = {**os.environ, "STACK_CPUS": args.stack_cpus, "LOAD_CPUS": args.load_cpus,
           "POSTGRES_CPUS": str(min(8, cpus(args.stack_cpus)))}
    must = options.pop("check", True)
    done = subprocess.run(["docker", "compose", "-p", PROJECT, *FILES, "--profile", "load", *command],
                          check=False, env=env, text=True, **options)
    if must and done.returncode:
        sys.exit(f"docker compose {command[0]} failed, see above")
    return done


def flushes(args):
    """Each commit waits for the disk once, so a slow disk is the end of many orders."""
    said = compose(args, "exec", "-T", "postgres", "pg_test_fsync", "-s", "2", "-f", "/var/lib/postgresql/data/pg_test_fsync.out",
                   capture_output=True).stdout
    for line in said.splitlines():
        if line.strip().startswith("fdatasync"):
            return float(line.split()[1])
    return 0.0


def step(args, rate, seconds):
    print(f"\n{rate} orders/s for {seconds:.0f} s", flush=True)
    before, limit = used()
    small = ["-workspaces", "8", "-stores", "4", "-orders", "1000"] if args.small else []
    done = compose(args, "run", "--rm", "--no-deps", "-T", "load", "-target", str(rate), "-seconds", str(int(seconds)), *small,
                   stdout=subprocess.PIPE, check=False)
    after, _ = used()
    if done.returncode:
        sys.exit("the load program ended with an error")
    got = json.loads(done.stdout.strip().splitlines()[-1])
    # CPU for an order is the same in the 15 seconds before the timing, so it counts all of them.
    spent = {name: after[name] - before.get(name, 0) for name in after if name != "load"}
    took = got["asked"] / rate
    got["cpuMs"] = {name: 1000 * s / max(got["paid"], 1) for name, s in spent.items()}
    got["full"] = [name for name, s in spent.items() if s / took > FULL * limit.get(name, 1)]
    if sum(spent.values()) / took > FULL * cpus(args.stack_cpus):
        got["full"].append("the stack as a whole")
    return got


def table(steps):
    lines = ["| Orders/s | Paid | Failed | Order and payment: half, 95 %, 99 % | Payment to order: half, 95 %, longest |"
             " Most in the queue | Lost, twice | CPU for an order | Result |", "|" + "---|" * 9]
    for s in steps:
        result = "not valid" if s.get("invalid") else "kept up" if not s["missed"] else "**not kept up**"
        lines.append(
            f"| {s['perSecond']} | {s['paid']:,} | {s['failed']} | " + ", ".join(f"{ms:.0f}" for ms in s["paidMs"]) + " ms | "
            + ", ".join(f"{x:.1f}" for x in s["orderSeconds"]) + f" s | {s['mostWaiting']:,} | {s['lost']}, {s['twice']} | "
            f"{sum(s['cpuMs'].values()):.1f} ms | {result} |")
    return "\n".join(lines)


def report(args, steps, disk):
    last = steps[-1]
    kept = [s for s in steps if not s["missed"] and not s.get("invalid")]
    reached = last["perSecond"] == args.rate and last in kept
    lines = [f"# {args.rate} orders a second for {args.minutes:g} minutes: {'shown' if reached else 'not shown'}", "",
             f"{datetime.datetime.now():%Y-%m-%d %H:%M}, commit {commit()}. {os.cpu_count()} CPUs ({model()}), "
             f"{args.stack_cpus} for the stack and {args.load_cpus} for the load. "
             f"The disk confirms {disk:,.0f} writes a second.", "", table(steps), ""]
    wrong = last["missed"] + ([last["invalid"]] if last.get("invalid") else [])
    lines += [f"- {last['perSecond']}/s: {why}" for why in wrong]
    if last["full"]:
        lines.append(f"- {last['perSecond']}/s: no more CPU for {', '.join(last['full'])}. Give it more, in target.yml or with --stack-cpus.")
    if not reached and kept:
        lines.append(f"- It kept up with {kept[-1]['perSecond']} orders a second.")
    lines += ["", "| CPU for an order | " + " | ".join(f"{s['perSecond']}/s" for s in steps) + " |", "|" + "---|" * (len(steps) + 1)]
    for name in sorted(last["cpuMs"], key=last["cpuMs"].get, reverse=True):
        if last["cpuMs"][name] >= 0.05:
            lines.append(f"| {name} | " + " | ".join(f"{s['cpuMs'].get(name, 0):.1f} ms" for s in steps) + " |")
    text = "\n".join(lines) + "\n"
    OUT.mkdir(parents=True, exist_ok=True)
    path = OUT / f"{datetime.datetime.now():%Y%m%d-%H%M%S}"
    path.with_suffix(".md").write_text(text)
    path.with_suffix(".json").write_text(json.dumps(steps, indent=1))
    print("\n" + text + f"\nIn {path}.md and .json")
    return reached


def commit():
    said = subprocess.run(["git", "describe", "--always", "--dirty"], capture_output=True, text=True, check=False)
    return said.stdout.strip() or "unknown"


def model():
    try:
        names = [line.split(":")[1].strip() for line in open("/proc/cpuinfo") if line.startswith("model name")]
        return names[0]
    except (OSError, IndexError):
        return platform.machine()


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    have = os.cpu_count()
    loads = max(1, have // 4)
    parser.add_argument("--rate", type=int, default=500, help="orders in each second")
    parser.add_argument("--minutes", type=float, default=5, help="how long the whole rate goes on")
    parser.add_argument("--stack-cpus", default=f"0-{have - loads - 1}", help="CPUs of the stack")
    parser.add_argument("--load-cpus", default=f"{have - loads}-{have - 1}", help="CPUs of the load program")
    parser.add_argument("--small", action="store_true", help="few workspaces, short steps and no check of the computer")
    parser.add_argument("--no-build", action="store_true", help="use the images that are there")
    parser.add_argument("--clean", action="store_true", help="only remove the stack of this script and its data")
    args = parser.parse_args()
    if args.clean:
        compose(args, "down", "-v", "--remove-orphans")
        return
    check(args)
    if not args.no_build:
        compose(args, "build", "podzone", "checkout", "load")
    compose(args, "up", "-d", "--no-build", "--wait", *SERVICES)
    disk = flushes(args)
    # The first run makes the workspaces, which would count as CPU of its orders.
    step(args, 1, 1)
    steps = []
    for share in (*SHARES, 1):
        seconds = args.minutes * 60 if share == 1 else 10 if args.small else 60
        steps.append(step(args, max(1, round(args.rate * share)), seconds))
        if steps[-1]["missed"] or steps[-1].get("invalid"):
            break
    if not report(args, steps, disk):
        sys.exit(1)


if __name__ == "__main__":
    main()
