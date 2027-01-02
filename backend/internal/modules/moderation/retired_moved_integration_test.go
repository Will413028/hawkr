//go:build integration

package moderation

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func TestRetiringTwoStoresLocksAllMeasureEvidenceRefsBeforePublishing(t *testing.T) {
	t.Parallel()
	f := setupSanctions(t)
	ctx := context.Background()
	retiredEvents := record[seller.StoreRetired](f)
	type evidenceHold struct {
		storeID   ids.StoreID
		measureID ids.MeasureID
		snapshot  uuid.UUID
	}
	holds := make([]evidenceHold, 0, 2)
	for i := 0; i < 2; i++ {
		accountID, s := f.open(t)
		snapshotID := uuid.NewV7()
		measure := f.takedownTargets(t, s.StoreID, []TakedownContent{{
			ContentRef:  contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()},
			EvidenceRef: &contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerSocial, SnapshotID: snapshotID},
		}})
		_, err := f.db.Pool().Exec(ctx, `
			INSERT INTO preservation.holds (subject_kind, owner_module, subject_id, holder_kind, holder_id, until, placed_at)
			VALUES ('EVIDENCE_SNAPSHOT', 'social', ($1::uuid)::text, 'MEASURE', $2, NULL, $3)`, snapshotID, measure.ID, f.now)
		must(t, err)
		_, err = sellerfixture.Close(ctx, f.db, f.seller, accountID)
		must(t, err)
		holds = append(holds, evidenceHold{storeID: s.StoreID, measureID: measure.ID, snapshot: snapshotID})
	}
	f.now = f.now.Add(seller.StoreRetireAfter + time.Second)
	if _, err := f.seller.PurgePII(ctx); err != nil {
		t.Fatal(err)
	}
	if events := retiredEvents.all(); len(events) != 2 {
		t.Fatalf("retired events=%d, want 2", len(events))
	}
	for _, hold := range holds {
		if !f.retired(t, hold.storeID) {
			t.Errorf("store %s was not retired", hold.storeID)
		}
		var until time.Time
		if err := f.db.Conn(ctx).QueryRow(ctx, `
			SELECT until FROM preservation.holds
			WHERE owner_module = 'social' AND subject_id = ($1::uuid)::text AND holder_kind = 'MEASURE' AND holder_id = $2`, hold.snapshot, hold.measureID).Scan(&until); err != nil {
			t.Fatal(err)
		}
		if !until.Equal(f.now.Add(retention.Period(retention.StoreClosure))) {
			t.Errorf("measure %s hold until=%s", hold.measureID, until)
		}
	}
}
