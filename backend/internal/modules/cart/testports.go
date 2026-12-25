//go:build integration

package cart

import "github.com/Will413028/hawkr/backend/internal/modules/cart/internal/line"

type (
	Ports   = ports
	Catalog = line.Catalog
	Stores  = line.Stores
	Buyers  = line.Buyers
)

func PortsOf(d Deps) Ports { return portsOf(d) }

func NewWithPorts(p Ports) *Module { return newModule(p) }
