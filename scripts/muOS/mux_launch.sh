#!/bin/bash
# HELP: A RomM Client for your retro doo-dad. Full documentation is available at grout.romm.app.
# ICON: grout
# GRID: Grout

. /opt/muos/script/var/func.sh
echo app >/tmp/act_go

GOV_GO="/tmp/gov_go"
[ -e "$GOV_GO" ] && cat "$GOV_GO" >"$(GET_VAR "device" "cpu/governor")"

CUR_DIR="$(dirname "$0")"
GROUT_ICON_PATH="${CUR_DIR}/glyph/grout.svg"

CURRENT_THEME_FILE="/opt/muos/config/theme/active"
# If the config file doesn't exist, copy the icon to the active theme directory
# MuOS version < 202601.0
ICON_DIR=/opt/muos/share/theme/active/glyph/muxapp/
cp "${GROUT_ICON_PATH}" "${ICON_DIR}/grout.svg"

THEME=$(cat "$CURRENT_THEME_FILE")
if [ -n "$THEME" ]; then

    # Possible paths to copy the icon to, depends on one or two SD cards setup
    TARGETS=(
        "/opt/muos/browse/SD1 (mmc)/MUOS/theme/${THEME}/glyph/muxapp"
        "/opt/muos/browse/SD2 (sdcard)/MUOS/theme/${THEME}/glyph/muxapp"
    )

    for DIR in "${TARGETS[@]}"; do
        if [ -d "$DIR" ]; then
            cp "$GROUT_ICON_PATH" "$DIR/grout.svg"
            if [ $? -eq 0 ]; then
                echo "Icon copied to $DIR"
            else
                echo "Failed to copy to $DIR"
            fi
        else
            echo "Dir $DIR not found, skipping."
        fi
    done
fi

cd "$CUR_DIR" || exit 1

# Apply pending update
if [ -d "../.update" ]; then
    cp -rf ../.update/* ..
    rm -rf ../.update
fi

export CFW=MUOS
export LD_LIBRARY_PATH=$CUR_DIR/lib:$LD_LIBRARY_PATH

./grout

# Sync on Game Launch (Settings > Save Sync): add or remove grout's hooks in
# muOS's core.json to match the setting. Done on every exit, so a muOS update
# that replaces core.json gets the hooks back the next time grout is opened.
if [ -x ./hooks/install.sh ]; then
    if [ "$(jq -r '.sync_on_game_launch // false' config.json 2>/dev/null)" = "true" ]; then
        ./hooks/install.sh enable
    else
        ./hooks/install.sh disable
    fi
fi
