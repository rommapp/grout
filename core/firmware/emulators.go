package firmware

import (
	_ "embed"
	"fmt"
	"slices"

	"github.com/BurntSushi/toml"
)

//go:embed emulators.toml
var emulatorCatalog []byte

type Catalog struct {
	SigilRef      string
	Layouts       []string
	StandaloneIDs []string
	LibretroRepo  string
	LibretroRef   string
	Cores         map[string]string
}

type catalogFile struct {
	Sigil struct {
		Ref        string   `toml:"ref"`
		Layouts    []string `toml:"layouts"`
		Standalone []string `toml:"standalone"`
	} `toml:"sigil"`
	Libretro struct {
		Repo  string            `toml:"repo"`
		Ref   string            `toml:"ref"`
		Cores map[string]string `toml:"cores"`
	} `toml:"libretro"`
}

func KnownEmulators() (Catalog, error) {
	return DecodeCatalog(emulatorCatalog)
}

func DecodeCatalog(data []byte) (Catalog, error) {
	var f catalogFile
	md, err := toml.Decode(string(data), &f)
	if err != nil {
		return Catalog{}, fmt.Errorf("emulators.toml: %w", err)
	}
	if un := md.Undecoded(); len(un) > 0 {
		return Catalog{}, fmt.Errorf("emulators.toml: unknown keys: %v", un)
	}
	return Catalog{
		SigilRef:      f.Sigil.Ref,
		Layouts:       f.Sigil.Layouts,
		StandaloneIDs: f.Sigil.Standalone,
		LibretroRepo:  f.Libretro.Repo,
		LibretroRef:   f.Libretro.Ref,
		Cores:         f.Libretro.Cores,
	}, nil
}

func (c Catalog) Known(id string) bool {
	if id == "" {
		return false
	}
	if _, ok := c.Cores[id]; ok {
		return true
	}
	_, found := slices.BinarySearch(c.Layouts, id)
	return found
}

func (c Catalog) Standalone(id string) bool {
	return slices.Contains(c.StandaloneIDs, id)
}

func (c Catalog) LibraryName(id string) (string, bool) {
	if c.Standalone(id) {
		return "", false
	}
	name, ok := c.Cores[id]
	return name, ok
}
