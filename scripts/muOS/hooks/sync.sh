#!/bin/sh
# Syncs saves from a muOS hook:
#
#   sync.sh before|after <rom path>   around one game (prep.sh, done.sh)
#   sync.sh startup                    once the system has booted
#   sync.sh shutdown                   while it powers off
#
# It must never stop a game from starting or the system from powering off, so
# it always exits 0; what happened is in logs/sync.log inside grout's folder.

PHASE="$1"
ROM="$2"

HOOK_DIR="$(cd "$(dirname "$0")" && pwd)"
APP_DIR="$(dirname "$HOOK_DIR")"

case "$PHASE" in
    before | after)
        [ -n "$ROM" ] || exit 0
        set -- "$PHASE" "$ROM"
        # The player is waiting.
        LIMIT=90
        ;;
    startup)
        set -- "$PHASE"
        # Runs in the background: waits for Wi-Fi, then syncs every game.
        LIMIT=600
        ;;
    shutdown)
        set -- "$PHASE"
        # muOS stops a shutdown hook after 10 seconds anyway.
        LIMIT=10
        ;;
    *) exit 0 ;;
esac

[ -x "$APP_DIR/grout-sync" ] || exit 0
cd "$APP_DIR" || exit 0

export CFW=MUOS
export LD_LIBRARY_PATH="$APP_DIR/lib:$LD_LIBRARY_PATH"

# grout-sync bounds each request itself; this only stops a hung run.
if command -v timeout >/dev/null 2>&1; then
    timeout "$LIMIT" ./grout-sync "$@" >/dev/null 2>&1
else
    ./grout-sync "$@" >/dev/null 2>&1
fi

exit 0
