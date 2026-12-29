//go:build integration

package evidence

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"os"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type catalogContentMatcher struct {
	registrations []contentmatch.Registration
	kept          []pdq.Hash
	alignment     contentmatch.SampleAlignment
}

func (m *catalogContentMatcher) Register(_ context.Context, registration contentmatch.Registration) error {
	m.registrations = append(m.registrations, registration)
	return nil
}

func (m *catalogContentMatcher) AlignContentSamples(_ context.Context, _ uuid.UUID, _ contentkind.Kind, _ uuid.UUID, keep []pdq.Hash, _ []contentkind.Kind) (contentmatch.SampleAlignment, error) {
	m.kept = keep
	return m.alignment, nil
}

func TestOnlyTheChosenDetectableImagesAreRegisteredWithTheirSnapshot(t *testing.T) {
	t.Parallel()
	database := pg.NewDB(t, testdb.Migrations(migrate.Module{Name: "catalog", Dir: os.DirFS("../../db/migrations")}))
	chosen, skipped, blurry := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	rootMeasureID, derivedMeasureID, productID, snapshotID := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	at := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	sharp, poor := int16(80), int16(49)
	hash := func(first byte) []byte { h := pdq.Hash{first}; return h[:] }
	content, err := json.Marshal(SnapshotContent{Title: "商品", Gallery: []SnapshotImage{
		{OriginalAssetID: chosen, SecureAssetID: uuid.NewV7(), PDQHash: hash(1), PDQQuality: &sharp},
		{OriginalAssetID: skipped, SecureAssetID: uuid.NewV7(), PDQHash: hash(2), PDQQuality: &sharp},
		{OriginalAssetID: blurry, SecureAssetID: uuid.NewV7(), PDQHash: hash(3), PDQQuality: &poor},
	}})
	if err != nil {
		t.Fatal(err)
	}
	matcher := &catalogContentMatcher{}
	var retained, widened int
	service := &Service{
		db: database, contentmatch: matcher,
		linkedIDs: func(context.Context, db.DBTX, int64) ([]int64, error) { return nil, nil }, newID: uuid.NewV7,
	}
	digest := sha256.Sum256(content)
	var registered int
	if err := database.InTx(t.Context(), func(ctx context.Context) error {
		if _, err := database.Conn(ctx).Exec(ctx, `WITH category AS (
			INSERT INTO catalog.categories (id, name, position) VALUES (uuidv7(), '{"zh-TW": "選圖測試"}', 0) RETURNING id
		)
		INSERT INTO catalog.products (id, store_id, category_id, title, status, min_price, max_price, currency, created_at, updated_at)
		SELECT $1, 701, id, '商品', 'DRAFT', 100, 100, 'TWD', $2, $2 FROM category`, productID, at); err != nil {
			return err
		}
		if _, err := service.q(ctx).InsertEvidenceSnapshot(ctx, store.InsertEvidenceSnapshotParams{
			ID: snapshotID, CaptureID: uuid.NewV7(), ProductID: productID, StoreID: 701,
			CapturedAt: at, ContentVersion: 1, Content: content, ContentSha256: digest[:], CreatedAt: at,
		}); err != nil {
			return err
		}
		in := contentaction.SampleRegistration{
			MeasureID: derivedMeasureID, DerivedFromMeasureID: &rootMeasureID, StoreID: 701, AccountID: 702,
			PrimaryCategory: policy.IPInfringement, OccurredAt: at,
			Content:  contentkind.ContentRef{Kind: contentkind.Product, ID: productID},
			Snapshot: contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerCatalog, SnapshotID: snapshotID},
			Choice:   &contentaction.ImageChoice{AssetIDs: []uuid.UUID{chosen, blurry}},
		}
		if registered, err = service.RegisterViolatingImages(ctx, in); err != nil {
			return err
		}
		if matcher.kept != nil {
			t.Error("a new measure must not touch existing samples after its content is locked")
		}
		in.Reconfirmed = true
		matcher.alignment = contentmatch.SampleAlignment{Retained: []pdq.Hash{{1}}}
		if retained, err = service.RegisterViolatingImages(ctx, in); err != nil {
			return err
		}
		matcher.alignment.Widened = true
		widened, err = service.RegisterViolatingImages(ctx, in)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if registered != 1 || len(matcher.registrations) != 1 {
		t.Fatalf("registered = %d, registrations = %d, want only the chosen detectable image", registered, len(matcher.registrations))
	}
	if retained != 0 || widened != 1 || !slices.Equal(matcher.kept, []pdq.Hash{{1}}) {
		t.Fatalf("retained = %d, widened = %d, kept = %x; want a kept sample registered again only as a wider scope", retained, widened, matcher.kept)
	}
	registration := matcher.registrations[0]
	if registration.AssetID != chosen || registration.SnapshotID != snapshotID || registration.MeasureID != derivedMeasureID || registration.RootMeasureID != rootMeasureID || registration.ContentKind != contentkind.Product || len(registration.ApplicableKinds) != 2 || registration.ApplicableKinds[0] != contentkind.Product || registration.ApplicableKinds[1] != contentkind.Post {
		t.Fatalf("registration = %+v", registration)
	}
}
