//go:build integration

package delegation

type (
	Ports           = ports
	Seller          = sellerStores
	SocialSchedules = socialSchedules
)

func PortsOf(d Deps) Ports { return portsOf(d) }

func NewWithPorts(p Ports) *Module { return newModule(p) }
