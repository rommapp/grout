package spruce

import (
	"testing"
	"testing/fstest"

	"github.com/rommapp/grout/core/firmware/host"
)

var raVars = map[string]string{"card": "/mnt/SDCARD"}

func TestRetroArchConfigPerPlatform(t *testing.T) {
	live := fstest.MapFS{
		"mnt/SDCARD/Saves/ra-configs/retroarch-A30.cfg":   {},
		"mnt/SDCARD/Saves/ra-configs/retroarch-Brick.cfg": {},
	}
	for _, tc := range []struct {
		name, platform, parent, want string
	}{
		{"own file", "A30", "", "/mnt/SDCARD/Saves/ra-configs/retroarch-A30.cfg"},
		{"parent when own is missing", "BrickOakMOSS", "Brick", "/mnt/SDCARD/Saves/ra-configs/retroarch-Brick.cfg"},
		{"own name when neither exists", "Flip", "", "/mnt/SDCARD/Saves/ra-configs/retroarch-Flip.cfg"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := &host.Fake{Files: live, Env: map[string]string{"PLATFORM": tc.platform, "PLATFORM_PARENT": tc.parent}}
			got, err := RetroArchConfig(h, raVars)
			if err != nil || got != tc.want {
				t.Fatalf("%q %v, want %q", got, err, tc.want)
			}
		})
	}
}

func TestRetroArchConfigNeedsPlatform(t *testing.T) {
	if _, err := RetroArchConfig(&host.Fake{Files: fstest.MapFS{}}, raVars); err == nil {
		t.Fatal("no error without PLATFORM")
	}
}

func cheevosConfig(mode, proxy string) *host.Fake {
	json := `{"menuOptions": {"RetroAchievements Settings": {"modeToggle": {"selected": "` + mode + `"}, "enableOfflineProxy": {"selected": "` + proxy + `"}}}}`
	return &host.Fake{Files: fstest.MapFS{"mnt/SDCARD/Saves/spruce/spruce-config.json": {Data: []byte(json)}}}
}

func TestHardcoreFromSpruceConfig(t *testing.T) {
	for _, tc := range []struct {
		mode, proxy       string
		hardcore, decided bool
	}{
		{"Hardcore", "False", true, true},
		{"Hardcore", "True", false, true},
		{"Casual", "False", false, true},
		{"Softcore", "False", false, true},
		{"Disabled", "False", false, true},
		{"Manual", "False", false, false},
		{"Something", "False", false, false},
	} {
		t.Run(tc.mode+"/"+tc.proxy, func(t *testing.T) {
			hardcore, decided, err := Hardcore(cheevosConfig(tc.mode, tc.proxy), raVars, "pcsx_rearmed", "/mnt/SDCARD/Roms/PS/a.cue")
			if err != nil || hardcore != tc.hardcore || decided != tc.decided {
				t.Fatalf("%v %v %v", hardcore, decided, err)
			}
		})
	}
}

func TestHardcoreWithoutSpruceConfigIsUndecided(t *testing.T) {
	_, decided, err := Hardcore(&host.Fake{Files: fstest.MapFS{}}, raVars, "pcsx_rearmed", "/mnt/SDCARD/Roms/PS/a.cue")
	if err != nil || decided {
		t.Fatalf("%v %v", decided, err)
	}
}

func TestHardcoreMalformedSpruceConfig(t *testing.T) {
	h := &host.Fake{Files: fstest.MapFS{"mnt/SDCARD/Saves/spruce/spruce-config.json": {Data: []byte("{")}}}
	if _, _, err := Hardcore(h, raVars, "pcsx_rearmed", "/mnt/SDCARD/Roms/PS/a.cue"); err == nil {
		t.Fatal("no error for malformed json")
	}
}
