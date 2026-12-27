package measure

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
)

func (s *Service) writeRestriction(ctx context.Context, m store.ModerationMeasure) error {
	r, restricts := RestrictionOf(m)
	if !restricts {
		return nil
	}
	return s.d.Stores.ImposeRestriction(ctx, r)
}

func RestrictionOf(m store.ModerationMeasure) (seller.Restriction, bool) {
	r := seller.Restriction{
		AccountID: m.AccountID, SourceKind: seller.RestrictionFromMeasure, SourceID: m.ID.String(),
		StartsAt: m.StartsAt, EndsAt: m.EndsAt, LiftedAt: m.RevokedAt,
		Basis: &m.Basis, TerminationGround: m.TerminationGround, RiskGround: m.RiskGround,
	}
	switch sanction.MeasureKind(m.Kind) {
	case sanction.MeasureSuspension:
		r.Kind, r.AffectsIdentity = seller.RestrictionSuspended, true
	case sanction.MeasureTermination:
		r.Kind = seller.RestrictionTerminated
		r.AffectsIdentity = m.TerminationGround != nil && seller.TerminationGround(*m.TerminationGround) != seller.GroundNotice
	case sanction.MeasureWarning, sanction.MeasureContentTakedown, sanction.MeasureBuyerRestriction, sanction.MeasureAccountSuspension:
		return seller.Restriction{}, false
	}
	return r, true
}
