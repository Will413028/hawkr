package read

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/reveal"
)

const (
	revealAuditTarget       = "order"
	returnRevealAuditTarget = "return_request"
)

func (s *Service) AdminRevealRecipient(ctx context.Context, actor adminaudit.Actor, orderNo string, grounds model.RevealGrounds) (model.RevealedContact, error) {
	if err := grounds.Validate(); err != nil {
		return model.RevealedContact{}, err
	}
	var out model.RevealedContact
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		r, err := s.q(ctx).GetAnyOrder(ctx, orderNo)
		if err != nil {
			return notFound(ctx, err)
		}
		order := toOrder(r.OrderingOrder)
		if order.PersonalDataClearedAt != nil {
			return model.ErrPersonalDataCleared
		}
		out = model.RevealedContact{Recipient: order.Recipient, BuyerNote: order.BuyerNote}
		return s.audit.Record(ctx, revealEntry(actor, revealAuditTarget, orderNo, grounds))
	})
	if err != nil {
		return model.RevealedContact{}, err
	}
	return out, nil
}

func (s *Service) AdminRevealReturnDetails(ctx context.Context, actor adminaudit.Actor, returnID ids.ReturnRequestID, grounds model.RevealGrounds) (model.RevealedReturn, error) {
	if err := grounds.Validate(); err != nil {
		return model.RevealedReturn{}, err
	}
	var out model.RevealedReturn
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		ref, err := s.q(ctx).GetAfterSaleOrder(ctx, returnID.UUID())
		if errors.Is(err, pgx.ErrNoRows) {
			return afterSaleNotFound(ctx)
		}
		if err != nil {
			return err
		}
		order, err := s.q(ctx).GetAnyOrder(ctx, ref.OrderNo)
		if err != nil {
			return notFound(ctx, err)
		}
		if order.OrderingOrder.PersonalDataClearedAt != nil {
			return model.ErrPersonalDataCleared
		}
		all, err := s.OrderAfterSales(ctx, []ids.OrderID{ref.OrderID})
		if err != nil {
			return err
		}
		requests := all[ref.OrderID].ReturnRequests
		i := slices.IndexFunc(requests, func(r model.ReturnRequest) bool { return r.ID == returnID })
		if i < 0 {
			return afterSaleNotFound(ctx)
		}
		out = model.RevealedReturn{ReturnAddress: requests[i].ReturnAddress, Evidence: requests[i].Evidence, Label: requests[i].Label}
		return s.audit.Record(ctx, revealEntry(actor, returnRevealAuditTarget, returnID.String(), grounds))
	})
	if err != nil {
		return model.RevealedReturn{}, err
	}
	return out, nil
}

func revealEntry(actor adminaudit.Actor, targetType, targetID string, grounds model.RevealGrounds) adminaudit.Entry {
	detail := reveal.AuditDetail(string(grounds.Reason), grounds.CaseReference)
	return adminaudit.Entry{Actor: actor, TargetType: targetType, TargetID: targetID, Detail: detail}
}
