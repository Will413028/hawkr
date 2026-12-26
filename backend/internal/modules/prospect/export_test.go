//go:build integration

package prospect

import "github.com/Will413028/hawkr/backend/internal/modules/prospect/internal/model"

func NewForTest(p Ports) *Module { return newModule(p) }

func (m *Module) SetTaxIDScan(batch, limit int32) { m.lead.SetTaxIDScan(batch, limit) }

type (
	Ports = ports
	Media = model.Media
)
