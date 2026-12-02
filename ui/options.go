package ui

import (
	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/rommapp/grout/core/firmware"
)

const themeColor uint32 = 0x007C77

func orientationFor(rotation int) gaba.DisplayOrientation {
	switch rotation {
	case 90:
		return gaba.OrientationRotate90
	case 180:
		return gaba.OrientationRotate180
	case 270:
		return gaba.OrientationRotate270
	}
	return gaba.OrientationNormal
}

func gabaOptions(fw *firmware.Firmware, swapFace bool) gaba.Options {
	quirks := fw.Quirks()
	return gaba.Options{
		WindowTitle:          "Grout",
		ShowBackground:       true,
		PrimaryThemeColorHex: themeColor,
		IsNextUI:             fw.Def.ID == "nextui",
		FlipFaceButtons:      swapFace,
		DisplayOrientation:   orientationFor(quirks.Rotation),
		DisabledInputSources: gaba.DisabledInputSources{
			Keyboard: quirks.DisableKeyboardJoystick,
			Joystick: quirks.DisableKeyboardJoystick,
		},
	}
}
