package quote

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/rfq"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type ListInput struct {
	BuyerID       ids.BuyerID
	RequestID     ids.ProcurementRequestID
	PublicationID ids.RfqPublicationID
	PageSize      int32
	PageToken     string
}

const (
	TokenSellerResponses    = "seller_responses"
	TokenSellerPublications = "seller_publications"
)

type Token[I interface{ IsZero() bool }] struct {
	Kind      string `json:"k"`
	CreatedAt int64  `json:"c"`
	ID        I      `json:"i"`
}

func EncodeToken[I interface{ IsZero() bool }](kind string, t time.Time, id I) string {
	b, _ := json.Marshal(Token[I]{Kind: kind, CreatedAt: t.UnixMicro(), ID: id})
	return base64.RawURLEncoding.EncodeToString(b)
}

var minTokenMicro = time.Date(-4712, 1, 2, 0, 0, 0, 0, time.UTC).UnixMicro()

func DecodeToken[I interface{ IsZero() bool }](kind, raw string) (Token[I], bool) {
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return Token[I]{}, false
	}
	var t Token[I]
	if err := json.Unmarshal(b, &t); err != nil || t.Kind != kind || t.ID.IsZero() || t.CreatedAt < minTokenMicro {
		return Token[I]{}, false
	}
	return t, true
}

func publishedRequest(ctx context.Context, q *store.Queries, buyerID ids.BuyerID, requestID ids.ProcurementRequestID, approvalID ids.PublicationApprovalID) (store.ProcurementRfqPublicationApproval, store.ProcurementRequestRevision, error) {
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
		return model.SellerResponsePage{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "page_size must not be negative").On("page_size")
	case pageSize == 0:
		pageSize = DefaultPageSize
	case pageSize > MaxPageSize:
		pageSize = MaxPageSize
	}
	params := store.ListCurrentSellerResponsesParams{RequestID: in.RequestID, PublicationID: in.PublicationID, BuyerID: &in.BuyerID, PageSize: pageSize + 1}
	if in.PageToken != "" {
		t, ok := DecodeToken[ids.SellerResponseID](TokenSellerResponses, in.PageToken)
		if !ok {
			return model.SellerResponsePage{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "page_token is not a valid page token").On("page_token")
		}
		after, id := time.UnixMicro(t.CreatedAt).UTC(), t.ID
		params.AfterCreatedAt, params.AfterID = &after, ids.UUIDPtr(&id)
	}
	var out model.SellerResponsePage
	err := s.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(s.DB.Conn(ctx))
		buyer := in.BuyerID
		pub, err := q.GetPublication(ctx, store.GetPublicationParams{ID: in.PublicationID, BuyerID: &buyer})
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && pub.RequestID != in.RequestID) {
			return apperr.ForUser(apperr.KindNotFound, proctext.ErrorPublicationNotFound(uitext.LocaleFrom(ctx)))
		}
		if err != nil {
			return fmt.Errorf("quote：讀取發布：%w", err)
		}
		if _, err := q.GetConversationByRequest(ctx, store.GetConversationByRequestParams{RequestID: in.RequestID, BuyerID: buyer}); errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, proctext.ErrorRequestConversationNotFound(uitext.LocaleFrom(ctx)))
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
		unit := ""
		if rev.Unit != nil {
			unit = *rev.Unit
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
			qt := QuoteOf(v)
			hash, err := PayloadHash(qt)
			if err != nil {
				return err
			}
			status := VersionStatus(v.Version, resp.LatestVersion, resp.WithdrawnVersion, v.ValidUntil, now)
			out.Responses = append(out.Responses, model.BuyerSellerResponse{
				ID: resp.ID, Version: v.Version, Status: status, PayloadHash: hash, SubmittedAt: v.SubmittedAt, StoreID: resp.StoreID, Quote: qt, Unit: unit,
				OutsideBuyerRequestedRange: OutsideRange(approval.RangeLowerAmount, approval.RangeUpperAmount, v),
				Shortlisted:                r.Shortlisted,
				Acceptability:              Acceptability(StandingOf(resp, v.Version, v.ValidUntil, now), status == model.ResponseWithdrawn, changed, liveErr == nil),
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
