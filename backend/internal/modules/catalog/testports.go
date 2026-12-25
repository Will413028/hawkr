//go:build integration

package catalog

import (
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/evidence"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/model"
)

type (
	Ports             = ports
	FingerprintReader = evidence.FingerprintReader
	Media             = model.Media
)

func PortsOf(d Deps) Ports { return portsOf(d) }

func NewWithPorts(p Ports) *Module { return newModule(p) }
