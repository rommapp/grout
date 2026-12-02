package ui

import (
	"testing"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/rommapp/grout/core/firmware"
)

func loadFirmware(t *testing.T, id string) *firmware.Firmware {
	t.Helper()
	d, err := firmware.Load(id)
	if err != nil {
		t.Fatal(err)
	}
	return &firmware.Firmware{Def: d, Device: "x"}
}

func TestGabaOptions(t *testing.T) {
	next := loadFirmware(t, "nextui")
	opts := gabaOptions(next, true)
	if !opts.IsNextUI {
		t.Error("IsNextUI should be true for nextui")
	}
	if !opts.FlipFaceButtons {
		t.Error("FlipFaceButtons should follow swapFace")
	}
	if opts.PrimaryThemeColorHex != 0x007C77 || !opts.ShowBackground || opts.WindowTitle != "Grout" {
		t.Errorf("unexpected theme options: %+v", opts)
	}
	if opts.DisplayOrientation != gaba.OrientationNormal {
		t.Errorf("orientation = %v, want normal", opts.DisplayOrientation)
	}
	if opts.DisabledInputSources.Keyboard || opts.DisabledInputSources.Joystick {
		t.Error("no input sources should be disabled without quirks")
	}

	other := loadFirmware(t, "nextui")
	other.Def.ID = "other"
	other.Def.Devices.Quirks = map[string]firmware.Quirks{
		"x": {Rotation: 270, DisableKeyboardJoystick: true},
	}
	opts = gabaOptions(other, false)
	if opts.IsNextUI {
		t.Error("IsNextUI should be false for other firmware")
	}
	if opts.FlipFaceButtons {
		t.Error("FlipFaceButtons should follow swapFace")
	}
	if opts.DisplayOrientation != gaba.OrientationRotate270 {
		t.Errorf("orientation = %v, want 270", opts.DisplayOrientation)
	}
	if !opts.DisabledInputSources.Keyboard || !opts.DisabledInputSources.Joystick {
		t.Errorf("keyboard and joystick should be disabled: %+v", opts.DisabledInputSources)
	}
}
