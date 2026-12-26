// Use only the bundled client's offline demo. No user config or server access.
import Gio from 'gi://Gio';
import GLib from 'gi://GLib';
import {readClient, readNames, readOnline, runUpdate} from '../extension/client.js';
import {accept, privateView} from '../extension/model.js';

const loop = new GLib.MainLoop(null, false);
const servers = new Map();
let pending = 3;
let stopMetrics;
let stopOnline;
function done() {
    stopMetrics?.();
    stopOnline?.();
    loop.quit();
}
function expect(ok) {
    if (!ok || --pending === 0)
        done();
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
    stopOnline = readOnline(['-demo'], available, (response, names) => {
        const view = privateView(available, response);
        expect(Array.isArray(view?.aliases) && names === undefined);
    }, ARGV[0]);
}, done, ARGV[0]);

// Exercise the GIO paths without calling any remote service or opening an RPM.
const [file, io] = Gio.File.new_tmp('vps-monitoring-test-XXXXXX');
try {
    io.get_output_stream().write_all(new TextEncoder().encode('{"revision":"test"}'), null);
    io.close(null);
    readNames(file, value => expect(value?.revision === 'test'));
    runUpdate(['-demo', '-online', 'alpha'], result => expect(result?.id === 'alpha'), ARGV[0]);
    loop.run();
} finally {
    file.delete(null);
}
if (pending)
    throw new Error('Demo client protocol test failed');
GLib.Source.remove(timer);
