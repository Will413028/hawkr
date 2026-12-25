//go:build integration

package content

import (
	"github.com/Will413028/hawkr/backend/internal/modules/content/internal/banner"
	"github.com/Will413028/hawkr/backend/internal/modules/content/internal/model"
)

type (
	Ports    = ports
	Social   = banner.Social
	Products = banner.Products
	Media    = model.Media
)

func NewWithPorts(p Ports) *Module { return newModule(p) }
