//go:build integration

package coupon

type Ports = ports

func PortsOf(d Deps) Ports { return portsOf(d) }

func NewForTest(p Ports) *Module { return newModule(p) }
