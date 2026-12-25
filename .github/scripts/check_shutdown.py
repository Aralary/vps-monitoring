"""Check the Linux agent's signal handling after its first snapshot."""

import asyncio
import json
import signal
from asyncio.subprocess import PIPE


async def check_shutdown(sig):
    print(f"Checking {sig.name}", flush=True)
    agent = await asyncio.create_subprocess_exec(
        "./bin/vps-agent", "-interval=1m", "-shutdown-timeout=2s", stdout=PIPE, stderr=PIPE
    )
    try:
        line = await asyncio.wait_for(agent.stdout.readline(), timeout=5)
        if not json.loads(line).get("extra_metrics"):
            raise RuntimeError("Missing metrics in the first snapshot")

        agent.send_signal(sig)
        _, stderr = await asyncio.wait_for(agent.communicate(), timeout=5)
        if agent.returncode != 0 or stderr:
            raise RuntimeError(
                f"{sig.name}: exit {agent.returncode}, stderr {len(stderr)} bytes"
            )
    finally:
        if agent.returncode is None:
            agent.kill()
            await agent.communicate()


for sig in (signal.SIGINT, signal.SIGTERM):
    asyncio.run(check_shutdown(sig))
