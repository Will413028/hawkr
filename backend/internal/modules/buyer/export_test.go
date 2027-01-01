//go:build integration

package buyer

import (
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/model"
)

func NewForTest(p Ports) *Module {
	if p.NewID == nil {
		p.NewID = uuid.NewV7
	}
	return newModule(p)
}

type (
	Ports = ports
	Media = model.Media
)
