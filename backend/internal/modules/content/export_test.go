//go:build integration

package content

func NewForTest(p Ports) *Module { return newModule(p) }
