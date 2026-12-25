//go:build integration

package coupon

import (
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/qualify"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/voucher"
)

type (
	Ports      = ports
	StoreFacts = qualify.StoreFacts
	Buyers     = voucher.Buyers
)

func PortsOf(d Deps) Ports { return portsOf(d) }

func NewWithPorts(p Ports) *Module { return newModule(p) }
