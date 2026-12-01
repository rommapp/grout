package spruce

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/rommapp/grout/core/firmware/host"
)

const (
	raConfigDir  = "Saves/ra-configs"
	spruceConfig = "Saves/spruce/spruce-config.json"
)

func RetroArchConfig(h host.Host, vars map[string]string) (string, error) {
	platform := h.Getenv("PLATFORM")
	if platform == "" {
		return "", errors.New("PLATFORM is not set")
	}
	cfg := func(name string) string {
		return path.Join(vars["card"], raConfigDir, "retroarch-"+name+".cfg")
	}
	for _, name := range []string{platform, h.Getenv("PLATFORM_PARENT")} {
		if name == "" {
			continue
		}
		if _, err := h.Stat(cfg(name)); err == nil {
			return cfg(name), nil
		}
	}
	return cfg(platform), nil
}

type selected struct {
	Selected string `json:"selected"`
}

type config struct {
	MenuOptions struct {
		Cheevos struct {
			Mode  selected `json:"modeToggle"`
			Proxy selected `json:"enableOfflineProxy"`
		} `json:"RetroAchievements Settings"`
	} `json:"menuOptions"`
}

func Hardcore(h host.Host, vars map[string]string, emulator, contentPath string) (bool, bool, error) {
	p := path.Join(vars["card"], spruceConfig)
	data, err := h.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	var c config
	if err := json.Unmarshal(data, &c); err != nil {
		return false, false, fmt.Errorf("%s: %w", p, err)
	}
	switch c.MenuOptions.Cheevos.Mode.Selected {
	case "Hardcore":
		return c.MenuOptions.Cheevos.Proxy.Selected != "True", true, nil
	case "Casual", "Softcore", "Disabled":
		return false, true, nil
	}
	return false, false, nil
}
