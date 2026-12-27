package intake

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
)

func (s *Service) OnSuspended(ctx context.Context, e identity.AccountSuspended) error {
	return s.Accept(ctx, "account_suspended", registry.AccountSuspendedParams{
		AccountID: e.AccountID, SuspensionID: e.SuspensionID, Category: e.Category, SuspendedAt: e.SuspendedAt,
	})
}

func (s *Service) OnUnsuspended(ctx context.Context, e identity.AccountUnsuspended) error {
	return s.Accept(ctx, "account_unsuspended", registry.AccountUnsuspendedParams{
		AccountID: e.AccountID, SuspensionID: e.SuspensionID, ReleasedAt: e.ReleasedAt,
	})
}

func (s *Service) OnBuyerRestricted(ctx context.Context, e buyer.BuyerRestricted) error {
	return s.Accept(ctx, "buyer_restricted", registry.BuyerRestrictedParams{
		AccountID: e.AccountID, RestrictionID: e.RestrictionID, Category: e.Category, RestrictedAt: e.OccurredAt,
	})
}

func (s *Service) OnBuyerRestrictionLifted(ctx context.Context, e buyer.BuyerRestrictionLifted) error {
	return s.Accept(ctx, "buyer_restriction_lifted", registry.BuyerRestrictionLiftedParams{
		AccountID: e.AccountID, RestrictionID: e.RestrictionID, LiftedAt: e.OccurredAt,
	})
}

func (s *Service) PurgeTokensOnAccountDeleted(ctx context.Context, e identity.AccountDeleted) error {
	return s.deleteAccountTokens(ctx, e.AccountID)
}
