package measure

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/suspension"
)

func WriteRestriction(ctx context.Context, q *store.Queries, m store.SellerMeasure) error {
	r := suspension.Restriction{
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
		return nil
	}
	return suspension.WriteRestriction(ctx, q, r)
}
