//go:build integration

package buyer

func NewForTest(p Ports) *Module { return newModule(p) }
