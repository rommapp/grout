package firmware

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/rommapp/grout/core/firmware/host"
)

const statesBase = `
id = "x"
name = "X"
maintained = "community"

[paths]
card = { value = "/card" }
roms = { value = "{card}/Roms" }
bios = { value = "{card}/Bios" }
saves = { value = "{card}/Saves" }

[platforms]
gba = { roms = ["GBA"], saves = ["GBA"] }

[devices]
default = "generic"
`

const statesSection = `
[states]
root = { value = "{card}/States/{platform}/{core_folder}/{stem}" }
slots = [
  { pattern = "resume.state", slot = "auto" },
  { pattern = "{slot}_{time:2006-01-02_15-04-05}.state", slot = "{slot}" },
]
screenshot = { value = "{state}.png" }
auto_pushes = true
hardcore_download = "clear"
[states.cores]
mgba = "mgba"
[states.default_core]
gba = "mgba"
`

func envHost(env map[string]string, files ...string) *host.Fake {
	fsys := fstest.MapFS{}
	for i := 0; i+1 < len(files); i += 2 {
		fsys[strings.TrimPrefix(files[i], "/")] = &fstest.MapFile{Data: []byte(files[i+1])}
	}
	return &host.Fake{Env: env, Files: fsys}
}

var stateTime = time.Date(2026, 12, 23, 14, 2, 11, 0, time.UTC)

func statesRules(t *testing.T, section string) *StateRules {
	t.Helper()
	d, err := LoadHost([]byte(statesBase+section), Hooks())
	if err != nil {
		t.Fatal(err)
	}
	f, err := Resolve(d, envHost(nil), Overrides{})
	if err != nil {
		t.Fatal(err)
	}
	r, ok := f.StateRules()
	if !ok {
		t.Fatal("no state rules")
	}
	return r
}

func statesErrors(t *testing.T, section string) string {
	t.Helper()
	known, err := KnownSlugs()
	if err != nil {
		t.Fatal(err)
	}
	d, err := Parse([]byte(statesBase + section))
	if err != nil {
		return err.Error()
	}
	var out []string
	for _, e := range ValidateHost(d, known, Hooks()) {
		out = append(out, e.Error())
	}
	return strings.Join(out, "\n")
}

func TestParseStatesSection(t *testing.T) {
	d, err := Parse([]byte(statesBase + statesSection))
	if err != nil {
		t.Fatal(err)
	}
	s := d.States
	if s == nil {
		t.Fatal("no states")
	}
	if got := s.Root.String(); got != "{card}/States/{platform}/{core_folder}/{stem}" {
		t.Errorf("root = %q", got)
	}
	if s.Screenshot == nil || s.Screenshot.String() != "{state}.png" {
		t.Errorf("screenshot = %v", s.Screenshot)
	}
	var slots []string
	for _, p := range s.Slots {
		slots = append(slots, p.Pattern+" "+p.Slot)
	}
	want := []string{"resume.state auto", "{slot}_{time:2006-01-02_15-04-05}.state {slot}"}
	if !slices.Equal(slots, want) {
		t.Errorf("slots = %q", slots)
	}
	if !s.AutoPushes || s.HardcoreDownload != HardcoreClear {
		t.Errorf("auto_pushes = %v, hardcore_download = %q", s.AutoPushes, s.HardcoreDownload)
	}
	if !maps.Equal(s.Cores, map[string]string{"mgba": "mgba"}) || !maps.Equal(s.DefaultCore, map[string]string{"gba": "mgba"}) {
		t.Errorf("cores = %v, default_core = %v", s.Cores, s.DefaultCore)
	}
}

func TestStatesDefaults(t *testing.T) {
	r := statesRules(t, `
[states]
root = { value = "/s/{core_folder}" }
slots = [ { pattern = "resume.state", slot = "auto" } ]
`)
	if r.AutoPushes || r.HardcoreDownload != HardcoreClear {
		t.Errorf("auto_pushes = %v, hardcore_download = %q", r.AutoPushes, r.HardcoreDownload)
	}
	if name, ok := r.Screenshot("resume.state"); ok {
		t.Errorf("screenshot = %q", name)
	}
	keep := statesRules(t, `
[states]
root = { value = "/s/{core_folder}" }
slots = [ { pattern = "resume.state", slot = "auto" } ]
hardcore_download = "keep"
`)
	if keep.HardcoreDownload != HardcoreKeep {
		t.Errorf("hardcore_download = %q", keep.HardcoreDownload)
	}
}

func TestStatePatternMatch(t *testing.T) {
	r := statesRules(t, statesSection)
	cases := []struct {
		name, slot string
		at         time.Time
		ok         bool
	}{
		{"resume.state", "auto", time.Time{}, true},
		{"3_2026-12-23_14-02-11.state", "3", stateTime, true},
		{"resume-refused-2.state", "", time.Time{}, false},
		{"Resume.state", "", time.Time{}, false},
		{"12_2026-12-23_14-02-11.state", "", time.Time{}, false},
		{"x_2026-12-23_14-02-11.state", "", time.Time{}, false},
		{"3_garbage.state", "", time.Time{}, false},
		{"3_2026-12-23_14-02-11.5.state", "", time.Time{}, false},
		{"3_2026-12-23_14-02-11.state.png", "", time.Time{}, false},
		{"", "", time.Time{}, false},
	}
	for _, c := range cases {
		slot, at, ok := r.Match(c.name)
		if slot != c.slot || ok != c.ok || !at.Equal(c.at) {
			t.Errorf("Match(%q) = %q, %v, %v; want %q, %v, %v", c.name, slot, at, ok, c.slot, c.at, c.ok)
		}
	}
}

func TestStateFileNameRoundTrip(t *testing.T) {
	r := statesRules(t, statesSection)
	name, ok := r.FileName("3", stateTime)
	if !ok || name != "3_2026-12-23_14-02-11.state" {
		t.Fatalf("FileName = %q, %v", name, ok)
	}
	if slot, at, ok := r.Match(name); !ok || slot != "3" || !at.Equal(stateTime) {
		t.Fatalf("Match = %q, %v, %v", slot, at, ok)
	}
	if name, ok := r.FileName("auto", stateTime); !ok || name != "resume.state" {
		t.Errorf("FileName(auto) = %q, %v", name, ok)
	}
	for _, slot := range []string{"", "10", "x", "{slot}"} {
		if name, ok := r.FileName(slot, stateTime); ok {
			t.Errorf("FileName(%q) = %q", slot, name)
		}
	}
}

func TestStateFileNamePrefersFixedSlot(t *testing.T) {
	r := statesRules(t, `
[states]
root = { value = "/s/{core_folder}" }
slots = [
  { pattern = "{slot}.state", slot = "{slot}" },
  { pattern = "quick.state", slot = "0" },
]
`)
	if name, ok := r.FileName("0", stateTime); !ok || name != "quick.state" {
		t.Errorf("FileName(0) = %q, %v", name, ok)
	}
	if name, ok := r.FileName("1", stateTime); !ok || name != "1.state" {
		t.Errorf("FileName(1) = %q, %v", name, ok)
	}
	if name, ok := r.FileName("auto", stateTime); ok {
		t.Errorf("FileName(auto) = %q", name)
	}
}

func TestStateStemPatterns(t *testing.T) {
	r := statesRules(t, `
[states]
root = { value = "/s/{core_folder}" }
slots = [
  { pattern = "{stem}.state.auto", slot = "auto" },
  { pattern = "{stem}.state{slot}", slot = "{slot}" },
  { pattern = "{stem}_{time:2006-01-02_15-04-05}.bak", slot = "9" },
]
`)
	if slot, at, ok := r.Match("Game_One_2026-12-23_14-02-11.bak"); !ok || slot != "9" || !at.Equal(stateTime) {
		t.Errorf("Match = %q, %v, %v", slot, at, ok)
	}
	if slot, _, ok := r.Match("Anything.state4"); !ok || slot != "4" {
		t.Errorf("Match = %q, %v", slot, ok)
	}
	if name, ok := r.FileName("4", stateTime); ok {
		t.Errorf("FileName without a stem = %q", name)
	}
	g := r.ForStem("Game {slot}")
	if name, ok := g.FileName("4", stateTime); !ok || name != "Game {slot}.state4" {
		t.Errorf("FileName = %q, %v", name, ok)
	}
	if slot, _, ok := g.Match("Game {slot}.state.auto"); !ok || slot != "auto" {
		t.Errorf("Match = %q, %v", slot, ok)
	}
	if slot, _, ok := g.Match("Other.state4"); ok {
		t.Errorf("Match of another stem = %q", slot)
	}
}

func TestStateRoot(t *testing.T) {
	r := statesRules(t, statesSection)
	got, err := r.Root("gba", "mgba", "Metroid {1}")
	if err != nil || got != "/card/States/gba/mgba/Metroid {1}" {
		t.Fatalf("Root = %q, %v", got, err)
	}
	for _, bad := range [][3]string{{"", "mgba", "g"}, {"gba", "", "g"}, {"gba", "mgba", ""}, {"gba", "..", "g"}, {"gba", "mgba", "a/b"}} {
		if got, err := r.Root(bad[0], bad[1], bad[2]); err == nil {
			t.Errorf("Root(%q) = %q, want error", bad, got)
		}
	}
}

func TestStateRootPickedByVersion(t *testing.T) {
	section := `
[version]
file = { value = "{card}/version" }
[states]
root = [
  { value = "/old/{core_folder}", until = "2.0" },
  { value = "/new/{core_folder}", since = "2.0" },
]
slots = [ { pattern = "resume.state", slot = "auto" } ]
`
	d, err := LoadHost([]byte(statesBase+section), Hooks())
	if err != nil {
		t.Fatal(err)
	}
	for version, want := range map[string]string{"1.0": "/old/c", "2.1": "/new/c"} {
		f, err := Resolve(d, envHost(nil, "/card/version", version), Overrides{})
		if err != nil {
			t.Fatal(err)
		}
		r, ok := f.StateRules()
		if !ok {
			t.Fatal("no state rules")
		}
		if got, err := r.Root("gba", "c", "g"); err != nil || got != want {
			t.Errorf("%s: Root = %q, %v", version, got, err)
		}
	}
}

func TestStateRootEnvChecked(t *testing.T) {
	section := `
[states]
root = { value = "{env.STATES}/{core_folder}" }
slots = [ { pattern = "resume.state", slot = "auto" } ]
`
	d, err := LoadHost([]byte(statesBase+section), Hooks())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve(d, envHost(nil), Overrides{}); err == nil || !strings.Contains(err.Error(), "states.root") {
		t.Fatalf("err = %v", err)
	}
	f, err := Resolve(d, envHost(map[string]string{"STATES": "/st"}), Overrides{})
	if err != nil {
		t.Fatal(err)
	}
	r, _ := f.StateRules()
	if got, err := r.Root("gba", "c", "g"); err != nil || got != "/st/c" {
		t.Errorf("Root = %q, %v", got, err)
	}
}

func TestStateScreenshot(t *testing.T) {
	r := statesRules(t, statesSection)
	if got, ok := r.Screenshot("3_2026-12-23_14-02-11.state"); !ok || got != "3_2026-12-23_14-02-11.png" {
		t.Errorf("Screenshot = %q, %v", got, ok)
	}
	for _, name := range []string{"", ".state"} {
		if got, ok := r.Screenshot(name); ok {
			t.Errorf("Screenshot(%q) = %q", name, got)
		}
	}
}

func TestStateCores(t *testing.T) {
	r := statesRules(t, `
[states]
root = { value = "/s/{core_folder}" }
slots = [ { pattern = "resume.state", slot = "auto" } ]
[states.cores]
mgba = "mgba"
"mGBA alt" = "mgba"
GPSP = "gpsp"
dsperate = "dsperate"
[states.default_core]
gba = "dsperate"
`)
	if id, ok := r.CoreID("GPSP"); !ok || id != "gpsp" {
		t.Errorf("CoreID = %q, %v", id, ok)
	}
	if id, ok := r.CoreID("nope"); ok {
		t.Errorf("CoreID(nope) = %q", id)
	}
	for id, want := range map[string]string{"gpsp": "GPSP", "mgba": "mgba", "dsperate": "dsperate"} {
		if got, ok := r.CoreFolder(id); !ok || got != want {
			t.Errorf("CoreFolder(%q) = %q, %v", id, got, ok)
		}
	}
	if got, ok := r.CoreFolder("nope"); ok {
		t.Errorf("CoreFolder(nope) = %q", got)
	}
	if got, ok := r.DefaultCore("gba"); !ok || got != "dsperate" {
		t.Errorf("DefaultCore = %q, %v", got, ok)
	}
	if got, ok := r.DefaultCore("psx"); ok {
		t.Errorf("DefaultCore(psx) = %q", got)
	}
}

func TestValidateStates(t *testing.T) {
	const root = `root = { value = "/s/{core_folder}" }`
	const slots = `slots = [ { pattern = "resume.state", slot = "auto" } ]`
	pattern := func(p, slot string) string {
		return "[states]\n" + root + "\nslots = [ { pattern = \"" + p + "\", slot = \"" + slot + "\" } ]\n"
	}
	cases := []struct{ name, section, want string }{
		{"slot target", pattern("a.state", "10"), "states.slots[0].slot"},
		{"slot word", pattern("a.state", "quick"), "states.slots[0].slot"},
		{"duplicate fixed", "[states]\n" + root + "\nslots = [ { pattern = \"a\", slot = \"1\" }, { pattern = \"b\", slot = \"1\" } ]\n", "states.slots[1].slot"},
		{"capture target without capture", pattern("a.state", "{slot}"), "{slot}"},
		{"capture without capture target", pattern("{slot}.state", "auto"), "{slot}"},
		{"two slot captures", pattern("{slot}{slot}.state", "{slot}"), "only one"},
		{"two time captures", pattern("{time:20060102150405}{time:20060102150405}", "1"), "only one"},
		{"layout without seconds", pattern("{time:2006-01-02_15-04}.state", "1"), "round-trip"},
		{"layout without fields", pattern("{time:abc}.state", "1"), "round-trip"},
		{"layout with slash", pattern("{time:2006/01/02_15-04-05}.state", "1"), "layout"},
		{"layout with brace", pattern("{time:{2006-01-02_15-04-05}.state", "1"), "layout"},
		{"path in pattern", pattern("a/b.state", "1"), "file name"},
		{"unknown placeholder", pattern("{name}.state", "1"), "{name}"},
		{"unclosed placeholder", pattern("{slot.state", "1"), "pattern"},
		{"empty pattern", pattern("", "1"), "pattern"},
		{"hardcore_download", "[states]\n" + root + "\n" + slots + "\nhardcore_download = \"wipe\"\n", "states.hardcore_download"},
		{"empty hardcore_download", "[states]\n" + root + "\n" + slots + "\nhardcore_download = \"\"\n", "states.hardcore_download"},
		{"no root", "[states]\n" + slots + "\n", "states.root: required"},
		{"no slots", "[states]\n" + root + "\n", "states.slots: required"},
		{"root without core_folder", "[states]\nroot = { value = \"/s/{stem}\" }\n" + slots + "\n", "{core_folder}"},
		{"relative root", "[states]\nroot = { value = \"s/{core_folder}\" }\n" + slots + "\n", "absolute"},
		{"unpadded layout", pattern("{time:200612150405}.state", "1"), "round-trip"},
		{"root starts with platform", "[states]\nroot = { value = \"{platform}/{core_folder}\" }\n" + slots + "\n", "absolute"},
		{"root starts with core_folder", "[states]\nroot = { value = \"{core_folder}/s\" }\n" + slots + "\n", "absolute"},
		{"root starts with stem", "[states]\nroot = { value = \"{stem}/{core_folder}\" }\n" + slots + "\n", "absolute"},
		{"screenshot with slash", "[states]\n" + root + "\n" + slots + "\nscreenshot = { value = \"shots/{state}.png\" }\n", "must not contain /"},
		{"screenshot is a state", "[states]\n" + root + "\n" + slots + "\nscreenshot = { value = \"{state}.state\" }\n", "matches a slot pattern"},
		{"screenshot is a numbered state", pattern("{slot}_{time:2006-01-02_15-04-05}.state", "{slot}") + "screenshot = { value = \"{state}.state\" }\n", "matches a slot pattern"},
		{"screenshot is a stem state", pattern("{stem}.state{slot}", "{slot}") + "screenshot = { value = \"{state}.state1\" }\n", "matches a slot pattern"},
		{"root variable", "[states]\nroot = { value = \"/s/{core_folder}/{rel}\" }\n" + slots + "\n", "{rel}"},
		{"root hook", "[states]\nroot = { hook = \"muos_rom_root\" }\n" + slots + "\n", "states.root"},
		{"root src", "[states]\nroot = { value = \"/s/{core_folder}\", src = \"a\" }\n" + slots + "\n", "src is not allowed"},
		{"screenshot without state", "[states]\n" + root + "\n" + slots + "\nscreenshot = { value = \"shot.png\" }\n", "{state}"},
		{"screenshot variable", "[states]\n" + root + "\n" + slots + "\nscreenshot = { value = \"{state}{card}\" }\n", "{card}"},
		{"screenshot src", "[states]\n" + root + "\n" + slots + "\nscreenshot = { value = \"{state}.png\", src = \"a\" }\n", "src is not allowed"},
		{"empty core", "[states]\n" + root + "\n" + slots + "\n[states.cores]\nx = \"\"\n", "states.cores.x"},
		{"core with colon", "[states]\n" + root + "\n" + slots + "\n[states.cores]\nx = \"a:b\"\n", "states.cores.x"},
		{"empty default_core", "[states]\n" + root + "\n" + slots + "\n[states.default_core]\ngba = \"\"\n", "states.default_core.gba"},
		{"default_core with colon", "[states]\n" + root + "\n" + slots + "\n[states.default_core]\ngba = \"a:b\"\n", "states.default_core.gba"},
		{"default_core platform", "[states]\n" + root + "\n" + slots + "\n[states.default_core]\nnope = \"mgba\"\n", "unknown platform slug"},
		{"unknown key", "[states]\n" + root + "\n" + slots + "\nextra = 1\n", "extra"},
		{"unknown slot key", "[states]\n" + root + "\nslots = [ { pattern = \"a\", slot = \"1\", extra = \"1\" } ]\n", "extra"},
		{"wrong type", "[states]\n" + root + "\n" + slots + "\nauto_pushes = \"yes\"\n", "auto_pushes"},
	}
	for _, c := range cases {
		if got := statesErrors(t, c.section); !strings.Contains(got, c.want) {
			t.Errorf("%s: errors %q, want %q", c.name, got, c.want)
		}
	}
	if got := statesErrors(t, statesSection); got != "" {
		t.Errorf("valid section: %s", got)
	}
}

func TestValidateStatesRootStart(t *testing.T) {
	for _, root := range []string{"/s", "{card}/s", "{roms}/s", "{bios}/s", "{saves}/s", "{env.STATES}/s"} {
		section := "[states]\nroot = { value = \"" + root + "/{core_folder}\" }\nslots = [ { pattern = \"resume.state\", slot = \"auto\" } ]\n"
		if got := statesErrors(t, section); got != "" {
			t.Errorf("%s: %s", root, got)
		}
	}
}

func TestValidateStatesUpstreamNeedsSrc(t *testing.T) {
	d, err := Parse([]byte(strings.Replace(statesBase, `"community"`, `"upstream"`, 1) + statesSection))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range ValidateHost(d, map[string]bool{"gba": true}, Hooks()) {
		got = append(got, e.Error())
	}
	for _, want := range []string{"states.root: src is required", "states.screenshot: src is required"} {
		if !slices.ContainsFunc(got, func(s string) bool { return strings.Contains(s, want) }) {
			t.Errorf("errors %q, want %q", got, want)
		}
	}
}

func TestDefinitionWithoutStates(t *testing.T) {
	d, err := LoadHost([]byte(statesBase), Hooks())
	if err != nil {
		t.Fatal(err)
	}
	f, err := Resolve(d, envHost(nil), Overrides{})
	if err != nil {
		t.Fatal(err)
	}
	if r, ok := f.StateRules(); ok {
		t.Fatalf("StateRules = %v", r)
	}
}
