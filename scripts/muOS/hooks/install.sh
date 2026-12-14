#!/bin/sh
# Adds grout's prep/done hooks to every core in muOS's core.json, or takes
# them out again: install.sh enable|disable
#
# mux_launch.sh runs this each time grout exits, to match the Sync on Game
# Launch setting. Running it every time also puts the hooks back after a muOS
# update replaces core.json.
#
# A core that already has a prep or done step of its own is left alone. The
# first change keeps a copy of the original next to it, as
# core.json.grout-backup.

CORE_JSON="/opt/muos/share/info/manifest/core.json"
HOOK_DIR="$(cd "$(dirname "$0")" && pwd)"

[ -f "$CORE_JSON" ] || exit 0
command -v jq >/dev/null 2>&1 || exit 0

# launch.sh reads a core as .[system][group][core]; only objects at that
# depth are cores. A hook is grout's if it is this copy's, or any copy's,
# should grout have moved to the other card.
COMMON='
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

case "$1" in
	enable)
		PROGRAM="$COMMON"'
at_cores(
	(if (.prep // "") == "" or (.prep | ours($prep; "prep.sh")) then .prep = $prep else . end)
	| (if (.done // "") == "" or (.done | ours($done; "done.sh")) then .done = $done else . end)
)'
		;;
	disable)
		PROGRAM="$COMMON"'
at_cores(
	(if (.prep | ours($prep; "prep.sh")) then del(.prep) else . end)
	| (if (.done | ours($done; "done.sh")) then del(.done) else . end)
)'
		;;
	*)
		echo "usage: install.sh enable|disable" >&2
		exit 2
		;;
esac

PREP="$HOOK_DIR/prep.sh"
DONE="$HOOK_DIR/done.sh"

# Nothing to change: leave the file, and its formatting, as it is.
if jq -e --arg prep "$PREP" --arg done "$DONE" "($PROGRAM) as \$new | \$new == ." "$CORE_JSON" >/dev/null 2>&1; then
	exit 0
fi

TMP="$CORE_JSON.grout-tmp"
if ! jq --arg prep "$PREP" --arg done "$DONE" "$PROGRAM" "$CORE_JSON" >"$TMP" 2>/dev/null || [ ! -s "$TMP" ]; then
	rm -f "$TMP"
	echo "Could not update $CORE_JSON" >&2
	exit 1
fi

[ -f "$CORE_JSON.grout-backup" ] || cp "$CORE_JSON" "$CORE_JSON.grout-backup"
mv "$TMP" "$CORE_JSON"
sync
echo "Launch sync hooks: $1d"
