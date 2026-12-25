//go:build integration

package sellerfixture

import (
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type SellerFakes struct {
	Jobs      jobs.ReportingEnqueuer
	Media     seller.Media
	Registry  seller.RegistryPort
	StoreCode func(time.Time) (int64, error)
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
	if fakes.StoreCode != nil {
		p.StoreCode = fakes.StoreCode
	}
	return seller.NewWithPorts(p)
}

type BuyerFakes struct {
	Jobs  jobs.Enqueuer
	Media buyer.Media
}

func BuyerWithFakes(d buyer.Deps, fakes BuyerFakes) *buyer.Module {
	p := buyer.PortsOf(d)
	if fakes.Jobs != nil {
		p.Jobs = fakes.Jobs
	}
	if fakes.Media != nil {
		p.Media = fakes.Media
	}
	return buyer.NewWithPorts(p)
}

func PaymentWithQueue(d payment.Deps, queue jobs.Enqueuer) *payment.Module {
	p := payment.PortsOf(d)
	p.Jobs = queue
	return payment.NewWithPorts(p)
}
