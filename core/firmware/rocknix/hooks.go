package rocknix

import (
	"errors"
	"io/fs"
	"path"
	"regexp"
	"strings"

	"github.com/rommapp/grout/core/firmware/host"
)

const systemConf = ".config/system/configs/system.cfg"

var folderSystems = map[string]string{
	"coleco":  "colecovision",
	"fbneo":   "fbn",
	"odyssey": "odyssey2",
	"pc88":    "pc-8800",
	"pc98":    "pc-9800",
	"sgfx":    "supergrafx",
}

var aliases = map[string]string{
	"pcsx_rearmed32":    "pcsx_rearmed",
	"beetle_ngp":        "mednafen_ngp",
	"beetle_pce_fast":   "mednafen_pce_fast",
	"beetle_pcfx":       "mednafen_pcfx",
	"beetle_vb":         "mednafen_vb",
	"beetle_wswan":      "mednafen_wswan",
	"beetle_supergrafx": "mednafen_supergrafx",
}

var cheevosSystems = strings.Join([]string{
	"arcade", "arduboy", "atari2600", "atari7800", "atarilynx", "cdi", "colecovision", "cps1", "cps2", "cps3",
	"dreamcast", "famicom", "fbn", "fds", "gamegear", "gb", "gbh", "gba", "gbah", "gbav", "gbc", "gbch", "gbh",
	"genesis", "genh", "ggh", "intellivision", "mastersystem", "megacd", "megadrive", "megadrive-japan", "msx",
	"msx2", "n64", "nds", "neogeo", "neogeocd", "nes", "nesh", "ngp", "ngpc", "odyssey2", "3do", "pcengine",
	"pcenginecd", "pcfx", "pokemini", "psp", "psx", "ps2", "saturn", "sega32x", "segacd", "sfc", "sg-1000",
	"snes", "snesh", "snesmsu1", "supergrafx", "supervision", "tg16", "tg16cd", "vectrex", "virtualboy",
	"wonderswan", "wonderswancolor",
}, " ")

func system(folder string) string {
	if s, ok := folderSystems[folder]; ok {
		return s
	}
	return folder
}

type line struct{ key, value string }

func load(h host.Host, vars map[string]string) ([]line, error) {
	data, err := h.ReadFile(path.Join(vars["card"], systemConf))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []line
	for l := range strings.SplitSeq(string(data), "\n") {
		if k, v, ok := strings.Cut(l, "="); ok {
			out = append(out, line{k, v})
		}
	}
	return out, nil
}

func last(lines []line, key string) string {
	var v string
	for _, l := range lines {
		if l.key == key {
			v = l.value
		}
	}
	return v
}

func first(lines []line, keys ...string) string {
	for _, k := range keys {
		for _, l := range lines {
			if l.key == k && l.value != "" {
				return l.value
			}
		}
	}
	return ""
}

func Core(h host.Host, vars map[string]string, folder, romPath string) (string, bool) {
	lines, err := load(h, vars)
	if err != nil {
		return "", true
	}
	sys := system(folder)
	pick := func(key string) string {
		if romPath != "" {
			game := strings.NewReplacer("=", "", "#", "").Replace(path.Base(romPath))
			if v := last(lines, sys+`["`+game+`"].`+key); v != "" && v != "auto" {
				return v
			}
		}
		if v := last(lines, sys+"."+key); v != "auto" {
			return v
		}
		return ""
	}
	if emu := pick("emulator"); emu != "" && !strings.HasPrefix(emu, "retroarch") {
		return "", true
	}
	core := pick("core")
	if core == "" {
		return "", false
	}
	if a, ok := aliases[core]; ok {
		return a, true
	}
	return core, true
}

func setting(lines []line, key, sys, rom string) string {
	return first(lines, sys+`["`+rom+`"].`+key, sys+"."+key, "system."+key, key, "global."+key)
}

func Hardcore(h host.Host, vars map[string]string, emulator, contentPath string) (bool, bool, error) {
	rel, ok := strings.CutPrefix(contentPath, strings.TrimSuffix(vars["roms"], "/")+"/")
	if !ok {
		return false, false, nil
	}
	folder, _, ok := strings.Cut(rel, "/")
	if !ok || folder == "" {
		return false, false, nil
	}
	lines, err := load(h, vars)
	if err != nil {
		return false, false, err
	}
	sys, rom := system(folder), path.Base(contentPath)
	if setting(lines, "retroachievements", sys, rom) != "1" {
		return false, true, nil
	}
	if re, err := regexp.Compile(sys); err != nil || !re.MatchString(cheevosSystems) {
		return false, true, nil
	}
	if setting(lines, "netplay", sys, rom) == "1" {
		return false, true, nil
	}
	v := setting(lines, "retroachievements.hardcore", sys, rom)
	return v == "1" || v == "true", true, nil
}
