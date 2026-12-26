//go:build integration

package crm

func NewForTest(p Ports) *Module { return newModule(p) }
