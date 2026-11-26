#!/bin/sh
set -eu

command -v gtk4-broadwayd >/dev/null
command -v dbus-run-session >/dev/null
runtime_dir=$(mktemp -d "${TMPDIR:-/tmp}/shutdown-timer-gtk.XXXXXX")
broadway_pid=
cleanup() {
    if [ -n "$broadway_pid" ]; then
        kill "$broadway_pid" 2>/dev/null || :
        wait "$broadway_pid" 2>/dev/null || :
    fi
    rm -rf "$runtime_dir"
}
trap cleanup EXIT HUP INT TERM

# Both display and HTTP sockets stay in the disposable directory; no TCP port.
XDG_RUNTIME_DIR="$runtime_dir" gtk4-broadwayd \
    --unixsocket="$runtime_dir/http.socket" :0 >"$runtime_dir/broadway.log" 2>&1 &
broadway_pid=$!
attempt=0
while [ ! -S "$runtime_dir/broadway1.socket" ]; do
    if ! kill -0 "$broadway_pid" 2>/dev/null || [ "$attempt" -ge 50 ]; then
        cat "$runtime_dir/broadway.log" >&2
        exit 1
    fi
    attempt=$((attempt + 1))
    sleep 0.1
done

dbus-run-session -- env XDG_RUNTIME_DIR="$runtime_dir" \
    GDK_BACKEND=broadway BROADWAY_DISPLAY=:0 GTK_A11Y=none \
    TIMER_GTK_TEST=1 go test -count=1 ./internal/ui "$@"
