import Gio from 'gi://Gio';
import GLib from 'gi://GLib';

const PIPE = Gio.SubprocessFlags.STDOUT_PIPE | Gio.SubprocessFlags.STDERR_SILENCE;

export function resolveConfig(callback) {
    const path = GLib.build_filenamev([GLib.get_user_config_dir(), 'vps-monitoring', 'servers.json']);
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
export function readClient(args, onMessage, onClosed, binary = '/usr/bin/vps-client') {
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
