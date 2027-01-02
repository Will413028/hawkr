package registry

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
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
	BuyerID   ids.BuyerID
	AccountID ids.AccountID
}

type Resolver interface {
	BuyerAccounts(ctx context.Context, buyerIDs []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error)

	StoreAccounts(ctx context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]ids.AccountID, error)

	StoreSuspended(ctx context.Context, storeID ids.StoreID) (bool, error)

	BuyersBlockedBetween(ctx context.Context, buyerA, buyerB ids.BuyerID) (bool, error)

	BuyerBlocksStore(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID) (bool, error)

	StoreBlocksBuyer(ctx context.Context, storeID ids.StoreID, buyerID ids.BuyerID) (bool, error)

	StoreFollowers(ctx context.Context, storeID ids.StoreID, afterBuyerID ids.BuyerID, limit int, followedBy time.Time) ([]FollowerRef, error)

	CaseReporters(ctx context.Context, caseID ids.CaseID, audience model.Audience, afterID uuid.UUID, limit int) ([]ReporterRef, error)
}

type ReporterRef struct {
	Principal
	ReportID ids.ReportID
	Mark     string
}

type Actor struct {
	Principal
	AccountID ids.AccountID
}

type Expansion struct {
	Recipient Recipient
	BuyerID   ids.BuyerID
	Actors    []Actor
}

type Expanded struct {
	Resolved

	Self Principal

	Actors []Actor
}

func (x *Expansion) validate(aud model.Audience) error {
	r := x.Recipient
	if r.AccountID.IsZero() {
		return fmt.Errorf("%w：解析結果沒有收件帳號", ErrBadParams)
	}
	switch aud {
	case model.AudienceBuyer:
		if x.BuyerID.IsZero() || !r.StoreID.IsZero() {
			return fmt.Errorf("%w：BUYER 收件人要有 buyer_id、不能有 store_id（%s、%s）", ErrBadParams, x.BuyerID, r.StoreID)
		}
	case model.AudienceStore:
		if r.StoreID.IsZero() || !x.BuyerID.IsZero() {
			return fmt.Errorf("%w：STORE 收件人要有 store_id、不能有 buyer_id（%s、%s）", ErrBadParams, r.StoreID, x.BuyerID)
		}
	}
	for _, a := range x.Actors {
		if !slices.Contains(model.Audiences(), a.Side()) || a.ID() == uuid.Nil() {
			return fmt.Errorf("%w：actor %v 不合法", ErrBadParams, a.Principal)
		}
	}
	return nil
}

func ResolveActors(ctx context.Context, r Resolver, ps ...Principal) ([]Actor, error) {
	var buyers []ids.BuyerID
	var stores []ids.StoreID
	for _, p := range ps {
		if p.ID() == uuid.Nil() {
			return nil, fmt.Errorf("%w：actor %v 的號碼不合法", ErrBadParams, p)
		}
		buyerID, isBuyer := p.Buyer()
		storeID, isStore := p.Store()
		switch {
		case isBuyer:
			buyers = append(buyers, buyerID)
		case isStore:
			stores = append(stores, storeID)
		default:
			return nil, fmt.Errorf("%w：actor 身分面 %q 不合法", ErrBadParams, p.Side())
		}
	}
	var buyerAcc map[ids.BuyerID]ids.AccountID
	var storeAcc map[ids.StoreID]ids.AccountID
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
		if buyerID, ok := p.Buyer(); ok {
			out[i].AccountID = buyerAcc[buyerID]
		} else {
			storeID, _ := p.Store()
			out[i].AccountID = storeAcc[storeID]
		}
	}
	return out, nil
}

func BuyerRecipient(ctx context.Context, r Resolver, buyerID ids.BuyerID, actors ...Principal) (*Expansion, error) {
	if buyerID.IsZero() {
		return nil, fmt.Errorf("%w：收件買家號碼 %s 不合法", ErrBadParams, buyerID)
	}
	accounts, err := r.BuyerAccounts(ctx, []ids.BuyerID{buyerID})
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

func StoreRecipient(ctx context.Context, r Resolver, storeID ids.StoreID, actors ...Principal) (*Expansion, error) {
	if storeID.IsZero() {
		return nil, fmt.Errorf("%w：收件店家號碼 %s 不合法", ErrBadParams, storeID)
	}
	accounts, err := r.StoreAccounts(ctx, []ids.StoreID{storeID})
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
	After      uuid.UUID
	Limit      int
	OccurredAt time.Time
}

type Target struct {
	ID     uuid.UUID
	Params any
}

type TargetPage struct {
	Targets []Target
	Next    uuid.UUID
	Done    bool
}

func FollowersCursor(page []FollowerRef, after uuid.UUID, limit int) (next uuid.UUID, done bool) {
	if len(page) == 0 {
		return after, true
	}
	return page[len(page)-1].BuyerID.UUID(), len(page) < limit
}

type Broadcast[P any] struct {
	Child string

	Targets func(ctx context.Context, r Resolver, p P, req PageRequest) (TargetPage, error)
}

func SpawnedKey(childName, parentKey string, targetID uuid.UUID) string {
	return scopedKey(childName, parentKey+"/"+targetID.String())
}
