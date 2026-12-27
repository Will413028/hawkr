package purge

import (
	"context"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

func (s *Service) OnAccountErasable(ctx context.Context, e identity.AccountErasable) error {
	return s.enqueue(ctx, RecipientArgs{AccountID: e.AccountID})
}

func (s *Service) OnBuyerErasable(ctx context.Context, e buyer.BuyerErasable) error {
	return s.enqueue(ctx, RecipientArgs{AccountID: e.AccountID, Audience: string(model.AudienceBuyer)})
}

func (s *Service) OnStoreRetired(ctx context.Context, e seller.StoreRetired) error {
	return s.enqueue(ctx, RecipientArgs{AccountID: e.AccountID, Audience: string(model.AudienceStore), StoreID: e.StoreID})
}

func (s *Service) PurgeTokensOnSuspended(ctx context.Context, e identity.AccountSuspended) error {
	return s.enqueue(ctx, SuspendedTokensArgs{AccountID: e.AccountID, SuspensionID: e.SuspensionID, SuspendedAt: e.SuspendedAt})
}

type purgeArgs interface {
	river.JobArgs
	InsertOpts() river.InsertOpts
}

func (s *Service) enqueue(ctx context.Context, a purgeArgs) error {
	opts := a.InsertOpts()
	return s.d.Jobs.Enqueue(ctx, a, &opts)
}
