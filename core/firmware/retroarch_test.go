package firmware

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rommapp/grout/core/firmware/host"
)

const (
	raConfig = "mnt/SDCARD/RetroArch/retroarch.cfg"
	raCore   = "mnt/SDCARD/RetroArch/config/PCSX-ReARMed/"
	raGame   = "/mnt/SDCARD/Roms/Sony PlayStation (PS)/Crash.cue"
)

func raDef(extra string) string {
	return emuDef("") + `
[retroarch]
config = { value = "{card}/RetroArch/retroarch.cfg" }
overrides = { value = "{card}/RetroArch/config" }
` + extra
}

func raSettings(t *testing.T, files fstest.MapFS, reg Registry, def string) (RetroArchSettings, error) {
	t.Helper()
	f := locFirmware(t, def, files, Overrides{}, reg)
	return f.RetroArchSettings("pcsx_rearmed", raGame)
}

func file(s string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(s)}
}

func TestParseCfg(t *testing.T) {
	got := parseCfg([]byte("# comment\na = \"quoted value\"\nb = plain\nnot a pair\n  c=\"x\"  \na = \"again\"\n"))
	want := map[string]string{"a": "again", "b": "plain", "c": "x"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
}

func TestHardcoreNeedsBothKeys(t *testing.T) {
	files := fstest.MapFS{raConfig: file(`cheevos_hardcore_mode_enable = "true"`)}
	s, err := raSettings(t, files, Registry{}, raDef(""))
	if err != nil || s.Hardcore {
		t.Fatalf("%+v %v", s, err)
	}
	files[raConfig] = file("cheevos_enable = \"true\"\ncheevos_hardcore_mode_enable = \"true\"\n")
	s, err = raSettings(t, files, Registry{}, raDef(""))
	if err != nil || !s.Hardcore {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestHardcoreKeysNarrowTheRule(t *testing.T) {
	files := fstest.MapFS{raConfig: file(`cheevos_hardcore_mode_enable = "true"`)}
	def := raDef(`hardcore_keys = { value = ["cheevos_hardcore_mode_enable"] }` + "\n")
	s, err := raSettings(t, files, Registry{}, def)
	if err != nil || !s.Hardcore {
		t.Fatalf("%+v %v", s, err)
	}
	files[raConfig] = file("cheevos_enable = \"true\"\ncheevos_hardcore_mode_enable = \"false\"\n")
	s, err = raSettings(t, files, Registry{}, def)
	if err != nil || s.Hardcore {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestGameOverrideBeatsGlobal(t *testing.T) {
	files := fstest.MapFS{
		raConfig:             file("cheevos_enable = \"true\"\ncheevos_hardcore_mode_enable = \"true\"\n"),
		raCore + "Crash.cfg": file(`cheevos_hardcore_mode_enable = "false"`),
	}
	s, err := raSettings(t, files, Registry{}, raDef(""))
	if err != nil || s.Hardcore {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestContentDirOverrideBetweenCoreAndGame(t *testing.T) {
	files := fstest.MapFS{
		raConfig:                             file(`cheevos_enable = "true"`),
		raCore + "PCSX-ReARMed.cfg":          file(`cheevos_hardcore_mode_enable = "false"`),
		raCore + "Sony PlayStation (PS).cfg": file(`cheevos_hardcore_mode_enable = "true"`),
	}
	s, err := raSettings(t, files, Registry{}, raDef(""))
	if err != nil || !s.Hardcore {
		t.Fatalf("%+v %v", s, err)
	}
	files[raCore+"Crash.cfg"] = file(`cheevos_hardcore_mode_enable = "false"`)
	s, err = raSettings(t, files, Registry{}, raDef(""))
	if err != nil || s.Hardcore {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestOptionsPrecedence(t *testing.T) {
	files := fstest.MapFS{
		"mnt/SDCARD/RetroArch/retroarch-core-options.cfg": file("k = \"global\"\nonly_global = \"g\"\n"),
		raCore + "PCSX-ReARMed.opt":                       file(`k = "core"`),
		raCore + "Sony PlayStation (PS).opt":              file(`k = "dir"`),
		raCore + "Crash.opt":                              file(`k = "game"`),
	}
	s, err := raSettings(t, files, Registry{}, raDef(""))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"k": "game", "only_global": "g"}
	if !reflect.DeepEqual(s.Options, want) {
		t.Fatalf("%v", s.Options)
	}
}

func TestCoreOptionsPathFromConfig(t *testing.T) {
	files := fstest.MapFS{
		raConfig: file(`core_options_path = "/mnt/SDCARD/elsewhere/opts.cfg"`),
		"mnt/SDCARD/RetroArch/retroarch-core-options.cfg": file(`k = "default"`),
		"mnt/SDCARD/elsewhere/opts.cfg":                   file(`k = "moved"`),
	}
	s, err := raSettings(t, files, Registry{}, raDef(""))
	if err != nil || s.Options["k"] != "moved" {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestCoreOptionsFact(t *testing.T) {
	files := fstest.MapFS{"mnt/SDCARD/opts/core.cfg": file(`k = "fact"`)}
	s, err := raSettings(t, files, Registry{}, raDef(`core_options = { value = "{card}/opts/core.cfg" }`))
	if err != nil || s.Options["k"] != "fact" {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestMissingFilesAreUnset(t *testing.T) {
	s, err := raSettings(t, fstest.MapFS{}, Registry{}, raDef(""))
	if err != nil || s.Hardcore || len(s.Options) != 0 {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestUnreadableFileIsError(t *testing.T) {
	files := fstest.MapFS{raCore + "PCSX-ReARMed.cfg/inner": file("")}
	_, err := raSettings(t, files, Registry{}, raDef(""))
	if err == nil || !strings.Contains(err.Error(), "PCSX-ReARMed.cfg") {
		t.Fatalf("err = %v", err)
	}
}

func TestStandaloneIsSoftcore(t *testing.T) {
	files := fstest.MapFS{raConfig: file("cheevos_enable = \"true\"\ncheevos_hardcore_mode_enable = \"true\"\n")}
	f := locFirmware(t, raDef(""), files, Overrides{}, Registry{})
	s, err := f.RetroArchSettings("ppsspp_standalone", raGame)
	if err != nil || s.Hardcore || s.Options != nil {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestNoRetroArchIsSoftcore(t *testing.T) {
	files := fstest.MapFS{raConfig: file("cheevos_enable = \"true\"\ncheevos_hardcore_mode_enable = \"true\"\n")}
	s, err := raSettings(t, files, Registry{}, emuDef(""))
	if err != nil || s.Hardcore || s.Options != nil {
		t.Fatalf("%+v %v", s, err)
	}
}

func hardcoreReg(hardcore, decided bool, err error, got *[]string) Registry {
	return Registry{Hardcore: map[string]HardcoreHook{
		"ra": func(h host.Host, vars map[string]string, emulator, contentPath string) (bool, bool, error) {
			if got != nil {
				*got = []string{vars["card"], emulator, contentPath}
			}
			return hardcore, decided, err
		},
	}}
}

func TestHardcoreHookDecidesAndOptionsStillRead(t *testing.T) {
	var got []string
	files := fstest.MapFS{"mnt/SDCARD/RetroArch/retroarch-core-options.cfg": file(`k = "file"`)}
	s, err := raSettings(t, files, hardcoreReg(true, true, nil, &got), raDef(`hardcore_hook = "ra"`))
	if err != nil || !s.Hardcore || s.Options["k"] != "file" {
		t.Fatalf("%+v %v", s, err)
	}
	if !reflect.DeepEqual(got, []string{"/mnt/SDCARD", "pcsx_rearmed", raGame}) {
		t.Fatalf("%v", got)
	}
	files[raConfig] = file("cheevos_enable = \"true\"\ncheevos_hardcore_mode_enable = \"true\"\n")
	s, err = raSettings(t, files, hardcoreReg(false, true, nil, nil), raDef(`hardcore_hook = "ra"`))
	if err != nil || s.Hardcore {
		t.Fatalf("a decided softcore must beat the cfg: %+v %v", s, err)
	}
}

func TestHardcoreHookUndecidedUsesKeys(t *testing.T) {
	files := fstest.MapFS{raConfig: file("cheevos_enable = \"true\"\ncheevos_hardcore_mode_enable = \"true\"\n")}
	s, err := raSettings(t, files, hardcoreReg(false, false, nil, nil), raDef(`hardcore_hook = "ra"`))
	if err != nil || !s.Hardcore {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestHardcoreHookError(t *testing.T) {
	_, err := raSettings(t, fstest.MapFS{}, hardcoreReg(false, false, errors.New("boom"), nil), raDef(`hardcore_hook = "ra"`))
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("%v", err)
	}
}

func TestHardcoreHookMustBeRegistered(t *testing.T) {
	d := parseValid(t, validTOML+"\n[retroarch]\nconfig = { value = \"{card}/ra.cfg\", src = \"x\" }\nhardcore_hook = \"ra\"\n")
	wantErr(t, check(d), "retroarch.hardcore_hook", `unknown hook "ra"`)
}
