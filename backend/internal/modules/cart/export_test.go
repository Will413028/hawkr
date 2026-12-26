//go:build integration

package cart

type Ports = ports

func PortsOf(d Deps) Ports { return portsOf(d) }

func NewForTest(p Ports) *Module { return newModule(p) }
