package grout

import (
	"context"
	"errors"
	"os"
	"path/filepath"
)

const inputMappingFile = "input_mapping.json"

func (g *Grout) InputMappingPath() string {
	return filepath.Join(g.dataDir, inputMappingFile)
}

func (g *Grout) HasInputMapping() bool {
	info, err := os.Stat(g.InputMappingPath())
	return err == nil && !info.IsDir()
}

func (g *Grout) SaveInputMapping(data []byte) error {
	_, end, err := g.begin(context.Background())
	if err != nil {
		return err
	}
	defer end()
	if err := writeFileAtomic(g.InputMappingPath(), data); err != nil {
		return newError(CodeStorage, err)
	}
	return nil
}

func (g *Grout) ResetInputMapping() error {
	_, end, err := g.begin(context.Background())
	if err != nil {
		return err
	}
	defer end()
	if err := os.Remove(g.InputMappingPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return newError(CodeStorage, err)
	}
	return nil
}
