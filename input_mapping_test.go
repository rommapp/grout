package grout

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveInputMappingWritesFile(t *testing.T) {
	g := openTest(t)
	data := []byte(`{"a":1}`)
	if err := g.SaveInputMapping(data); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(g.InputMappingPath())
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(data) {
		t.Fatalf("file = %q, want %q", got, data)
	}
	if !g.HasInputMapping() {
		t.Fatal("HasInputMapping = false")
	}
	if filepath.Base(g.InputMappingPath()) != "input_mapping.json" {
		t.Fatalf("path = %q", g.InputMappingPath())
	}
}

func TestResetInputMappingRemovesFile(t *testing.T) {
	g := openTest(t)
	if err := g.SaveInputMapping([]byte("{}")); err != nil {
		t.Fatal(err)
	}
	if err := g.ResetInputMapping(); err != nil {
		t.Fatal(err)
	}
	if g.HasInputMapping() {
		t.Fatal("HasInputMapping = true after reset")
	}
}

func TestResetInputMappingMissingIsFine(t *testing.T) {
	g := openTest(t)
	if err := g.ResetInputMapping(); err != nil {
		t.Fatal(err)
	}
}

func TestSaveInputMappingStorageError(t *testing.T) {
	g := openTest(t)
	if err := os.Mkdir(g.InputMappingPath(), 0o755); err != nil {
		t.Fatal(err)
	}
	wantCode(t, g.SaveInputMapping([]byte("{}")), CodeStorage)
}
