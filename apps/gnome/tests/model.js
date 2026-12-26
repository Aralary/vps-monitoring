import {accept, ClientUpdate, format, PrivateList, privateView, rate, WINDOW} from '../extension/model.js';

function check(condition, message) {
    if (!condition)
        throw new Error(message);
}

const now = Date.now();
const iso = ms => new Date(ms).toISOString();
function sample(id, at) {
    return {
        id, name: 'Тест', status: 'ok', revision: 'original',
        metrics: {
            sampled_at: iso(at),
            cpu_percent: 0,
            memory: {used_percent: 58, used_bytes: 2 ** 30, total_bytes: 2 ** 32},
            network: {rx_bytes_per_sec: 2300000, tx_bytes_per_sec: null},
            xray: {online_accounts: 2, accounts_sampled_at: iso(at), established_tcp: 0},
            extra_metrics: [
                {id: 'demo.t', label: 'Датчик', view: 'sparkline', value: -3, unit: '°C', sampled_at: iso(at)},
                {id: 'disk', label: 'Диск', view: 'bar', value: 0, unit: '%', sampled_at: iso(at)},
                {id: 'new', label: 'Прочее', view: 'future', value: null, unit: 'шт', sampled_at: null},
                {id: 'bad', label: 'Ошибка', value: 'secret'},
                null,
            ],
        },
    };
}

const servers = new Map();
const first = accept(servers, sample('first', now), now);
const second = accept(servers, sample('second', now), now);
const precise = sample('precision', now);
precise.metrics.sampled_at = iso(now).replace('Z', '123456Z');
check(accept(new Map(), precise, now).lastSuccess === now, 'nanosecond RFC3339 timestamps');
check(first && second && first !== second && servers.size === 2, 'independent servers');
check(first.current.memory === '1 / 4 ГиБ' && first.current.rx === '18,4 Мбит/с', 'units');
check(first.current.tx === '—' && rate(-1) === '—' && format(0) === '0', 'missing values');
check(first.panel(['cpu']) === '0 %', 'compact CPU');
check(first.panel(['extra:disk', 'tcp']) === 'Диск 0 %   TCP 0', 'custom ordering');
check(first.current.extras.size === 3 && first.current.extras.get('new').view === 'number', 'unknown metrics');

accept(servers, sample('first', now), now);
check(first.points('cpu', now).length === 1 && first.points('extra:demo.t', now).length === 1, 'deduplication');
for (const status of ['offline', 'auth', 'forbidden', 'tls', 'stale', 'invalid', 'unavailable']) {
    accept(servers, {id: 'first', name: 'Тест', status, revision: 'original', metrics: null}, now);
    check(first.current === null && first.status === status && first.lastSuccess === now, 'last success');
    check(second.current.accounts === 2, 'unrelated server overwritten');
}
check(accept(servers, {id: 'bad', status: 'ok'}) === null, 'invalid envelope');
const later = sample('first', now + 5000);
later.metrics.extra_metrics[0].label = 'Новое имя';
accept(servers, later, now + 5000);
const points = first.points('extra:demo.t', now + 5000);
check(points.length === 2 && points[1].gap && points[1].value === -3, 'gap and stable ID');
later.metrics.extra_metrics = [];
accept(servers, later, now + 5000);
check(first.panel(['extra:demo.t']) === '0 %', 'hidden module fallback');
check(first.points('cpu', now + WINDOW + 5001).length === 0, 'history expires');

const response = {
    id: 'second', status: 'ok', revision: 'original',
    online: {online_accounts: 2, accounts_sampled_at: iso(now), aliases: ['Луна'], unlabeled_count: 1},
};
check(privateView(second, response, now)?.unlabeled === 1, 'unlabeled accounts');
check(!privateView(second, {...response, revision: 'different'}, now), 'replaced configuration');
const future = sample('future', now);
future.metrics.extra_metrics[0].sampled_at = iso(now + 3600000);
const isolated = accept(servers, future, now);
accept(servers, sample('future', now + 1000), now + 1000);
check(isolated.points('extra:demo.t', now + 1000)[0].at === now + 1000, 'future time blocked history');
check(!privateView(first, response, now), 'cross-server result');
check(!privateView(second, response, now + 30001), 'stale answer');
check(!privateView(second, {...response, online: {...response.online, aliases: []}}, now), 'wrong total');
check(!privateView(second, {...response, online: {...response.online, accounts_sampled_at: iso(now - 1)}}, now), 'old sample');
const denied = privateView(second, {...response, status: 'forbidden'}, now);
check(denied.error && !denied.aliases, 'forbidden must omit aliases');

let stopped = 0;
const replies = [];
const start = callback => {
    replies.push(callback);
    return () => stopped++;
};
let elapsed = 0;
const list = new PrivateList(() => elapsed);
list.open(second, start, () => {});
list.close();
check(!list.active && stopped === 1, 'close must stop the process');
list.open(second, start, () => {});
replies[0](response);
check(!list.active.view, 'late response after reopening');
replies[1](response);
check(list.active.view.aliases[0] === 'Луна' && stopped === 2, 'read one private reply');
check(list.expire(now + 30001) && !list.active.view.aliases, 'clear expired results');
list.open(second, start, () => {});
elapsed += 7000;
check(list.expire(Date.now() - 3600000) && stopped === 3, 'request timeout');
replies[2](response);
check(!list.active.view.aliases, 'late response after timeout');
list.close();
list.open(second, start, () => {});
replies[3](response);
elapsed += 31000;
check(list.expire(now - 3600000) && !list.active.view.aliases, 'wall clock rollback');
list.close();
check(!JSON.stringify(second).includes('Луна'), 'private data entered ordinary state');

const revision = 'a'.repeat(32);
const email = 'reader@example.invalid';
const names = {revision, servers: {second: {'Луна': email}}};
const local = accept(new Map(), {...sample('second', now), revision}, now);
const named = {...response, revision};
const displayed = dictionary => privateView(local, named, now, dictionary)?.aliases[0];
check(displayed(names) === email && displayed(null) === 'Луна', 'private name or alias fallback');
check(displayed({...names, revision: 'b'.repeat(32)}) === 'Луна', 'changed profile');
check(displayed({revision, servers: {first: names.servers.second}}) === 'Луна', 'other server');
check(displayed({revision, servers: {second: Object.create(names.servers.second)}}) === 'Луна', 'inherited name');
for (const unsafe of ['', ' leading', 'new\nline', 'hidden\u200dname', 'ab\u202ecd', 'x'.repeat(257)])
    check(displayed({revision, servers: {second: {'Луна': unsafe}}}) === 'Луна', 'unsafe name');
const collision = {...named, online: {...named.online, aliases: ['Луна', email], unlabeled_count: 0}};
check(privateView(local, collision, now, names).aliases[0] === 'Луна', 'ambiguous names');
check(privateView({...local, revision: 'demo'}, {...named, revision: 'demo'}, now,
    {...names, revision: 'demo'}).aliases[0] === 'Луна', 'demo must never use local names');
list.open(local, start, () => {});
list.close();
replies[4](named, names);
check(!list.active && !JSON.stringify([local, named]).includes(email), 'late or retained local name');

const version = '1.0.1';
const latest = '1.0.10';
const updates = new ClientUpdate(version, '/cache');
const available = {status: 'available', version, latest};
const path = '/cache/vps-monitoring/updates/' + latest + '/gnome-shell-extension-vps-monitoring.x86_64.rpm';
check(updates.begin().join() === '-check-update' && !updates.begin(), 'single manual check');
check(!updates.finish({status: 'current', version}) && updates.status === 'current', 'current version');
for (const invalid of [null, {status: 'downloaded', path}, {...available, version: '1.1.0'},
    ...[version, '0.9.9', '1.0.1000', 'v1.1.0', '1.0.11/x', '1.1.0\n', '-demo', 2]
        .map(v => ({...available, latest: v}))]) {
    updates.begin();
    check(!updates.finish(invalid) && updates.status === 'error', 'invalid check result');
}
for (const badPath of ['https://example.invalid/file.rpm', path + '.sh', 'file.rpm', '/tmp/other.rpm', path]) {
    check(updates.begin().join() === '-check-update' && !updates.finish(available), 'check must not install');
    check(updates.begin().join() === '-download-update,' + latest && !updates.begin(), 'explicit download');
    check(updates.finish({status: 'downloaded', path: badPath, version, latest}) === (badPath === path ? path : null),
        'restrict packages to verified target');
}
check(updates.status === 'downloaded' && !updates.finish({status: 'downloaded', path}), 'no duplicate launch');
