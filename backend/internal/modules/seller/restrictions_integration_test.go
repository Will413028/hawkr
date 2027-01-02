//go:build integration

package seller_test

import (
	"context"
	"errors"
	"testing"
	"time"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func TestAnAccountWithoutAStoreThatIsTerminatedCannotOpenOne(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID := f.account(t)
	_, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO seller.restrictions (id, account_id, kind, source_kind, source_id, affects_identity, starts_at)
		VALUES (uuidv7(), $1, 'TERMINATED', 'MEASURE', uuidv7()::text, TRUE, $2)`, accountID, f.now)
	must(t, err)
	_, err = f.module.Apply(ctx, validApply(accountID))
	var refused *apperr.Error
	if !errors.As(err, &refused) || refused.Reason != apperr.ReasonStoreOpeningTerminated {
		t.Fatalf("Apply=%v", err)
	}
	if n := f.count(t, "SELECT count(*) FROM seller.stores WHERE account_id = $1", accountID); n != 0 {
		t.Fatalf("被終止的帳號開了店：%d", n)
	}
}

func TestIdentityHitsStopWhenTheRestrictionLapses(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, s, _ := f.submittedCompany(t, taxIDOne)
	ends := f.now.Add(time.Hour)
	f.violate(t, s.StoreID, &ends)
	hits := func() int64 {
		return f.count(t, "SELECT count(*) FROM seller.measure_identity_sources($1::timestamptz)", f.now)
	}
	if hits() == 0 {
		t.Fatal("生效中的限制要參與身分比對")
	}
	f.now = ends
	if n := hits(); n != 0 {
		t.Fatalf("限制到期後仍命中：%d", n)
	}
	_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE seller.restrictions SET ends_at = NULL, lifted_at = $1", f.now)
	must(t, err)
	if n := hits(); n != 0 {
		t.Fatalf("限制解除後仍命中：%d", n)
	}
}

func TestReconcileContinuesPastAFailingAccount(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	failing, first := f.open(t)
	_, second := f.open(t)
	ends := f.now.Add(time.Hour)
	f.violate(t, first.StoreID, &ends)
	f.violate(t, second.StoreID, &ends)
	boom := errors.New("subscriber failed")
	events.Subscribe(f.bus, func(_ context.Context, e StoreUnsuspended) error {
		if e.AccountID == failing {
			return boom
		}
		return nil
	})
	f.now = ends.Add(time.Hour)
	if _, err := f.module.ReconcileSuspensions(ctx); !errors.Is(err, boom) {
		t.Fatalf("錯誤要回傳：%v", err)
	}
	marked := func(storeID ids.StoreID) int64 {
		return f.count(t, "SELECT count(*) FROM seller.stores WHERE store_id = $1 AND suspension_id IS NOT NULL", storeID)
	}
	if marked(first.StoreID) != 1 || marked(second.StoreID) != 0 {
		t.Fatalf("失敗的帳號保留、其他照做：first=%d second=%d", marked(first.StoreID), marked(second.StoreID))
	}
}
