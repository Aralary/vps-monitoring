import Clutter from 'gi://Clutter';
import GLib from 'gi://GLib';
import Pango from 'gi://Pango';
import St from 'gi://St';
import * as PopupMenu from 'resource:///org/gnome/shell/ui/popupMenu.js';

import {bar, chart, pulse} from './charts.js';
import {format, statusText} from './model.js';

const center = Clutter.ActorAlign.CENTER;
const ALIASES_PER_PAGE = 10;

function box(style, vertical = false) {
    return new St.BoxLayout({
        style_class: style,
        orientation: vertical ? Clutter.Orientation.VERTICAL : Clutter.Orientation.HORIZONTAL,
        x_expand: true,
    });
}

function label(value, style = '', expand = false) {
    const actor = new St.Label({text: value, style_class: style, y_align: center, x_expand: expand});
    actor.clutter_text.ellipsize = Pango.EllipsizeMode.END;
    return actor;
}

function wrapped(value, style = '') {
    const actor = label(value, style, true);
    actor.clutter_text.ellipsize = Pango.EllipsizeMode.NONE;
    actor.clutter_text.line_wrap = true;
    actor.clutter_text.line_wrap_mode = Pango.WrapMode.WORD_CHAR;
    return actor;
}

function clock(ms) {
    if (!ms)
        return '—';
    const local = GLib.DateTime.new_from_unix_local(Math.floor(ms / 1000));
    return local.format(Date.now() - ms > 86400000 ? '%d.%m %H:%M' : '%H:%M:%S');
}

function action(child, title, style, onClick) {
    const button = new St.Button({
        child, accessible_name: title, style_class: style,
        can_focus: true, track_hover: true, reactive: true,
    });
    button.connect('clicked', onClick);
    return button;
}

function icon(name) {
    return new St.Icon({icon_name: name + '-symbolic', style_class: 'vps-icon', y_align: center});
}

function add(parent, ...children) {
    for (const child of children)
        parent.add_child(child);
    return parent;
}

function valueChart(server, id) {
    const body = box('vps-measure', true);
    const value = label('—', 'vps-value', true);
    const note = label(id === 'cpu' ? '5 мин' : '', 'vps-caption');
    const plot = chart(server, id);
    add(body, label(id.toUpperCase(), 'vps-muted'), add(box('vps-line'), value, note), plot);
    return {body, value, note, plot};
}

class Card {
    _listPage = 0;

    constructor(server, actions) {
        this.actor = box('vps-card', true);
        this.dot = label('●');
        this.title = label('', 'vps-server', true);
        this.status = label('');
        this.shortCPU = label('', 'vps-mint');
        this.shortRAM = label('', 'vps-iris');
        this.shortOnline = label('');
        this.summary = add(box('vps-summary'), this.shortCPU, this.shortRAM, this.shortOnline);
        this.summary.x_expand = false;
        this.chevron = icon('pan-up');
        this.header = action(add(box('vps-head'), this.dot, add(box('', true), this.title, this.status),
            this.summary, this.chevron), server.name, 'vps-switch', () => actions.select(server.id));

        this.cpu = valueChart(server, 'cpu');
        this.ram = valueChart(server, 'ram');
        this.rx = label('', 'vps-rate', true);
        this.tx = label('', 'vps-rate', true);
        this.iface = label('', 'vps-caption');
        this.extras = box('vps-extras', true);
        this.tcp = label('', 'vps-muted', true);
        this.count = label('', 'vps-mint', true);
        this.arrow = icon('go-next');
        this.online = action(add(box('vps-line'), this.count, this.arrow), 'Кто онлайн',
            'vps-online', () => actions.online(server.id));
        this.list = box('vps-list', true);
        const traffic = add(box('vps-traffic'),
            label('↓', 'vps-down'), this.rx, this.iface, label('↑', 'vps-iris'), this.tx);
        const xray = add(box('vps-xray'), label('Xray', 'vps-name'), this.tcp, this.online);
        this.details = add(box('vps-details', true),
            add(box('vps-plots'), this.cpu.body, new St.Widget({style_class: 'vps-rule'}), this.ram.body),
            traffic, this.extras, xray, this.list);
        add(this.actor, this.header, this.details);
    }

    update(server, expanded, request) {
        const sample = server.current;
        this.title.text = server.name;
        this.header.accessible_name = server.name + ' · ' + statusText(server.status);
        this.dot.style_class = sample ? 'vps-mint' : 'vps-error';
        this.status.style_class = sample ? 'vps-status vps-mint' : 'vps-status vps-error';
        this.status.text = statusText(server.status);
        this.status.visible = expanded || !sample;
        this.summary.visible = !expanded && !!sample;
        this.shortCPU.text = 'CPU ' + format(sample?.cpu, '%', 0);
        this.shortRAM.text = 'RAM ' + format(sample?.ram, '%', 0);
        this.shortOnline.text = format(sample?.accounts) + ' онлайн';
        this.chevron.icon_name = expanded ? 'pan-up-symbolic' : 'pan-down-symbolic';
        this.details.visible = expanded;
        this.showList(expanded ? request : null);
        if (!expanded)
            return;

        this.cpu.value.text = format(sample?.cpu, '%', 0);
        this.ram.value.text = format(sample?.ram, '%', 0);
        this.ram.note.text = sample?.memory ?? '';
        this.cpu.plot.queue_repaint();
        this.ram.plot.queue_repaint();
        this.rx.text = sample?.rx ?? '—';
        this.tx.text = sample?.tx ?? '—';
        this.iface.text = sample?.state || sample?.network || '';
        this.tcp.text = format(sample?.tcp, 'TCP');
        const available = sample?.accounts != null;
        this.count.text = format(sample?.accounts) + ' онлайн';
        this.online.accessible_name = 'Кто онлайн · ' + this.count.text;
        this.online.reactive = available;
        this.online.can_focus = available;
        this.online.opacity = available ? 255 : 140;
        this.arrow.icon_name = request ? 'pan-up-symbolic' : 'go-next-symbolic';
        // A new sample owns a new map. Other cards can update independently.
        const extras = sample?.extras ?? null;
        if (this._shownExtras === extras)
            return;
        this._shownExtras = extras;
        this.extras.destroy_all_children();
        this.extras.visible = !!extras?.size;
        for (const m of extras?.values() ?? []) {
            const row = add(box('vps-line'), label(m.label, 'vps-muted', true), label(format(m.value, m.unit)));
            this.extras.add_child(row);
            if (m.view === 'bar')
                this.extras.add_child(bar(m.value));
            if (m.view === 'sparkline')
                this.extras.add_child(chart(server, m.id));
        }
    }

    showList(request) {
        const content = request?.view ?? request;
        if (content === this._listContent)
            return;
        this._listContent = content;
        this.list.destroy_all_children();
        this.list.visible = !!request;
        if (!request || request.view?.error)
            this._listPage = 0;
        if (!request)
            return;
        const view = request.view;
        add(this.list, add(box('vps-line'), label('Кто онлайн', 'vps-name', true),
            label(view?.at ? clock(view.at) : '', 'vps-caption')));
        if (!view || view.error) {
            add(this.list, label(view?.error ?? 'Загрузка…', view ? 'vps-error' : 'vps-muted'));
            return;
        }
        if (!view.aliases.length && !view.unlabeled)
            add(this.list, label('Никого нет', 'vps-muted'));
        this.showAliases(view);
        if (view.unlabeled)
            add(this.list, label('Без подписи · ' + view.unlabeled, 'vps-muted'));
    }

    showAliases(view) {
        const pages = Math.ceil(view.aliases.length / ALIASES_PER_PAGE);
        const rows = box('vps-list', true);
        const draw = page => {
            if (this._listContent !== view)
                return;
            this._listPage = page;
            rows.destroy_all_children();
            const start = page * ALIASES_PER_PAGE;
            for (const name of view.aliases.slice(start, start + ALIASES_PER_PAGE))
                add(rows, add(box('vps-line'), label('●', 'vps-mint'), wrapped(name)));
        };
        if (pages <= 1) {
            draw(0);
        } else {
            const index = label('', 'vps-muted', true);
            const previous = action(icon('go-previous'), 'Предыдущая страница', 'vps-action',
                () => turn(this._listPage - 1));
            const next = action(icon('go-next'), 'Следующая страница', 'vps-action',
                () => turn(this._listPage + 1));
            const turn = page => {
                if (this._listContent !== view || page < 0 || page >= pages)
                    return;
                draw(page);
                index.text = `Страница ${page + 1} из ${pages}`;
                previous.reactive = previous.can_focus = page > 0;
                next.reactive = next.can_focus = page + 1 < pages;
                previous.opacity = previous.reactive ? 255 : 100;
                next.opacity = next.reactive ? 255 : 100;
            };
            add(this.list, add(box('vps-line'), index, previous, next));
            turn(Math.min(this._listPage, pages - 1));
        }
        if (pages)
            this.list.add_child(rows);
    }
}

export class Dashboard {
    cards = new Map();

    constructor(button, actions) {
        this.actions = actions;
        this.indicator = label('VPS', 'vps-indicator');
        add(button, add(box('vps-panel'), pulse(), this.indicator));
        const item = new PopupMenu.PopupBaseMenuItem({
            reactive: false, can_focus: false, style_class: 'vps-content',
        });
        button.menu.actor.add_style_class_name('vps-menu');
        button.menu.addMenuItem(item);

        this.demo = label('Демо', 'vps-demo');
        this.gear = action(icon('emblem-system'), 'Настройки и обновления', 'vps-action',
            () => actions.settings());
        const head = add(box('vps-top'), label('Мои серверы', 'vps-title', true), this.demo, this.gear);
        this.version = label('', 'vps-name', true);
        this.updateTitle = label('');
        this.updateButton = action(this.updateTitle, 'Проверить обновления', 'vps-update-button',
            () => actions.update());
        this.updateNote = wrapped('', 'vps-muted');
        this.software = add(box('vps-software', true),
            add(box('vps-line'), this.version, this.updateButton), this.updateNote);
        this.preferences = box('vps-settings', true);
        this.body = box('vps-body', true);
        const scroll = new St.ScrollView({style_class: 'vps-scroll', x_expand: true, overlay_scrollbars: true});
        scroll.set_policy(St.PolicyType.NEVER, St.PolicyType.AUTOMATIC);
        scroll.set_child(add(box('vps-stack', true), this.software, this.preferences, this.body));
        this.note = label('', 'vps-muted', true);
        const footer = add(box('vps-footer'), this.note,
            action(icon('view-refresh'), 'Перечитать настройки и обновить метрики', 'vps-action', () => actions.refresh()));
        add(item, add(box('vps-root', true), head, scroll, footer));
    }

    reset() {
        this.body.destroy_all_children();
        this.cards.clear();
        this._settingsKey = null;
        this.preferences.destroy_all_children();
    }

    showSoftware(update) {
        const {status, version, latest, path} = update;
        const pending = status === 'checking' || status === 'downloading';
        this.version.text = 'Версия ' + version;
        this.updateTitle.text = this.updateButton.accessible_name = ({
            checking: 'Проверяем…',
            available: 'Скачать RPM ' + latest,
            downloading: 'Скачиваем…',
        })[status] ?? 'Проверить обновления';
        this.updateButton.reactive = this.updateButton.can_focus = !pending;
        this.updateButton.opacity = pending ? 160 : 255;
        this.updateNote.style_class = status === 'error' ? 'vps-error' : 'vps-muted';
        this.updateNote.text = path
            ? 'После установки выйдите из сеанса GNOME и войдите снова. Команда для ручной установки\n' +
                'sudo dnf install ' + GLib.shell_quote(path)
            : ({
                current: 'Установлена актуальная версия',
                available: 'Доступна версия ' + latest + '. После скачивания откроется установщик.',
                error: 'Не удалось получить или проверить обновление. Попробуйте ещё раз.',
            })[status] ?? '';
        this.updateNote.visible = !!this.updateNote.text;
    }

    render(servers, selected, expanded, pins, request, settings, demo, error, software) {
        const server = servers.get(selected);
        this.demo.visible = demo;
        this.indicator.text = (demo ? 'Демо · ' : '') +
            (server ? server.name + '  ' + server.panel(pins) : error ? 'VPS · Ошибка' : 'VPS…');
        this.note.text = error || (server
            ? (server.current ? 'Обновлено в ' : 'Последний замер · ') + clock(server.lastSuccess)
            : 'Получаем данные…');
        for (const entry of servers.values()) {
            if (!this.cards.has(entry.id)) {
                const card = new Card(entry, this.actions);
                this.cards.set(entry.id, card);
                this.body.add_child(card.actor);
            }
            this.cards.get(entry.id).update(entry, entry.id === expanded, entry.id === request?.id ? request : null);
        }
        this.software.visible = settings;
        if (settings)
            this.showSoftware(software);
        this.preferences.visible = settings && !!server;
        if (!this.preferences.visible)
            return;

        const choices = server.choices();
        // Keep pins removable while their modules are offline.
        for (const id of pins) {
            if (!choices.some(choice => choice.id === id))
                choices.push({id, label: id.replace(/^extra:/, '') + ' · недоступно'});
        }
        const key = JSON.stringify([selected, pins, choices.map(m => [m.id, m.label])]);
        if (key === this._settingsKey)
            return;
        this._settingsKey = key;
        this.preferences.destroy_all_children();
        this.preferences.add_child(label('На панели · до двух в порядке выбора', 'vps-muted'));
        for (const choice of choices) {
            const order = pins.indexOf(choice.id);
            const row = add(box('vps-line'), label(choice.label, '', true),
                label(order < 0 ? '+' : '✓  ' + (order + 1), 'vps-mint'));
            const button = action(row, choice.label, 'vps-switch', () => this.actions.pin(choice.id));
            if (order < 0 && pins.length >= 2) {
                button.reactive = false;
                button.can_focus = false;
                button.opacity = 130;
            }
            this.preferences.add_child(button);
        }
    }
}
