//go:build integration

package review

import (
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/write"
)

type (
	Ports       = ports
	OrderReader = orderReader
	Media       = model.Media
	Orders      = model.Orders
	Catalog     = model.Catalog
	Buyers      = write.Buyers
	Stores      = write.Stores
)

func OrdersFrom(r OrderReader) Orders { return reviewOrders{r} }

func PortsOf(d Deps) Ports { return portsOf(d) }

func NewWithPorts(p Ports) *Module { return newModule(p) }
