//go:build integration

package seller_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (f *fixture) buyerAccount(t *testing.T) (ids.AccountID, ids.BuyerID) {
	t.Helper()
	ctx := context.Background()
	accountID := f.account(t)
	buyerID, err := f.buyers.CurrentBuyerID(ctx, accountID)
	must(t, err)
	return accountID, buyerID
}

func (f *fixture) restrict(ctx context.Context, buyerID ids.BuyerID) error {
	accountID, err := f.buyers.AccountIDByBuyerID(ctx, buyerID)
	if err != nil {
		return err
	}
	return f.db.InTx(ctx, func(ctx context.Context) error {
		if _, err := f.identity.LockAccount(ctx, accountID); err != nil {
			return err
		}
		return f.buyers.RestrictBuyer(ctx, buyer.RestrictInput{MeasureID: restrictionOf(buyerID), BuyerID: buyerID, At: time.Now()})
	})
}

func restrictionOf(buyerID ids.BuyerID) ids.MeasureID {
	measureID := buyerID.UUID()
	measureID[15] ^= 0xff
	return ids.From[ids.MeasureID](measureID)
}

func (f *fixture) apply(ctx context.Context, accountID ids.AccountID) error {
	_, err := f.module.Apply(ctx, ApplyInput{AcceptedAgreements: CurrentApplyAcceptances(), AccountID: accountID, StoreName: "測試小店"})
	return err
}

func (f *fixture) openingBlockers(t *testing.T, accountID ids.AccountID) []OpeningBlocker {
	t.Helper()
	opening, err := f.module.StoreOpening(context.Background(), accountID)
	must(t, err)
	if opening.CanApply != (len(opening.Unavailable) == 0) {
		t.Fatalf("CanApply=%v 與原因清單 %v 不一致", opening.CanApply, opening.Unavailable)
	}
	var out []OpeningBlocker
	for _, u := range opening.Unavailable {
		out = append(out, u.Blocker)
	}
	return out
}

func wantBuyerRestricted(t *testing.T, err error) {
	t.Helper()
	wantReason(t, err, apperr.KindPermissionDenied, apperr.ReasonBuyerRestricted)
}

func wantReason(t *testing.T, err error, kind apperr.Kind, reason apperr.Reason) {
	t.Helper()
	e, ok := errors.AsType[*apperr.Error](err)
	if !ok || e.Kind() != kind || e.Reason != reason {
		t.Fatalf("err=%v，預期 kind=%v reason=%v", err, kind, reason)
	}
}

func (f *fixture) storesOf(t *testing.T, accountID ids.AccountID) int64 {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM seller.stores WHERE account_id = $1", accountID)
}

func TestARestrictedBuyerCannotOpenAStoreUntilLifted(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	accountID, buyerID := f.buyerAccount(t)
	must(t, f.restrict(ctx, buyerID))

	if got := f.openingBlockers(t, accountID); !slices.Equal(got, []OpeningBlocker{OpeningBuyerRestricted}) {
		t.Fatalf("受限時的開店原因 = %v", got)
	}
	wantBuyerRestricted(t, f.apply(ctx, accountID))
	if n := f.storesOf(t, accountID); n != 0 || f.isSeller(t, accountID) {
		t.Fatalf("被拒絕的開店留下了店家 %d 或賣家角色", n)
	}

	must(t, f.buyers.LiftRestriction(ctx, buyerID, restrictionOf(buyerID), time.Now()))
	if got := f.openingBlockers(t, accountID); len(got) != 0 {
		t.Fatalf("解除後的開店原因 = %v", got)
	}
	must(t, f.apply(ctx, accountID))
}

func TestARestrictionLeavesAnAccountThatAlreadyHasAStoreUnchanged(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	accountID, buyerID := f.buyerAccount(t)
	must(t, f.apply(ctx, accountID))
	must(t, f.restrict(ctx, buyerID))

	if got := f.openingBlockers(t, accountID); !slices.Equal(got, []OpeningBlocker{OpeningStoreExists}) {
		t.Fatalf("已有店家又受限的開店原因 = %v", got)
	}
	if err := f.apply(ctx, accountID); apperr.KindOf(err) != apperr.KindAlreadyExists {
		t.Fatalf("已有店家又受限的重送 = %v", err)
	}
}

func TestOpeningFailsForAnAccountWithoutABuyer(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	var accountID ids.AccountID
	must(t, f.db.Conn(ctx).QueryRow(ctx, "INSERT INTO identity.accounts (id, self_entered_email) VALUES ($1, 'seller@example.com') RETURNING id", uuid.NewV7()).Scan(&accountID))

	if err := f.apply(ctx, accountID); err == nil || apperr.KindOf(err) != apperr.KindInternal {
		t.Fatalf("沒有買家列的帳號開店 = %v，預期內部錯誤", err)
	}
	if n := f.storesOf(t, accountID); n != 0 {
		t.Fatalf("沒有買家列的帳號留下了 %d 家店", n)
	}
}

func TestOpeningWaitsForARestrictionInFlightAndIsRefused(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	accountID, buyerID := f.buyerAccount(t)

	written, release := make(chan struct{}), make(chan struct{})
	restricted := make(chan error, 1)
	go func() {
		restricted <- f.db.InTx(ctx, func(ctx context.Context) error {
			if err := f.restrict(ctx, buyerID); err != nil {
				return err
			}
			close(written)
			<-release
			return nil
		})
	}()
	select {
	case <-written:
	case err := <-restricted:
		t.Fatalf("限制沒有寫入：%v", err)
	}
	opened := make(chan error, 1)
	go func() { opened <- f.apply(ctx, accountID) }()
	f.waitForLockWaiters(t, 1)
	close(release)

	must(t, <-restricted)
	wantBuyerRestricted(t, <-opened)
	if n := f.storesOf(t, accountID); n != 0 {
		t.Fatalf("限制先成立時仍建了 %d 家店", n)
	}
}

func TestARestrictionWaitsForAnOpeningInFlight(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	accountID, buyerID := f.buyerAccount(t)

	created, release := make(chan struct{}), make(chan struct{})
	events.Subscribe(f.bus, func(context.Context, StoreOpened) error {
		close(created)
		<-release
		return nil
	})
	opened := make(chan error, 1)
	go func() { opened <- f.apply(ctx, accountID) }()
	select {
	case <-created:
	case err := <-opened:
		t.Fatalf("開店沒有走到建店：%v", err)
	}
	restricted := make(chan error, 1)
	go func() { restricted <- f.restrict(ctx, buyerID) }()
	f.waitForLockWaiters(t, 1)
	close(release)

	must(t, <-opened)
	must(t, <-restricted)
	if n := f.storesOf(t, accountID); n != 1 {
		t.Fatalf("開店先成立時的店家數 = %d", n)
	}
}
