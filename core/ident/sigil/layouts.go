package sigil

import (
	"slices"

	binding "github.com/rommforge/argosy-sigil/bindings/go"

	"github.com/rommapp/grout/core/ident"
)

func LayoutOptions(layout, rommSlug string, read map[string]string) (map[string]string, error) {
	platform, ok := ident.Platform(rommSlug)
	if !ok {
		platform = rommSlug
	}
	rows, err := binding.Layouts(platform)
	if err != nil {
		return nil, err
	}
	var row *binding.Layout
	for i := range rows {
		r := &rows[i]
		if r.ID != layout {
			continue
		}
		if r.Platform != "" {
			row = r
			break
		}
		if row == nil {
			row = r
		}
	}
	out := map[string]string{}
	if row == nil {
		return out, nil
	}
	for _, o := range row.Options {
		v := read[o.Key]
		if v == "" || (len(o.Values) > 0 && !slices.Contains(o.Values, v)) {
			v = o.Default
		}
		if v != "" {
			out[o.Key] = v
		}
	}
	return out, nil
}
