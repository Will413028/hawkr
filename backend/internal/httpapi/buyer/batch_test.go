package buyer

import (
	"context"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestBatchIDsParsesAndModuleOwnsTheLimit(t *testing.T) {
	ids := make([]string, buyer.MaxBatchSize+1)
	for i := range ids {
		ids[i] = "0190a000-0000-7000-8000-000000000001"
	}
	parsed, err := batchUUIDs(ids, "product_ids")
	if err != nil || len(parsed) != buyer.MaxBatchSize+1 {
		t.Fatalf("parse %d ids: len=%d err=%v", len(ids), len(parsed), err)
	}
	if _, err := buyer.New(buyer.Deps{NewID: uuid.NewV7, Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, DB: &db.DB{}, Events: events.NewBus(), Media: &media.Module{}, Jobs: jobs.NewDiscard(), Now: time.Now}).BatchCheckFavorites(context.Background(), idfixture.Buyer(1), parsed); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("module limit err=%v", err)
	}
	for _, bad := range []string{"0", "1", "00000000000000000000000000000001", "urn:uuid:0190a000-0000-7000-8000-000000000001"} {
		if _, err := batchUUIDs([]string{"0190a000-0000-7000-8000-000000000001", bad}, "product_ids"); err == nil {
			t.Fatalf("%q must fail", bad)
		}
	}
	if storeIDs, err := batchIDs([]string{"9007199254740993"}, "store_ids"); err != nil || len(storeIDs) != 1 || storeIDs[0] != idfixture.Store(9007199254740993) {
		t.Fatalf("ids=%v err=%v", storeIDs, err)
	}
}
