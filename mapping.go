package grout

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/firmware"
	"github.com/rommapp/grout/core/firmware/host"
	"github.com/rommapp/grout/core/romm"
)

type MappingKind string

const (
	MappingSkip   MappingKind = "skip"
	MappingFolder MappingKind = "folder"
	MappingCreate MappingKind = "create"
	MappingCustom MappingKind = "custom"
)

func MappingKinds() []MappingKind {
	return []MappingKind{MappingSkip, MappingFolder, MappingCreate, MappingCustom}
}

type MappingOption struct {
	Kind         MappingKind
	RelativePath string
}

type MappingChoice struct {
	FSSlug   string
	Slug     string
	Name     string
	RomCount int
	Options  []MappingOption
	Selected int
}

type Mapping struct {
	RomsFound bool
	Platforms []MappingChoice
}

type MappingPick struct {
	FSSlug       string
	Slug         string
	RelativePath string
}

var (
	errBadMappingPath = errors.New("mapping path must stay inside the ROM folder")
	errNoMappingSlug  = errors.New("mapping needs a platform slug")
)

func (g *Grout) MappingChoices(ctx context.Context) (Mapping, error) {
	ctx, end, err := g.begin(ctx)
	if err != nil {
		return Mapping{}, err
	}
	defer end()
	cfg, _ := g.settings()
	h, err := requireHost(cfg)
	if err != nil {
		return Mapping{}, err
	}
	if h.Token == "" {
		return Mapping{}, newError(CodeNotConfigured, errNoToken)
	}
	fw := g.Firmware()
	if _, err := fw.Host.Stat(fw.Roms); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Mapping{}, nil
		}
		return Mapping{}, newError(CodeStorage, err)
	}
	platforms, err := hostClient(cfg, h).Platforms(ctx)
	if err != nil {
		return Mapping{}, classify(ctx, err, CodeServerUnreachable)
	}
	slices.SortFunc(platforms, func(a, b romm.Platform) int {
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return a.ID - b.ID
	})
	out := Mapping{RomsFound: true, Platforms: make([]MappingChoice, 0, len(platforms))}
	for _, p := range platforms {
		out.Platforms = append(out.Platforms, mappingChoice(fw, cfg, p))
	}
	return out, nil
}

func mappingChoice(fw *firmware.Firmware, cfg *config.Config, p romm.Platform) MappingChoice {
	options := []MappingOption{{Kind: MappingSkip}}
	firstFolder := -1
	for _, dir := range fw.RomDirs(p.Slug) {
		rel := strings.TrimPrefix(dir, fw.Roms+"/")
		kind := MappingCreate
		if _, err := fw.Host.Stat(dir); err == nil {
			kind = MappingFolder
			if firstFolder < 0 {
				firstFolder = len(options)
			}
		}
		options = append(options, MappingOption{Kind: kind, RelativePath: rel})
	}
	custom := len(options)
	options = append(options, MappingOption{Kind: MappingCustom})
	selected := 0
	if firstFolder >= 0 {
		selected = firstFolder
	}
	if m, ok := cfg.DirectoryMappings[p.FSSlug]; ok && m.RelativePath != "" {
		selected = custom
		options[custom].RelativePath = m.RelativePath
		for i, o := range options[:custom] {
			if o.Kind != MappingSkip && o.RelativePath == m.RelativePath {
				selected = i
				options[custom].RelativePath = ""
				break
			}
		}
	}
	return MappingChoice{
		FSSlug:   p.FSSlug,
		Slug:     p.Slug,
		Name:     p.Name,
		RomCount: p.RomCount,
		Options:  options,
		Selected: selected,
	}
}

func validMappingPath(rel string) bool {
	if rel == "" || path.IsAbs(rel) {
		return false
	}
	c := path.Clean(rel)
	return c != ".." && !strings.HasPrefix(c, "../")
}

func (g *Grout) SaveMappings(ctx context.Context, picks []MappingPick) error {
	_, end, err := g.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer end()
	for _, p := range picks {
		if p.FSSlug == "" {
			return newError(CodeBadRequest, errNoMappingSlug)
		}
		if !validMappingPath(p.RelativePath) {
			return newError(CodeBadRequest, errBadMappingPath)
		}
	}
	fw := g.Firmware()
	w, ok := fw.Host.(host.Writable)
	if !ok {
		return newError(CodeStorage, errReadOnly)
	}
	mappings := make(map[string]config.DirectoryMapping, len(picks))
	for _, p := range picks {
		real, err := w.Real(path.Join(fw.Roms, p.RelativePath))
		if err != nil {
			return newError(CodeStorage, err)
		}
		if err := os.MkdirAll(real, 0o755); err != nil {
			return newError(CodeStorage, err)
		}
		mappings[p.FSSlug] = config.DirectoryMapping{RomMSlug: p.Slug, RelativePath: p.RelativePath}
	}
	return g.update(func(c *config.Config) error {
		c.DirectoryMappings = mappings
		return nil
	})
}
