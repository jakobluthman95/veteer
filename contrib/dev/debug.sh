#!/bin/sh
# Look inside a local dev build of the Dogumentor app (make desktop-dev-install).
#
#   debug.sh eval '<javascript>'   run JavaScript in the app's page; `dgm` has helpers
#                                  (dgm.q, dgm.qa, dgm.click, dgm.byText, dgm.waitFor, dgm.text, dgm.sleep)
#   debug.sh logs [since]          the page's console and errors (JSON), after sequence number `since`
#   debug.sh shot [file.png]       a picture of the app's page; the app stays where it is
#
# Start a copy with DGM_BACKGROUND=1 to test without it ever taking focus or showing a window.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
sock="${XDG_CONFIG_HOME:-$HOME/.config}/dogumentor/desktop-$(printf '%s' "$(dgm --dir)" | shasum -a 256 | cut -c1-8).sock"
[ -S "$sock" ] || sock=$(ls -t "${XDG_CONFIG_HOME:-$HOME/.config}"/dogumentor/desktop-*.sock 2>/dev/null | head -1)

case "${1:-}" in
eval)
	printf '%s' "${2:?javascript}" | curl -sS --unix-socket "$sock" --data-binary @- "http://dogumentor/debug/eval?timeout=${3:-20}"
	echo ;;
logs)
	curl -sS --unix-socket "$sock" "http://dogumentor/debug/logs?since=${2:-0}"
	echo ;;
shot)
	out="${2:-/tmp/dogumentor.png}"
	curl -fsS --unix-socket "$sock" http://dogumentor/debug/shot -o "$out"
	echo "$out" ;;
*)
	sed -n '2,8p' "$0"; exit 2 ;;
esac
