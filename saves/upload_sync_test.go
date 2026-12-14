package saves

import (
	"encoding/json"
	"strings"
	"testing"

	"grout/romm"
)

// Powering off leaves too little time to finish a download safely, so only
// uploads are kept.
func TestUploadOperations_KeepsUploadsOnly(t *testing.T) {
	ops := []romm.SyncOperationSchema{
		{Action: "upload", RomID: 1},
		{Action: "download", RomID: 2},
		{Action: "conflict", RomID: 3},
		{Action: "no_op", RomID: 4},
		{Action: "upload", RomID: 5},
	}

	got := UploadOperations(ops)

	if len(got) != 2 || got[0].RomID != 1 || got[1].RomID != 5 {
		t.Fatalf("kept %+v, want the uploads of roms 1 and 5", got)
	}
}

// The game being played is left out; the rest of the plan stays in order.
func TestWithoutRom(t *testing.T) {
	items := []SyncItem{
		{LocalSave: LocalSave{RomID: 1}},
		{LocalSave: LocalSave{RomID: 2}},
		{LocalSave: LocalSave{RomID: 1}},
		{LocalSave: LocalSave{RomID: 3}},
	}

	got := WithoutRom(items, 1)

	if len(got) != 2 || got[0].LocalSave.RomID != 2 || got[1].LocalSave.RomID != 3 {
		t.Fatalf("kept %+v, want roms 2 and 3", got)
	}
}

// An empty scope must reach the server as [] (only the games of the saves
// sent), and no scope as null (the whole library): the two mean different
// things, so neither may be dropped.
func TestNegotiatePayload_RomScope(t *testing.T) {
	cases := map[string]struct {
		ids  []int
		want string
	}{
		"whole library": {nil, `"rom_ids":null`},
		"saves only":    {[]int{}, `"rom_ids":[]`},
		"one game":      {[]int{7}, `"rom_ids":[7]`},
	}

	for name, tc := range cases {
		body, err := json.Marshal(romm.SyncNegotiatePayload{DeviceID: "d", RomIDs: tc.ids})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), tc.want) {
			t.Errorf("%s: %s lacks %s", name, body, tc.want)
		}
	}
}
