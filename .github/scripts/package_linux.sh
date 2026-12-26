#!/usr/bin/env bash
set -euo pipefail

# Package explicit files only. In particular, never glob private agent settings.
mkdir -p bin/release
archive=bin/release/vps-monitoring-linux-amd64.tar.gz
tar -czf "$archive" \
    -C bin vps-agent vps-client \
    -C ../deploy/linux vps-agent.service vps-agent-podman.service README.md \
    -C ../.. configs/vps-agent.example.json configs/vps-agent.demo.json

# Check the actual archive as a user would unpack it.
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
tar -xzf "$archive" -C "$work"
(
  cd "$work"
  ./vps-agent -once > /dev/null
  ./vps-client -demo -once > /dev/null
  if command -v systemd-analyze > /dev/null; then
    sed "s|/usr/local/bin/vps-agent|$work/vps-agent|" vps-agent.service > check.service
    # Validate unit syntax on builders without a container runtime.
    sed "s|/usr/bin/podman|/usr/bin/true|g" vps-agent-podman.service > check-podman.service
    SYSTEMD_UNIT_PATH="$work:/usr/lib/systemd/system" systemd-analyze verify --man=no check.service check-podman.service
  fi
)
sha256sum "$archive"
