package main

import (
	"strings"
	"testing"

	"github.com/rommapp/grout/core/firmware"
)

func TestRenderEmulators(t *testing.T) {
	with := mustParse(t, strings.NewReplacer(`id = "nextui"`, `id = "aaa"`, `name = "NextUI"`, `name = "Alpha"`).Replace(minimal)+`
[emulators]
MGBA = { value = "mgba", src = "cores/mgba.cfg" }
GBA = { value = "gpsp", src = "a/b c.cfg" }
emulator_hook = "x_core"
`)
	without := mustParse(t, minimal)
	out := render([]*firmware.Definition{with, without})
	for _, want := range []string{
		"\n## Emulators\n",
		"Native only: NextUI.",
		"\n### Alpha\n",
		"Emulator hook: x_core",
		"| Folder | Emulator |",
		"| GBA | [gpsp](https://github.com/LoveRetro/NextUI/blob/v6.4.1/a/b%20c.cfg) |\n| MGBA | [mgba](https://github.com/LoveRetro/NextUI/blob/v6.4.1/cores/mgba.cfg) |",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if strings.Index(out, "## Emulators") < strings.Index(out, "## Platforms") {
		t.Error("emulators must follow platforms")
	}
}

func TestRenderOtherRepoSrc(t *testing.T) {
	d := mustParse(t, minimal+`
[retroarch]
config = { value = "{card}/ra.cfg", src = "github.com/x/tool@abc123/src/paths c.c" }
`)
	out := render([]*firmware.Definition{d})
	want := "[{card}/ra.cfg](https://github.com/x/tool/blob/abc123/src/paths%20c.c)"
	if !strings.Contains(out, want) {
		t.Errorf("missing %q", want)
	}
}

func TestRenderRetroArchCoreOptionsAndHook(t *testing.T) {
	d := mustParse(t, minimal+`
[retroarch]
config = { value = "{card}/ra.cfg", src = "ra.cfg" }
core_options = { value = "{card}/opts.cfg", src = "opts.cfg" }
hardcore_hook = "x_ra"
hardcore_keys = { value = ["cheevos_hardcore_mode_enable"], src = "ra.c" }
`)
	out := render([]*firmware.Definition{d})
	for _, want := range []string{"| hardcore keys | [cheevos_hardcore_mode_enable](https://github.com/LoveRetro/NextUI/blob/v6.4.1/ra.c) |", "| core options | [{card}/opts.cfg](https://github.com/LoveRetro/NextUI/blob/v6.4.1/opts.cfg) |", "| hardcore hook | hook: x_ra |"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestMatrixListsSaveRoots(t *testing.T) {
	d := mustParse(t, minimal+`
[emulators]
GBA = { value = "gpsp", src = "a.cfg" }
[emulators.save_roots.gba]
flycast = { value = "{bios}/dc", src = "a/b c.cfg" }
`)
	out := render([]*firmware.Definition{d})
	for _, want := range []string{
		"| Platform | Emulator | Save root |",
		"| gba | flycast | [{bios}/dc](https://github.com/LoveRetro/NextUI/blob/v6.4.1/a/b%20c.cfg) |",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
}
