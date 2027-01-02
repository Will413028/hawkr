//go:build integration

package seller_test

import (
	"context"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestOpeningAStoreSetsItsCurrencyFromTheSellerCountry(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.open(t)
	if s.Currency != "TWD" {
		t.Fatalf("store currency = %q", s.Currency)
	}
	got, err := f.module.StoreCurrency(ctx, s.StoreID)
	if err != nil || got != "TWD" {
		t.Fatalf("StoreCurrency = %q, %v", got, err)
	}
	if n := f.count(t, `SELECT count(*) FROM seller.stores WHERE store_id = $1 AND currency = 'TWD'`, s.StoreID); n != 1 {
		t.Fatalf("stored currency rows = %d", n)
	}
	read, err := f.module.Store(ctx, s.StoreID)
	if err != nil || read.Currency != "TWD" {
		t.Fatalf("Store = %+v, %v", read, err)
	}
}

func TestStoreCurrencyOfAnUnknownStoreIsNotFound(t *testing.T) {
	t.Parallel()
	f := setup(t)
	if _, err := f.module.StoreCurrency(context.Background(), idfixture.Store(987654321)); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("error = %v", err)
	}
	if _, err := f.module.StoreCurrency(context.Background(), ids.StoreID{}); err == nil {
		t.Fatal("a non-positive store id must be rejected")
	}
}

func TestLockingAnUnknownStoreIsNotFound(t *testing.T) {
	t.Parallel()
	f := setup(t)
	err := f.db.InTx(context.Background(), func(ctx context.Context) error {
		_, err := f.module.LockStoreAccount(ctx, idfixture.Store(987654321))
		return err
	})
	if apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("error = %v", err)
	}
}

func TestStoreCurrencyIsRequiredAndLimitedToThePlatformTable(t *testing.T) {
	t.Parallel()
	f := setup(t)
	_, s := f.open(t)
	for name, sql := range map[string]string{
		"NULL":                `UPDATE seller.stores SET currency = NULL WHERE store_id = $1`,
		"outside the table":   `UPDATE seller.stores SET currency = 'USD' WHERE store_id = $1`,
		"lower case spelling": `UPDATE seller.stores SET currency = 'twd' WHERE store_id = $1`,
		"empty string":        `UPDATE seller.stores SET currency = '' WHERE store_id = $1`,
	} {
		if _, err := f.db.Pool().Exec(context.Background(), sql, s.StoreID); err == nil {
			t.Errorf("%s: the database accepted it", name)
		}
	}
}

func TestStoreFactsCarryTheStoreCurrency(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s := f.open(t)
	facts, err := f.module.StoreFacts(ctx, s.StoreID)
	if err != nil || facts.Currency != "TWD" {
		t.Fatalf("StoreFacts = %+v, %v", facts, err)
	}
	missing, err := f.module.StoreFacts(ctx, idfixture.Store(987654321))
	if err != nil || missing.Exists || missing.Currency != "" {
		t.Fatalf("missing store facts = %+v, %v", missing, err)
	}
}
