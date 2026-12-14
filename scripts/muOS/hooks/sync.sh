#!/bin/sh
# Syncs one game's saves around a launch: sync.sh before|after <rom path>.
#
# Called by prep.sh and done.sh, which muOS runs from core.json. It must never
# stop a game from starting, so it always exits 0; what happened is in
# logs/sync.log inside grout's folder.

PHASE="$1"
ROM="$2"

HOOK_DIR="$(cd "$(dirname "$0")" && pwd)"
APP_DIR="$(dirname "$HOOK_DIR")"

[ -n "$ROM" ] || exit 0
[ -x "$APP_DIR/grout-sync" ] || exit 0
cd "$APP_DIR" || exit 0

export CFW=MUOS
export LD_LIBRARY_PATH="$APP_DIR/lib:$LD_LIBRARY_PATH"

# grout-sync bounds each request itself; this only stops a hung run from
# holding the game forever.
if command -v timeout >/dev/null 2>&1; then
	timeout 90 ./grout-sync "$PHASE" "$ROM" >/dev/null 2>&1
else
	./grout-sync "$PHASE" "$ROM" >/dev/null 2>&1
fi

exit 0
