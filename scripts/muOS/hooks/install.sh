#!/bin/sh
# Installs or removes grout's muOS hooks to match the Save Sync settings in
# grout's config.json:
#
#   Sync on Game Launch  prep and done steps on every core in core.json
#   Sync on Startup      a startup script
#   Sync on Shutdown     a shutdown script (muOS with user hooks only)
#
# mux_launch.sh runs this each time grout exits. Running it every time also
# puts the hooks back after a muOS update replaces them.
#
# The prep and done steps also stay while only Sync on Startup is on: they tell
# the startup sync which game is being played, so it leaves that save alone.

HOOK_DIR="$(cd "$(dirname "$0")" && pwd)"
APP_DIR="$(dirname "$HOOK_DIR")"
CONFIG="$APP_DIR/config.json"

command -v jq >/dev/null 2>&1 || exit 0

setting() {
    [ "$(jq -r ".$1 // false" "$CONFIG" 2>/dev/null)" = "true" ]
}

CHANGED=0

# --- Game launch: prep and done steps in core.json ---------------------------

CORE_JSON="/opt/muos/share/info/manifest/core.json"

# launch.sh reads a core as .[system][group][core]; only objects at that
# depth are cores. A hook is grout's if it is this copy's, or any copy's,
# should grout have moved to the other card.
CORE_COMMON='
def at_cores(f):
    if type == "object" then map_values(
        if type == "object" then map_values(
            if type == "object" then map_values(
                if type == "object" then f else . end
            ) else . end
        ) else . end
    ) else . end;
def ours($mine; $script):
    . == $mine or ((. // "") | (contains("Grout") and endswith("/hooks/" + $script)));
'

CORE_ENABLE="$CORE_COMMON"'
at_cores(
    (if (.prep // "") == "" or (.prep | ours($prep; "prep.sh")) then .prep = $prep else . end)
    | (if (.done // "") == "" or (.done | ours($done; "done.sh")) then .done = $done else . end)
)'

CORE_DISABLE="$CORE_COMMON"'
at_cores(
    (if (.prep | ours($prep; "prep.sh")) then del(.prep) else . end)
    | (if (.done | ours($done; "done.sh")) then del(.done) else . end)
)'

# A core that already has a prep or done step of its own is left alone. The
# first change keeps a copy of the original next to it, as
# core.json.grout-backup.
core_hooks() {
    [ -f "$CORE_JSON" ] || return 0

    PROGRAM="$1"
    PREP="$HOOK_DIR/prep.sh"
    DONE="$HOOK_DIR/done.sh"

    # Nothing to change: leave the file, and its formatting, as it is.
    if jq -e --arg prep "$PREP" --arg done "$DONE" "($PROGRAM) as \$new | \$new == ." "$CORE_JSON" >/dev/null 2>&1; then
        return 0
    fi

    TMP="$CORE_JSON.grout-tmp"
    if ! jq --arg prep "$PREP" --arg done "$DONE" "$PROGRAM" "$CORE_JSON" >"$TMP" 2>/dev/null || [ ! -s "$TMP" ]; then
        rm -f "$TMP"
        echo "Could not update $CORE_JSON" >&2
        return 1
    fi

    [ -f "$CORE_JSON.grout-backup" ] || cp "$CORE_JSON" "$CORE_JSON.grout-backup"
    mv "$TMP" "$CORE_JSON"
    CHANGED=1
}

if setting sync_on_game_launch || setting sync_on_startup; then
    core_hooks "$CORE_ENABLE" && echo "Launch hooks: on"
else
    core_hooks "$CORE_DISABLE" && echo "Launch hooks: off"
fi

# --- Startup and shutdown: user hook scripts ---------------------------------

# Both live on the card, bound under muOS's storage folder. muOS 2606 runs
# startup scripts from init/ (with Settings > Advanced > User Init Scripts on)
# and has no shutdown hook. Newer muOS runs hook/<event>/ through hook.sh, with
# the same setting, and gives a shutdown hook about 10 seconds.
STORE="/run/muos/storage"
HOOK_NAME="grout-sync.sh"

if [ -f /opt/muos/script/system/hook.sh ]; then
    STARTUP_DIR="$STORE/hook/startup"
    SHUTDOWN_DIR="$STORE/hook/shutdown"
    STALE_DIR="$STORE/init"
else
    STARTUP_DIR="$STORE/init"
    SHUTDOWN_DIR=""
    STALE_DIR=""
fi

# place_hook DIR PHASE: a script that runs sync.sh for PHASE. muOS passes its
# own arguments (the shutdown action), which grout-sync has no use for.
place_hook() {
    CONTENT=$(printf '#!/bin/sh\n# Added by Grout (Settings > Save Sync), which removes it when the setting is off.\nexec "%s/sync.sh" %s\n' "$HOOK_DIR" "$2")

    [ -f "$1/$HOOK_NAME" ] && [ "$(cat "$1/$HOOK_NAME")" = "$CONTENT" ] && return 0
    mkdir -p "$1" || return 1
    printf '%s\n' "$CONTENT" >"$1/$HOOK_NAME" || return 1
    chmod a+x "$1/$HOOK_NAME"
    CHANGED=1
}

remove_hook() {
    [ -n "$1" ] && [ -f "$1/$HOOK_NAME" ] || return 0
    rm -f "$1/$HOOK_NAME"
    CHANGED=1
}

if [ -d "$STORE" ]; then
    # A muOS update moves startup scripts from init/ to hook/startup/.
    remove_hook "$STALE_DIR"

    if setting sync_on_startup; then
        place_hook "$STARTUP_DIR" startup && echo "Startup hook: on"
    else
        remove_hook "$STARTUP_DIR" && echo "Startup hook: off"
    fi

    if [ -n "$SHUTDOWN_DIR" ] && setting sync_on_shutdown; then
        place_hook "$SHUTDOWN_DIR" shutdown && echo "Shutdown hook: on"
    else
        remove_hook "$SHUTDOWN_DIR" && echo "Shutdown hook: off"
    fi
fi

[ "$CHANGED" -eq 1 ] && sync
exit 0
