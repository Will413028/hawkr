package measure

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
)

func (s *Service) writeRestriction(ctx context.Context, m store.SellerMeasure) error {
	r, restricts := RestrictionOf(m)
	if !restricts {
		return nil
	}
	return s.d.Stores.Impose(ctx, r)
}

func RestrictionOf(m store.SellerMeasure) (model.Restriction, bool) {
	r := model.Restriction{
		AccountID: m.AccountID, SourceKind: model.RestrictionFromMeasure, SourceID: m.ID.String(),
		StartsAt: m.StartsAt, EndsAt: m.EndsAt, LiftedAt: m.RevokedAt,
		Basis: &m.Basis, TerminationGround: m.TerminationGround, RiskGround: m.RiskGround,
	}
	switch model.MeasureKind(m.Kind) {
	case model.MeasureSuspension:
		r.Kind, r.AffectsIdentity = model.RestrictionSuspended, true
	case model.MeasureTermination:
		r.Kind = model.RestrictionTerminated
		r.AffectsIdentity = m.TerminationGround != nil && model.TerminationGround(*m.TerminationGround) != model.GroundNotice
	case model.MeasureWarning, model.MeasureContentTakedown:
		return model.Restriction{}, false
	}
	return r, true
}
