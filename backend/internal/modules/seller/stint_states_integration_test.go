//go:build integration

package seller_test

import (
	"context"
	"slices"
	"testing"
	"time"

	. "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

type stintWorld struct {
	exposed, pending, suspended, deleting, closed, reopened Store
	closedAccount                                           ids.AccountID
	suspension                                              sanction
}

func (f *fixture) stintWorld(t *testing.T) stintWorld {
	t.Helper()
	ctx := context.Background()
	var w stintWorld
	_, w.exposed = f.exposable(t)
	_, w.pending = f.open(t)
	_, w.suspended = f.exposable(t)
	_, w.deleting = f.exposable(t)
	w.closedAccount, w.closed = f.exposable(t)
	w.suspension = f.suspend(t, w.suspended.StoreID)
	must(t, f.db.InTx(ctx, func(ctx context.Context) error { return f.module.BeginDeletion(ctx, w.deleting.StoreID) }))
	_, err := sellerfixture.Close(ctx, f.db, f.module, w.closedAccount)
	must(t, err)
	w.reopened, err = f.module.Apply(ctx, validApply(w.closedAccount))
	must(t, err)
	return w
}

func TestStoreBatchesRejectOversizedAndNonPositiveIDs(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	tooMany := make([]ids.StoreID, 101)
	for i := range tooMany {
		tooMany[i] = idfixture.Store(int64(i + 1))
	}
	for label, idList := range map[string][]ids.StoreID{"too many": tooMany, "zero": {ids.StoreID{}}} {
		if _, err := f.module.StoresByIDs(ctx, idList); apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s: %v", label, err)
		}
	}
}

func TestCapabilitiesAgreeWithExposableStoresAcrossStintStates(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.stintWorld(t)
	storeIDs := []ids.StoreID{w.exposed.StoreID, w.pending.StoreID, w.suspended.StoreID, w.deleting.StoreID, w.closed.StoreID, w.reopened.StoreID}
	got, err := f.module.StoresByIDs(context.Background(), storeIDs)
	must(t, err)
	exposed := f.exposed(t, storeIDs...)
	if !slices.Equal(exposed, []ids.StoreID{w.exposed.StoreID}) || len(got) != len(storeIDs) {
		t.Fatalf("exposed=%v got=%d", exposed, len(got))
	}
	for i, st := range got {
		if st.StoreID != storeIDs[i] {
			t.Errorf("%s: %+v", storeIDs[i], st)
		}
	}
	for id, want := range map[ids.StoreID]bool{w.exposed.StoreID: true, w.pending.StoreID: true, w.suspended.StoreID: false, w.deleting.StoreID: false, w.closed.StoreID: false} {
		for _, st := range got {
			if st.StoreID == id && st.Can(CapProductManage) != want {
				t.Errorf("store %s Can(CapProductManage)=%v, want %v", id, !want, want)
			}
		}
	}
}

func TestStoreIDsByAccountListsEveryStint(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.stintWorld(t)
	got, err := f.module.StoreIDsByAccount(context.Background(), w.closedAccount)
	must(t, err)
	if !slices.Equal(got, []ids.StoreID{w.closed.StoreID, w.reopened.StoreID}) {
		t.Fatalf("got=%v", got)
	}
	none, err := f.module.StoreIDsByAccount(context.Background(), idfixture.Account(999999))
	if err != nil || none == nil || len(none) != 0 {
		t.Fatalf("none=%v %v", none, err)
	}
	if _, err := f.module.StoreIDsByAccount(context.Background(), idfixture.Account(0)); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("err=%v", err)
	}
}

func TestStoreCarriesTheEffectiveMeasuresOfTheSameRead(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	_, gov := f.exposable(t)
	w := f.stintWorld(t)
	got, err := f.module.Store(ctx, w.suspended.StoreID)
	must(t, err)
	if !got.Suspended() || len(got.EffectiveRestrictions()) != 1 || got.EffectiveRestrictions()[0].SourceID != w.suspension.ID || got.EffectiveRestrictions()[0].Basis != "RISK" ||
		got.EffectiveRestrictions()[0].RiskGround == nil || *got.EffectiveRestrictions()[0].RiskGround != RiskFraud {
		t.Fatalf("got=%+v", got)
	}
	got, err = f.module.Store(ctx, w.exposed.StoreID)
	must(t, err)
	if got.Suspended() || len(got.EffectiveRestrictions()) != 0 {
		t.Fatalf("got=%+v", got)
	}
	ends := f.now.Add(30 * 24 * time.Hour)
	f.violate(t, gov.StoreID, &ends)
	got, err = f.module.Store(ctx, gov.StoreID)
	must(t, err)
	if !got.Suspended() || len(got.EffectiveRestrictions()) != 1 || got.EffectiveRestrictions()[0].Basis != "VIOLATION" || got.EffectiveRestrictions()[0].RiskGround != nil {
		t.Fatalf("got=%+v", got)
	}
	cur, err := f.module.CurrentStore(ctx, w.suspended.AccountID)
	must(t, err)
	if cur.StoreID != w.suspended.StoreID || !cur.Suspended() || len(cur.EffectiveRestrictions()) != 1 || cur.EffectiveRestrictions()[0].SourceID != w.suspension.ID {
		t.Fatalf("cur=%+v", cur)
	}
	if _, err := f.module.CurrentStore(ctx, idfixture.Account(999999)); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("err=%v", err)
	}
	if _, err := f.module.Store(ctx, idfixture.Store(999999)); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("err=%v", err)
	}
	batch, err := f.module.StoresByIDs(ctx, []ids.StoreID{w.suspended.StoreID, gov.StoreID})
	must(t, err)
	if len(batch) != 2 || len(batch[0].EffectiveRestrictions()) != 1 || batch[0].EffectiveRestrictions()[0].Basis != "RISK" || batch[1].EffectiveRestrictions()[0].Basis != "VIOLATION" {
		t.Fatalf("batch=%+v", batch)
	}
}

func TestClosedStintReadsItsSuspensionAndReapplyWaitsUntilItEnds(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	accountID, old := f.exposable(t)
	measure := f.suspend(t, old.StoreID)
	_, err := sellerfixture.Close(ctx, f.db, f.module, accountID)
	must(t, err)
	closed, err := f.module.Store(ctx, old.StoreID)
	must(t, err)
	if closed.Status != Closed || !closed.Suspended() || len(closed.EffectiveRestrictions()) != 1 || closed.EffectiveRestrictions()[0].SourceID != measure.ID {
		t.Fatalf("closed=%+v", closed)
	}
	if _, err := f.module.Apply(ctx, validApply(accountID)); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("有生效停權時不能重新開店：%v", err)
	}
	if _, err := f.lift(ctx, measure); err != nil {
		t.Fatal(err)
	}
	current, err := f.module.Apply(ctx, validApply(accountID))
	must(t, err)
	if current.StoreID == old.StoreID || current.Suspended() || len(current.EffectiveRestrictions()) != 0 {
		t.Fatalf("current=%+v", current)
	}
}
