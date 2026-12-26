"""Verify Linux system metrics without logging the runner's snapshots."""

import json
import math
import subprocess


def require(condition, field):
    if not condition:
        raise RuntimeError(f"Invalid agent output for {field}")


def nonnegative(value):
    return type(value) in (int, float) and math.isfinite(value) and value >= 0


def check_host(snapshot, first):
    require(snapshot["sampled_at"].endswith("Z"), "sampled_at")
    cpu = snapshot["cpu_percent"]
    # A counter reset (including a decrease in iowait) needs a fresh baseline.
    require(cpu is None or (not first and nonnegative(cpu) and cpu <= 100), "cpu_percent")

    memory = snapshot["memory"]
    used, total = memory["used_bytes"], memory["total_bytes"]
    require(type(used) is int and type(total) is int and total > 0 and 0 <= used <= total, "memory")
    percent = memory["used_percent"]
    require(nonnegative(percent) and math.isclose(percent, 100 * used / total), "memory percent")

    extras = {item["id"]: item for item in snapshot["extra_metrics"]}
    for key in ("agent.uptime_seconds", "disk.root.used_percent"):
        require(nonnegative(extras[key]["value"]) and extras[key]["sampled_at"].endswith("Z"), key)
    require(extras["disk.root.used_percent"]["value"] <= 100, "disk percent")


def snapshots(count, *args):
    result = subprocess.run(["./bin/vps-agent", *args], capture_output=True, timeout=15, check=True)
    lines = result.stdout.splitlines()
    require(not result.stderr and len(lines) == count, "JSON line count or diagnostics")
    values = [json.loads(line) for line in lines]
    for index, value in enumerate(values):
        check_host(value, first=index == 0)
    return values


def check_network(network, first):
    require(bool(network["interface"]) and bool(network["state"]), "interface and state")
    for key in ("rx_bytes_per_sec", "tx_bytes_per_sec"):
        require(network[key] is None if first else nonnegative(network[key]), key)


print("Checking automatic interface selection", flush=True)
auto, = snapshots(1, "-config", "configs/vps-agent.example.json", "-once")
if auto["network"] is not None:  # A default route is optional.
    check_network(auto["network"], first=True)

print("Checking three demo snapshots on loopback", flush=True)
demo = snapshots(3, "-config", "configs/vps-agent.demo.json", "-network-interface", "lo")
require(any(frame["cpu_percent"] is not None for frame in demo[1:]), "CPU recovery")
for index, snapshot in enumerate(demo):
    network = snapshot["network"]
    require(network is not None and network["interface"] == "lo", "loopback selection")
    check_network(network, first=index == 0)

print("Checking isolation of an unavailable interface", flush=True)
missing, = snapshots(1, "-once", "-network-interface", "missing-demo0")
require(missing["network"] is None, "unavailable interface")
