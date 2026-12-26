package procurement

import (
	"sort"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/candidate"
)

type (
	Wiring       = ports
	SellerStores = sellerStores
)

func WiringOf(d Deps) Wiring { return portsOf(d) }

func NewFromWiring(w Wiring) *Module { return newModule(w) }

func NewOpenStores(s SellerStores) candidate.OpenStores { return openStores{sellers: s} }

func NewBlockedStores(s SellerStores) candidate.BlockedStores { return blockingStores{sellers: s} }

func (m *Module) ExecutorTypes() []string {
	var out []string
	for k := range m.dispatcher.Executors {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (m *Module) RfqStorePortsWired() bool { return m.rfq.Blocks != nil && m.rfq.Open != nil }
