#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
libs="$root/apps/android/app/libs"
work=$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/vps-mobile.XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT

# gomobile needs x/mobile in the module being bound. Keep it out of the
# collector's module, and install gobind explicitly because init uses @latest.
version=v0.0.0-20261210021432-8278c22f72ca
export GOWORK=off GOBIN="$work/bin"
export PATH="$GOBIN:$PATH"
export ANDROID_NDK_HOME="$ANDROID_HOME/ndk/27.2.12479018"
mkdir -p "$libs" "$GOBIN" "$work/src"
cp -R "$root/go.mod" "$root/internal" "$root/mobile" "$work/src/"
if [[ -f "$root/go.sum" ]]; then cp "$root/go.sum" "$work/src/"; fi
cd "$work/src"
go get -tool "golang.org/x/mobile/cmd/gomobile@$version" "golang.org/x/mobile/cmd/gobind@$version"
go install golang.org/x/mobile/cmd/gomobile golang.org/x/mobile/cmd/gobind
gomobile bind -target=android -androidapi 26 -trimpath \
    -bootclasspath "$ANDROID_HOME/platforms/android-36/android.jar" \
    -ldflags="-s -w -extldflags=-Wl,-z,max-page-size=16384,-z,common-page-size=16384" \
    -o "$libs/monitor.aar" ./mobile
