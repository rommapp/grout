package sigil

import (
	"slices"
	"testing"

	binding "github.com/rommforge/argosy-sigil/bindings/go"

	"github.com/rommapp/grout/core/firmware"
)

func TestCatalogLayoutsMatchSigil(t *testing.T) {
	c, err := firmware.KnownEmulators()
	if err != nil {
		t.Fatal(err)
	}
	layouts, err := binding.Layouts("")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, l := range layouts {
		ids = append(ids, l.ID)
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	if !slices.Equal(c.Layouts, ids) {
		t.Fatalf("catalog layouts = %v\nsigil layouts = %v", c.Layouts, ids)
	}
}
