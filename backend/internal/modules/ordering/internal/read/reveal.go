package read

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
)

const revealAuditTarget = "order"

func (s *Service) AdminRevealRecipient(ctx context.Context, actor adminaudit.Actor, orderNo string) (model.Recipient, error) {
	var out model.Recipient
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		r, err := s.q(ctx).GetAnyOrder(ctx, orderNo)
		if err != nil {
			return notFound(err)
		}
		out = toOrder(r.OrderingOrder).Recipient
		return s.audit.Record(ctx, revealEntry(actor, orderNo))
	})
	if err != nil {
		return model.Recipient{}, err
	}
	return out, nil
}

func revealEntry(actor adminaudit.Actor, orderNo string) adminaudit.Entry {
	return adminaudit.Entry{Actor: actor, TargetType: revealAuditTarget, TargetID: orderNo}
}
