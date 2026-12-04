package ui

import (
	"testing"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
)

func TestLoopTableLeavesWithSavedOutcome(t *testing.T) {
	s := testScreens(t)
	stubUpdateSettings(t)
	stubDrawTable(t, func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
		return &gaba.OptionsListResult{Items: items, Action: gaba.ListActionConfirmed}, nil
	})
	out, err := s.loopTable(testTable(), func(tableResult) OutcomeKind { return OutcomeSignedOut }, func(settingKey) OutcomeKind {
		t.Fatal("no row should open")
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	if o, _ := out.(Outcome); o.Kind != OutcomeSignedOut {
		t.Errorf("outcome = %+v, want signed out", out)
	}
}

func TestAdvancedScanUnauthorizedLeavesSignedOut(t *testing.T) {
	s := testScreens(t)
	previousSave := updateSettings
	updateSettings = func(g *grout.Grout, p grout.SettingsPatch) (config.Config, error) {
		cfg := g.Settings()
		if p.MuOSRomStorage != nil {
			cfg.MuOSRomStorage = *p.MuOSRomStorage
		}
		return cfg, nil
	}
	t.Cleanup(func() { updateSettings = previousSave })
	previousScan := scanRomStorage
	scanRomStorage = func(*screens) OutcomeKind { return OutcomeSignedOut }
	t.Cleanup(func() { scanRomStorage = previousScan })
	stubDrawTable(t, func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
		pick(items, settingKeyRomStorage, 2)
		return &gaba.OptionsListResult{Items: items, Action: gaba.ListActionConfirmed}, nil
	})
	out, err := s.runAdvanced(advancedRows(selectableMuOS(t), false))
	if err != nil {
		t.Fatal(err)
	}
	if o, _ := out.(Outcome); o.Kind != OutcomeSignedOut {
		t.Errorf("outcome = %+v, want signed out", out)
	}
}
