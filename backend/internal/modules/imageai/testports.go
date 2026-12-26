//go:build integration

package imageai

type (
	Ports       = ports
	StoreGuard  = storeGuard
	StoreReader = storeReader
)

func PortsOf(d Deps) Ports { return portsOf(d) }

func NewWithPorts(p Ports) *Module { return newModule(p) }
