package qualify

import (
	"context"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

type testStoreFacts struct{ fact StoreFact }

func (s testStoreFacts) StoreFacts(context.Context, int64) (StoreFact, error) {
	return s.fact, nil
}

func TestCheckMissingIssuerStoreHasReason(t *testing.T) {
	now := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	storeID := int64(17)
	err := New(Deps{StoreFacts: testStoreFacts{fact: StoreFact{StoreID: storeID}}}).Check(context.Background(), model.Campaign{
		Status: model.StatusActive, IssuerStoreID: &storeID, TargetType: model.TargetAll,
		StartAt: now.Add(-time.Hour), EndAt: now.Add(time.Hour),
	}, 23, now)
	if apperr.KindOf(err) != apperr.KindNotFound || model.ReasonOf(err) != model.ReasonStoreNotFound {
		t.Fatalf("missing issuer store error = %v, kind=%q reason=%q", err, apperr.KindOf(err), model.ReasonOf(err))
	}
}

func TestCheckPendingDeletionActsLikeSuspension(t *testing.T) {
	now := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	storeID := int64(17)
	err := New(Deps{StoreFacts: testStoreFacts{fact: StoreFact{StoreID: storeID, Exists: true, PendingDeletion: true}}}).Check(context.Background(), model.Campaign{
		Status: model.StatusActive, IssuerStoreID: &storeID, TargetType: model.TargetAll,
		StartAt: now.Add(-time.Hour), EndAt: now.Add(time.Hour),
	}, 23, now)
	if apperr.KindOf(err) != apperr.KindFailedPrecondition || model.ReasonOf(err) != model.ReasonStoreSuspended {
		t.Fatalf("pending-deletion issuer error = %v, kind=%q reason=%q", err, apperr.KindOf(err), model.ReasonOf(err))
	}
}
