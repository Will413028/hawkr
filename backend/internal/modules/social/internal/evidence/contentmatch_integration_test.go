//go:build integration

package evidence

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type socialFingerprintReader struct {
	assetID uuid.UUID
}

func (r socialFingerprintReader) ImageFingerprints(_ context.Context, _ db.DBTX, _ []uuid.UUID) (map[uuid.UUID]media.ImageFingerprint, error) {
	var hash pdq.Hash
	hash[0] = 1
	return map[uuid.UUID]media.ImageFingerprint{r.assetID: {Hash: hash, Quality: 80}}, nil
}

type socialContentMatcher struct {
	registrations []contentmatch.Registration
}

func (m *socialContentMatcher) Register(_ context.Context, _ db.DBTX, registration contentmatch.Registration) error {
	m.registrations = append(m.registrations, registration)
	return nil
}

type socialEvidenceReader struct {
	content model.EvidenceContent
}

func (r socialEvidenceReader) EvidenceContent(context.Context, model.Target) (model.EvidenceContent, error) {
	return r.content, nil
}

func TestRegisterFingerprintsCarriesRootMeasureAndApplicableKinds(t *testing.T) {
	t.Parallel()
	database := pg.NewDB(t)
	assetID := uuid.NewV7()
	rootMeasureID := uuid.NewV7()
	derivedMeasureID := uuid.NewV7()
	postID := uuid.NewV7()
	matcher := &socialContentMatcher{}
	service := &Service{
		db: database, fingerprints: socialFingerprintReader{assetID: assetID}, contentmatch: matcher,
		linkedIDs: func(context.Context, db.DBTX, uuid.UUID, int64) ([]int64, error) { return nil, nil },
		reader:    socialEvidenceReader{content: model.EvidenceContent{Exists: true, StoreID: 703, Body: "貼文", MediaRefs: []string{assetID.String()}}}, newID: uuid.NewV7,
	}
	event := seller.MeasureCreated{
		MeasureID: derivedMeasureID, DerivedFromMeasureID: &rootMeasureID, StoreID: 703, AccountID: 704,
		Kind: seller.MeasureContentTakedown, PrimaryCategory: policy.IPInfringement,
		OccurredAt: time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC), Contents: []seller.ContentRef{{Kind: contentkind.Post, ID: postID}},
	}
	if err := database.InTx(t.Context(), func(ctx context.Context) error {
		return service.RegisterFingerprints(ctx, event)
	}); err != nil {
		t.Fatal(err)
	}
	if len(matcher.registrations) != 1 {
		t.Fatalf("registrations = %d, want 1", len(matcher.registrations))
	}
	registration := matcher.registrations[0]
	if registration.MeasureID != derivedMeasureID || registration.RootMeasureID != rootMeasureID || registration.ContentKind != contentkind.Post || len(registration.ApplicableKinds) != 2 || registration.ApplicableKinds[0] != contentkind.Product || registration.ApplicableKinds[1] != contentkind.Post {
		t.Fatalf("registration = %+v", registration)
	}
}
