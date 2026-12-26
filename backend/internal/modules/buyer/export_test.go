//go:build integration

package buyer

import (
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/model"
)

func NewForTest(p Ports) *Module { return newModule(p) }

type (
	Ports = ports
	Media = model.Media
)
