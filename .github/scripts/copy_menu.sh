#!/usr/bin/env bash
# Copies the text of a field of NXPress on Linux with its right-click menu, on a virtual screen
# (Xvfb): the name each file gets, in Rename (#189). A screenshot with the menu open is kept as
# window-<name>-copy-menu.png.
#   copy_menu.sh <name> [program]
set -euo pipefail

name="$1"
program="${2:-./out/nxpress}"

if [ -z "${COPY_SCREEN:-}" ]; then
	# a screen and a session of its own; WebKitGTK draws in software on a screen without a GPU
	XDG_RUNTIME_DIR="$(mktemp -d)"
	export XDG_RUNTIME_DIR COPY_SCREEN=1 WEBKIT_DISABLE_DMABUF_RENDERER=1 LIBGL_ALWAYS_SOFTWARE=1 GDK_BACKEND=x11
	exec dbus-run-session -- xvfb-run -a -s "-screen 0 1600x900x24" bash "$0" "$@"
fi

work="$(mktemp -d)"
# the program ends before its folder is removed, for it writes in it until then
trap 'kill $(jobs -p) 2>/dev/null || true; wait 2>/dev/null || true; rm -rf "${work}"' EXIT

HOME="${work}" "${program}" &
window=""
for _ in $(seq 1 120); do
	window="$(xdotool search --onlyvisible --name '^NXPress' 2>/dev/null | tail -n 1 || true)"
	[ -n "${window}" ] && break
	sleep 0.5
done
if [ -z "${window}" ]; then
	echo "the window did not open" >&2
	exit 1
fi
sleep "${COPY_WAIT:-8}"
xdotool windowmove "${window}" 0 0

# Rename in the menu at the left, then the field at the top of its options: all of its text, and
# Copy, the second of the menu after Cut
xdotool mousemove 112 419 click 1
sleep 2
xdotool mousemove 980 60 click 1
sleep 0.5
xdotool key ctrl+a
sleep 0.5
xdotool click 3
sleep 1.5
import -window root "window-${name}-copy-menu.png"
xdotool key Down Down Return
sleep 1

copied="$(/usr/bin/python3 - <<'PYTHON'
import gi

gi.require_version("Gtk", "3.0")
gi.require_version("Gdk", "3.0")
from gi.repository import Gdk, Gtk

print(Gtk.Clipboard.get(Gdk.SELECTION_CLIPBOARD).wait_for_text() or "")
PYTHON
)"
echo "copied: ${copied}"
if [[ "${copied}" != *"{name}"* ]]; then
	echo "the right-click menu of a field does not copy its text" >&2
	exit 1
fi
