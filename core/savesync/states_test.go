package savesync

import "testing"

func TestDecideStates(t *testing.T) {
	mine := Bank{"0": "aaaa"}
	other := Bank{"0": "bbbb"}
	third := Bank{"0": "cccc"}
	wider := Bank{"0": "aaaa", "1": "dddd"}
	cases := []struct {
		name    string
		held    *StatesPoint
		current *StatesPoint
		local   Bank
		reason  Reason
		snap    *int
	}{
		{"no current, no states", nil, nil, nil, "nothing-no-save", nil},
		{"no current", nil, nil, mine, "push-states-empty-channel", nil},
		{"no current, held", &StatesPoint{ID: 4, Slots: other}, nil, mine, "push-states-empty-channel", nil},
		{"first sync, no local", nil, &StatesPoint{ID: 5, Slots: mine}, nil, "download-states-first-sync", ptr(5)},
		{"first sync, save holds some locals differently", nil, &StatesPoint{ID: 5, Slots: other, HasSave: true}, mine, "conflict-states-first-sync", ptr(5)},
		{"first sync, save lacks a local slot", nil, &StatesPoint{ID: 5, Slots: mine, HasSave: true}, wider, "conflict-states-first-sync", ptr(5)},
		{"first sync, save holds every local", nil, &StatesPoint{ID: 5, Slots: wider, HasSave: true}, mine, "download-states-first-sync", ptr(5)},
		{"first sync, save holds exactly the locals", nil, &StatesPoint{ID: 5, Slots: mine, HasSave: true}, mine, "download-states-first-sync", ptr(5)},
		{"first sync, equal", nil, &StatesPoint{ID: 5, Slots: mine}, mine, "adopt-states-match-current", ptr(5)},
		{"first sync, current has no states", nil, &StatesPoint{ID: 5}, mine, "push-states-empty-channel", ptr(5)},
		{"first sync, differs", nil, &StatesPoint{ID: 5, Slots: other}, mine, "conflict-states-first-sync", ptr(5)},
		{"first sync, current holds more", nil, &StatesPoint{ID: 5, Slots: wider}, mine, "download-states-first-sync", ptr(5)},
		{"holds current, dirty", &StatesPoint{ID: 5, Slots: other}, &StatesPoint{ID: 5, Slots: other}, mine, "push-states-changed", ptr(5)},
		{"holds current, held unreadable", &StatesPoint{ID: 5}, &StatesPoint{ID: 5, Slots: mine}, mine, "push-states-changed", ptr(5)},
		{"holds current, local gone", &StatesPoint{ID: 5, Slots: mine}, &StatesPoint{ID: 5, Slots: mine}, nil, "download-states-local-missing", ptr(5)},
		{"holds current, clean", &StatesPoint{ID: 5, Slots: mine}, &StatesPoint{ID: 5, Slots: mine}, mine, "nothing-states-up-to-date", nil},
		{"holds current, no states anywhere", &StatesPoint{ID: 5}, &StatesPoint{ID: 5}, nil, "nothing-states-up-to-date", nil},
		{"dirty equals current", &StatesPoint{ID: 4, Slots: mine}, &StatesPoint{ID: 5, Slots: other}, other, "adopt-states-match-current", ptr(5)},
		{"dirty differs", &StatesPoint{ID: 4, Slots: mine}, &StatesPoint{ID: 5, Slots: other}, third, "conflict-states-both-changed", ptr(5)},
		{"clean and behind", &StatesPoint{ID: 4, Slots: mine}, &StatesPoint{ID: 5, Slots: other}, mine, "download-states-server-ahead", ptr(5)},
		{"behind, local gone", &StatesPoint{ID: 4, Slots: mine}, &StatesPoint{ID: 5, Slots: other}, Bank{}, "download-states-server-ahead", ptr(5)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := DecideStates(c.held, c.current, c.local)
			if d.Reason != c.reason || d.Action != c.reason.Action() || !sameIntPtr(d.Snapshot, c.snap) {
				t.Fatalf("got %+v", d)
			}
		})
	}
}

func TestStatesChangedIgnoresAutoUnlessConfigured(t *testing.T) {
	held := Bank{StateAuto: "aaaa", "0": "bbbb"}
	autoOnly := Bank{StateAuto: "cccc", "0": "bbbb"}
	cases := []struct {
		name        string
		held, local Bank
		autoPushes  bool
		want        bool
	}{
		{"auto differs, ignored", held, autoOnly, false, false},
		{"auto differs, counted", held, autoOnly, true, true},
		{"slot differs", held, Bank{StateAuto: "aaaa", "0": "dddd"}, false, true},
		{"slot removed", held, Bank{StateAuto: "aaaa"}, false, true},
		{"equal", held, held, true, false},
		{"no local", held, nil, true, false},
		{"only auto, nothing held", nil, Bank{StateAuto: "aaaa"}, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := StatesChanged(c.held, c.local, c.autoPushes); got != c.want {
				t.Fatalf("got %v", got)
			}
		})
	}
}

func TestParseStateSlot(t *testing.T) {
	for _, s := range []string{"auto", "0", "9"} {
		if got, ok := ParseStateSlot(s); !ok || got != StateSlot(s) {
			t.Errorf("%q = %q %v", s, got, ok)
		}
	}
	for _, s := range []string{"10", "-1", "Auto", "", "a", "00"} {
		if got, ok := ParseStateSlot(s); ok || got != "" {
			t.Errorf("%q = %q %v", s, got, ok)
		}
	}
}
