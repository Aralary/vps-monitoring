%global uuid vps-monitoring@aralary.github.io
%global extdir %{_datadir}/gnome-shell/extensions/%{uuid}
# The Go client is supplied as a prebuilt native executable.
%global debug_package %{nil}

Name:           gnome-shell-extension-vps-monitoring
Version:        1.0.0
Release:        1%{?dist}
Summary:        Personal VPS monitor for GNOME Shell
License:        LicenseRef-VPS-Monitoring
URL:            https://github.com/Aralary/vps-monitoring
Source0:        vps-monitoring.tar.gz
Source1:        vps-client

BuildRequires:  gjs
BuildRequires:  glib2
BuildRequires:  nodejs
Requires:       gnome-shell >= 49
Requires:       gnome-shell < 52

%description
Russian-language GNOME Shell extension for viewing VPS metrics and Xray
account statistics. Includes the native vps-client executable.

%prep
%setup -q -c

%build
glib-compile-schemas --strict extension/schemas

%install
install -Dpm0755 %{SOURCE1} %{buildroot}%{_bindir}/vps-client
install -d %{buildroot}%{extdir}/schemas
install -pm0644 extension/*.js extension/metadata.json extension/stylesheet.css %{buildroot}%{extdir}/
install -pm0644 extension/schemas/* %{buildroot}%{extdir}/schemas/

%check
for file in extension/*.js tests/*.js; do
    node --input-type=module --check < "$file"
done
node -e 'JSON.parse(require("fs").readFileSync("extension/metadata.json", "utf8"))'
gjs -m tests/model.js
gjs -m tests/client.js %{buildroot}%{_bindir}/vps-client

%files
%doc README.md
%{_bindir}/vps-client
%{extdir}/
