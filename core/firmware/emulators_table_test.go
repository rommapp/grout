package firmware

import (
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rommapp/grout/core/firmware/host"
)

func withEmulators(t *testing.T, table string) *Definition {
	t.Helper()
	return parseValid(t, validTOML+"\n[emulators]\n"+table+"\n")
}

func TestEmulatorsValid(t *testing.T) {
	d := withEmulators(t, `GBA = { value = "gpsp", src = "sys/emu" }`)
	if errs := check(d); len(errs) != 0 {
		t.Fatal(errs)
	}
}

func TestEmulatorsUnknownID(t *testing.T) {
	d := withEmulators(t, `GBA = { value = "PCSX-ReARMed", src = "sys/emu" }`)
	wantErr(t, check(d), "emulators.GBA", `unknown emulator id "PCSX-ReARMed"`)
}

func TestEmulatorsUnknownFolder(t *testing.T) {
	d := withEmulators(t, `Nope = { value = "gpsp", src = "sys/emu" }`)
	wantErr(t, check(d), "emulators.Nope", "not a save folder of any platform")
}

func TestEmulatorsNeedSrcWhenUpstream(t *testing.T) {
	d := withEmulators(t, `GBA = { value = "gpsp" }`)
	wantErr(t, check(d), "emulators.GBA", "src is required")
}

func TestEmulatorsRejectArrayValue(t *testing.T) {
	d := withEmulators(t, `GBA = { value = ["gpsp"], src = "sys/emu" }`)
	wantErr(t, check(d), "emulators.GBA", "single string")
}

func TestEmulatorsRejectUnknownFactKey(t *testing.T) {
	if _, err := Parse([]byte(validTOML + "\n[emulators]\nGBA = { value = \"gpsp\", src = \"x\", bogus = \"y\" }\n")); err == nil {
		t.Fatal("unknown fact key accepted")
	}
}

func TestEmulatorsBesideRomsKeyedByRomFolder(t *testing.T) {
	src := strings.Replace(validTOML, `layout = { value = "per-emulator", src = "sys/f" }`, `layout = { value = "beside-roms", src = "sys/f" }`, 1)
	src = strings.Replace(src, `saves = ["GBA"]`, `saves = []`, 1)
	d := parseValid(t, src+"\n[emulators]\n\"Game Boy Advance (GBA)\" = { value = \"gpsp\", src = \"sys/emu\" }\n")
	if errs := check(d); len(errs) != 0 {
		t.Fatal(errs)
	}
	d = parseValid(t, src+"\n[emulators]\nGBA = { value = \"gpsp\", src = \"sys/emu\" }\n")
	wantErr(t, check(d), "emulators.GBA", "not a ROM folder of any platform")
}

func TestEmulatorHookMustBeRegistered(t *testing.T) {
	d := withEmulators(t, `emulator_hook = "fw_core"`)
	if d.Emulators.Hook != "fw_core" || len(d.Emulators.Entries) != 0 {
		t.Fatalf("%+v", d.Emulators)
	}
	wantErr(t, check(d), "emulators.emulator_hook", `unknown hook "fw_core"`)
	reg := Registry{Emulator: map[string]EmulatorHook{"fw_core": nil}}
	if errs := Validate(d, knownForTest, reg, fstest.MapFS{}); len(errs) != 0 {
		t.Fatal(errs)
	}
}

func emuDef(extra string) string {
	return locDef(extra) + `
[emulators]
GBA = { value = "gpsp" }
PS = { value = "pcsx_rearmed" }
`
}

func emulatorsOf(locs []SaveLocation) map[string]string {
	out := map[string]string{}
	for _, l := range locs {
		out[l.Dir] = l.Emulator
	}
	return out
}

func TestSaveLocationsCarryEmulator(t *testing.T) {
	f := locFirmware(t, emuDef(""), nil, Overrides{}, Registry{})
	locs, _ := f.SaveLocations("gba", "/mnt/SDCARD/Roms/Game Boy Advance (GBA)/x.gba")
	want := map[string]string{"/mnt/SDCARD/Saves/GBA": "gpsp", "/mnt/SDCARD/Saves/MGBA": ""}
	if got := emulatorsOf(locs); !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
}

func TestSaveLocationsBesideRomsEmulatorByRomFolder(t *testing.T) {
	def := replaceOnce(locDef(""), `value = "per-emulator"`, `value = "beside-roms"`) + `
[emulators]
"Game Boy Advance (GBA)" = { value = "gpsp" }
`
	f := locFirmware(t, def, nil, Overrides{}, Registry{})
	locs, _ := f.SaveLocations("gba", "/mnt/SDCARD/Roms/Game Boy Advance (GBA)/x.gba")
	if len(locs) != 1 || locs[0].Emulator != "gpsp" {
		t.Fatalf("%+v", locs)
	}
}

func TestOverrideFolderKeepsReplacedEmulator(t *testing.T) {
	files := fstest.MapFS{"mnt/SDCARD/Saves/Custom/keep": {}, "mnt/SDCARD/Saves/PS/keep": {}}
	f := locFirmware(t, emuDef(""), files, Overrides{SaveFolders: map[string]string{"gba": "Custom"}}, Registry{})
	locs, _ := f.SaveLocations("gba", "/mnt/SDCARD/Roms/Game Boy Advance (GBA)/x.gba")
	if locs[0].Source != "override" || locs[0].Emulator != "gpsp" {
		t.Fatalf("%+v", locs[0])
	}
	f = locFirmware(t, emuDef(""), files, Overrides{SaveFolders: map[string]string{"gba": "PS"}}, Registry{})
	locs, _ = f.SaveLocations("gba", "/mnt/SDCARD/Roms/Game Boy Advance (GBA)/x.gba")
	if locs[0].Source != "override" || locs[0].Emulator != "pcsx_rearmed" {
		t.Fatalf("%+v", locs[0])
	}
}

func TestHookFolderUnknownCoreIsNative(t *testing.T) {
	reg := Registry{Folders: map[string]FoldersHook{
		"extra": func(h host.Host, romFolder string) ([]ExtraFolder, bool) {
			return []ExtraFolder{{Dir: "X", Emulator: "not_a_core"}, {Dir: "Y", Emulator: "pcsx_rearmed"}}, false
		},
	}}
	f := locFirmware(t, emuDef(`extra_folders_hook = "extra"`), nil, Overrides{}, reg)
	locs, _ := f.SaveLocations("psx", "/mnt/SDCARD/Roms/Sony PlayStation (PS)/x.cue")
	got := emulatorsOf(locs)
	if got["/mnt/SDCARD/Saves/X"] != "" || got["/mnt/SDCARD/Saves/Y"] != "pcsx_rearmed" {
		t.Fatalf("%v", got)
	}
}

func TestEmulatorHookWins(t *testing.T) {
	var id string
	var ok bool
	var gotFolder string
	reg := Registry{Emulator: map[string]EmulatorHook{
		"core": func(h host.Host, vars map[string]string, folder, romPath string) (string, bool) {
			gotFolder = folder + "|" + romPath
			return id, ok
		},
	}}
	def := emuDef("") + "emulator_hook = \"core\"\n"
	f := locFirmware(t, def, nil, Overrides{}, reg)
	id, ok = "snes9x", true
	if got := f.EmulatorFor("GBA", "/r/x.gba"); got != "snes9x" || gotFolder != "GBA|/r/x.gba" {
		t.Fatalf("%q %q", got, gotFolder)
	}
	id, ok = "", false
	if got := f.EmulatorFor("GBA", ""); got != "gpsp" {
		t.Fatalf("%q", got)
	}
	id, ok = "snes9x_next", true
	if got := f.EmulatorFor("GBA", ""); got != "" {
		t.Fatalf("a hook core outside the catalog must be native, got %q", got)
	}
	id, ok = "duckstation", true
	if got := f.EmulatorFor("GBA", ""); got != "" {
		t.Fatalf("a hook answer naming a standalone layout must be native, got %q", got)
	}
}

func TestMergeHooksKeepsEmulatorAndHardcore(t *testing.T) {
	extra := Registry{
		Emulator: map[string]EmulatorHook{"e": func(host.Host, map[string]string, string, string) (string, bool) { return "", false }},
		Hardcore: map[string]HardcoreHook{"h": func(host.Host, map[string]string, string, string) (bool, bool, error) { return false, false, nil }},
	}
	m := MergeHooks(Registry{}, extra)
	if m.Emulator["e"] == nil || m.Hardcore["h"] == nil {
		t.Fatalf("%+v", m)
	}
}

func TestSaveRootParsed(t *testing.T) {
	d := withEmulators(t, "GBA = { value = \"gpsp\", src = \"sys/emu\" }\n[emulators.save_roots.gba]\nflycast = { value = \"{bios}/dc\", src = \"sys/root\" }")
	if _, folder := d.Emulators.Entries["save_roots"]; folder || len(d.Emulators.SaveRoots) != 1 || d.Emulators.SaveRoots["gba"]["flycast"].String() != "{bios}/dc" {
		t.Fatalf("%+v", d.Emulators)
	}
	if errs := check(d); len(errs) != 0 {
		t.Fatal(errs)
	}
}

func TestSaveRootUnknownID(t *testing.T) {
	d := withEmulators(t, "[emulators.save_roots.gba]\nnotacore = { value = \"{bios}/dc\", src = \"sys/root\" }")
	wantErr(t, check(d), "emulators.save_roots.gba.notacore", "unknown emulator id")
}

func TestSaveRootUnknownPlatform(t *testing.T) {
	d := withEmulators(t, "[emulators.save_roots.dc]\nflycast = { value = \"{bios}/dc\", src = \"sys/root\" }")
	wantErr(t, check(d), "emulators.save_roots.dc", "not a platform of this definition")
}

func TestSaveRootSlugMustBeTable(t *testing.T) {
	_, err := Parse([]byte(validTOML + "\n[emulators.save_roots]\ngba = \"{bios}/dc\"\n"))
	if err == nil || !strings.Contains(err.Error(), "emulators.save_roots.gba") {
		t.Fatalf("%v", err)
	}
}

func TestSaveRootNeedsSrc(t *testing.T) {
	d := withEmulators(t, "[emulators.save_roots.gba]\nflycast = { value = \"{bios}/dc\" }")
	wantErr(t, check(d), "emulators.save_roots.gba.flycast", "src is required")
}

func TestSaveRootNotAbsolute(t *testing.T) {
	d := withEmulators(t, "[emulators.save_roots.gba]\nflycast = { value = \"dc\", src = \"sys/root\" }")
	wantErr(t, check(d), "emulators.save_roots.gba.flycast", "absolute")
}

func rootDef(roots, extra string) string {
	def := locDef(extra) + `
[emulators]
DC = { value = "flycast" }
NAOMI = { value = "flycast" }
[emulators.save_roots.dc]
` + roots + "\n"
	return replaceOnce(def, `psx = {`, `dc = { roms = ["Dreamcast (DC)"], saves = ["DC", "NAOMI"] }`+"\n"+`naomi = { roms = ["Naomi"], saves = ["NAOMI"] }`+"\n"+`psx = {`)
}

func TestSaveRootOtherPlatformUntouched(t *testing.T) {
	f := locFirmware(t, rootDef(`flycast = { value = "{bios}/dc" }`, ""), nil, Overrides{}, Registry{})
	locs, _ := f.SaveLocations("naomi", "/mnt/SDCARD/Roms/Naomi/x.zip")
	if len(locs) != 1 || locs[0].Dir != "/mnt/SDCARD/Saves/NAOMI" || locs[0].Emulator != "flycast" {
		t.Fatalf("%+v", locs)
	}
}

func TestSaveRootReplacesFolder(t *testing.T) {
	f := locFirmware(t, rootDef(`flycast = { value = "{bios}/dc" }`, ""), nil, Overrides{}, Registry{})
	locs, _ := f.SaveLocations("dc", "/mnt/SDCARD/Roms/Dreamcast (DC)/x.gdi")
	if len(locs) != 1 || locs[0].Dir != "/mnt/SDCARD/Bios/dc" || locs[0].Emulator != "flycast" || locs[0].Label != "DC" {
		t.Fatalf("%+v", locs)
	}
}

func TestSaveRootLabelHookGetsOriginalFolder(t *testing.T) {
	var got []string
	reg := Registry{Label: map[string]LabelHook{"lab": func(s string) string { got = append(got, s); return "L-" + s }}}
	f := locFirmware(t, rootDef(`flycast = { value = "{bios}/dc" }`, `label_hook = "lab"`), nil, Overrides{}, reg)
	locs, _ := f.SaveLocations("dc", "/mnt/SDCARD/Roms/Dreamcast (DC)/x.gdi")
	if len(locs) != 1 || locs[0].Label != "L-DC" || locs[0].Dir != "/mnt/SDCARD/Bios/dc" {
		t.Fatalf("%+v %v", locs, got)
	}
}

func TestSaveRootBesideRomsKeepsFolderLabel(t *testing.T) {
	def := replaceOnce(locDef(""), `value = "per-emulator"`, `value = "beside-roms"`) + `
[emulators]
"Game Boy Advance (GBA)" = { value = "flycast" }
[emulators.save_roots.gba]
flycast = { value = "{bios}/dc" }
`
	f := locFirmware(t, def, nil, Overrides{}, Registry{})
	locs, _ := f.SaveLocations("gba", "/mnt/SDCARD/Roms/Game Boy Advance (GBA)/x.gba")
	if len(locs) != 1 || locs[0].Label != "Game Boy Advance (GBA)" {
		t.Fatalf("%+v", locs)
	}
}

func TestSaveRootDedupes(t *testing.T) {
	f := locFirmware(t, rootDef(`flycast = { value = "{bios}/dc" }`, ""), nil, Overrides{}, Registry{})
	locs, _ := f.SaveLocations("dc", "/mnt/SDCARD/Roms/Dreamcast (DC)/x.gdi")
	if len(locs) != 1 || locs[0].Label != "DC" || locs[0].Dir != "/mnt/SDCARD/Bios/dc" {
		t.Fatalf("%+v", locs)
	}
}

func TestSaveRootRelativeAfterResolveKeepsFolder(t *testing.T) {
	h := &host.Fake{Env: map[string]string{"DCROOT": "rel/dc"}}
	def := rootDef(`flycast = { value = "{env.DCROOT}" }`, "")
	f, err := ResolveWith(mustParse(t, def), h, Overrides{}, Registry{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := f.SaveRoot("dc", "flycast"); err == nil || ok || !strings.Contains(err.Error(), "absolute") {
		t.Fatalf("%v %v", ok, err)
	}
	locs, _ := f.SaveLocations("dc", "/mnt/SDCARD/Roms/Dreamcast (DC)/x.gdi")
	if len(locs) != 2 || locs[0].Dir != "/mnt/SDCARD/Saves/DC" {
		t.Fatalf("%+v", locs)
	}
}

func TestSaveRootOverrideWins(t *testing.T) {
	files := fstest.MapFS{"mnt/SDCARD/Saves/Mine/keep": {}}
	f := locFirmware(t, rootDef(`flycast = { value = "{bios}/dc" }`, ""), files, Overrides{SaveFolders: map[string]string{"dc": "Mine"}}, Registry{})
	locs, _ := f.SaveLocations("dc", "/mnt/SDCARD/Roms/Dreamcast (DC)/x.gdi")
	if len(locs) == 0 || locs[0].Dir != "/mnt/SDCARD/Saves/Mine" || locs[0].Source != "override" {
		t.Fatalf("%+v", locs)
	}
}

func TestSaveRootBesideRoms(t *testing.T) {
	def := replaceOnce(locDef(""), `value = "per-emulator"`, `value = "beside-roms"`) + `
[emulators]
"Game Boy Advance (GBA)" = { value = "flycast" }
[emulators.save_roots.gba]
flycast = { value = "{bios}/dc" }
`
	f := locFirmware(t, def, nil, Overrides{}, Registry{})
	locs, _ := f.SaveLocations("gba", "/mnt/SDCARD/Roms/Game Boy Advance (GBA)/x.gba")
	if len(locs) != 1 || locs[0].Dir != "/mnt/SDCARD/Bios/dc" || locs[0].Emulator != "flycast" {
		t.Fatalf("%+v", locs)
	}
}

func TestSaveRootVersioned(t *testing.T) {
	def := replaceOnce(rootDef(`flycast = { value = "{bios}/dc", since = "2" }`, ""), "[saves]", "[version]\nfile = { value = \"{card}/version.txt\" }\n[saves]")
	for version, want := range map[string]string{"1": "/mnt/SDCARD/Saves/DC", "3": "/mnt/SDCARD/Bios/dc"} {
		files := fstest.MapFS{"mnt/SDCARD/version.txt": {Data: []byte(version)}}
		f := locFirmware(t, def, files, Overrides{}, Registry{})
		locs, _ := f.SaveLocations("dc", "/mnt/SDCARD/Roms/Dreamcast (DC)/x.gdi")
		if len(locs) == 0 || locs[0].Dir != want {
			t.Fatalf("version %s: %+v", version, locs)
		}
	}
}

func TestSaveRootAccessor(t *testing.T) {
	f := locFirmware(t, rootDef(`flycast = { value = "{bios}/dc/" }`, ""), nil, Overrides{}, Registry{})
	if got, ok, err := f.SaveRoot("dc", "flycast"); err != nil || !ok || got != "/mnt/SDCARD/Bios/dc" {
		t.Fatalf("%q %v %v", got, ok, err)
	}
	if _, ok, _ := f.SaveRoot("dc", "gpsp"); ok {
		t.Fatal("unexpected root")
	}
	if _, ok, _ := f.SaveRoot("naomi", "flycast"); ok {
		t.Fatal("unexpected root on another platform")
	}
}
