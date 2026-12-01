package knulli

import (
	"bufio"
	"bytes"
	"errors"
	"io/fs"
	"path"
	"regexp"
	"strings"

	"github.com/rommapp/grout/core/firmware/host"
)

const (
	confFile  = "system/knulli.conf"
	boardFile = "/usr/share/knulli/configgen/configgen-defaults-arch.yml"
)

var aliases = map[string]string{
	"genesisplusgx":    "genesis_plus_gx",
	"mame078plus":      "mame2003_plus",
	"pce":              "mednafen_pce",
	"pce_fast":         "mednafen_pce_fast",
	"pcfx":             "mednafen_pcfx",
	"vb":               "mednafen_vb",
	"mupen64plus-next": "mupen64plus_next",
	"vba-m":            "vbam",
}

var cheevosCores = []string{
	"arduous", "beetle-saturn", "blastem", "bluemsx", "bsnes", "bsnes_hd", "cap32", "desmume", "duckstation",
	"fbneo", "fceumm", "flycast", "flycastvl", "freechaf", "freeintv", "gambatte", "genesisplusgx",
	"genesisplusgx-wide", "handy", "kronos", "mednafen_lynx", "mednafen_ngp", "mednafen_psx",
	"mednafen_supergrafx", "mednafen_wswan", "melonds", "mesen", "mesens", "mgba", "mupen64plus-next", "neocd",
	"o2em", "opera", "parallel_n64", "pce", "pce_fast", "pcfx", "pcsx_rearmed", "picodrive", "pokemini", "potator",
	"ppsspp", "prosystem", "quasi88", "snes9x", "sameduck", "snes9x_next", "stella", "stella2014", "swanstation",
	"uzem", "vb", "vba-m", "vecx", "virtualjaguar", "wasm4",
}

var cheevosIDs = func() map[string]bool {
	ids := map[string]bool{}
	for _, c := range cheevosCores {
		ids[id(c)] = true
	}
	return ids
}()

var unsafeRun = regexp.MustCompile(`[^A-Za-z0-9-.]+`)

func id(core string) string {
	if a, ok := aliases[core]; ok {
		return a
	}
	return core
}

func protect(s string) string {
	return unsafeRun.ReplaceAllString(s, "_")
}

type settings map[string]string

func load(h host.Host, vars map[string]string) (settings, error) {
	data, err := h.ReadFile(path.Join(vars["card"], confFile))
	if errors.Is(err, fs.ErrNotExist) {
		return settings{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := settings{}
	s := bufio.NewScanner(bytes.NewReader(data))
	for s.Scan() {
		line := s.Text()
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || trimmed[0] == '#' || trimmed[0] == ';' {
			continue
		}
		i := strings.IndexAny(trimmed, "=:")
		if i < 0 {
			continue
		}
		out[protect(strings.TrimSpace(trimmed[:i]))] = strings.TrimSpace(trimmed[i+1:])
	}
	return out, s.Err()
}

func (c settings) get(key string, scopes ...string) (string, bool) {
	var value string
	var found bool
	for _, scope := range scopes {
		v, ok := c[protect(scope)+"."+key]
		if !ok || v == "" || v == "default" || v == "auto" {
			continue
		}
		value, found = v, true
	}
	return value, found
}

func (c settings) on(key string, scopes ...string) bool {
	v, _ := c.get(key, scopes...)
	switch strings.ToLower(v) {
	case "1", "true", "on", "enabled":
		return true
	}
	return false
}

func boardDefaults(h host.Host, system string) (emulator, core string, err error) {
	data, err := h.ReadFile(boardFile)
	if errors.Is(err, fs.ErrNotExist) {
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	inside := false
	for line := range strings.SplitSeq(string(data), "\n") {
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		if line[0] != ' ' {
			inside = strings.TrimSpace(line) == system+":"
			continue
		}
		if !inside || strings.HasPrefix(line, "   ") {
			continue
		}
		k, v, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		switch k {
		case "emulator":
			emulator = v
		case "core":
			core = v
		}
	}
	return emulator, core, nil
}

func Core(h host.Host, vars map[string]string, folder, romPath string) (string, bool) {
	if strings.Contains(folder, "/") {
		return "", false
	}
	emulator, core, err := boardDefaults(h, folder)
	if err != nil {
		return "", true
	}
	c, err := load(h, vars)
	if err != nil {
		return "", true
	}
	scopes := []string{"global", folder}
	if romPath != "" {
		game := strings.NewReplacer("=", "", "#", "").Replace(path.Base(romPath))
		scopes = append(scopes, folder+`.folder["`+path.Dir(romPath)+`"]`, folder+`["`+game+`"]`)
	}
	if v, ok := c.get("emulator", scopes...); ok {
		emulator = v
	}
	if v, ok := c.get("core", scopes...); ok {
		core = v
	}
	if emulator != "" && emulator != "libretro" {
		return "", true
	}
	if core == "" {
		return "", false
	}
	return id(core), true
}

func Hardcore(h host.Host, vars map[string]string, emulator, contentPath string) (bool, bool, error) {
	rel, ok := strings.CutPrefix(contentPath, strings.TrimSuffix(vars["roms"], "/")+"/")
	if !ok {
		return false, false, nil
	}
	system, _, ok := strings.Cut(rel, "/")
	if !ok || system == "" {
		return false, false, nil
	}
	c, err := load(h, vars)
	if err != nil {
		return false, false, err
	}
	game := strings.NewReplacer("=", "", "#", "").Replace(path.Base(contentPath))
	scopes := []string{"global", system, system + `.folder["` + path.Dir(contentPath) + `"]`, system + `["` + game + `"]`}
	if !c.on("retroachievements", scopes...) {
		return false, true, nil
	}
	if !cheevosIDs[emulator] && !c.on("cheevos_force", scopes...) {
		return false, true, nil
	}
	return c.on("retroachievements.hardcore", scopes...), true, nil
}
