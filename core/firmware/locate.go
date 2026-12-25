package firmware

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

type SaveLocation struct {
	Dir       string
	Label     string
	Source    string
	Preferred bool
	Emulator  string
}

type Dropped struct {
	Slug   string
	Dir    string
	Reason string
}

var validSaveExtensions = map[string]bool{
	".srm": true,
	".sav": true,
	".dsv": true,
	".mcr": true,
	".mcd": true,
	".brm": true,
	".eep": true,
	".sra": true,
	".fla": true,
	".mpk": true,
	".nv":  true,
}

func (f *Firmware) IsSaveData(name, stem string) bool {
	ext := strings.ToLower(path.Ext(name))
	if validSaveExtensions[ext] {
		return true
	}
	if slot, ok := strings.CutPrefix(ext, ".state"); ok && strings.Trim(slot, "0123456789") == "" {
		return true
	}
	rules, ok := f.StateRules()
	if !ok {
		return false
	}
	_, _, matched := rules.ForStem(stem).Match(name)
	return matched
}

func (f *Firmware) RomDirs(slug string) []string {
	if v, ok := f.Overrides.RomFolders[slug]; ok && v != "" {
		return []string{path.Join(f.Roms, v)}
	}
	var out []string
	for _, r := range f.Rows()[slug].Roms {
		out = append(out, path.Join(f.Roms, r))
	}
	return out
}

func Tag(folder string) string {
	var b strings.Builder
	rest := folder
	for {
		open := strings.IndexByte(rest, '(')
		if open < 0 {
			break
		}
		end := strings.IndexByte(rest[open:], ')')
		if end < 0 {
			break
		}
		b.WriteString(rest[open+1 : open+end])
		rest = rest[open+end+1:]
	}
	return b.String()
}

func (f *Firmware) SaveLocations(slug, romPath string) ([]SaveLocation, []Dropped) {
	romDir := path.Clean(path.Dir(romPath))
	layout, _ := f.Def.Saves.Layout.Pick(f.Version)
	if layout.String() == "beside-roms" {
		emulator := f.EmulatorFor(path.Base(romDir), romPath)
		return []SaveLocation{f.location(f.rootOr(slug, romDir, emulator), romDir, "definition", false, emulator)}, nil
	}

	var defs []string
	emulatorOf := map[string]string{}
	if row, ok := f.Rows()[slug]; ok {
		for _, s := range row.Saves {
			dir := path.Join(f.Saves, s)
			defs = append(defs, dir)
			emulatorOf[dir] = f.EmulatorFor(s, romPath)
		}
	}
	defs = f.tagFirst(defs, path.Base(romDir))

	var hookDirs []string
	preferred := false
	if name := f.Def.Saves.ExtraFoldersHook; name != "" {
		folders, pref := f.reg.Folders[name](f.Host, path.Base(romDir))
		preferred = pref
		catalog, _ := KnownEmulators()
		for _, x := range folders {
			d := x.Dir
			if !path.IsAbs(d) {
				d = path.Join(f.Saves, d)
			}
			d = path.Clean(d)
			hookDirs = append(hookDirs, d)
			if _, seen := emulatorOf[d]; !seen && catalog.Known(x.Emulator) {
				emulatorOf[d] = x.Emulator
			}
		}
	}

	var dropped []Dropped
	var overrideDir string
	if v, ok := f.Overrides.SaveFolders[slug]; ok && v != "" {
		dir := path.Join(f.Saves, v)
		if _, err := f.Host.Stat(dir); err != nil {
			dropped = append(dropped, Dropped{Slug: slug, Dir: dir, Reason: "override folder does not exist"})
		} else {
			overrideDir = dir
			if id := f.EmulatorFor(v, romPath); id != "" {
				emulatorOf[dir] = id
			} else if len(defs) > 0 {
				emulatorOf[dir] = emulatorOf[defs[0]]
			}
		}
	}

	var locs []SaveLocation
	seen := map[string]bool{}
	add := func(dir, source string, pref bool) {
		emulator := emulatorOf[dir]
		target := dir
		if source != "override" {
			target = f.rootOr(slug, dir, emulator)
		}
		if seen[target] {
			return
		}
		seen[target] = true
		locs = append(locs, f.location(target, dir, source, pref, emulator))
	}
	if preferred {
		for _, d := range hookDirs {
			add(d, "hook", true)
		}
	}
	if overrideDir != "" {
		add(overrideDir, "override", false)
	}
	for _, d := range defs {
		add(d, "definition", false)
	}
	if !preferred {
		for _, d := range hookDirs {
			add(d, "hook", false)
		}
	}
	return locs, dropped
}

func (f *Firmware) EmulatorFor(folder, romPath string) string {
	if name := f.Def.Emulators.Hook; name != "" {
		if hook := f.reg.Emulator[name]; hook != nil {
			if id, ok := hook(f.Host, f.vars(), folder, romPath); ok {
				if catalog, err := KnownEmulators(); err != nil || !catalog.Known(id) || catalog.Standalone(id) {
					return ""
				}
				return id
			}
		}
	}
	fact, ok := f.Def.Emulators.Entries[folder]
	if !ok {
		return ""
	}
	picked, ok := fact.Pick(f.Version)
	if !ok {
		return ""
	}
	return picked.String()
}

func (f *Firmware) SaveRoot(slug, emulator string) (string, bool, error) {
	fact, ok := f.Def.Emulators.SaveRoots[slug][emulator]
	if !ok {
		return "", false, nil
	}
	if _, ok := fact.Pick(f.Version); !ok {
		return "", false, nil
	}
	key := "emulators.save_roots." + slug + "." + emulator
	dir, err := resolvePath(key, fact, f.Version, f.Host, f.vars(), f.reg)
	if err != nil {
		return "", false, err
	}
	dir = path.Clean(dir)
	if !path.IsAbs(dir) {
		return "", false, fmt.Errorf("%s: %q is not an absolute path", key, dir)
	}
	return dir, true, nil
}

func (f *Firmware) rootOr(slug, dir, emulator string) string {
	if root, ok, err := f.SaveRoot(slug, emulator); err == nil && ok {
		return root
	}
	return dir
}

func (f *Firmware) vars() map[string]string {
	return map[string]string{"card": f.Card, "roms": f.Roms, "bios": f.Bios, "saves": f.Saves, "device": f.Device, "muos_rom_storage": f.Overrides.MuOSRomStorage}
}

func (f *Firmware) location(dir, labelDir, source string, preferred bool, emulator string) SaveLocation {
	label := path.Base(labelDir)
	if name := f.Def.Saves.LabelHook; name != "" {
		label = f.reg.Label[name](relSlash(f.Saves, labelDir))
	}
	return SaveLocation{Dir: dir, Label: label, Source: source, Preferred: preferred, Emulator: emulator}
}

func (f *Firmware) tagFirst(dirs []string, parent string) []string {
	tag := Tag(parent)
	for i, d := range dirs {
		base := path.Base(d)
		if strings.EqualFold(base, parent) || (tag != "" && strings.EqualFold(base, tag)) {
			out := make([]string, 0, len(dirs))
			out = append(out, d)
			out = append(out, dirs[:i]...)
			return append(out, dirs[i+1:]...)
		}
	}
	return dirs
}

func (f *Firmware) SaveName(romFile, dir string) string {
	if name := f.Def.Saves.NamingHook; name != "" {
		vars := map[string]string{"card": f.Card, "roms": f.Roms, "bios": f.Bios, "saves": f.Saves}
		if keep, ext, ok := f.reg.Naming[name](f.Host, vars); ok {
			return saveFileName(romFile, ext, keep)
		}
	}
	if keep, ext, ok := f.inferSaveName(romFile, dir); ok {
		return saveFileName(romFile, ext, keep)
	}
	naming, _ := f.Def.Saves.Naming.Pick(f.Version)
	keep, ext := naming.String() == "keep-rom-ext", "srm"
	if keep {
		ext = "sav"
	}
	if picked, ok := f.Def.Saves.SaveExt.Pick(f.Version); ok && picked.String() != "" {
		ext = picked.String()
	}
	return saveFileName(romFile, ext, keep)
}

func saveExtValues() []string {
	out := make([]string, 0, len(validSaveExtensions))
	for ext := range validSaveExtensions {
		out = append(out, strings.TrimPrefix(ext, "."))
	}
	slices.Sort(out)
	return out
}

func saveFileName(romFile, ext string, keepRomExt bool) string {
	ext = strings.TrimPrefix(ext, ".")
	if keepRomExt {
		return romFile + "." + ext
	}
	return strings.TrimSuffix(romFile, path.Ext(romFile)) + "." + ext
}

func (f *Firmware) inferSaveName(romFile, dir string) (keep bool, ext string, ok bool) {
	entries, err := f.Host.ReadDir(dir)
	if err != nil {
		return false, "", false
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		saveExt := path.Ext(name)
		if !validSaveExtensions[strings.ToLower(saveExt)] {
			continue
		}
		if !ok {
			ext = saveExt
			ok = true
		}
		stem := strings.TrimSuffix(name, saveExt)
		if inner := path.Ext(stem); inner != "" && strings.EqualFold(inner, path.Ext(romFile)) {
			return true, saveExt, true
		}
	}
	return false, ext, ok
}

func relSlash(base, target string) string {
	b := strings.Split(strings.Trim(path.Clean(base), "/"), "/")
	t := strings.Split(strings.Trim(path.Clean(target), "/"), "/")
	i := 0
	for i < len(b) && i < len(t) && b[i] == t[i] {
		i++
	}
	var parts []string
	for range b[i:] {
		parts = append(parts, "..")
	}
	parts = append(parts, t[i:]...)
	return strings.Join(parts, "/")
}
