//go:build integration

package review

func NewForTest(p Ports) *Module { return newModule(p) }
