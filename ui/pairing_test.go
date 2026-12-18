package ui

import "testing"

func TestPairingQRSize(t *testing.T) {
	cases := map[int32]int{768: 512, 480: 320, 720: 480}
	for height, want := range cases {
		if got := pairingQRSize(height); got != want {
			t.Errorf("height %d: size %d, want %d", height, got, want)
		}
	}
}
