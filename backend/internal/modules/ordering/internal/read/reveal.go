package read

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
)

const revealAuditTarget = "order"

func (s *Service) AdminRevealRecipient(ctx context.Context, actor adminaudit.Actor, orderNo string, grounds model.RevealGrounds) (model.RevealedContact, error) {
	if err := grounds.Validate(); err != nil {
		return model.RevealedContact{}, err
	}
	var out model.RevealedContact
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		r, err := s.q(ctx).GetAnyOrder(ctx, orderNo)
		if err != nil {
			return notFound(err)
		}
		order := toOrder(r.OrderingOrder)
		out = model.RevealedContact{Recipient: order.Recipient, BuyerNote: order.BuyerNote}
		return s.audit.Record(ctx, revealEntry(actor, orderNo, grounds))
	})
	if err != nil {
		return model.RevealedContact{}, err
	}
	return out, nil
}

func revealEntry(actor adminaudit.Actor, orderNo string, grounds model.RevealGrounds) adminaudit.Entry {
	detail := map[string]any{"reason": string(grounds.Reason)}
	if grounds.CaseReference != "" {
		detail["case_reference"] = grounds.CaseReference
	}
	return adminaudit.Entry{Actor: actor, TargetType: revealAuditTarget, TargetID: orderNo, Detail: detail}
}
