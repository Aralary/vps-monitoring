"""Check both local Xray inputs, with synthetic accounts and ephemeral sockets."""

import json
import pathlib
import socket
import subprocess
import tempfile
from contextlib import ExitStack


def check(config_path, config, tcp, accounts):
    config_path.write_text(json.dumps(config), encoding="utf-8")
    result = subprocess.run(
        ["./bin/vps-agent", "-once", "-config", str(config_path)],
        capture_output=True, timeout=8, check=True,
    )
    if result.stderr or any(item in result.stdout for item in (b"secret-id", b"private-label")):
        raise RuntimeError("Unexpected output or private data in a public snapshot")
    sample = json.loads(result.stdout)
    xray = sample["xray"]
    if xray["established_tcp"] != tcp or xray["online_accounts"] != accounts:
        raise RuntimeError("Incorrect Xray counts")
    if bool(xray["accounts_sampled_at"]) != (accounts is not None) or not sample["memory"]:
        raise RuntimeError("Unexpected sample availability")


with ExitStack() as stack:
    root = pathlib.Path(stack.enter_context(tempfile.TemporaryDirectory()))
    config_path = root / "settings.json"
    executable = root / "sample"
    executable.write_text(
        "#!/bin/sh\n"
        'test "$1" = api && test "$2" = statsgetallonlineusers || exit 1\n'
        "echo '{\"users\":[\"user>>>secret-id>>>online\","
        "\"user>>>secret-id>>>online\",\"user>>>unlabeled>>>online\"]}'\n",
        encoding="utf-8",
    )
    executable.chmod(0o700)

    def connected_pair():
        listener = stack.enter_context(socket.socket())
        listener.bind(("localhost", 0))
        listener.listen()
        stack.enter_context(socket.create_connection(listener.getsockname(), timeout=2))
        stack.enter_context(listener.accept()[0])
        return listener.getsockname()

    address, port = connected_pair()
    connected_pair()  # A connection to an unrelated port must not count.
    check(config_path, {}, None, None)
    settings = {
        "tcp_ports": [port],
        "binary": str(executable),
        "stats_server": f"{address}:{port}",
        "aliases": {"secret-id": "private-label"},
    }
    config = {"xray": settings}
    check(config_path, config, 1, None)
    settings["stats_confirmed"] = True
    check(config_path, config, 1, 2)
    executable.write_text("#!/bin/sh\necho '{}'\n", encoding="utf-8")
    check(config_path, config, 1, 0)
    executable.write_text("#!/bin/sh\nexit 1\n", encoding="utf-8")
    check(config_path, config, 1, None)

print("Xray disabled, isolated TCP, duplicate accounts, zero, failure and privacy passed")
