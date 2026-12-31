package write

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/rows"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/review/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/revalidate"
	"github.com/Will413028/hawkr/backend/internal/platform/textfilter"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Buyers interface {
	AccountIDByBuyerID(ctx context.Context, buyerID int64) (int64, error)

	RequireActive(ctx context.Context, buyerID int64) error
}

type Stores interface {
	Store(ctx context.Context, storeID int64) (seller.Store, error)
}

type Deps struct {
	DB     *db.DB
	Events *events.Bus
	Media  model.Media
	Jobs   jobs.Enqueuer
	Buyers Buyers
	Stores Stores
	Orders model.Orders
	NewID  func() uuid.UUID
	Now    func() time.Time
	Logger *slog.Logger
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func orderNotFound(l uitext.Locale) error {
	return model.WithReason(apperr.ForUser(apperr.KindNotFound, text.ReviewOrderNotFound(l)), model.ReasonOrderNotFound)
}

func (s *Service) Submit(ctx context.Context, in model.SubmitInput) (model.Review, error) {
	l := uitext.LocaleFrom(ctx)
	content, rating, err := s.checkSubmit(l, &in)
	if err != nil {
		return model.Review{}, err
	}

	order, err := s.d.Orders.OrderForReview(ctx, in.OrderNo)
	switch {
	case errors.Is(err, model.ErrOrderNotFound):
		return model.Review{}, orderNotFound(l)
	case err != nil:
		return model.Review{}, apperr.WithCause(apperr.ForUser(apperr.KindUnavailable, text.ReviewOrderUnavailable(l)), err)
	}
	if order.BuyerID != in.BuyerID {
		return model.Review{}, orderNotFound(l)
	}
	if err := statusRefusal(order.Status); err != nil {
		return model.Review{}, err
	}
	if err := refundRefusal(order.FullyRefunded); err != nil {
		return model.Review{}, err
	}
	inactive, err := s.q(ctx).AuthorInactive(ctx, in.BuyerID)
	if err != nil {
		return model.Review{}, err
	}
	if inactive {
		return model.Review{}, apperr.ForUser(apperr.KindFailedPrecondition, text.ReviewAuthorInactive(l))
	}
	if err := windowRefusal(order.CompletedAt, s.d.Now()); err != nil {
		return model.Review{}, err
	}
	item, ok := findItem(order.Items, in.OrderItemID)
	if !ok {
		return model.Review{}, apperr.ForUser(apperr.KindInvalidInput, text.ReviewItemNotInOrder(l)).On("OrderItemID")
	}
	if err := productRefusal(item.ProductID); err != nil {
		return model.Review{}, err
	}

	orderStore, err := s.d.Stores.Store(ctx, order.StoreID)
	if err != nil {
		return model.Review{}, apperr.WithCause(apperr.ForUser(apperr.KindUnavailable, text.ReviewOrderUnavailable(l)), err)
	}

	var uploader media.Uploader
	if len(in.StagedTokens) > 0 {
		accountID, err := s.d.Buyers.AccountIDByBuyerID(ctx, in.BuyerID)
		if err != nil {
			return model.Review{}, err
		}
		uploader = media.Uploader{ID: accountID}
	}

	var out model.Review
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		if err := s.d.Buyers.RequireActive(ctx, in.BuyerID); err != nil {
			if k := apperr.KindOf(err); k == apperr.KindFailedPrecondition || k == apperr.KindNotFound {
				return apperr.ForUser(apperr.KindFailedPrecondition, text.ReviewAuthorInactive(l))
			}
			return err
		}
		now := s.d.Now().UTC()
		id := s.d.NewID()
		row, err := q.InsertReview(ctx, store.InsertReviewParams{
			ID: id, OrderNo: order.OrderNo, OrderItemID: item.OrderItemID, BuyerID: in.BuyerID, StoreID: order.StoreID, ProductID: item.ProductID,
			Rating: rating, Content: optional(content), SkuName: item.SkuName, Price: item.Price, Currency: orderStore.Currency, CreatedAt: now,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return model.WithReason(apperr.DeveloperOnly(apperr.KindAlreadyExists, "the order item has already been reviewed"), model.ReasonAlreadyExists)
		}
		if err != nil {
			return err
		}
		items := make([]media.ConfirmItem, len(in.StagedTokens))
		for i, token := range in.StagedTokens {
			items[i] = media.ConfirmItem{Field: apperr.IndexedField("StagedTokens", i), Token: token}
		}
		assets, err := media.ConfirmFields(ctx, s.d.Media, uploader, items, media.VisibilityPublic)
		if err != nil {
			return err
		}
		images := make([]model.Image, len(assets))
		for i, a := range assets {
			if err := q.InsertReviewImage(ctx, store.InsertReviewImageParams{ReviewID: id, Position: int16(i), AssetID: a.ID, ObjectKey: a.ObjectKey}); err != nil {
				return err
			}
			images[i] = model.Image{AssetID: a.ID, ObjectKey: a.ObjectKey}
		}
		if err := rows.RequestRatingRecompute(ctx, q, now, item.ProductID); err != nil {
			return err
		}
		if err := s.bust(ctx, order.StoreID, item.ProductID); err != nil {
			return err
		}
		if err := events.Publish(ctx, s.d.Events, model.ReviewCreated{EventID: s.d.NewID(), OccurredAt: now, ReviewID: id, BuyerID: in.BuyerID, StoreID: order.StoreID, ProductID: item.ProductID}); err != nil {
			return err
		}
		out = rows.Review(row, images)
		return nil
	})
	return out, err
}

func (s *Service) checkSubmit(l uitext.Locale, in *model.SubmitInput) (string, int16, error) {
	if in.OrderNo == "" {
		return "", 0, apperr.ForUser(apperr.KindInvalidInput, text.ReviewOrderRequired(l)).On("OrderNo")
	}
	if in.OrderItemID == uuid.Nil() {
		return "", 0, apperr.ForUser(apperr.KindInvalidInput, text.ReviewOrderItemInvalid(l)).On("OrderItemID")
	}
	if in.Rating < model.MinRating || in.Rating > model.MaxRating {
		return "", 0, apperr.ForUser(apperr.KindInvalidInput, text.ReviewRatingInvalid(l)).On("Rating")
	}
	if len(in.StagedTokens) > model.MaxImages {
		return "", 0, apperr.ForUser(apperr.KindInvalidInput, text.ReviewTooManyImages(l, text.ReviewTooManyImagesArgs{Max: model.MaxImages})).On("StagedTokens")
	}
	tokens := make([]string, len(in.StagedTokens))
	seen := make(map[string]struct{}, len(tokens))
	for i, t := range in.StagedTokens {
		t = strings.TrimSpace(t)
		field := apperr.IndexedField("StagedTokens", i)
		if t == "" {
			return "", 0, apperr.ForUser(apperr.KindInvalidInput, text.ReviewStagedTokenBlank(l)).On(field)
		}
		if _, dup := seen[t]; dup {
			return "", 0, apperr.ForUser(apperr.KindInvalidInput, text.ReviewStagedTokenDuplicate(l)).On(field)
		}
		seen[t] = struct{}{}
		tokens[i] = t
	}
	in.StagedTokens = tokens
	if !utf8.ValidString(in.Content) {
		return "", 0, apperr.ForUser(apperr.KindInvalidInput, text.ReviewContentInvalidText(l)).On("Content")
	}
	content := trimtext.Trim(in.Content)
	if utf8.RuneCountInString(content) > model.MaxContentRunes {
		return "", 0, apperr.ForUser(apperr.KindInvalidInput, text.ReviewContentTooLong(l, text.ReviewContentTooLongArgs{Max: model.MaxContentRunes})).On("Content")
	}
	if hit, _ := textfilter.Check(content); hit {
		return "", 0, model.WithReason(apperr.ForUser(apperr.KindInvalidInput, text.ReviewModerationRejected(l)).On("Content"), model.ReasonModerationRejected)
	}
	return content, int16(in.Rating), nil
}

func findItem(items []model.OrderItem, id uuid.UUID) (model.OrderItem, bool) {
	for _, it := range items {
		if it.OrderItemID == id {
			return it, true
		}
	}
	return model.OrderItem{}, false
}

func (s *Service) bust(ctx context.Context, storeID int64, productID uuid.UUID) error {
	tags := []string{revalidate.ProductTag(productID)}
	st, err := s.d.Stores.Store(ctx, storeID)
	switch {
	case err == nil:
		tags = append(tags, revalidate.StoreTags(st.StoreID, st.StoreCode)...)
	case apperr.KindOf(err) == apperr.KindNotFound:
	default:
		return err
	}
	return s.d.Jobs.Enqueue(ctx, revalidate.Args{Tags: tags}, nil)
}

func (s *Service) Reply(ctx context.Context, in model.ReplyInput) (model.Review, error) {
	l := uitext.LocaleFrom(ctx)
	if err := seller.Authorize(uitext.LocaleFrom(ctx), in.Store, seller.CapMarketing); err != nil {
		return model.Review{}, err
	}
	if !utf8.ValidString(in.Content) {
		return model.Review{}, apperr.ForUser(apperr.KindInvalidInput, text.ReviewReplyInvalidText(l)).On("Content")
	}
	content := trimtext.Trim(in.Content)
	if content == "" {
		return model.Review{}, apperr.ForUser(apperr.KindInvalidInput, text.ReviewReplyRequired(l)).On("Content")
	}
	if utf8.RuneCountInString(content) > model.MaxContentRunes {
		return model.Review{}, apperr.ForUser(apperr.KindInvalidInput, text.ReviewReplyTooLong(l, text.ReviewReplyTooLongArgs{Max: model.MaxContentRunes})).On("Content")
	}
	if hit, _ := textfilter.Check(content); hit {
		return model.Review{}, model.WithReason(apperr.ForUser(apperr.KindInvalidInput, text.ReviewModerationRejected(l)).On("Content"), model.ReasonModerationRejected)
	}

	var out model.Review
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		if _, err := q.LockReview(ctx, in.ReviewID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.ForUser(apperr.KindNotFound, text.ReviewNotFound(l))
			}
			return err
		}
		now := s.d.Now().UTC()
		params := store.ReplyToReviewParams{ID: in.ReviewID, StoreID: in.Store.StoreID, Content: &content, Now: &now}
		row, err := q.ReplyToReview(ctx, params)
		if errors.Is(err, pgx.ErrNoRows) {
			if derr := s.diagnoseReply(ctx, q, in); !errors.Is(derr, errReplyRefusalUnexplained) {
				return derr
			}
			row, err = q.ReplyToReview(ctx, params)
			if errors.Is(err, pgx.ErrNoRows) {
				derr := s.diagnoseReply(ctx, q, in)
				if errors.Is(derr, errReplyRefusalUnexplained) {
					return fmt.Errorf("review：回覆 %s 被拒絕但查不到原因", in.ReviewID)
				}
				return derr
			}
		}
		if err != nil {
			return err
		}
		images, err := q.ListReviewImages(ctx, []uuid.UUID{row.ID})
		if err != nil {
			return err
		}
		out = rows.Review(row, rows.Images(images)[row.ID])
		return nil
	})
	return out, err
}

var errReplyRefusalUnexplained = errors.New("review：回覆被拒絕但沒有任何事實能解釋")

func (s *Service) diagnoseReply(ctx context.Context, q *store.Queries, in model.ReplyInput) error {
	l := uitext.LocaleFrom(ctx)
	existing, err := q.GetReviewForDiagnosis(ctx, in.ReviewID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return apperr.ForUser(apperr.KindNotFound, text.ReviewNotFound(l))
	case err != nil:
		return err
	case existing.StoreID != in.Store.StoreID && existing.Hidden:
		return apperr.ForUser(apperr.KindNotFound, text.ReviewNotFound(l))
	case existing.AuthorInactive:
		return apperr.ForUser(apperr.KindNotFound, text.ReviewNotFound(l))
	case existing.StoreID != in.Store.StoreID:
		return apperr.ForUser(apperr.KindPermissionDenied, text.ReviewNotYourReview(l))
	case existing.Hidden:
		return model.WithReason(apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the review is hidden"), model.ReasonHidden)
	case existing.ReplyTakenDown:
		return model.WithReason(apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the reply to the review was taken down"), model.ReasonReplyTakenDown)
	}
	return errReplyRefusalUnexplained
}

func (s *Service) aggregateChanged(ctx context.Context, q *store.Queries, storeID int64, productID uuid.UUID) error {
	if err := s.bust(ctx, storeID, productID); err != nil {
		return err
	}
	return rows.RequestRatingRecompute(ctx, q, s.d.Now().UTC(), productID)
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
