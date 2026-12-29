#!/usr/bin/env bash
# Drags two files over the window of NXPress on Linux and drops them on its menu, on a virtual
# screen (Xvfb): the layer of a drop must show, and the files must be in the list, wherever they
# are dropped (#189). Screenshots are kept as window-<name>-drop-over.png and
# window-<name>-drop-end.png.
#   drop_files.sh <name> [program]
set -euo pipefail

name="$1"
program="${2:-./out/nxpress}"

if [ -z "${DROP_SCREEN:-}" ]; then
	# a screen and a session of its own; WebKitGTK draws in software on a screen without a GPU
	XDG_RUNTIME_DIR="$(mktemp -d)"
	export XDG_RUNTIME_DIR DROP_SCREEN=1 WEBKIT_DISABLE_DMABUF_RENDERER=1 LIBGL_ALWAYS_SOFTWARE=1 GDK_BACKEND=x11
	exec dbus-run-session -- xvfb-run -a -s "-screen 0 1600x900x24" bash "$0" "$@"
fi

work="$(mktemp -d)"
# the program ends before its folder is removed, for it writes in it until then
trap 'kill $(jobs -p) 2>/dev/null || true; wait 2>/dev/null || true; rm -rf "${work}"' EXIT
mkdir -p "${work}/home" "${work}/games of ñ"
head -c 300000 /dev/urandom > "${work}/games of ñ/one [v0].nsp"
head -c 400000 /dev/urandom > "${work}/two.xci"

HOME="${work}/home" "${program}" &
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
sleep "${DROP_WAIT:-8}"
xdotool windowmove "${window}" 0 0

# another window to drag the files from, at the right of NXPress
/usr/bin/python3 - "${work}/games of ñ/one [v0].nsp" "${work}/two.xci" <<'PYTHON' &
import pathlib
import sys

import gi

gi.require_version("Gtk", "3.0")
from gi.repository import Gdk, Gtk

window = Gtk.Window(title="files")
window.set_default_size(160, 120)
area = Gtk.EventBox()
window.add(area)
area.drag_source_set(Gdk.ModifierType.BUTTON1_MASK, [], Gdk.DragAction.COPY)
area.drag_source_add_uri_targets()
uris = [pathlib.Path(path).as_uri() for path in sys.argv[1:]]
area.connect("drag-data-get", lambda _area, _context, data, _info, _time: data.set_uris(uris))
window.show_all()
window.move(1420, 20)
Gtk.main()
PYTHON
sleep 2

# the part of the window with the list, away from the menu and its tips
shot() { import -window root -crop 580x420+240+190 +repage "${work}/$1.png"; }
changed() { compare -metric AE -fuzz 10% "${work}/before.png" "${work}/$1.png" null: 2>&1 | awk '{ print int($1) }' || true; }
move() { xdotool mousemove "$1" "$2"; sleep 0.1; }

shot before
move 1500 80
xdotool mousedown 1
for step in 5 15 30 45; do move $((1500 - step)) $((80 + step)); done
for step in 1 2 3 4 5 6 7 8 9 10; do move $((1450 - 134 * step)) $((130 + 39 * step)); done
move 112 522
sleep 1
shot over
import -window root "window-${name}-drop-over.png"
xdotool mouseup 1
sleep 2
shot end
import -window root "window-${name}-drop-end.png"

over="$(changed over)"
end="$(changed end)"
echo "changed with the files over the window: ${over} pixels; once dropped: ${end}"
if [ "${over}" -lt 2000 ]; then
	echo "the window tells nothing of the files dragged over it" >&2
	exit 1
fi
if [ "${end}" -lt 2000 ]; then
	echo "the files dropped are not in the list" >&2
	exit 1
fi
