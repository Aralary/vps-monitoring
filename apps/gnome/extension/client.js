import Gio from 'gi://Gio';
import GLib from 'gi://GLib';

import {privateView} from './model.js';

const PIPE = Gio.SubprocessFlags.STDOUT_PIPE | Gio.SubprocessFlags.STDERR_SILENCE;
const CLIENT = '/usr/bin/vps-client';

function configPath(name) {
    return GLib.build_filenamev([GLib.get_user_config_dir(), 'vps-monitoring', name]);
}

export function resolveConfig(callback) {
    const path = configPath('servers.json');
    const file = Gio.File.new_for_path(path);
    const cancel = new Gio.Cancellable();
    // Only absence selects the demo. Let the client report permission and
    // validation failures instead of silently substituting demo data.
    file.query_info_async('standard::type', Gio.FileQueryInfoFlags.NOFOLLOW_SYMLINKS,
        GLib.PRIORITY_DEFAULT, cancel, (source, result) => {
            let demo = false;
            try {
                source.query_info_finish(result);
            } catch (e) {
                demo = e.matches(Gio.IOErrorEnum, Gio.IOErrorEnum.NOT_FOUND);
            }
            if (!cancel.is_cancelled())
                callback(demo ? ['-demo'] : ['-config', path]);
        });
    return () => cancel.cancel();
}

// Start one reader per process. Cancellation silences all outstanding callbacks
// and terminates the child even if it is blocked waiting on a remote server.
export function readClient(args, onMessage, onClosed, binary = CLIENT) {
    const child = Gio.Subprocess.new([binary, ...args], PIPE);
    const input = new Gio.DataInputStream({base_stream: child.get_stdout_pipe()});
    const cancel = new Gio.Cancellable();
    function stop() {
        if (cancel.is_cancelled())
            return;
        cancel.cancel();
        child.force_exit();
    }

    function read() {
        input.read_line_async(GLib.PRIORITY_DEFAULT, cancel, (stream, result) => {
            let message;
            try {
                const [line] = stream.read_line_finish_utf8(result);
                if (cancel.is_cancelled())
                    return;
                if (!line || line.length > 1024 * 1024)
                    throw new Error();
                message = JSON.parse(line);
            } catch {
                if (!cancel.is_cancelled()) {
                    stop();
                    onClosed();
                }
                return;
            }
            onMessage(message);
            if (!cancel.is_cancelled())
                read();
        });
    }
    read();
    return stop;
}

// Local labels are optional. Fail closed to aliases without ever logging file contents.
export function readNames(file, receive) {
    const cancel = new Gio.Cancellable();
    const limit = 1024 * 1024;
    const finish = names => {
        if (!cancel.is_cancelled())
            receive(names);
    };
    file.query_info_async('standard::type,standard::size,unix::uid,unix::mode',
        Gio.FileQueryInfoFlags.NOFOLLOW_SYMLINKS, GLib.PRIORITY_DEFAULT, cancel, (source, result) => {
            try {
                const info = source.query_info_finish(result);
                if (info.get_file_type() !== Gio.FileType.REGULAR || info.get_size() > limit ||
                    info.get_attribute_uint32('unix::uid') !== Gio.Credentials.new().get_unix_user() ||
                    (info.get_attribute_uint32('unix::mode') & 0o077) !== 0)
                    throw new Error();
                source.load_contents_async(cancel, (input, response) => {
                    let names = null;
                    try {
                        const [ok, data] = input.load_contents_finish(response);
                        if (ok && data.length <= limit && !cancel.is_cancelled())
                            names = JSON.parse(new TextDecoder('utf-8', {fatal: true}).decode(data));
                    } catch {
                        // Missing, unreadable or malformed dictionary.
                    }
                    finish(names);
                });
            } catch {
                finish(null);
            }
        });
    return () => cancel.cancel();
}

export function readOnline(args, server, receive, binary = CLIENT) {
    let stop = readClient([...args, '-online', server.id], message => {
        stop();
        // Check the private reply before reading the dictionary. PrivateList checks it
        // again on delivery in case the sample changed during the asynchronous read.
        if (args[0] === '-config' && privateView(server, message)?.aliases?.length)
            stop = readNames(Gio.File.new_for_path(configPath('accounts.json')), names => receive(message, names));
        else
            receive(message);
    }, () => receive(null), binary);
    return () => stop();
}

// An update must complete successfully before a local package can be opened.
export function runUpdate(args, receive, binary = CLIENT) {
    const child = Gio.Subprocess.new([binary, ...args], PIPE);
    const cancel = new Gio.Cancellable();
    child.communicate_utf8_async(null, cancel, (process, result) => {
        let response = null;
        try {
            const [, stdout] = process.communicate_utf8_finish(result);
            if (process.get_successful() && stdout && stdout.length <= 8192)
                response = JSON.parse(stdout);
        } catch {
            // Report only a generic failure. Never surface process output in Shell.
        }
        if (!cancel.is_cancelled())
            receive(response);
    });
    return () => {
        cancel.cancel();
        child.force_exit();
    };
}
