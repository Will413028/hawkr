//go:build integration

package seller_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (f *fixture) snapshotsOf(t *testing.T, m sanction) int64 {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM seller.measure_identities mi JOIN seller.restrictions r ON r.id = mi.restriction_id WHERE r.source_id = $1::uuid::text", m.ID)
}

func (f *fixture) placeHold(t *testing.T, subject preservation.Subject) preservation.Holder {
	t.Helper()
	registry := preservation.New(preservation.Deps{DB: f.db, Now: func() time.Time { return f.now }})
	holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
	must(t, f.db.InTx(context.Background(), func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, subject, holder, preservation.Indefinite())
	}))
	return holder
}

func (f *fixture) liftHold(t *testing.T, owner preservation.Owner, holder preservation.Holder) {
	t.Helper()
	registry := preservation.New(preservation.Deps{DB: f.db, Now: func() time.Time { return f.now }})
	must(t, f.db.InTx(context.Background(), func(ctx context.Context) error {
		return registry.Release(ctx, owner, holder)
	}))
}

func TestHeldAccountOrStoreKeepsTheIdentitySnapshotUntilReconcileAfterRelease(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		subject func(ids.AccountID, Store) preservation.Subject
		owner   preservation.Owner
	}{
		"account hold": {func(account ids.AccountID, _ Store) preservation.Subject { return preservation.Account(account) }, preservation.OwnerIdentity},
		"store hold":   {func(_ ids.AccountID, s Store) preservation.Subject { return preservation.Store(s.StoreID) }, preservation.OwnerSeller},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := setup(t)
			ctx := context.Background()
			unsuspended := record[StoreUnsuspended](f)
			accountID, s := f.open(t)
			f.savedDraft(t, companyDraft(accountID, taxIDOne))
			risk := f.riskSuspend(t, s.StoreID)
			before := f.snapshotsOf(t, risk)
			if before == 0 {
				t.Fatal("前提：停權措施要快照身分")
			}
			holder := f.placeHold(t, c.subject(accountID, s))

			_, err := f.lift(context.Background(), risk)
			must(t, err)

			if got := f.snapshotsOf(t, risk); got != before {
				t.Fatalf("保留中不能刪身分快照：%d，原本 %d", got, before)
			}
			if len(unsuspended.all()) != 1 || f.openSuspensions(t) != 0 {
				t.Fatalf("限制要照常失效：events=%+v open=%d", unsuspended.all(), f.openSuspensions(t))
			}
			if _, err := f.module.ActingStore(ctx, accountID, CapProductManage); err != nil {
				t.Fatalf("權限要照常恢復：%v", err)
			}
			_, err = f.module.ReconcileSuspensions(ctx)
			must(t, err)
			if got := f.snapshotsOf(t, risk); got != before {
				t.Fatalf("保留中對帳不能刪：%d", got)
			}

			f.liftHold(t, c.owner, holder)
			_, err = f.module.ReconcileSuspensions(ctx)
			must(t, err)
			if got := f.snapshotsOf(t, risk); got != 0 {
				t.Fatalf("解除後對帳要補刪：%d", got)
			}
		})
	}
}

func TestReconcileKeepsTheIdentitySnapshotOfAHeldAccountAndPrunesTheOthers(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	ends := f.now.Add(30 * 24 * time.Hour)
	heldAccount, heldStore := f.open(t)
	f.savedDraft(t, companyDraft(heldAccount, taxIDOne))
	held := f.violate(t, heldStore.StoreID, &ends)
	freeAccount, freeStore := f.open(t)
	f.savedDraft(t, companyDraft(freeAccount, taxIDTwo))
	free := f.violate(t, freeStore.StoreID, &ends)
	before := f.snapshotsOf(t, held)
	if before == 0 || f.snapshotsOf(t, free) == 0 {
		t.Fatal("前提：兩個停權措施都要快照身分")
	}
	holder := f.placeHold(t, preservation.Account(heldAccount))
	f.now = ends.Add(time.Second)

	must(t, f.module.ExpireMeasure(ctx, held.ID, ends))
	if got := f.snapshotsOf(t, held); got != before {
		t.Fatalf("到期工作不能刪保留帳號的快照：%d，原本 %d", got, before)
	}
	if f.snapshotsOf(t, free) == 0 {
		t.Fatal("到期工作不清快照，清除只在對帳")
	}
	_, err := f.module.ReconcileSuspensions(ctx)
	must(t, err)
	if f.snapshotsOf(t, held) != before || f.snapshotsOf(t, free) != 0 {
		t.Fatalf("對帳要略過保留帳號、清掉其他：held=%d free=%d", f.snapshotsOf(t, held), f.snapshotsOf(t, free))
	}

	f.liftHold(t, preservation.OwnerIdentity, holder)
	_, err = f.module.ReconcileSuspensions(ctx)
	must(t, err)
	if got := f.snapshotsOf(t, held); got != 0 {
		t.Fatalf("解除後對帳要補刪：%d", got)
	}
}
