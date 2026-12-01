package firmware

import "testing"

func TestKnownEmulatorsDecodes(t *testing.T) {
	c, err := KnownEmulators()
	if err != nil {
		t.Fatal(err)
	}
	if c.SigilRef != "4d94424" {
		t.Fatalf("SigilRef = %q, want 4d94424", c.SigilRef)
	}
	for _, id := range []string{"pcsx_rearmed", "ppsspp_standalone", "snes9x"} {
		if !c.Known(id) {
			t.Errorf("Known(%q) = false", id)
		}
	}
	for _, id := range []string{"PCSX-ReARMed", ""} {
		if c.Known(id) {
			t.Errorf("Known(%q) = true", id)
		}
	}
	if name, ok := c.LibraryName("pcsx_rearmed"); !ok || name != "PCSX-ReARMed" {
		t.Errorf("LibraryName(pcsx_rearmed) = %q, %v", name, ok)
	}
	if _, ok := c.LibraryName("ppsspp_standalone"); ok {
		t.Error("LibraryName(ppsspp_standalone) ok")
	}
	if !c.Standalone("duckstation") || c.Standalone("pcsx_rearmed") {
		t.Errorf("Standalone(duckstation) = %v, Standalone(pcsx_rearmed) = %v", c.Standalone("duckstation"), c.Standalone("pcsx_rearmed"))
	}
	if _, ok := c.LibraryName("duckstation"); ok {
		t.Error("LibraryName(duckstation) ok for a standalone layout")
	}
}
