package procurementtest

import (
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/run"
)

func RunStream(events []procurement.RunEvent, tail error) *procurement.RunStream {
	return run.NewReplayStream(events, tail)
}
