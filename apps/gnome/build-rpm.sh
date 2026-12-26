#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/../.."
if [[ ! -x bin/vps-client ]]; then
    echo 'Сначала соберите исполняемый bin/vps-client для Linux.' >&2
    exit 1
fi

mkdir -p .cache
topdir=$(mktemp -d "$PWD/.cache/gnome-rpm.XXXXXXXX")
trap 'rm -rf -- "$topdir"' EXIT
mkdir -p "$topdir"/{BUILD,BUILDROOT,RPMS,SOURCES,SPECS,SRPMS}
install -m 0755 bin/vps-client "$topdir/SOURCES/vps-client"
# Only package tracked extension sources. No configuration or build output.
tar -C apps/gnome -czf "$topdir/SOURCES/vps-monitoring.tar.gz" \
    README.md extension/{metadata.json,stylesheet.css,extension.js,view.js,model.js,charts.js,client.js} \
    extension/schemas/org.gnome.shell.extensions.vps-monitoring.gschema.xml \
    tests/{model.js,client.js}
rpmbuild -bb --define "_topdir $topdir" apps/gnome/vps-monitoring.spec
for package in "$topdir"/RPMS/*/gnome-shell-extension-vps-monitoring-*.rpm; do
    rpm -qpl "$package"
    install -m 0644 "$package" bin/
done
