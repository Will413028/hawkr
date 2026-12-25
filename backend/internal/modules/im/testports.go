//go:build integration

package im

import (
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/write"
)

type (
	Ports  = ports
	Media  = model.Media
	Orders = model.Orders
	Buyers = write.Buyers
	Stores = write.Stores
)

func PortsOf(d Deps) Ports { return portsOf(d) }

func NewWithPorts(p Ports) *Module { return newModule(p) }
