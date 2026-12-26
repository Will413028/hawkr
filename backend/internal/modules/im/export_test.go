package im

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/write"

	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/live"
)

func SetLiveHooks(m *Module, afterRegister, afterBackfill func()) {
	m.hub.AfterRegister, m.hub.AfterBackfill = afterRegister, afterBackfill
}

func LiveReceived(m *Module) int64 { return m.hub.Received() }

func RunWithGatedDial(ctx context.Context, m *Module, dialing chan<- struct{}, gate <-chan struct{}) error {
	real := live.DialPG(m.pool.Pool().Config().ConnConfig)
	return m.hub.Run(ctx, func(ctx context.Context) (live.Conn, error) {
		select {
		case dialing <- struct{}{}:
		default:
		}
		select {
		case <-gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return real(ctx)
	})
}

func NewForTest(p ports) *Module { return newModule(p) }

type (
	Ports  = ports
	Media  = model.Media
	Orders = model.Orders
	Buyers = write.Buyers
	Stores = write.Stores
)

func PortsOf(d Deps) Ports { return portsOf(d) }
