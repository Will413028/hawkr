//go:build integration && !race

package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
)

func TestSaveTimeMatchingStaysWithinItsLatencyBudget(t *testing.T) {
	const (
		maxPostRunes      = 2200
		maxTitleRunes     = 100
		samples           = 500
		galleryImages     = 9
		descriptionImages = 20
		runs              = 200
		warmup            = 20
		budget            = 50 * time.Millisecond
	)
	text := func(kind contentkind.Kind, seed int) string {
		limit := maxPostRunes
		if kind == contentkind.Product {
			limit = maxTitleRunes
		}
		prefix := fmt.Sprintf("第 %d 版 ", seed)
		filler := []rune(strings.Repeat("限量手作陶杯現貨附贈杯墊與提袋天地玄黃宇宙洪荒", limit/20+1))
		return prefix + string(filler[:limit-len([]rune(prefix))])
	}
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
			prepare := func() func(seed int) time.Duration {
				accountID, storeID := w.accountID, w.storeID
				id := w.draft()
				if kind == contentkind.Post {
					w.image(id, 0)
					w.publish(id)
					st, err := w.m.Seller.Store(ctx, storeID)
					w.must(err)
					version := w.post(id).Version
					return func(seed int) time.Duration {
						body := text(kind, seed)
						start := time.Now()
						p, err := w.m.Social.UpdatePost(ctx, st, social.UpdatePostInput{PostID: id, Version: version, Body: &body}, nil)
						elapsed := time.Since(start)
						w.must(err)
						version = p.Version
						return elapsed
					}
				}
				seeded := w.product(id)
				in := catalog.ProductInput{Title: text(kind, 0), CategoryID: seeded.CategoryID, Skus: []catalog.SkuInput{{Currency: "TWD", Price: 120, StockQty: 5}}}
				for range galleryImages {
					in.Gallery = append(in.Gallery, catalog.Image{Token: stagedImage(t, w.m.Media, accountID)})
				}
				for range descriptionImages {
					in.Description = append(in.Description, catalog.Block{Kind: catalog.BlockImage, Image: &catalog.Image{Token: stagedImage(t, w.m.Media, accountID)}})
				}
				p, err := w.m.Catalog.UpdateProduct(ctx, storeID, media.Uploader{AccountID: accountID}, ids.From[ids.ProductID](id), seeded.Version, in, nil)
				w.must(err)
				for i, image := range p.Gallery {
					in.Gallery[i] = catalog.Image{AssetID: image.AssetID}
					setFingerprint(t, w.d, image.AssetID, near(i), 80)
				}
				for i, block := range p.Description {
					in.Description[i] = catalog.Block{Kind: catalog.BlockImage, Image: &catalog.Image{AssetID: block.Image.AssetID}}
					setFingerprint(t, w.d, block.Image.AssetID, near(galleryImages+i), 80)
				}
				if len(p.Gallery) != galleryImages || len(p.Description) != descriptionImages {
					t.Fatalf("前提：主圖 %d 張、說明圖 %d 張", len(p.Gallery), len(p.Description))
				}
				w.publish(id)
				version := w.product(id).Version
				return func(seed int) time.Duration {
					in.Title = text(kind, seed)
					start := time.Now()
					p, err := w.m.Catalog.UpdateProduct(ctx, storeID, media.Uploader{AccountID: accountID}, ids.From[ids.ProductID](id), version, in, nil)
					elapsed := time.Since(start)
					w.must(err)
					version = p.Version
					return elapsed
				}
			}

			sampled := w.accountID
			withSamples := prepare()
			w.accountID, w.storeID = w.store()
			withoutSamples := prepare()

			w.must(w.d.InTx(ctx, func(ctx context.Context) error {
				for i := range samples {
					measureID := ids.New[ids.MeasureID](uuid.NewV7)
					if err := w.m.ContentMatch.Register(ctx, contentmatch.Registration{
						SnapshotID: uuid.NewV7(),
						AssetID:    ids.New[ids.AssetID](uuid.NewV7),
						ID:         ids.New[ids.BankEntryID](uuid.NewV7), MeasureID: measureID, RootMeasureID: measureID, ApplicableKinds: []contentkind.Kind{contentkind.Product, contentkind.Post},
						ContentKind: contentkind.Post, ContentID: uuid.NewV7(), OwnerAccountID: sampled, Fingerprint: near(i), Quality: 91,
						Title: text(contentkind.Post, i), CreatedAt: w.now,
					}); err != nil {
						return err
					}
				}
				return nil
			}))

			var matched, plain []time.Duration
			for i := range warmup + runs {
				a, b := withSamples(i+1), withoutSamples(i+1)
				if i >= warmup {
					matched, plain = append(matched, a), append(plain, b)
				}
			}
			if held := w.count(`SELECT (SELECT count(*) FROM catalog.match_holds) + (SELECT count(*) FROM social.match_holds)`); held != 1 {
				t.Fatalf("前提：只有有樣本的那一份被扣住，實際 %d", held)
			}
			slices.Sort(matched)
			slices.Sort(plain)
			at := func(d []time.Duration, percent int) time.Duration { return d[len(d)*percent/100-1] }
			added := at(matched, 95) - at(plain, 95)
			t.Logf("%s 存檔（樣本 %d、%d 次）：有樣本 p50=%s p95=%s；沒有樣本 p50=%s p95=%s；p95 增加 %s",
				kind, samples, runs, at(matched, 50), at(matched, 95), at(plain, 50), at(plain, 95), added)
			if added > budget {
				t.Fatalf("p95 增加 %s，超過 %s", added, budget)
			}
		})
	}
}
