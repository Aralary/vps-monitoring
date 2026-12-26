import GLib from 'gi://GLib';
import {Extension} from 'resource:///org/gnome/shell/extensions/extension.js';
import * as Main from 'resource:///org/gnome/shell/ui/main.js';
import * as PanelMenu from 'resource:///org/gnome/shell/ui/panelMenu.js';

import {readClient, resolveConfig} from './client.js';
import {accept, PrivateList} from './model.js';
import {Dashboard} from './view.js';

const monotonic = () => GLib.get_monotonic_time() / 1000;

export default class VpsMonitoring extends Extension {
    enable() {
        this._settings = this.getSettings();
        this._pins = new Map(Object.entries(this._settings.get_value('pins').deepUnpack()));
        this._servers = new Map();
        this._list = new PrivateList(monotonic);
        this._button = new PanelMenu.Button(0.5, 'Мониторинг VPS');
        this._view = new Dashboard(this._button, {
            select: id => this._select(id),
            online: id => this._toggleList(id),
            refresh: () => this._reload(),
            settings: () => {
                this._list.close();
                this._showSettings = !this._showSettings;
                this._render();
            },
            pin: id => this._pin(id),
        });
        this._openSignal = this._button.menu.connect('open-state-changed', (_menu, open) => {
            this._list.close();
            this._showSettings = false;
            this._render();
            if (this._args && !this._locked())
                this._start(open);
        });
        this._sessionSignal = Main.sessionMode.connect('updated', () => {
            if (this._locked()) {
                this._stop();
                this._button.menu.close();
                this._render();
            } else if (!this._stream && !this._config) {
                this._reload();
            }
        });
        this._timer = GLib.timeout_add_seconds(GLib.PRIORITY_DEFAULT, 1, () => {
            this._check();
            return GLib.SOURCE_CONTINUE;
        });
        Main.panel.addToStatusArea(this.uuid, this._button);
        this._reload();
    }

    disable() {
        GLib.Source.remove(this._timer);
        Main.sessionMode.disconnect(this._sessionSignal);
        this._button.menu.disconnect(this._openSignal);
        this._stop();
        this._button.destroy();
        this._servers.clear();
        this._button = this._view = this._pins = this._settings = this._list = null;
    }

    _locked() {
        return Main.sessionMode.isLocked || Main.sessionMode.currentMode === 'unlock-dialog';
    }

    _stop() {
        this._list.close();
        this._stream?.();
        this._config?.();
        this._stream = this._config = this._args = null;
    }

    _reload() {
        this._stop();
        this._servers.clear();
        this._view.reset();
        this._selected = this._expanded = null;
        this._preferred = this._settings.get_string('selected');
        this._showSettings = false;
        this._error = '';
        this._render();
        if (this._locked())
            return;
        this._config = resolveConfig(args => {
            this._config = null;
            this._args = args;
            if (args[0] === '-demo' && !this._preferred)
                this._preferred = 'alpha';
            this._render();
            this._start(this._button.menu.isOpen);
        });
    }

    _start(open) {
        this._stream?.();
        this._stream = null;
        this._interval = open ? 5 : 30;
        this._lastMessage = monotonic();
        try {
            this._stream = readClient([...this._args, '-interval', this._interval + 's'],
                message => this._update(message), () => this._failed());
        } catch {
            this._failed();
        }
    }

    _failed() {
        this._stream?.();
        this._stream = null;
        this._list.close();
        this._error = 'Проверьте клиент и файл настроек';
        this._retryAt = monotonic() + 30000;
        for (const server of this._servers.values())
            server.fail('unavailable');
        this._render();
    }

    _update(message) {
        if (message?.revision !== this._revision) {
            this._revision = message?.revision;
            this._list.close();
            this._servers.clear();
            this._view.reset();
            this._selected = this._expanded = null;
        }
        const server = accept(this._servers, message);
        if (!server) {
            this._failed();
            return;
        }
        this._error = '';
        this._lastMessage = monotonic();
        server.lastTick = this._lastMessage;
        if (!this._selected || (server.id === this._preferred && server.id !== this._selected)) {
            this._list.close();
            this._selected = this._expanded = server.id;
        }
        const active = this._list.active;
        if (active?.id === server.id) {
            if (server.current?.accounts == null)
                this._list.close();
            else if (server.current.accountsAt !== active.sample)
                this._fetchList(server);
        }
        this._render();
    }

    _check() {
        if (!this._args || this._locked())
            return;
        const now = Date.now();
        const tick = monotonic();
        if (!this._stream) {
            if (tick >= this._retryAt)
                this._start(this._button.menu.isOpen);
            return;
        }
        const limit = this._interval * 1000 + 10000;
        // All servers can be in the client's one-minute retry backoff.
        if (tick - this._lastMessage > 70000) {
            this._failed();
            return;
        }
        let changed = this._list.expire(now);
        for (const server of this._servers.values()) {
            if (server.current && (tick - server.lastTick > limit || now - server.received > limit)) {
                server.fail('stale');
                changed = true;
            }
            if (server.current?.accounts != null && now - server.current.accountsAt > 30000) {
                server.current.accounts = null;
                changed = true;
            }
            if (this._list.active?.id === server.id && server.current?.accounts == null)
                this._list.close();
        }
        if (changed)
            this._render();
    }

    _select(id) {
        this._list.close();
        this._selected = this._preferred = id;
        this._expanded = this._expanded === id ? null : id;
        this._settings.set_string('selected', id);
        this._render();
    }

    _toggleList(id) {
        const server = this._servers.get(id);
        if (this._list.active)
            this._list.close();
        else if (this._expanded === id && server?.current?.accounts != null)
            this._fetchList(server);
        this._render();
    }

    _fetchList(server) {
        if (!this._args || !this._button.menu.isOpen || this._locked())
            return;
        this._showSettings = false;
        this._list.open(server, receive => readClient([...this._args, '-online', server.id],
            receive, () => receive(null)), () => this._render());
    }

    _pin(id) {
        const current = this._pins.get(this._selected) ?? ['cpu'];
        const next = current.includes(id) ? current.filter(key => key !== id) : [...current, id];
        this._pins.set(this._selected, next.slice(0, 2));
        this._settings.set_value('pins', new GLib.Variant('a{sas}', Object.fromEntries(this._pins)));
        this._render();
    }

    _render() {
        const pins = this._pins.get(this._selected) ?? ['cpu'];
        this._view.render(this._servers, this._selected, this._expanded, pins, this._list.active,
            this._showSettings, this._args?.[0] === '-demo', this._error);
    }
}
