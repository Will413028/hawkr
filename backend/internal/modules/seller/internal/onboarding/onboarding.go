package onboarding

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/agreement"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/money"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Identity interface {
	LockAccount(context.Context, ids.AccountID) (bool, error)
	GrantRole(context.Context, identity.GrantRoleInput) error
	Account(context.Context, ids.AccountID) (identity.Account, error)
}

type Buyers interface {
	BuyerIDsByAccount(context.Context, ids.AccountID) ([]ids.BuyerID, error)
	AccountRestricted(context.Context, ids.AccountID) (bool, error)
}

type Deps struct {
	NewID     func() uuid.UUID
	DB        *db.DB
	Events    *events.Bus
	Jobs      jobs.Enqueuer
	Identity  Identity
	Buyers    Buyers
	Now       func() time.Time
	StoreCode func(now time.Time) (int64, error)
}

type Service struct {
	d Deps
}

const maxStoreCodeAttempts = 5

func New(d Deps) *Service {
	if d.StoreCode == nil {
		d.StoreCode = RandomStoreCode
	}
	return &Service{d: d}
}

func RandomStoreCode(now time.Time) (int64, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(100_000_000))
	if err != nil {
		return 0, fmt.Errorf("seller：產生 store_code：%w", err)
	}
	return int64(now.UTC().Year()%100)*100_000_000 + n.Int64(), nil
}

func (s *Service) Apply(ctx context.Context, in model.ApplyInput) (model.Store, error) {
	if err := model.NonNil(in.AccountID); err != nil {
		return model.Store{}, err
	}
	profile := model.Profile{
		StoreName:    in.StoreName,
		Description:  model.Text(in.Description),
		ContactPhone: model.Text(in.ContactPhone),
		Address:      in.Address,
		Prize:        model.Text(in.Prize),
	}
	if err := model.Normalize(uitext.LocaleFrom(ctx), &profile); err != nil {
		return model.Store{}, err
	}
	if err := model.CheckAgreements(uitext.LocaleFrom(ctx), model.ApplyAgreements, in.AcceptedAgreements); err != nil {
		return model.Store{}, err
	}
	var created store.SellerStore
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if _, err := s.d.Identity.LockAccount(ctx, in.AccountID); err != nil {
			return err
		}
		if err := s.requireBuyer(ctx, in.AccountID); err != nil {
			return err
		}
		q := store.New(s.d.DB.Conn(ctx))
		if _, err := q.LockAccountStores(ctx, in.AccountID); err != nil {
			return err
		}
		now := s.d.Now().UTC()
		state, err := s.openingState(ctx, q, in.AccountID, now)
		if err != nil {
			return err
		}
		if err := model.OpeningBlock(uitext.LocaleFrom(ctx), state); err != nil {
			return err
		}
		if created, err = s.insert(ctx, q, in.AccountID, profile, now); err != nil {
			return err
		}
		if err := agreement.Record(ctx, q, s.d.NewID, created.StoreID, in.AccountID, in.AcceptedAgreements, now, agreement.Subject{},
			agreement.Source{ClientIP: in.ClientIP, UserAgent: in.UserAgent}); err != nil {
			return err
		}
		if err := s.d.Identity.GrantRole(ctx, identity.GrantRoleInput{
			AccountID: in.AccountID, Role: identity.RoleSeller,
		}); err != nil {
			return err
		}
		if err := events.PublishRequired(ctx, s.d.Events, model.StoreOpened{
			EventID: uuid.NewV7(), OccurredAt: now,
			StoreID: created.StoreID, StoreCode: created.StoreCode, AccountID: created.AccountID,
		}, model.StoreOpenedShippingSubscriber, model.StoreOpenedMeasureSubscriber); err != nil {
			return err
		}
		return stint.Invalidate(ctx, s.d.Jobs, created)
	})
	if err != nil {
		return model.Store{}, err
	}
	return stint.Load(ctx, store.New(s.d.DB.Conn(ctx)), created, s.d.Now().UTC())
}

func (s *Service) requireBuyer(ctx context.Context, accountID ids.AccountID) error {
	ids, err := s.d.Buyers.BuyerIDsByAccount(ctx, accountID)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return fmt.Errorf("seller：帳號 %s 沒有買家列", accountID)
	}
	return nil
}

func (s *Service) openingState(ctx context.Context, q *store.Queries, accountID ids.AccountID, now time.Time) (model.OpeningState, error) {
	hasStore := true
	if _, err := q.CurrentStore(ctx, accountID); errors.Is(err, pgx.ErrNoRows) {
		hasStore = false
	} else if err != nil {
		return model.OpeningState{}, err
	}
	account, err := s.d.Identity.Account(ctx, accountID)
	if err != nil {
		return model.OpeningState{}, err
	}
	restricted, err := s.d.Buyers.AccountRestricted(ctx, accountID)
	if err != nil {
		return model.OpeningState{}, err
	}
	sanctions, err := stint.Effective(ctx, q, accountID, now)
	if err != nil {
		return model.OpeningState{}, err
	}
	return model.OpeningState{HasStore: hasStore, AccountActive: account.Lifecycle == identity.LifecycleActive, AccountSuspended: account.Suspended, BuyerRestricted: restricted, Sanctions: sanctions}, nil
}

func (s *Service) Opening(ctx context.Context, accountID ids.AccountID) (model.StoreOpening, error) {
	if err := model.NonNil(accountID); err != nil {
		return model.StoreOpening{}, err
	}
	state, err := s.openingState(ctx, store.New(s.d.DB.Conn(ctx)), accountID, s.d.Now().UTC())
	if err != nil {
		return model.StoreOpening{}, err
	}
	blockers := model.OpeningBlockers(state)
	return model.StoreOpening{CanApply: len(blockers) == 0, Unavailable: model.OpeningUnavailabilities(uitext.LocaleFrom(ctx), blockers)}, nil
}

func (s *Service) insert(ctx context.Context, q *store.Queries, accountID ids.AccountID, p model.Profile, now time.Time) (store.SellerStore, error) {
	currency, ok := money.CurrencyForRegion(postaladdr.SellerRegion)
	if !ok {
		return store.SellerStore{}, fmt.Errorf("seller：賣家國別 %s 沒有對應的幣別", postaladdr.SellerRegion)
	}
	for range maxStoreCodeAttempts {
		code, err := s.d.StoreCode(now)
		if err != nil {
			return store.SellerStore{}, err
		}
		c := model.ColumnsOf(p.Address)
		row, err := q.CreateStore(ctx, store.CreateStoreParams{
			StoreID: ids.New[ids.StoreID](s.d.NewID), StoreCode: code, AccountID: accountID, StoreName: p.StoreName, Currency: currency, Description: p.Description,
			ContactPhone: p.ContactPhone,
			RegionCode:   c.RegionCode, PostalCode: c.PostalCode, AdministrativeArea: c.AdministrativeArea, Locality: c.Locality,
			AddressLine1: c.AddressLine1, AddressLine2: c.AddressLine2,
			Prize: p.Prize, Now: now,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return row, err
		}
		return row, nil
	}
	return store.SellerStore{}, fmt.Errorf("seller：store_code 連續 %d 次撞號", maxStoreCodeAttempts)
}
