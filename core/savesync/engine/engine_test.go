package engine

import "github.com/rommapp/grout/core/romm"

var (
	_ Server = (*romm.Client)(nil)
	_ Server = (*fakeServer)(nil)
	_ Units  = (*fakeUnits)(nil)
)
