//go:build integration

package sellerfixture

import (
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type SellerFakes struct {
	Jobs     jobs.ReportingEnqueuer
	Media    seller.Media
	Registry seller.RegistryPort
}

func SellerWithFakes(d seller.Deps, fakes SellerFakes) *seller.Module {
	p := seller.PortsOf(d)
	if fakes.Jobs != nil {
		p.Jobs = fakes.Jobs
	}
	if fakes.Media != nil {
		p.Media = fakes.Media
	}
	if fakes.Registry != nil {
		p.Registry = fakes.Registry
	}
	return seller.NewWithPorts(p)
}

func PaymentWithQueue(d payment.Deps, queue jobs.Enqueuer) *payment.Module {
	p := payment.PortsOf(d)
	p.Jobs = queue
	return payment.NewWithPorts(p)
}
