package buyer_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var validUUID = uuid.MustParse("0190a000-0000-7000-8000-000000000001")

func TestNilUUIDsRejectedBeforeDatabaseAccess(t *testing.T) {
	module := unbackedModule()
	ctx := context.Background()
	nilID := ids.ProductID{}
	for name, check := range map[string]func() error{
		"add favorite":    func() error { return module.AddFavorite(ctx, idfixture.Buyer(1), nilID) },
		"remove favorite": func() error { return module.RemoveFavorite(ctx, idfixture.Buyer(1), nilID) },
		"check favorite":  func() error { _, err := module.CheckFavorite(ctx, idfixture.Buyer(1), nilID); return err },
		"record visit":    func() error { return module.RecordVisit(ctx, idfixture.Buyer(1), nilID) },
		"favorite list": func() error {
			_, err := module.ListFavorites(ctx, ProductListInput{BuyerID: idfixture.Buyer(1), After: &ProductCursor{Time: time.Now()}})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			if err := check(); apperr.KindOf(err) != apperr.KindInvalidInput {
				t.Fatalf("%v", err)
			}
		})
	}
}

func TestInvalidIDsRejectedBeforeDatabaseAccess(t *testing.T) {
	module := unbackedModule()
	ctx := context.Background()
	for _, invalidID := range []uuid.UUID{uuid.Nil()} {
		checks := map[string]func() error{
			"profile":          func() error { _, err := module.Profile(ctx, ids.AccountID{}); return err },
			"profile by buyer": func() error { _, err := module.ProfileByBuyerID(ctx, ids.From[ids.BuyerID](invalidID)); return err },
			"lock active":      func() error { return module.LockActive(ctx, ids.From[ids.BuyerID](invalidID)) },
			"account stints":   func() error { _, err := module.BuyerIDsByAccount(ctx, ids.AccountID{}); return err },
			"addresses":        func() error { _, err := module.ListAddresses(ctx, ids.From[ids.BuyerID](invalidID)); return err },
			"address owner": func() error {
				_, err := module.GetAddress(ctx, ids.From[ids.BuyerID](invalidID), validUUID)
				return err
			},
			"address ID": func() error { _, err := module.GetAddress(ctx, idfixture.Buyer(1), uuid.Nil()); return err },
			"remove favorite buyer": func() error {
				return module.RemoveFavorite(ctx, ids.From[ids.BuyerID](invalidID), ids.From[ids.ProductID](validUUID))
			},
			"add favorite buyer": func() error {
				return module.AddFavorite(ctx, ids.From[ids.BuyerID](invalidID), ids.From[ids.ProductID](validUUID))
			},
			"record visit buyer": func() error {
				return module.RecordVisit(ctx, ids.From[ids.BuyerID](invalidID), ids.From[ids.ProductID](validUUID))
			},
			"check favorite buyer": func() error {
				_, err := module.CheckFavorite(ctx, ids.From[ids.BuyerID](invalidID), ids.From[ids.ProductID](validUUID))
				return err
			},
			"unfollow buyer": func() error { return module.Unfollow(ctx, ids.From[ids.BuyerID](invalidID), idfixture.Store(1)) },
			"unfollow store": func() error { return module.Unfollow(ctx, idfixture.Buyer(1), ids.From[ids.StoreID](invalidID)) },
			"check follow": func() error {
				_, err := module.CheckFollow(ctx, idfixture.Buyer(1), ids.From[ids.StoreID](invalidID))
				return err
			},
			"clear visits": func() error { return module.ClearVisits(ctx, ids.From[ids.BuyerID](invalidID)) },
			"subscriber counts": func() error {
				_, err := module.SubscriberCounts(ctx, []ids.StoreID{ids.From[ids.StoreID](invalidID)})
				return err
			},
			"subscriber stats": func() error {
				_, err := module.SubscriberStats(ctx, ids.From[ids.StoreID](invalidID), []TimeWindow{{Start: time.Unix(1, 0), End: time.Unix(2, 0)}})
				return err
			},
			"entitlement":       func() error { _, err := module.Entitlement(ctx, ids.From[ids.BuyerID](invalidID)); return err },
			"complete deletion": func() error { return module.CloseForDeletion(ctx, ids.From[ids.BuyerID](invalidID)) },
		}
		for name, check := range checks {
			t.Run(name, func(t *testing.T) {
				if err := check(); apperr.KindOf(err) != apperr.KindInvalidInput {
					t.Fatalf("ID %s: %v", invalidID, err)
				}
			})
		}
	}
}

func TestSubscriberStatsRejectsBadWindowsBeforeDatabaseAccess(t *testing.T) {
	module := unbackedModule()
	at := time.Unix(100, 0)
	ok := TimeWindow{Start: at, End: at.Add(time.Hour)}
	for name, windows := range map[string][]TimeWindow{
		"none":     nil,
		"too many": {ok, ok, ok, ok, ok},
		"empty":    {{Start: at, End: at}},
		"reversed": {ok, {Start: at, End: at.Add(-time.Second)}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := module.SubscriberStats(context.Background(), idfixture.Store(1), windows); apperr.KindOf(err) != apperr.KindInvalidInput {
				t.Fatalf("windows %s: %v", name, err)
			}
		})
	}
}

func TestBatchBoundariesRejectedBeforeDatabaseAccess(t *testing.T) {
	module := unbackedModule()
	ctx := context.Background()
	oversized := make([]ids.StoreID, MaxBatchSize+1)
	for index := range oversized {
		oversized[index] = idfixture.Store(int64(index + 1))
	}
	for _, batch := range [][]ids.StoreID{{idfixture.Store(1), ids.StoreID{}}, oversized} {
		checks := map[string]func() error{
			"display": func() error {
				_, err := module.BatchDisplay(ctx, ids.FromSlice[ids.BuyerID](ids.UUIDs(batch)))
				return err
			},
			"meta": func() error {
				_, err := module.BatchMeta(ctx, ids.FromSlice[ids.BuyerID](ids.UUIDs(batch)))
				return err
			},
			"principals": func() error {
				_, err := module.ResolvePrincipals(ctx, ids.FromSlice[ids.BuyerID](ids.UUIDs(batch)))
				return err
			},
			"counts": func() error { _, err := module.SubscriberCounts(ctx, batch); return err },
		}
		for name, check := range checks {
			t.Run(name, func(t *testing.T) {
				if err := check(); apperr.KindOf(err) != apperr.KindInvalidInput {
					t.Fatalf("batch %v: %v", batch, err)
				}
			})
		}
	}
}

func TestUUIDBatchBoundariesRejectedBeforeDatabaseAccess(t *testing.T) {
	module := unbackedModule()
	ctx := context.Background()
	oversized := make([]ids.ProductID, MaxBatchSize+1)
	for index := range oversized {
		oversized[index] = ids.New[ids.ProductID](uuid.NewV7)
	}
	for _, ids := range [][]ids.ProductID{{ids.From[ids.ProductID](validUUID), {}}, oversized} {
		for name, check := range map[string]func() error{
			"favorites": func() error { _, err := module.BatchCheckFavorites(ctx, idfixture.Buyer(1), ids); return err },
		} {
			t.Run(name, func(t *testing.T) {
				if err := check(); apperr.KindOf(err) != apperr.KindInvalidInput {
					t.Fatalf("batch of %d: %v", len(ids), err)
				}
			})
		}
	}
}
