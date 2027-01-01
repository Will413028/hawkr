package registry

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

var ErrBadParams = errors.New("通知參數永久不合法")

const MaxFollowerPage = 1000

func permanent(err error) error {
	if err != nil && !errors.Is(err, ErrBadParams) && apperr.KindOf(err) == apperr.KindInvalidInput {
		return fmt.Errorf("%w：%w", ErrBadParams, err)
	}
	return err
}

type FollowerRef struct {
	BuyerID   int64
	AccountID uuid.UUID
}

type Resolver interface {
	BuyerAccounts(ctx context.Context, buyerIDs []int64) (map[int64]uuid.UUID, error)

	StoreAccounts(ctx context.Context, storeIDs []int64) (map[int64]uuid.UUID, error)

	StoreSuspended(ctx context.Context, storeID int64) (bool, error)

	BuyersBlockedBetween(ctx context.Context, buyerA, buyerB int64) (bool, error)

	BuyerBlocksStore(ctx context.Context, buyerID, storeID int64) (bool, error)

	StoreBlocksBuyer(ctx context.Context, storeID, buyerID int64) (bool, error)

	StoreFollowers(ctx context.Context, storeID, afterBuyerID int64, limit int, followedBy time.Time) ([]FollowerRef, error)

	CaseReporters(ctx context.Context, caseID uuid.UUID, audience model.Audience, afterID int64, limit int) ([]ReporterRef, error)
}

type ReporterRef struct {
	ID       int64
	ReportID uuid.UUID
	Mark     string
}

type Principal struct {
	Side model.Audience
	ID   int64
}

type Actor struct {
	Principal
	AccountID uuid.UUID
}

type Expansion struct {
	Recipient Recipient
	BuyerID   int64
	Actors    []Actor
}

type Expanded struct {
	Resolved

	Self Principal

	Actors []Actor
}

func (x *Expansion) validate(aud model.Audience) error {
	r := x.Recipient
	if r.AccountID == uuid.Nil() {
		return fmt.Errorf("%w：解析結果沒有收件帳號", ErrBadParams)
	}
	switch aud {
	case model.AudienceBuyer:
		if x.BuyerID <= 0 || r.StoreID != 0 {
			return fmt.Errorf("%w：BUYER 收件人要有 buyer_id、不能有 store_id（%d、%d）", ErrBadParams, x.BuyerID, r.StoreID)
		}
	case model.AudienceStore:
		if r.StoreID <= 0 || x.BuyerID != 0 {
			return fmt.Errorf("%w：STORE 收件人要有 store_id、不能有 buyer_id（%d、%d）", ErrBadParams, r.StoreID, x.BuyerID)
		}
	}
	for _, a := range x.Actors {
		if !slices.Contains(model.Audiences(), a.Side) || a.ID <= 0 {
			return fmt.Errorf("%w：actor %v 不合法", ErrBadParams, a.Principal)
		}
	}
	return nil
}

func ResolveActors(ctx context.Context, r Resolver, ps ...Principal) ([]Actor, error) {
	var buyers, stores []int64
	for _, p := range ps {
		if p.ID <= 0 {
			return nil, fmt.Errorf("%w：actor %v 的號碼不合法", ErrBadParams, p)
		}
		switch p.Side {
		case model.AudienceBuyer:
			buyers = append(buyers, p.ID)
		case model.AudienceStore:
			stores = append(stores, p.ID)
		default:
			return nil, fmt.Errorf("%w：actor 身分面 %q 不合法", ErrBadParams, p.Side)
		}
	}
	var buyerAcc, storeAcc map[int64]uuid.UUID
	var err error
	if len(buyers) > 0 {
		if buyerAcc, err = r.BuyerAccounts(ctx, buyers); err != nil {
			return nil, fmt.Errorf("解析 actor 買家帳號：%w", err)
		}
	}
	if len(stores) > 0 {
		if storeAcc, err = r.StoreAccounts(ctx, stores); err != nil {
			return nil, fmt.Errorf("解析 actor 店家帳號：%w", err)
		}
	}
	out := make([]Actor, len(ps))
	for i, p := range ps {
		out[i] = Actor{Principal: p}
		if p.Side == model.AudienceBuyer {
			out[i].AccountID = buyerAcc[p.ID]
		} else {
			out[i].AccountID = storeAcc[p.ID]
		}
	}
	return out, nil
}

func BuyerRecipient(ctx context.Context, r Resolver, buyerID int64, actors ...Principal) (*Expansion, error) {
	if buyerID <= 0 {
		return nil, fmt.Errorf("%w：收件買家號碼 %d 不合法", ErrBadParams, buyerID)
	}
	accounts, err := r.BuyerAccounts(ctx, []int64{buyerID})
	if err != nil {
		return nil, fmt.Errorf("解析收件買家帳號：%w", err)
	}
	account, ok := accounts[buyerID]
	if !ok {
		return nil, nil
	}
	resolved, err := ResolveActors(ctx, r, actors...)
	if err != nil {
		return nil, err
	}
	return &Expansion{Recipient: Recipient{AccountID: account}, BuyerID: buyerID, Actors: resolved}, nil
}

func StoreRecipient(ctx context.Context, r Resolver, storeID int64, actors ...Principal) (*Expansion, error) {
	if storeID <= 0 {
		return nil, fmt.Errorf("%w：收件店家號碼 %d 不合法", ErrBadParams, storeID)
	}
	accounts, err := r.StoreAccounts(ctx, []int64{storeID})
	if err != nil {
		return nil, fmt.Errorf("解析收件店家帳號：%w", err)
	}
	account, ok := accounts[storeID]
	if !ok {
		return nil, nil
	}
	resolved, err := ResolveActors(ctx, r, actors...)
	if err != nil {
		return nil, err
	}
	return &Expansion{Recipient: Recipient{AccountID: account, StoreID: storeID}, Actors: resolved}, nil
}

type PageRequest struct {
	After      int64
	Limit      int
	OccurredAt time.Time
}

type Target struct {
	ID     int64
	Params any
}

type TargetPage struct {
	Targets []Target
	Next    int64
	Done    bool
}

func FollowersCursor(page []FollowerRef, after int64, limit int) (next int64, done bool) {
	if len(page) == 0 {
		return after, true
	}
	return page[len(page)-1].BuyerID, len(page) < limit
}

type Broadcast[P any] struct {
	Child string

	Targets func(ctx context.Context, r Resolver, p P, req PageRequest) (TargetPage, error)
}

func SpawnedKey(childName, parentKey string, targetID int64) string {
	return scopedKey(childName, parentKey+"/"+strconv.FormatInt(targetID, 10))
}
