//go:build integration

package social

func NewForTest(p Ports) *Module { return newModule(p) }
