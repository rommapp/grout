package sigil

import (
	"testing"

	binding "github.com/rommforge/argosy-sigil/bindings/go"
)

func layoutRow(t *testing.T, id, platform string) binding.Layout {
	t.Helper()
	rows, err := binding.Layouts(platform)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.ID == id && r.Platform != "" {
			return r
		}
	}
	for _, r := range rows {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("no %s row for %s", id, platform)
	return binding.Layout{}
}

func optionOf(t *testing.T, row binding.Layout, key string) binding.LayoutOption {
	t.Helper()
	for _, o := range row.Options {
		if o.Key == key {
			return o
		}
	}
	t.Fatalf("%s has no option %s", row.ID, key)
	return binding.LayoutOption{}
}

func TestLayoutOptionsDefaults(t *testing.T) {
	row := layoutRow(t, "genesis_plus_gx", "segacd")
	got, err := LayoutOptions("genesis_plus_gx", "segacd", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := optionOf(t, row, "genesis_plus_gx_region_detect").Default
	if got["genesis_plus_gx_region_detect"] != want {
		t.Fatalf("%v, want region %q", got, want)
	}
	if len(got) != len(row.Options) {
		t.Fatalf("%v, want every option of %v", got, row.Options)
	}
}

func TestLayoutOptionsReadValueWins(t *testing.T) {
	opt := optionOf(t, layoutRow(t, "pcsx_rearmed", "psx"), "pcsx_rearmed_memcard2")
	var pick string
	for _, v := range opt.Values {
		if v != opt.Default {
			pick = v
		}
	}
	got, err := LayoutOptions("pcsx_rearmed", "psx", map[string]string{"pcsx_rearmed_memcard2": pick})
	if err != nil || got["pcsx_rearmed_memcard2"] != pick {
		t.Fatalf("%v %v, want %q", got, err, pick)
	}
}

func TestLayoutOptionsInvalidValueFallsBack(t *testing.T) {
	opt := optionOf(t, layoutRow(t, "pcsx_rearmed", "psx"), "pcsx_rearmed_memcard2")
	got, err := LayoutOptions("pcsx_rearmed", "psx", map[string]string{"pcsx_rearmed_memcard2": "nonsense"})
	if err != nil || got["pcsx_rearmed_memcard2"] != opt.Default {
		t.Fatalf("%v %v, want %q", got, err, opt.Default)
	}
}

func TestLayoutOptionsFreeFormValueKept(t *testing.T) {
	got, err := LayoutOptions("mednafen_psx", "psx", map[string]string{"beetle_psx_memcard_left_index": "7"})
	if err != nil || got["beetle_psx_memcard_left_index"] != "7" {
		t.Fatalf("%v %v", got, err)
	}
}

func TestLayoutOptionsDropsUnnamed(t *testing.T) {
	got, err := LayoutOptions("pcsx_rearmed", "psx", map[string]string{"video_scale": "3"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got["video_scale"]; ok {
		t.Fatalf("%v", got)
	}
}

func TestLayoutOptionsUnknownLayout(t *testing.T) {
	got, err := LayoutOptions("snes9x", "snes", map[string]string{"x": "y"})
	if err != nil || len(got) != 0 {
		t.Fatalf("%v %v", got, err)
	}
}

func TestLayoutOptionsPlatformRow(t *testing.T) {
	cube, err := LayoutOptions("dolphin", "ngc", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range layoutRow(t, "dolphin", "gamecube").Options {
		if _, ok := cube[o.Key]; !ok && o.Default != "" {
			t.Fatalf("gamecube %v lacks %s", cube, o.Key)
		}
	}
	wii, err := LayoutOptions("dolphin", "wii", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(wii) != len(layoutRow(t, "dolphin", "wii").Options) {
		t.Fatalf("wii %v", wii)
	}
}
