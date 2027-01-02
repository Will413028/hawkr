package sellerside

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/quote"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/rfq"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const RequiredCapability = seller.CapMarketing

const (
	DefaultPageSize = 20
	MaxPageSize     = 50
)

var validDayChoices = []int32{7, 14, 30, 60, 90}

func validUntil(from time.Time, days int32) time.Time {
	return from.UTC().AddDate(0, 0, int(days))
}

func ParseVersion(field, raw string) (int32, error) {
	if raw == "" {
		return 0, nil
	}
	v, err := strconv.ParseInt(raw, 10, 32)
	if err != nil || v <= 0 {
		return 0, apperr.DeveloperOnly(apperr.KindInvalidInput, field+" is not a valid version").On(field)
	}
	return int32(v), nil
}

type Stores interface {
	RequireNotRetired(ctx context.Context, storeID ids.StoreID) error
	Store(ctx context.Context, storeID ids.StoreID) (seller.Store, error)
	StoreCurrency(ctx context.Context, storeID ids.StoreID) (string, error)
}

type Service struct {
	DB     *db.DB
	Now    func() time.Time
	Stores Stores
}

func (s Service) check() error {
	if s.Stores == nil {
		return errors.New("sellerside：Service.Stores 必填")
	}
	return nil
}

func (s Service) authorize(ctx context.Context, storeID ids.StoreID) error {
	st, err := s.Stores.Store(ctx, storeID)
	if err != nil {
		return err
	}
	return seller.Authorize(uitext.LocaleFrom(ctx), st, RequiredCapability)
}

func (s Service) guardWrite(ctx context.Context, storeID ids.StoreID) error {
	if err := s.Stores.RequireNotRetired(ctx, storeID); err != nil {
		return err
	}
	return s.authorize(ctx, storeID)
}

func (s Service) checkQuoteCurrency(ctx context.Context, storeID ids.StoreID, currency string) error {
	storeCurrency, err := s.Stores.StoreCurrency(ctx, storeID)
	if err != nil {
		return err
	}
	if currency != storeCurrency {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "the quote currency must be the store currency "+storeCurrency).On("Currency")
	}
	return nil
}

func checkRangeCurrency(ctx context.Context, quoteCurrency string, payload model.SellerFacing) error {
	if quoteCurrency != payload.Currency {
		return apperr.ForUser(apperr.KindFailedPrecondition, proctext.ErrorRangeCurrencyMismatch(uitext.LocaleFrom(ctx)))
	}
	return nil
}

func notFound(l uitext.Locale) error {
	return apperr.ForUser(apperr.KindNotFound, proctext.ErrorInquiryNotFound(l))
}

type closureFacts struct {
	Declined         bool
	RequesterDeleted bool
	RequestClosed    bool
	DeadlinePassed   bool
	ActiveAcceptance bool
	RequestChanged   bool
}

func (f closureFacts) cause() string {
	switch {
	case f.Declined:
		return model.WriteClosedDeclined
	case f.RequesterDeleted:
		return model.WriteClosedRequesterDeleted
	case f.RequestClosed:
		return model.WriteClosedRequestClosed
	case f.ActiveAcceptance:
		return model.WriteClosedActiveAcceptance
	case f.RequestChanged:
		return model.WriteClosedRequestChanged
	case f.DeadlinePassed:
		return model.WriteClosedDeadlinePassed
	}
	return ""
}

func closedError(cause string) error {
	switch cause {
	case model.WriteClosedDeclined:
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the seller declined this quote request").WithReason(apperr.ReasonRfqDeclinedBySeller)
	case model.WriteClosedRequesterDeleted:
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the buyer who sent this quote request was deleted").WithReason(apperr.ReasonRfqRequesterDeleted)
	case model.WriteClosedRequestClosed:
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the buyer closed this quote request").WithReason(apperr.ReasonRfqRequestClosed)
	case model.WriteClosedDeadlinePassed:
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the response deadline of this quote request has passed").WithReason(apperr.ReasonRfqResponseDeadlinePassed)
	case model.WriteClosedActiveAcceptance:
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "a quote has already been accepted for this request").WithReason(apperr.ReasonRfqCheckoutAlreadyActive)
	case model.WriteClosedRequestChanged:
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the request behind this quote request has changed").WithReason(apperr.ReasonRfqRequestChanged)
	}
	return nil
}

type view struct {
	pub       store.ProcurementRfqPublication
	approval  store.ProcurementRfqPublicationApproval
	published store.ProcurementRequestRevision
	payload   model.SellerFacing
	hash      string

	requesterGone bool
}

func newView(pub store.ProcurementRfqPublication, a store.ProcurementRfqPublicationApproval, rev store.ProcurementRequestRevision, requesterGone bool) (view, error) {
	payload, hash, err := rfq.SellerFacingOf(a, rev)
	if err != nil {
		return view{}, err
	}
	return view{pub: pub, approval: a, published: rev, payload: payload, hash: hash, requesterGone: requesterGone}, nil
}

func (v view) requestChanged(current map[ids.ProcurementRequestID]*store.ProcurementRequestRevision) (bool, error) {
	return rfq.RequestChanged(v.approval, v.published, current[v.pub.RequestID])
}

func storeAcceptances(ctx context.Context, q *store.Queries, storeID ids.StoreID, publicationIDs []ids.RfqPublicationID) (map[ids.RfqPublicationID]*model.SellerAcceptance, error) {
	rows, err := q.ListStoreAcceptances(ctx, store.ListStoreAcceptancesParams{StoreID: storeID, PublicationIds: ids.UUIDs(publicationIDs)})
	if err != nil {
		return nil, fmt.Errorf("sellerside：讀取本店的成交：%w", err)
	}
	out := make(map[ids.RfqPublicationID]*model.SellerAcceptance, len(rows))
	for _, r := range rows {
		out[r.PublicationID] = &model.SellerAcceptance{OrderNo: r.OrderNo, Version: r.SellerResponseVersion}
	}
	return out, nil
}

func currentRevisions(ctx context.Context, q *store.Queries, requestIDs []ids.ProcurementRequestID) (map[ids.ProcurementRequestID]*store.ProcurementRequestRevision, error) {
	rows, err := q.ListActiveRevisions(ctx, ids.UUIDs(requestIDs))
	if err != nil {
		return nil, fmt.Errorf("sellerside：讀取需求的現行版本：%w", err)
	}
	out := make(map[ids.ProcurementRequestID]*store.ProcurementRequestRevision, len(rows))
	for _, r := range rows {
		out[r.RequestID] = &r
	}
	return out, nil
}

func (v view) summary() model.SellerPublicationSummary {
	return model.SellerPublicationSummary{
		PublicationID: v.pub.ID, Version: v.pub.Version, SellerFacingHash: v.hash, PublishedAt: v.pub.PublishedAt,
	}
}

func loadView(ctx context.Context, q *store.Queries, storeID ids.StoreID, publicationID ids.RfqPublicationID) (view, error) {
	row, err := q.GetSellerPublicationView(ctx, store.GetSellerPublicationViewParams{PublicationID: publicationID, StoreID: storeID})
	if errors.Is(err, pgx.ErrNoRows) {
		return view{}, notFound(uitext.LocaleFrom(ctx))
	}
	if err != nil {
		return view{}, fmt.Errorf("sellerside：讀取詢價 %s：%w", publicationID, err)
	}
	return newView(row.ProcurementRfqPublication, row.ProcurementRfqPublicationApproval, row.ProcurementRequestRevision, row.RequesterGone)
}

func versionOf(resp store.ProcurementSellerResponse, v store.ProcurementSellerResponseVersion, payload model.SellerFacing, now time.Time) (model.SellerResponseVersion, error) {
	qt := quote.QuoteOf(v)
	hash, err := quote.PayloadHash(qt)
	if err != nil {
		return model.SellerResponseVersion{}, err
	}
	out := model.SellerResponseVersion{
		ResponseID: resp.ID, Version: v.Version, PublicationID: resp.PublicationID,
		Status:      quote.VersionStatus(v.Version, resp.LatestVersion, resp.WithdrawnVersion, v.ValidUntil, now),
		PayloadHash: hash, SubmittedAt: v.SubmittedAt, Quote: qt,
		OutsideRange: quote.OutsideRange(payload.LowerBoundAmount, payload.UpperBoundAmount, v),
	}
	if v.Version < resp.LatestVersion {
		out.SupersededByVersion = v.Version + 1
	}
	return out, nil
}

func closureOf(r store.ProcurementSellerResponse) model.ResponseClosure {
	c := model.ResponseClosure{ResponseID: r.ID, PublicationID: r.PublicationID, LatestVersion: r.LatestVersion, WriteClosedAt: r.WriteClosedAt}
	if r.WithdrawnVersion != nil {
		c.WithdrawnVersion = *r.WithdrawnVersion
	}
	if r.WriteClosedReason != nil {
		c.WriteClosedReason = *r.WriteClosedReason
	}
	return c
}

func (s Service) ensureAndLock(ctx context.Context, q *store.Queries, storeID ids.StoreID, publicationID ids.RfqPublicationID) (store.ProcurementSellerResponse, error) {
	if err := q.EnsureSellerResponse(ctx, store.EnsureSellerResponseParams{ID: ids.New[ids.SellerResponseID](uuid.NewV7), PublicationID: publicationID, StoreID: storeID, Now: s.Now()}); err != nil {
		return store.ProcurementSellerResponse{}, fmt.Errorf("sellerside：建立回價身分列：%w", err)
	}
	return s.lock(ctx, q, storeID, publicationID)
}

func (s Service) lock(ctx context.Context, q *store.Queries, storeID ids.StoreID, publicationID ids.RfqPublicationID) (store.ProcurementSellerResponse, error) {
	r, err := q.LockSellerResponseForStore(ctx, store.LockSellerResponseForStoreParams{PublicationID: publicationID, StoreID: storeID})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.ProcurementSellerResponse{}, notFound(uitext.LocaleFrom(ctx))
	}
	if err != nil {
		return store.ProcurementSellerResponse{}, fmt.Errorf("sellerside：鎖回價身分列：%w", err)
	}
	return r, nil
}

func deadlinePassed(payload model.SellerFacing, now time.Time) bool {
	return rfq.DeadlinePassed(payload.ResponseDate, now)
}

func checkWritable(ctx context.Context, q *store.Queries, resp store.ProcurementSellerResponse, v view, clock func() time.Time) (time.Time, error) {
	facts, now, err := lockClosureFacts(ctx, q, resp, v, clock)
	if err != nil {
		return time.Time{}, err
	}
	return now, closedError(facts.cause())
}

func checkWithdrawable(ctx context.Context, q *store.Queries, resp store.ProcurementSellerResponse, v view, clock func() time.Time) (time.Time, error) {
	facts, now, err := lockClosureFacts(ctx, q, resp, v, clock)
	if err != nil {
		return time.Time{}, err
	}
	facts.RequestChanged = false
	facts.DeadlinePassed = false
	return now, closedError(facts.cause())
}

func lockClosureFacts(ctx context.Context, q *store.Queries, resp store.ProcurementSellerResponse, v view, clock func() time.Time) (closureFacts, time.Time, error) {
	none := func(err error) (closureFacts, time.Time, error) { return closureFacts{}, time.Time{}, err }
	closed, err := q.LockRequestConversationDeleted(ctx, resp.RequestID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return none(fmt.Errorf("sellerside：鎖需求 %s 的對話列：%w", resp.RequestID, err))
	}
	gone, err := q.PublicationRequesterGone(ctx, v.pub.ID)
	if err != nil {
		return none(fmt.Errorf("sellerside：讀取詢價 %s 的詢價者狀態：%w", v.pub.ID, err))
	}
	now := clock()
	active, err := q.HasActiveAcceptance(ctx, resp.RequestID)
	if err != nil {
		return none(fmt.Errorf("sellerside：讀取需求 %s 的成交：%w", resp.RequestID, err))
	}
	current, err := currentRevisions(ctx, q, []ids.ProcurementRequestID{v.pub.RequestID})
	if err != nil {
		return none(err)
	}
	changed, err := v.requestChanged(current)
	if err != nil {
		return none(err)
	}
	return closureFacts{
		Declined:         resp.WriteClosedAt != nil,
		RequesterDeleted: gone,
		RequestClosed:    closed,
		DeadlinePassed:   deadlinePassed(v.payload, now),
		ActiveAcceptance: active,
		RequestChanged:   changed,
	}, now, nil
}
