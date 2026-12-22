package quote

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/rfq"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

type ListInput struct {
	BuyerID                  int64
	RequestID, PublicationID uuid.UUID
	PageSize                 int32
	PageToken                string
}

const (
	TokenSellerResponses    = "seller_responses"
	TokenSellerPublications = "seller_publications"
)

type Token struct {
	Kind      string    `json:"k"`
	CreatedAt int64     `json:"c"`
	ID        uuid.UUID `json:"i"`
}

func EncodeToken(kind string, t time.Time, id uuid.UUID) string {
	b, _ := json.Marshal(Token{Kind: kind, CreatedAt: t.UnixMicro(), ID: id})
	return base64.RawURLEncoding.EncodeToString(b)
}

var minTokenMicro = time.Date(-4712, 1, 2, 0, 0, 0, 0, time.UTC).UnixMicro()

func DecodeToken(kind, raw string) (Token, bool) {
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return Token{}, false
	}
	var t Token
	if err := json.Unmarshal(b, &t); err != nil || t.Kind != kind || t.ID == (uuid.UUID{}) || t.CreatedAt < minTokenMicro {
		return Token{}, false
	}
	return t, true
}

func publishedRequest(ctx context.Context, q *store.Queries, buyerID int64, requestID, approvalID uuid.UUID) (store.ProcurementRfqPublicationApproval, store.ProcurementRequestRevision, error) {
	approval, err := q.GetApproval(ctx, store.GetApprovalParams{ID: approvalID, RequestID: requestID, BuyerID: &buyerID})
	if err != nil {
		return store.ProcurementRfqPublicationApproval{}, store.ProcurementRequestRevision{}, fmt.Errorf("quote：讀取核准 %s：%w", approvalID, err)
	}
	rev, err := q.GetRevision(ctx, store.GetRevisionParams{ID: approval.RequestRevisionID, RequestID: requestID, BuyerID: &buyerID})
	if err != nil {
		return store.ProcurementRfqPublicationApproval{}, store.ProcurementRequestRevision{}, fmt.Errorf("quote：讀取核准 %s 的需求版本：%w", approvalID, err)
	}
	return approval, rev, nil
}

func (s Service) List(ctx context.Context, in ListInput) (model.SellerResponsePage, error) {
	pageSize := in.PageSize
	switch {
	case pageSize < 0:
		return model.SellerResponsePage{}, apperr.InvalidInputOn([]string{"page_size"}, "page_size 不能是負數")
	case pageSize == 0:
		pageSize = DefaultPageSize
	case pageSize > MaxPageSize:
		pageSize = MaxPageSize
	}
	params := store.ListCurrentSellerResponsesParams{RequestID: in.RequestID, PublicationID: in.PublicationID, BuyerID: &in.BuyerID, PageSize: pageSize + 1}
	if in.PageToken != "" {
		t, ok := DecodeToken(TokenSellerResponses, in.PageToken)
		if !ok {
			return model.SellerResponsePage{}, apperr.InvalidInputOn([]string{"page_token"}, "page_token 不是有效的分頁 token")
		}
		after, id := time.UnixMicro(t.CreatedAt).UTC(), t.ID
		params.AfterCreatedAt, params.AfterID = &after, &id
	}
	var out model.SellerResponsePage
	err := s.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(s.DB.Conn(ctx))
		buyer := in.BuyerID
		pub, err := q.GetPublication(ctx, store.GetPublicationParams{ID: in.PublicationID, BuyerID: &buyer})
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && pub.RequestID != in.RequestID) {
			return apperr.NotFound("找不到這次發布")
		}
		if err != nil {
			return fmt.Errorf("quote：讀取發布：%w", err)
		}
		if _, err := q.GetConversationByRequest(ctx, store.GetConversationByRequestParams{RequestID: in.RequestID, BuyerID: buyer}); errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("找不到這張需求的對話")
		} else if err != nil {
			return fmt.Errorf("quote：讀取對話：%w", err)
		}
		approval, rev, err := publishedRequest(ctx, q, buyer, in.RequestID, pub.ApprovalID)
		if err != nil {
			return err
		}
		var current *store.ProcurementRequestRevision
		switch active, err := q.GetActiveRevision(ctx, store.GetActiveRevisionParams{RequestID: in.RequestID, BuyerID: &buyer}); {
		case err == nil:
			current = &active
		case !errors.Is(err, pgx.ErrNoRows):
			return fmt.Errorf("quote：讀取現行版本：%w", err)
		}
		changed, err := rfq.RequestChanged(approval, rev, current)
		if err != nil {
			return err
		}
		basisQty, basisUnit := int32(0), ""
		if rev.Unit != nil {
			basisQty, basisUnit = rfq.Basis(*rev.Unit)
		}
		_, liveErr := q.GetLiveAcceptance(ctx, store.GetLiveAcceptanceParams{RequestID: in.RequestID, BuyerID: &buyer})
		if liveErr != nil && !errors.Is(liveErr, pgx.ErrNoRows) {
			return fmt.Errorf("quote：讀取進行中的成交：%w", liveErr)
		}
		rows, err := q.ListCurrentSellerResponses(ctx, params)
		if err != nil {
			return fmt.Errorf("quote：列出賣家回價：%w", err)
		}
		more := len(rows) > int(pageSize)
		if more {
			rows = rows[:pageSize]
		}
		now := s.Now()
		for _, r := range rows {
			v, resp := r.ProcurementSellerResponseVersion, r.ProcurementSellerResponse
			qt, err := QuoteOf(v)
			if err != nil {
				return err
			}
			hash, err := PayloadHash(qt)
			if err != nil {
				return err
			}
			status := VersionStatus(v.Version, resp.LatestVersion, resp.WithdrawnVersion, v.ValidUntil, now)
			out.Responses = append(out.Responses, model.BuyerSellerResponse{
				ID: resp.ID, Version: v.Version, Status: status, PayloadHash: hash, SubmittedAt: v.SubmittedAt, StoreID: resp.StoreID, Quote: qt,
				OutsideBuyerRequestedRange: OutsideRange(approval.RangeLowerAmount, approval.RangeUpperAmount, basisQty, basisUnit, v),
				Shortlisted:                r.Shortlisted,
				Acceptability:              Acceptability(status, changed, resp.WriteClosedAt != nil, liveErr == nil),
			})
		}
		if more {
			last := rows[len(rows)-1]
			out.NextPageToken = EncodeToken(TokenSellerResponses, last.ProcurementSellerResponse.CreatedAt, last.ProcurementSellerResponse.ID)
		}
		return nil
	})
	return out, err
}
