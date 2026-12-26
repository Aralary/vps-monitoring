"""Exercise the Linux agent with real signals and output pipes."""

import json
import os
import signal
import time
from contextlib import contextmanager
from subprocess import PIPE, STDOUT, Popen


def timed_out(*_):
    raise TimeoutError("Agent failed to produce a snapshot or exit")


@contextmanager
def running_agent(interval, stderr=PIPE):
    args = ["./bin/vps-agent", f"-interval={interval}", "-shutdown-timeout=200ms"]
    with Popen(args, stdout=PIPE, stderr=stderr) as agent:
        try:
            signal.alarm(5)  # Bound even a stalled first readline.
            if not json.loads(agent.stdout.readline()).get("extra_metrics"):
                raise RuntimeError("Missing metrics in the first snapshot")
            yield agent
        finally:
            signal.alarm(0)
            if agent.poll() is None:
                agent.kill()


def expect_exit(agent, expected):
    actual = agent.wait(timeout=2)
    if actual != expected:
        raise RuntimeError(f"Expected exit {expected}, got {actual}")


def fill_pipe(reader):
    # Open a separate nonblocking writer without changing the agent's file flags.
    with open(f"/proc/self/fd/{reader.fileno()}", "wb", buffering=0) as writer:
        os.set_blocking(writer.fileno(), False)
        for chunk in (b"x" * 4096, b"x"):
            while writer.write(chunk):
                pass


signal.signal(signal.SIGALRM, timed_out)
for sig in (signal.SIGINT, signal.SIGTERM):
    print(f"Checking {sig.name}", flush=True)
    with running_agent("1m") as agent:
        agent.send_signal(sig)
        expect_exit(agent, 0)
        if agent.stderr.read():
            raise RuntimeError("Unexpected diagnostic on clean shutdown")

print("Checking closed stdout", flush=True)
with running_agent("10ms") as agent:
    agent.stdout.close()
    expect_exit(agent, 1)
    if not agent.stderr.read():
        raise RuntimeError("Missing output failure diagnostic")

print("Checking closed stdout with blocked stderr", flush=True)
with running_agent("10ms") as agent:
    fill_pipe(agent.stderr)
    agent.stdout.close()
    expect_exit(agent, 1)

print("Checking blocked stdout and stderr", flush=True)
with running_agent("1ms", stderr=STDOUT) as agent:
    fill_pipe(agent.stdout)
    time.sleep(0.1)  # Allow the next snapshot to block on the full pipe.
    agent.terminate()
    expect_exit(agent, 1)  # Never drain the pipe before the agent exits.
