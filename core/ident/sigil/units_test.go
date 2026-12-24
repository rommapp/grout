package sigil

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"

	binding "github.com/rommforge/argosy-sigil/bindings/go"

	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync/engine"
)

func unitRequest(root string) engine.UnitRequest {
	return engine.UnitRequest{
		Emulator: "gambatte",
		Content:  "/Roms/GB/Game.gb",
		Root:     root,
		Game:     engine.Identity{Platform: "gb"},
	}
}

func TestUnitsCollectLibretroDefault(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "Game.srm"), []byte("sram"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Units{}.Collect(unitRequest(root))
	if err != nil {
		t.Fatal(err)
	}
	sum := md5.Sum([]byte("sram"))
	if got.Shape != romm.ShapeSingle || string(got.Data) != "sram" || got.Hashes.Content != hex.EncodeToString(sum[:]) {
		t.Fatalf("got %+v", got)
	}
}

func TestUnitsCollectNoSave(t *testing.T) {
	got, err := Units{}.Collect(unitRequest(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	if got.Data != nil {
		t.Fatalf("got %+v", got)
	}
}

func TestUnitsRestoreRoundTrip(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "Game.srm"), []byte("sram"), 0o644); err != nil {
		t.Fatal(err)
	}
	collected, err := Units{}.Collect(unitRequest(src))
	if err != nil {
		t.Fatal(err)
	}
	dst := t.TempDir()
	restored, err := Units{}.Restore(collected.Data, unitRequest(dst))
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dst, "Game.srm"))
	if err != nil || string(b) != "sram" {
		t.Fatalf("file %q err %v", b, err)
	}
	if restored.Hashes != collected.Hashes {
		t.Fatalf("hashes %+v vs %+v", restored.Hashes, collected.Hashes)
	}
}

func TestUnitsPrimaryExpected(t *testing.T) {
	root := t.TempDir()
	got, err := Units{}.Primary(unitRequest(root))
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root, "Game.srm"); got != want {
		t.Fatalf("got %q", got)
	}
}

func TestUnitsMapsErrors(t *testing.T) {
	cases := []struct {
		in                     error
		choice, lost, nolayout bool
	}{
		{binding.ErrAmbiguous, true, false, false},
		{&binding.ProblemError{Err: binding.ErrAmbiguous, Problem: "a\nb"}, true, false, false},
		{binding.ErrConflict, false, true, false},
		{binding.ErrUnsupportedFormat, false, false, true},
		{binding.ErrUnknownPlatform, false, false, true},
		{binding.ErrIO, false, false, false},
	}
	for _, c := range cases {
		err := mapError(c.in)
		if errors.Is(err, engine.ErrNeedsChoice) != c.choice || errors.Is(err, engine.ErrLocalChanged) != c.lost || errors.Is(err, engine.ErrNoLayout) != c.nolayout {
			t.Fatalf("%v mapped to %v", c.in, err)
		}
	}
}

func TestUnitsRestoreBadUnitIsNotNoLayout(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "Game.srm"), []byte("sram"), 0o644); err != nil {
		t.Fatal(err)
	}
	collected, err := Units{}.Collect(unitRequest(src))
	if err != nil {
		t.Fatal(err)
	}
	r := unitRequest(t.TempDir())
	r.Emulator = "fceumm"
	r.Content = "/Roms/NES/Game.nes"
	r.Game = engine.Identity{Platform: "nes"}
	_, err = Units{}.Restore(collected.Data, r)
	if err == nil {
		t.Fatal("restored")
	}
	if errors.Is(err, engine.ErrNoLayout) {
		t.Fatalf("got %v", err)
	}
	if !errors.Is(err, binding.ErrUnsupportedFormat) {
		t.Fatalf("lost sigil error: %v", err)
	}
}

func TestUnitsCollectNESIsNoLayout(t *testing.T) {
	r := unitRequest(t.TempDir())
	r.Emulator = "fceumm"
	r.Content = "/Roms/NES/Game.nes"
	r.Game = engine.Identity{Platform: "nes"}
	_, err := Units{}.Collect(r)
	if !errors.Is(err, engine.ErrNoLayout) {
		t.Fatalf("got %v", err)
	}
}
