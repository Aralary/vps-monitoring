// Pure presentation model, also used by the headless GJS tests.
export const WINDOW = 5 * 60 * 1000;
const statuses = new Map([
    ['ok', 'На связи'], ['offline', 'Нет связи'], ['auth', 'Ошибка токена'],
    ['forbidden', 'Нет доступа'], ['tls', 'Ошибка TLS'], ['stale', 'Данные устарели'],
    ['invalid', 'Ошибка ответа'], ['unavailable', 'Нет данных'],
]);

export function statusText(status) {
    return statuses.get(status) ?? 'Ошибка ответа';
}

export function text(value, limit = 80) {
    return typeof value === 'string' && value.trim() !== '' && value.length <= limit &&
        !/[\u0000-\u001f\u007f-\u009f\u202a-\u202e\u2066-\u2069]/u.test(value);
}

function amount(v) {
    return Number.isFinite(v) && v >= 0 ? v : null;
}

function percent(v) {
    return amount(v) !== null && v <= 100 ? v : null;
}

function count(v) {
    return Number.isSafeInteger(v) && v >= 0 ? v : null;
}

function stamp(v) {
    // Go emits RFC3339 with up to nine fractional digits. JS dates use ms.
    const ms = typeof v === 'string' ? Date.parse(v.replace(/(\.\d{3})\d+(?=Z$)/, '$1')) : NaN;
    return Number.isFinite(ms) ? ms : null;
}

export function format(value, unit = '', places = 1) {
    if (!Number.isFinite(value))
        return '—';
    const number = Math.abs(value) >= 1e9 ? value.toExponential(1) : Number(value.toFixed(places)).toString();
    return number.replace('.', ',') + (unit ? ' ' + unit : '');
}

export function rate(bytes) {
    return amount(bytes) === null ? '—' : format(bytes * 8 / 1e6, 'Мбит/с');
}

function extras(list, sampledAt) {
    const result = new Map();
    if (!Array.isArray(list))
        return result;
    for (const m of list) {
        if (!text(m?.id, 128) || !text(m.label, 256) || (m.unit !== '' && !text(m.unit, 64)) ||
            result.has(m.id) || !(m.value === null || Number.isFinite(m.value)))
            continue;
        const at = stamp(m.sampled_at);
        if (m.value !== null && (at === null || at > sampledAt))
            continue;
        const view = m.view === 'sparkline' || (m.view === 'bar' && m.unit === '%') ? m.view : 'number';
        result.set(m.id, {
            id: 'extra:' + m.id, label: m.label, unit: m.unit, view, at,
            value: m.unit === '%' ? percent(m.value) : m.value,
        });
    }
    return result;
}

function reading(m) {
    const at = stamp(m?.sampled_at);
    if (at === null)
        return null;
    const accountsAt = stamp(m.xray?.accounts_sampled_at);
    const used = amount(m.memory?.used_bytes);
    const total = amount(m.memory?.total_bytes);
    const memory = used !== null && total > 0 && used <= total
        ? format(used / 2 ** 30) + ' / ' + format(total / 2 ** 30, 'ГиБ')
        : '';
    return {
        at, cpu: percent(m.cpu_percent), ram: percent(m.memory?.used_percent), memory,
        rx: rate(m.network?.rx_bytes_per_sec), tx: rate(m.network?.tx_bytes_per_sec),
        network: text(m.network?.interface) ? m.network.interface : '',
        state: m.network?.state === 'down' ? 'Отключён' : '',
        tcp: count(m.xray?.established_tcp), accountsAt,
        accounts: accountsAt === null ? null : count(m.xray?.online_accounts),
        extras: extras(m.extra_metrics, at),
    };
}

// A gap separates disconnected runs. Old timestamps can recur after a failed
// read, so only a new sample may append a measured value.
class Series {
    points = [];
    last = -Infinity;
    gap = true;

    add(at, value) {
        if (value === null) {
            this.gap = true;
        } else if (at > this.last) {
            this.points.push({at, value, gap: this.gap});
            this.last = at;
            this.gap = false;
        }
    }

    prune(now) {
        while (this.points.length && this.points[0].at < now - WINDOW)
            this.points.shift();
        if (!this.points.length) {
            this.last = -Infinity;
            this.gap = true;
        }
    }
}

export class Server {
    history = new Map();
    lastSuccess = null;
    current = null;

    constructor(id) {
        this.id = id;
    }

    update(message, now) {
        this.name = message.name;
        this.revision = message.revision;
        this.received = now;
        const sample = message.status === 'ok' ? reading(message.metrics) : null;
        if (!sample) {
            this.fail(message.status === 'ok' ? 'invalid' : message.status);
            return;
        }
        this.current = sample;
        this.status = 'ok';
        this.lastSuccess = sample.at;
        const active = new Set();
        const add = (id, at, value) => {
            active.add(id);
            if (!this.history.has(id))
                this.history.set(id, new Series());
            this.history.get(id).add(at, value);
        };
        add('cpu', sample.at, sample.cpu);
        add('ram', sample.at, sample.ram);
        for (const metric of sample.extras.values()) {
            if (metric.view === 'sparkline')
                add(metric.id, metric.at, metric.value);
        }
        for (const [id, series] of this.history) {
            series.prune(now);
            if (!active.has(id)) {
                series.gap = true;
                if (!series.points.length)
                    this.history.delete(id);
            }
        }
    }

    fail(status) {
        this.status = status;
        this.current = null;
        for (const series of this.history.values())
            series.gap = true;
    }

    points(id, now) {
        const series = this.history.get(id);
        series?.prune(now);
        return series?.points ?? [];
    }

    choices() {
        const sample = this.current;
        const choices = [
            {id: 'cpu', label: 'CPU', display: format(sample?.cpu, '%', 0)},
            {id: 'ram', label: 'RAM', display: format(sample?.ram, '%', 0)},
            {id: 'accounts', label: 'Онлайн', display: format(sample?.accounts)},
            {id: 'tcp', label: 'TCP', display: format(sample?.tcp)},
        ];
        for (const m of sample?.extras.values() ?? [])
            choices.push({id: m.id, label: m.label, display: format(m.value, m.unit)});
        return choices;
    }

    panel(pins) {
        if (!this.current)
            return statusText(this.status);
        const choices = this.choices();
        const selected = pins.map(id => choices.find(choice => choice.id === id)).filter(Boolean);
        if (!selected.length || (selected.length === 1 && selected[0].id === 'cpu'))
            return choices[0].display;
        return selected.map(m => m.label + ' ' + m.display).join('   ');
    }
}

export function accept(servers, message, now = Date.now()) {
    if (!text(message?.id, 128) || !text(message.name, 128) || !text(message.revision, 64) ||
        !statuses.has(message.status))
        return null;
    const server = servers.get(message.id) ?? new Server(message.id);
    server.update(message, now);
    servers.set(server.id, server);
    return server;
}

// Keep this view outside the history. The private command may return a newer
// account sample if the agent updated between the two independent requests.
export function privateView(server, message, now = Date.now()) {
    const sample = server?.current;
    if (!sample || sample.accounts === null || message?.id !== server.id ||
        message.revision !== server.revision)
        return null;
    if (message.status !== 'ok')
        return {error: statusText(message.status)};
    const data = message.online;
    const at = stamp(data?.accounts_sampled_at);
    if (at === null || at < sample.accountsAt || now - at > 30000 ||
        count(data.online_accounts) === null || count(data.unlabeled_count) === null ||
        !Array.isArray(data.aliases) || !data.aliases.every(alias => text(alias, 256)) ||
        new Set(data.aliases).size !== data.aliases.length ||
        data.aliases.length + data.unlabeled_count !== data.online_accounts ||
        (at === sample.accountsAt && data.online_accounts !== sample.accounts))
        return null;
    return {at, aliases: data.aliases.slice(), unlabeled: data.unlabeled_count};
}

// Each request gets its own identity, even when reopening the same server.
export class PrivateList {
    active = null;

    constructor(monotonic = Date.now) {
        this._monotonic = monotonic;
    }

    close() {
        const old = this.active;
        this.active = null;
        old?.stop?.();
    }

    open(server, start, redraw) {
        this.close();
        const request = {
            id: server.id,
            sample: server.current.accountsAt,
            started: this._monotonic(),
        };
        this.active = request;
        const finish = message => {
            if (request !== this.active || request.view)
                return;
            request.view = privateView(server, message) ?? {error: 'Список недоступен'};
            if (!request.view.error) {
                const age = Math.max(0, Date.now() - request.view.at);
                request.deadline = this._monotonic() + Math.max(0, 30000 - age);
            }
            request.stop?.();
            request.stop = null;
            redraw();
        };
        try {
            request.stop = start(finish);
        } catch {
            finish(null);
        }
    }

    expire(now) {
        const request = this.active;
        if (!request || request.view?.error)
            return false;
        const tick = this._monotonic();
        const expired = request.view
            ? now - request.view.at > 30000 || tick >= request.deadline
            : tick - request.started > 6000;
        if (!expired)
            return false;
        request.view = {error: 'Список недоступен'};
        request.stop?.();
        request.stop = null;
        return true;
    }
}
