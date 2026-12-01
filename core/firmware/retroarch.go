package firmware

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"strconv"
	"strings"

	"github.com/rommapp/grout/core/firmware/host"
)

type RetroArchSettings struct {
	Hardcore bool
	Options  map[string]string
}

type HardcoreHook func(h host.Host, vars map[string]string, emulator, contentPath string) (hardcore, decided bool, err error)

const (
	coreOptionsFile    = "retroarch-core-options.cfg"
	coreOptionsPathKey = "core_options_path"
	cheevosKey         = "cheevos_enable"
	hardcoreKey        = "cheevos_hardcore_mode_enable"
)

func (f *Firmware) RetroArchSettings(emulator, contentPath string) (RetroArchSettings, error) {
	r := f.Def.RetroArch
	if r == nil {
		return RetroArchSettings{}, nil
	}
	catalog, err := KnownEmulators()
	if err != nil {
		return RetroArchSettings{}, err
	}
	library, ok := catalog.LibraryName(emulator)
	if !ok {
		return RetroArchSettings{}, nil
	}
	if r.Config == nil {
		return RetroArchSettings{}, nil
	}
	config, err := resolvePath("retroarch.config", *r.Config, f.Version, f.Host, f.vars(), f.reg)
	if err != nil {
		return RetroArchSettings{}, err
	}
	var layers []string
	if r.Overrides != nil {
		ov, err := resolvePath("retroarch.overrides", *r.Overrides, f.Version, f.Host, f.vars(), f.reg)
		if err != nil {
			return RetroArchSettings{}, err
		}
		game := strings.TrimSuffix(path.Base(contentPath), path.Ext(contentPath))
		dir := path.Base(path.Dir(contentPath))
		for _, name := range []string{library, dir, game} {
			layers = append(layers, path.Join(ov, library, name))
		}
	}

	settings := map[string]string{}
	if err := f.mergeCfg(settings, config); err != nil {
		return RetroArchSettings{}, err
	}
	for _, l := range layers {
		if err := f.mergeCfg(settings, l+".cfg"); err != nil {
			return RetroArchSettings{}, err
		}
	}

	optionsFile := path.Join(path.Dir(config), coreOptionsFile)
	if r.CoreOptions != nil {
		if optionsFile, err = resolvePath("retroarch.core_options", *r.CoreOptions, f.Version, f.Host, f.vars(), f.reg); err != nil {
			return RetroArchSettings{}, err
		}
	}
	if p := settings[coreOptionsPathKey]; p != "" {
		optionsFile = p
	}
	options := map[string]string{}
	if err := f.mergeCfg(options, optionsFile); err != nil {
		return RetroArchSettings{}, err
	}
	for _, l := range layers {
		if err := f.mergeCfg(options, l+".opt"); err != nil {
			return RetroArchSettings{}, err
		}
	}
	if r.HardcoreHook != "" {
		hook := f.reg.Hardcore[r.HardcoreHook]
		if hook == nil {
			return RetroArchSettings{}, fmt.Errorf("retroarch.hardcore_hook: hardcore hook %q is not registered", r.HardcoreHook)
		}
		hardcore, decided, err := hook(f.Host, f.vars(), emulator, contentPath)
		if err != nil {
			return RetroArchSettings{}, fmt.Errorf("retroarch.hardcore_hook %s: %w", r.HardcoreHook, err)
		}
		if decided {
			return RetroArchSettings{Hardcore: hardcore, Options: options}, nil
		}
	}
	keys := []string{cheevosKey, hardcoreKey}
	if r.HardcoreKeys != nil {
		if picked, ok := r.HardcoreKeys.Pick(f.Version); ok {
			keys = picked.Strings()
		}
	}
	hardcore := len(keys) > 0
	for _, k := range keys {
		hardcore = hardcore && settings[k] == "true"
	}
	return RetroArchSettings{Hardcore: hardcore, Options: options}, nil
}

func (f *Firmware) mergeCfg(dst map[string]string, p string) error {
	data, err := f.Host.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("retroarch: read %s: %w", p, err)
	}
	maps.Copy(dst, parseCfg(data))
	return nil
}

func parseCfg(data []byte) map[string]string {
	out := map[string]string{}
	s := bufio.NewScanner(bytes.NewReader(data))
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
			v = v[1 : len(v)-1]
		} else if u, err := strconv.Unquote(v); err == nil {
			v = u
		}
		if k != "" {
			out[k] = v
		}
	}
	return out
}
