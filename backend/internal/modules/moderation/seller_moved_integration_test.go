//go:build integration

package moderation

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestRiskSuspensionAndEnd(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	suspended := record[seller.StoreSuspended](f)
	unsuspended := record[seller.StoreUnsuspended](f)
	accountID, s := f.open(t)
	review := f.now.Add(7 * 24 * time.Hour)
	if _, err := f.module.CreateMeasure(ctx, CreateMeasureInput{Action: "test", AdminID: idfixture.Admin(7), StoreID: s.StoreID, Kind: MeasureSuspension, Statement: "x", Note: "n", ReviewBy: &review, Risk: &RiskBasis{Ground: "FOOD"}}); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("unknown ground: %v", err)
	}
	first := f.riskSuspend(t, s.StoreID)
	if got := suspended.all(); len(got) != 1 || got[0].SuspensionID == (uuid.UUID{}) || got[0].AccountID != accountID {
		t.Fatalf("suspended events=%+v", got)
	}
	current, err := f.seller.Store(ctx, s.StoreID)
	must(t, err)
	if !current.Suspended() || current.Version != s.Version {
		t.Fatalf("store=%+v", current)
	}
	_, other := f.open(t)
	_ = other
	f.afterCreation(first)
	ended, err := f.module.EndMeasure(ctx, EndMeasureInput{Action: "test", MeasureID: first.ID, AdminID: idfixture.Admin(9), ExpectedVersion: first.Version})
	must(t, err)
	if ended.State != StateEnded || ended.CurrentRevision != first.CurrentRevision+1 || ended.EndsAt == nil || !ended.EndsAt.Equal(f.now) {
		t.Fatalf("ended=%+v", ended)
	}
	if _, err := f.module.EndMeasure(ctx, EndMeasureInput{Action: "test", MeasureID: first.ID, AdminID: idfixture.Admin(9), ExpectedVersion: first.Version}); apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("end with the old version: %v", err)
	}
	if _, err := f.module.EndMeasure(ctx, EndMeasureInput{Action: "test", MeasureID: first.ID, AdminID: idfixture.Admin(9), ExpectedVersion: ended.Version}); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("end twice: %v", err)
	}
	if got := unsuspended.all(); len(got) != 1 || got[0].SuspensionID != suspended.all()[0].SuspensionID || got[0].StoreID != s.StoreID {
		t.Fatalf("one suspension period must carry one id: suspended=%+v unsuspended=%+v", suspended.all(), got)
	}
	if f.isSuspended(t, s.StoreID) {
		t.Fatal("ended measure still suspends")
	}
}
