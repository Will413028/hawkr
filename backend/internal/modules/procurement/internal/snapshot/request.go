package snapshot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/refimage"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/slots"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/turn"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func (r Reader) GetByRequest(ctx context.Context, buyerID ids.BuyerID, requestID ids.ProcurementRequestID) (model.RequestSnapshot, error) {
	var out model.RequestSnapshot
	err := r.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		var err error
		out, err = r.readRequest(ctx, buyerID, requestID)
		return err
	})
	return out, err
}

func (r Reader) readRequest(ctx context.Context, buyerID ids.BuyerID, requestID ids.ProcurementRequestID) (model.RequestSnapshot, error) {
	q := store.New(r.DB.Conn(ctx))
	owner := buyerID
	req, err := q.GetRequestForBuyer(ctx, store.GetRequestForBuyerParams{ID: requestID, BuyerID: &owner})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.RequestSnapshot{}, apperr.ForUser(apperr.KindNotFound, proctext.ErrorRequestNotFound(uitext.LocaleFrom(ctx)))
	}
	if err != nil {
		return model.RequestSnapshot{}, fmt.Errorf("snapshot：讀取需求：%w", err)
	}
	if _, err := q.GetConversationByRequest(ctx, store.GetConversationByRequestParams{RequestID: requestID, BuyerID: buyerID}); errors.Is(err, pgx.ErrNoRows) {
		return model.RequestSnapshot{}, apperr.ForUser(apperr.KindNotFound, proctext.ErrorRequestNotFound(uitext.LocaleFrom(ctx)))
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
	var pending *model.ClarifyQuestion
	if (req.Status == "CLARIFYING" || req.Status == "REQUIREMENT_READY") && p.confirmation == nil && p.active == nil {
		if pending, err = pendingQuestion(ctx, q, buyerID, requestID, rev.ID); err != nil {
			return model.RequestSnapshot{}, err
		}
	}
	slotsOut := slotsOf(set)
	if err := refimage.Fill(ctx, q, slotsOut.ReferenceImages); err != nil {
		return model.RequestSnapshot{}, err
	}
	return model.RequestSnapshot{
		PendingQuestion: pending,
		RequestID:       req.ID, RevisionID: rev.ID, Status: req.Status, Slots: slotsOut, MissingRequired: set.MissingRequired(),
		Runs: p.runs, ActiveRunID: p.active, OpenConfirmation: p.confirmation, PublishedRfq: p.published,
	}, nil
}

func pendingQuestion(ctx context.Context, q *store.Queries, buyerID ids.BuyerID, requestID ids.ProcurementRequestID, revisionID ids.RequestRevisionID) (*model.ClarifyQuestion, error) {
	latest, err := q.GetLatestTurnByRequest(ctx, store.GetLatestTurnByRequestParams{RequestID: requestID, BuyerID: buyerID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("snapshot：讀取最新一輪：%w", err)
	}
	if latest.ResultRevisionID != revisionID {
		return nil, nil
	}
	var result struct {
		Question *turn.QuestionJSON `json:"question"`
	}
	if err := json.Unmarshal(latest.TurnResult, &result); err != nil {
		return nil, fmt.Errorf("snapshot：解析輪次 %s 的 turn_result：%w", latest.ID, err)
	}
	if result.Question == nil || slotKeyOf(result.Question.SlotKey) == slots.ItemDisambiguation {
		return nil, nil
	}
	out := questionOf(*result.Question)
	return &out, nil
}

func slotsOf(s slots.Set) model.RequirementSlots {
	out := model.RequirementSlots{
		Item: s.Item, Quantity: s.Quantity, Unit: s.Unit, Spec: s.Spec, BudgetPerUnit: s.BudgetPerUnit, BudgetCurrency: s.BudgetCurrency,
		DeliveryDate: s.DeliveryDate, ReferenceImages: refimage.Of(s.Images),
	}
	if s.Destination != nil {
		out.DeliveryArea = &model.DeliveryArea{RegionCode: s.Destination.RegionCode, AdministrativeArea: s.Destination.AdministrativeArea, Locality: s.Destination.Locality}
	}
	if s.Resolution != nil {
		out.ItemResolution = &model.ItemResolution{Kind: string(s.Resolution.Kind), Label: s.Resolution.Label, DisplayValue: s.Resolution.DisplayValue()}
	}
	return out
}

func (r Reader) Messages(ctx context.Context, buyerID ids.BuyerID, conversationID ids.ProcurementConversationID) (model.ConversationMessages, error) {
	var out model.ConversationMessages
	err := r.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(r.DB.Conn(ctx))
		conv, err := q.GetConversationForBuyer(ctx, store.GetConversationForBuyerParams{ID: conversationID, BuyerID: buyerID})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, proctext.ErrorConversationNotFound(uitext.LocaleFrom(ctx)))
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
