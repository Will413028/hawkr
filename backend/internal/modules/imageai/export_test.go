//go:build integration

package imageai

type Ports = ports

func NewForTest(p Ports) *Module { return newModule(p) }
