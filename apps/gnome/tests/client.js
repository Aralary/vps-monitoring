// Use only the bundled client's offline demo. No user config or server access.
import GLib from 'gi://GLib';
import {readClient} from '../extension/client.js';
import {accept, privateView} from '../extension/model.js';

const loop = new GLib.MainLoop(null, false);
const servers = new Map();
let passed = false;
let stopMetrics;
let stopOnline;
function done() {
    stopMetrics?.();
    stopOnline?.();
    loop.quit();
}
const timer = GLib.timeout_add_seconds(GLib.PRIORITY_DEFAULT, 10, () => {
    done();
    return GLib.SOURCE_REMOVE;
});

stopMetrics = readClient(['-demo', '-interval', '5s'], message => {
    const server = accept(servers, message);
    if (!server) {
        done();
        return;
    }
    if (servers.size < 2)
        return;
    stopMetrics();
    const available = [...servers.values()].find(s => s.current?.accounts != null);
    if (!available) {
        done();
        return;
    }
    stopOnline = readClient(['-demo', '-online', available.id], response => {
        const view = privateView(available, response);
        passed = Array.isArray(view?.aliases);
        done();
    }, done, ARGV[0]);
}, done, ARGV[0]);
loop.run();
if (!passed)
    throw new Error('Demo client protocol test failed');
GLib.Source.remove(timer);
