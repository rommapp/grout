package engine

import "testing"

func TestEnumsListed(t *testing.T) {
	if len(Phases()) != 3 || len(Outcomes()) != 6 || len(Choices()) != 2 {
		t.Fatalf("%d %d %d", len(Phases()), len(Outcomes()), len(Choices()))
	}
	seen := map[string]bool{}
	for _, p := range Phases() {
		seen[string(p)] = true
	}
	for _, o := range Outcomes() {
		seen[string(o)] = true
	}
	for _, c := range Choices() {
		seen[string(c)] = true
	}
	if len(seen) != 11 {
		t.Fatalf("duplicates: %d distinct", len(seen))
	}
}
