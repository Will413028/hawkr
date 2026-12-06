//go:build integration

package evidence

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type catalogFingerprintReader struct {
	assetID uuid.UUID
}

func (r catalogFingerprintReader) ImageFingerprints(_ context.Context, _ db.DBTX, _ []uuid.UUID) (map[uuid.UUID]media.ImageFingerprint, error) {
	var hash pdq.Hash
	hash[0] = 1
	return map[uuid.UUID]media.ImageFingerprint{r.assetID: {Hash: hash, Quality: 80}}, nil
}

type catalogContentMatcher struct {
	registrations []contentmatch.Registration
}

func (m *catalogContentMatcher) Register(_ context.Context, _ db.DBTX, registration contentmatch.Registration) error {
	m.registrations = append(m.registrations, registration)
	return nil
}

func TestRegisterFingerprintsCarriesRootMeasureAndApplicableKinds(t *testing.T) {
	t.Parallel()
	database := pg.NewDB(t)
	assetID := uuid.NewV7()
	rootMeasureID := uuid.NewV7()
	derivedMeasureID := uuid.NewV7()
	matcher := &catalogContentMatcher{}
	service := &Service{
		db: database, fingerprints: catalogFingerprintReader{assetID: assetID}, contentmatch: matcher,
		linkedIDs: func(context.Context, db.DBTX, uuid.UUID, int64) ([]int64, error) { return nil, nil }, newID: uuid.NewV7,
	}
	event := seller.MeasureCreated{
		MeasureID: derivedMeasureID, DerivedFromMeasureID: &rootMeasureID, StoreID: 701, AccountID: 702,
		PrimaryCategory: policy.IPInfringement, OccurredAt: time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC),
	}
	product := model.Product{ID: uuid.NewV7(), Title: "商品", Gallery: []model.Image{{AssetID: assetID}}}
	if err := database.InTx(t.Context(), func(ctx context.Context) error {
		return service.registerFingerprints(ctx, event, product)
	}); err != nil {
		t.Fatal(err)
	}
	if len(matcher.registrations) != 1 {
		t.Fatalf("registrations = %d, want 1", len(matcher.registrations))
	}
	registration := matcher.registrations[0]
	if registration.MeasureID != derivedMeasureID || registration.RootMeasureID != rootMeasureID || registration.ContentKind != contentkind.Product || len(registration.ApplicableKinds) != 2 || registration.ApplicableKinds[0] != contentkind.Product || registration.ApplicableKinds[1] != contentkind.Post {
		t.Fatalf("registration = %+v", registration)
	}
}
