package write

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/live"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/rows"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Buyers interface {
	AccountIDByBuyerID(ctx context.Context, buyerID int64) (int64, error)
	ProfileByBuyerID(ctx context.Context, buyerID int64) (buyer.Profile, error)
	IsBlockingStore(ctx context.Context, buyerID, storeID int64) (bool, error)

	LockNotClosed(ctx context.Context, buyerID int64) error
	RequireUnrestricted(ctx context.Context, buyerID int64) error
}

type Stores interface {
	Store(ctx context.Context, storeID int64) (seller.Store, error)
	StoreBlocksBuyer(ctx context.Context, storeID, buyerID int64) (bool, error)

	StoresBlockingBuyer(ctx context.Context, buyerID int64, storeIDs []int64) (map[int64]bool, error)
	BuyersBlockedByStore(ctx context.Context, storeID int64, buyerIDs []int64) (map[int64]bool, error)

	LockNotRetired(ctx context.Context, storeID int64) error
}

type Deps struct {
	DB     *db.DB
	Events *events.Bus
	Media  model.Media
	Buyers Buyers
	Stores Stores
	Orders model.Orders
	NewID  func() uuid.UUID
	Now    func() time.Time
	Logger *slog.Logger
}

type Service struct {
	d        Deps
	inactive func(ctx context.Context, kind model.PartyKind, id int64) (bool, error)
}

func New(d Deps) *Service {
	s := &Service{d: d}
	s.inactive = func(ctx context.Context, kind model.PartyKind, id int64) (bool, error) {
		return s.q(ctx).PartyInactive(ctx, store.PartyInactiveParams{Kind: string(kind), PartyID: id})
	}
	return s
}

func (s *Service) inTx(ctx context.Context, fn func(ctx context.Context) error) error {
	_, nested := db.TxFrom(ctx)
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if !nested {
			ms := strconv.FormatInt(model.WriteTxTimeout.Milliseconds(), 10)
			if _, err := s.d.DB.Conn(ctx).Exec(ctx,
				`SELECT set_config('statement_timeout', $1, true), set_config('idle_in_transaction_session_timeout', $1, true), set_config('transaction_timeout', $1, true)`, ms); err != nil {
				return err
			}
		}
		return fn(ctx)
	})
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func (s *Service) MarkRead(ctx context.Context, conversationID uuid.UUID, p model.Party, uptoSeq int64) error {
	l := uitext.LocaleFrom(ctx)
	if err := p.Authorize(uitext.LocaleFrom(ctx)); err != nil {
		return err
	}
	return s.inTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		var buyerID, storeID, readSeq int64
		var advanced bool
		var side string
		var err error
		if p.Kind == model.PartyBuyer {
			var r store.MarkReadBuyerRow
			r, err = q.MarkReadBuyer(ctx, store.MarkReadBuyerParams{UptoSeq: uptoSeq, ID: conversationID, BuyerID: p.BuyerID})
			buyerID, storeID, readSeq, advanced, side = r.BuyerID, r.StoreID, r.ReadSeq, r.Advanced, live.SideBuyer
		} else {
			var r store.MarkReadStoreRow
			r, err = q.MarkReadStore(ctx, store.MarkReadStoreParams{UptoSeq: uptoSeq, ID: conversationID, StoreID: p.Store.StoreID})
			buyerID, storeID, readSeq, advanced, side = r.BuyerID, r.StoreID, r.ReadSeq, r.Advanced, live.SideStore
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, text.ImConversationNotFound(l))
		}
		if err != nil {
			return err
		}
		if !advanced {
			return nil
		}
		return q.Notify(ctx, live.Read(conversationID, buyerID, storeID, readSeq, side).Encode())
	})
}

func (s *Service) MarkAllRead(ctx context.Context, p model.Party) error {
	if err := p.Authorize(uitext.LocaleFrom(ctx)); err != nil {
		return err
	}
	return s.inTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		var n int64
		var err error
		payload := live.ReadBatch(p.BuyerID, 0)
		if p.Kind == model.PartyBuyer {
			n, err = q.MarkAllReadBuyer(ctx, p.BuyerID)
		} else {
			payload = live.ReadBatch(0, p.Store.StoreID)
			n, err = q.MarkAllReadStore(ctx, p.Store.StoreID)
		}
		if err != nil || n == 0 {
			return err
		}
		return q.Notify(ctx, payload.Encode())
	})
}

func (s *Service) Hide(ctx context.Context, in model.HideInput) (model.Hide, error) {
	in.Text, in.SourceRef = trimtext.Trim(in.Text), trimtext.Trim(in.SourceRef)
	if err := checkReason(in); err != nil {
		return model.Hide{}, err
	}
	var out model.Hide
	err := s.inTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		msg, err := q.LockMessage(ctx, in.MessageID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.ForUser(apperr.KindNotFound, text.HideMessageNotFound())
			}
			return err
		}
		if model.PartyKind(msg.SenderKind) == model.PartyStore {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.HideStoreMessage())
		}
		id := s.d.NewID()
		row, err := q.InsertHide(ctx, store.InsertHideParams{
			ID: id, MessageID: in.MessageID, ReasonCategory: in.Category, ReasonText: in.Text, SourceRef: optional(in.SourceRef), AdminID: in.AdminID, Now: s.d.Now().UTC(),
		})
		if err != nil {
			return err
		}
		out = rows.Hide(row, row.ID == id)
		if row.ID != id {
			return nil
		}
		if err := q.Notify(ctx, live.Visible(msg.ConversationID, msg.BuyerID, msg.StoreID, msg.Seq).Encode()); err != nil {
			return err
		}
		return events.Publish(ctx, s.d.Events, model.MessageHidden{
			EventID: s.d.NewID(), OccurredAt: out.HiddenAt, SanctionID: out.ID, ConversationID: msg.ConversationID, MessageID: in.MessageID,
			AuthorKind: model.PartyBuyer, AuthorID: msg.BuyerID, Category: policy.Category(out.Category), SourceRef: out.SourceRef, EnforcementID: in.EnforcementID, AppealDeadline: in.AppealDeadline,
		})
	})
	return out, err
}

func (s *Service) Restore(ctx context.Context, in model.RestoreInput) (model.Hide, error) {
	in.Reason = trimtext.Trim(in.Reason)
	if in.AdminID <= 0 {
		return model.Hide{}, apperr.ForUser(apperr.KindInvalidInput, text.HideAdminRequired()).On("AdminID")
	}
	if !utf8.ValidString(in.Reason) {
		return model.Hide{}, apperr.ForUser(apperr.KindInvalidInput, text.HideTextInvalid()).On("Reason")
	}
	if n := utf8.RuneCountInString(in.Reason); n < 1 || n > model.MaxHideReasonRunes {
		return model.Hide{}, apperr.ForUser(apperr.KindInvalidInput, text.HideRestoreReason(text.HideRestoreReasonArgs{Max: model.MaxHideReasonRunes})).On("Reason")
	}
	var out model.Hide
	err := s.inTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		msg, err := q.LockMessage(ctx, in.MessageID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.ForUser(apperr.KindNotFound, text.HideMessageNotFound())
			}
			return err
		}
		row, err := q.RestoreHide(ctx, store.RestoreHideParams{MessageID: in.MessageID, AdminID: &in.AdminID, Reason: &in.Reason, Now: s.d.Now().UTC(), SourceRef: optional(in.SourceRef)})
		if errors.Is(err, pgx.ErrNoRows) {
			if active, aerr := q.HasActiveHide(ctx, in.MessageID); aerr != nil {
				return aerr
			} else if active {
				return apperr.ForUser(apperr.KindFailedPrecondition, text.HideSourceMismatch())
			}
			return apperr.ForUser(apperr.KindFailedPrecondition, text.HideNotHidden())
		}
		if err != nil {
			return err
		}
		out = rows.Hide(row, false)
		if err := q.Notify(ctx, live.Visible(msg.ConversationID, msg.BuyerID, msg.StoreID, msg.Seq).Encode()); err != nil {
			return err
		}
		return events.Publish(ctx, s.d.Events, model.MessageRestored{
			EventID: s.d.NewID(), OccurredAt: *out.RestoredAt, SanctionID: out.ID, ConversationID: msg.ConversationID, MessageID: in.MessageID,
			AuthorKind: model.PartyBuyer, AuthorID: msg.BuyerID, Category: policy.Category(out.Category), SourceRef: out.SourceRef, EnforcementID: in.EnforcementID, Cause: in.Cause,
		})
	})
	return out, err
}

func checkReason(in model.HideInput) error {
	if in.AdminID <= 0 {
		return apperr.ForUser(apperr.KindInvalidInput, text.HideAdminRequired()).On("AdminID")
	}
	valid := false
	for _, c := range policy.CommunityAssessable() {
		valid = valid || string(c) == in.Category
	}
	if !valid {
		return apperr.ForUser(apperr.KindInvalidInput, text.HideCategoryInvalid()).On("Category")
	}
	if !utf8.ValidString(in.Text) || !utf8.ValidString(in.SourceRef) {
		return apperr.ForUser(apperr.KindInvalidInput, text.HideTextInvalid()).On("Text")
	}
	if utf8.RuneCountInString(in.Text) > model.MaxHideReasonRunes {
		return apperr.ForUser(apperr.KindInvalidInput, text.HideReasonTooLong(text.HideReasonTooLongArgs{Max: model.MaxHideReasonRunes})).On("Text")
	}
	if utf8.RuneCountInString(in.SourceRef) > model.MaxSourceRefRunes {
		return apperr.ForUser(apperr.KindInvalidInput, text.HideSourceRefTooLong(text.HideSourceRefTooLongArgs{Max: model.MaxSourceRefRunes})).On("SourceRef")
	}
	return nil
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (s *Service) HiddenContentsByHideIDs(ctx context.Context, hideIDs []uuid.UUID) ([]model.HiddenContent, error) {
	rows, err := s.q(ctx).HiddenContentByHideIDs(ctx, hideIDs)
	if err != nil {
		return nil, fmt.Errorf("im：讀取被隱藏的內容：%w", err)
	}
	out := make([]model.HiddenContent, len(rows))
	for i, r := range rows {
		out[i] = model.HiddenContent{HideID: r.HideID, ContentID: r.MessageID, StoreID: r.StoreID, Body: r.Body, Text: r.ReasonText}
	}
	return out, nil
}
