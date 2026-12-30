#!/bin/sh
# Look inside a local dev build of the Veteer app (make desktop-dev-install).
#
#   debug.sh eval '<javascript>'   run JavaScript in the app's page; `vtr` has helpers
#                                  (vtr.q, vtr.qa, vtr.click, vtr.byText, vtr.waitFor, vtr.text, vtr.sleep)
#   debug.sh logs [since]          the page's console and errors (JSON), after sequence number `since`
#   debug.sh shot [file.png]       a picture of the app's page; the app stays where it is
#
# Start a copy with VTR_BACKGROUND=1 to test without it ever taking focus or showing a window.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
sock="${XDG_CONFIG_HOME:-$HOME/.config}/veteer/desktop-$(printf '%s' "$(vtr --dir)" | shasum -a 256 | cut -c1-8).sock"
[ -S "$sock" ] || sock=$(ls -t "${XDG_CONFIG_HOME:-$HOME/.config}"/veteer/desktop-*.sock 2>/dev/null | head -1)

case "${1:-}" in
eval)
	printf '%s' "${2:?javascript}" | curl -sS --unix-socket "$sock" --data-binary @- "http://veteer/debug/eval?timeout=${3:-20}"
	echo ;;
logs)
	curl -sS --unix-socket "$sock" "http://veteer/debug/logs?since=${2:-0}"
	echo ;;
shot)
	out="${2:-/tmp/veteer.png}"
	curl -fsS --unix-socket "$sock" http://veteer/debug/shot -o "$out"
	echo "$out" ;;
*)
	sed -n '2,8p' "$0"; exit 2 ;;
esac
