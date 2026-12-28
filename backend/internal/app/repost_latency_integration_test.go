//go:build integration

package app

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
)

func TestSaveTimeMatchingStaysWithinItsLatencyBudget(t *testing.T) {
	const (
		samples          = 500
		galleryImages    = 9
		descriptionImage = 20
		runs             = 200
		budget           = 50 * time.Millisecond
	)
	for _, kind := range holdKinds {
		t.Run(string(kind), func(t *testing.T) {
			w := newHoldWorld(t, kind)
			ctx := context.Background()
			near := func(k int) pdq.Hash {
				h := w.hash
				for i := range k % 32 {
					h[(i+k)%32] ^= 1 << (i % 8)
				}
				return h
			}
			w.must(w.d.InTx(ctx, func(ctx context.Context) error {
				for i := range samples {
					measureID := uuid.NewV7()
					if err := w.m.ContentMatch.Register(ctx, contentmatch.Registration{
						ID: uuid.NewV7(), MeasureID: measureID, RootMeasureID: measureID, ApplicableKinds: []contentkind.Kind{kind},
						ContentKind: kind, ContentID: uuid.NewV7(), OwnerAccountID: w.accountID, Fingerprint: near(i), Quality: 91,
						Title: fmt.Sprintf("限量手作陶杯 現貨 附贈杯墊與提袋 第 %d 批", i), CreatedAt: w.now,
					}); err != nil {
						return err
					}
				}
				return nil
			}))

			var id uuid.UUID
			match := w.m.Social.MatchContent
			if kind == contentkind.Product {
				match = w.m.Catalog.MatchContent
				seeded := w.seed.product(w.storeID, w.accountID, catalog.StatusDraft, 1)
				in := catalog.ProductInput{Title: "限量手作陶杯 現貨 附贈杯墊與提袋", CategoryID: seeded.CategoryID, Skus: []catalog.SkuInput{{Currency: "TWD", Price: 120}}}
				for range galleryImages {
					in.Gallery = append(in.Gallery, catalog.Image{Token: stagedImage(t, w.m.Media, w.accountID)})
				}
				for range descriptionImage {
					in.Description = append(in.Description, catalog.Block{Kind: catalog.BlockImage, Image: &catalog.Image{Token: stagedImage(t, w.m.Media, w.accountID)}})
				}
				p, err := w.m.Catalog.UpdateProduct(ctx, w.storeID, media.Uploader{ID: w.accountID}, seeded.ID, seeded.Version, in, nil)
				w.must(err)
				assets := make([]uuid.UUID, 0, galleryImages+descriptionImage)
				for _, image := range p.Gallery {
					assets = append(assets, image.AssetID)
				}
				for _, block := range p.Description {
					assets = append(assets, block.Image.AssetID)
				}
				if len(assets) != galleryImages+descriptionImage {
					t.Fatalf("前提：圖片 %d 張", len(assets))
				}
				for i, asset := range assets {
					setFingerprint(t, w.d, asset, near(i), 80)
				}
				id = p.ID
				w.publish(id)
			} else {
				id = w.draft()
				w.image(id, 0)
				w.retitle(id, "限量手作陶杯 現貨 附贈杯墊與提袋")
				w.publish(id)
			}

			durations := make([]time.Duration, 0, runs)
			for range runs {
				start := time.Now()
				hit, err := match(ctx, id, uuid.Nil())
				durations = append(durations, time.Since(start))
				w.must(err)
				if !hit.Found {
					t.Fatal("前提：要比中樣本")
				}
			}
			slices.Sort(durations)
			p50, p95, worst := durations[runs/2-1], durations[runs*95/100-1], durations[runs-1]
			t.Logf("%s 儲存時比對（樣本 %d、%d 次）p50=%s p95=%s max=%s", kind, samples, runs, p50, p95, worst)
			if p95 > budget {
				t.Fatalf("p95 = %s，超過 %s", p95, budget)
			}
		})
	}
}
