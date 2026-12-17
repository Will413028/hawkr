package snapshot

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/slots"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func (r Reader) GetByRequest(ctx context.Context, buyerID int64, requestID uuid.UUID) (model.RequestSnapshot, error) {
	var out model.RequestSnapshot
	err := r.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		var err error
		out, err = r.readRequest(ctx, buyerID, requestID)
		return err
	})
	return out, err
}

func (r Reader) readRequest(ctx context.Context, buyerID int64, requestID uuid.UUID) (model.RequestSnapshot, error) {
	q := store.New(r.DB.Conn(ctx))
	owner := buyerID
	req, err := q.GetRequestForBuyer(ctx, store.GetRequestForBuyerParams{ID: requestID, BuyerID: &owner})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.RequestSnapshot{}, apperr.NotFound("找不到這個需求")
	}
	if err != nil {
		return model.RequestSnapshot{}, fmt.Errorf("snapshot：讀取需求：%w", err)
	}
	if _, err := q.GetConversationByRequest(ctx, store.GetConversationByRequestParams{RequestID: requestID, BuyerID: buyerID}); errors.Is(err, pgx.ErrNoRows) {
		return model.RequestSnapshot{}, apperr.NotFound("找不到這個需求")
	} else if err != nil {
		return model.RequestSnapshot{}, fmt.Errorf("snapshot：讀取需求的對話：%w", err)
	}
	rev, err := q.GetActiveRevision(ctx, store.GetActiveRevisionParams{RequestID: requestID, BuyerID: &owner})
	if err != nil {
		return model.RequestSnapshot{}, fmt.Errorf("snapshot：讀取需求 %s 的現行版本：%w", requestID, err)
	}
	set := slots.FromRevision(rev)
	p, err := r.progress(ctx, q, buyerID, requestID)
	if err != nil {
		return model.RequestSnapshot{}, err
	}
	return model.RequestSnapshot{
		RequestID: req.ID, RevisionID: rev.ID, Status: req.Status, Slots: slotsOf(set), MissingRequired: set.MissingRequired(),
		Runs: p.runs, ActiveRunID: p.active, OpenConfirmation: p.confirmation, PublishedRfq: p.published,
	}, nil
}

func slotsOf(s slots.Set) model.RequirementSlots {
	out := model.RequirementSlots{
		Item: s.Item, Quantity: s.Quantity, Unit: s.Unit, Packaging: s.Packaging, BudgetPerUnit: s.BudgetPerUnit, BudgetCurrency: s.BudgetCurrency,
		DeliveryCity: s.DeliveryCity, DeliveryDate: s.DeliveryDate, ExactMatchRequired: s.ExactMatchRequired,
	}
	if s.Resolution != nil {
		out.ItemResolution = &model.ItemResolution{Kind: string(s.Resolution.Kind), Label: s.Resolution.Label, DisplayValue: s.Resolution.DisplayValue()}
	}
	return out
}

func (r Reader) Messages(ctx context.Context, buyerID int64, conversationID uuid.UUID) (model.ConversationMessages, error) {
	var out model.ConversationMessages
	err := r.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(r.DB.Conn(ctx))
		conv, err := q.GetConversationForBuyer(ctx, store.GetConversationForBuyerParams{ID: conversationID, BuyerID: buyerID})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("找不到這個對話")
		}
		if err != nil {
			return fmt.Errorf("snapshot：讀取對話：%w", err)
		}
		owner := buyerID
		req, err := q.GetRequestForBuyer(ctx, store.GetRequestForBuyerParams{ID: conv.RequestID, BuyerID: &owner})
		if err != nil {
			return fmt.Errorf("snapshot：讀取需求：%w", err)
		}
		turns, err := q.ListTurnsByRequest(ctx, store.ListTurnsByRequestParams{RequestID: req.ID, BuyerID: buyerID})
		if err != nil {
			return fmt.Errorf("snapshot：讀取輪次：%w", err)
		}
		out = model.ConversationMessages{ConversationID: conv.ID, RequestID: req.ID, Status: req.Status, Title: conv.Title}
		out.Messages, err = messagesOf(turns)
		return err
	})
	return out, err
}
