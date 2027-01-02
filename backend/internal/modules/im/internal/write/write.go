package write

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/live"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Buyers interface {
	AccountIDByBuyerID(ctx context.Context, buyerID ids.BuyerID) (ids.AccountID, error)
	ProfileByBuyerID(ctx context.Context, buyerID ids.BuyerID) (buyer.Profile, error)
	IsBlockingStore(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID) (bool, error)

	RequireNotClosed(ctx context.Context, buyerID ids.BuyerID) error
	RequireUnrestricted(ctx context.Context, buyerID ids.BuyerID) error
}

type Stores interface {
	Store(ctx context.Context, storeID ids.StoreID) (seller.Store, error)
	StoreBlocksBuyer(ctx context.Context, storeID ids.StoreID, buyerID ids.BuyerID) (bool, error)

	StoresBlockingBuyer(ctx context.Context, buyerID ids.BuyerID, storeIDs []ids.StoreID) (map[ids.StoreID]bool, error)
	BuyersBlockedByStore(ctx context.Context, storeID ids.StoreID, buyerIDs []ids.BuyerID) (map[ids.BuyerID]bool, error)

	RequireNotRetired(ctx context.Context, storeID ids.StoreID) error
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
	d                  Deps
	inactive           func(ctx context.Context, kind model.PartyKind, id uuid.UUID) (bool, error)
	conversationExists func(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID) (bool, error)
}

func New(d Deps) *Service {
	s := &Service{d: d}
	s.inactive = func(ctx context.Context, kind model.PartyKind, id uuid.UUID) (bool, error) {
		return s.q(ctx).PartyInactive(ctx, store.PartyInactiveParams{Kind: string(kind), PartyID: id})
	}
	s.conversationExists = func(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID) (bool, error) {
		return s.q(ctx).ConversationExists(ctx, store.ConversationExistsParams{BuyerID: buyerID, StoreID: storeID})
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
		var buyerID ids.BuyerID
		var storeID ids.StoreID
		var readSeq int64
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
		payload := live.ReadBatch(p.BuyerID, ids.StoreID{})
		if p.Kind == model.PartyBuyer {
			n, err = q.MarkAllReadBuyer(ctx, p.BuyerID)
		} else {
			payload = live.ReadBatch(ids.BuyerID{}, p.Store.StoreID)
			n, err = q.MarkAllReadStore(ctx, p.Store.StoreID)
		}
		if err != nil || n == 0 {
			return err
		}
		return q.Notify(ctx, payload.Encode())
	})
}
