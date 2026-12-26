"""Exercise the actual Linux TLS listener on loopback. Keep all test data ephemeral."""

import base64
import hashlib
import http.client
import json
import os
from pathlib import Path
import secrets
import signal
import socket
import ssl
import subprocess
import tempfile
import time


def digest(secret):
    return hashlib.sha256(secret.encode()).hexdigest()


def request(secret, path, status):
    client = http.client.HTTPSConnection("localhost", port, context=context, timeout=3)
    try:
        headers = {"Authorization": f"Bearer {secret}"} if secret else {}
        client.request("GET", path, headers=headers)
        response = client.getresponse()
        data = response.read()
        if response.status != status or response.getheader("Cache-Control") != "no-store":
            raise RuntimeError(f"Expected status {status}, received {response.status}")
        if status != 200 and data:
            raise RuntimeError("Unexpected response body")
        if data and not json.loads(data)["memory"]:
            raise RuntimeError("No memory sample")
    finally:
        client.close()


with tempfile.TemporaryDirectory() as tmp:
    root = Path(tmp)
    cert, key = root / "cert.pem", root / "key.pem"
    subprocess.run([
        "openssl", "req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:prime256v1",
        "-keyout", key, "-out", cert, "-days", "1", "-nodes", "-subj", "/CN=localhost",
        "-addext", "subjectAltName=DNS:localhost",
        "-addext", "basicConstraints=critical,CA:FALSE", "-addext", "extendedKeyUsage=serverAuth",
    ], check=True, capture_output=True, timeout=15)
    context = ssl.create_default_context(cafile=str(cert))
    with socket.socket() as sock:
        sock.bind(("localhost", 0))
        host, port = sock.getsockname()
    basic, private = secrets.token_urlsafe(32), secrets.token_urlsafe(32)
    config = root / "settings.json"
    config.write_text(json.dumps({"api": {
        "listen": f"{host}:{port}", "certificate": str(cert), "key": str(key),
        "tokens": [{"sha256": digest(basic)}, {"sha256": digest(private), "online": True}],
    }}), encoding="utf-8")
    proc = subprocess.Popen(["./bin/vps-agent", "-config", str(config)],
                            stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    try:
        for attempt in range(60):
            try:
                request(None, "/v1/metrics", 401)
                break
            except ConnectionRefusedError:
                time.sleep(0.05)
        else:
            raise RuntimeError("HTTPS failed to start")
        request(basic, "/v1/xray/online", 403)
        request(private, "/v1/xray/online", 503)
        request(secrets.token_urlsafe(32), "/v1/metrics", 401)
        settings = root / "servers.json"

        certificate = base64.b64encode(ssl.PEM_cert_to_DER_cert(cert.read_text())).decode("ascii")

        def client(secret, *args, trust=True, pin=False, hostname="localhost"):
            server = {"id": "test", "name": "Demo", "url": f"https://{hostname}:{port}", "token": secret}
            if pin:
                server["certificate_der"] = certificate
            settings.write_text(json.dumps({"servers": [server]}), encoding="utf-8")
            env = dict(os.environ)
            if trust:
                env["SSL_CERT_FILE"] = str(cert)
            else:
                env.pop("SSL_CERT_FILE", None)
            proc = subprocess.run(["./bin/vps-client", "-config", settings, *args],
                                  env=env, capture_output=True, timeout=7, check=True)
            if proc.stderr or any(v.encode() in proc.stdout for v in (secret, hostname, certificate)):
                raise RuntimeError("Client disclosed a credential or endpoint")
            return json.loads(proc.stdout)

        if client(basic, "-once", trust=False)["status"] != "tls":
            raise RuntimeError("Untrusted certificate accepted")
        if client(basic, "-once", trust=False, pin=True, hostname=host)["status"] != "tls":
            raise RuntimeError("Per-server certificate bypassed hostname verification")
        if client(secrets.token_urlsafe(32), "-once")["status"] != "auth":
            raise RuntimeError("Authentication error not detected")
        if client(basic, "-online", "test")["status"] != "forbidden":
            raise RuntimeError("Restricted list available")
        if client(private, "-online", "test")["status"] != "unavailable":
            raise RuntimeError("Unavailable list did not fail closed")
        for attempt in range(10):
            snapshot = client(basic, "-once")
            if snapshot["status"] != "stale":
                break
            time.sleep(0.1)
        if snapshot["status"] != "ok" or not snapshot["metrics"]["memory"]:
            raise RuntimeError("Failed to fetch public metrics")
        if client(basic, "-once", trust=False, pin=True)["status"] != "ok":
            raise RuntimeError("Failed to fetch metrics with a per-server certificate")
        request(basic, "/v1/metrics", 200)
        proc.send_signal(signal.SIGTERM)
        streams = proc.communicate(timeout=7)
        if proc.returncode or any(streams):
            raise RuntimeError("Unexpected output or HTTPS shutdown code")
    finally:
        if proc.poll() is None:
            proc.kill()
            proc.wait()

print("HTTPS, token isolation, no-store, account permissions and shutdown passed")
