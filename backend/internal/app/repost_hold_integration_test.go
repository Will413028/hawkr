//go:build integration

package app

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

const (
	highBits        = 2
	lowBits         = 24
	cleanBits       = 128
	moreThanOnePage = 200
)

var holdKinds = []contentkind.Kind{contentkind.Product, contentkind.Post}

type holdWorld struct {
	*dispositionFixture
	kind      contentkind.Kind
	job       *moderation.Repost
	accountID ids.AccountID
	storeID   ids.StoreID
	hash      pdq.Hash
}

func newHoldWorld(t *testing.T, kind contentkind.Kind) *holdWorld {
	t.Helper()
	f := newDispositionFixture(t)
	w := &holdWorld{dispositionFixture: f, kind: kind, job: moderation.NewRepost(moderation.RepostDeps{
		DB: f.d, Jobs: f.m.Jobs, Catalog: f.m.Catalog, Social: f.m.Social, ContentMatch: f.m.ContentMatch, Sanctions: moderationOf(f.m).Sanctions(), Logger: slog.New(slog.DiscardHandler),
	})}
	w.accountID, w.storeID = f.store()
	for i := range w.hash {
		w.hash[i] = byte(i * 37)
	}
	return w
}

func forEachHoldKind(t *testing.T, run func(*testing.T, contentkind.Kind)) {
	t.Helper()
	for _, kind := range holdKinds {
		t.Run(string(kind), func(t *testing.T) {
			t.Parallel()
			run(t, kind)
		})
	}
}

func (w *holdWorld) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *holdWorld) exec(sql string, args ...any) {
	w.t.Helper()
	_, err := w.d.Pool().Exec(context.Background(), sql, args...)
	w.must(err)
}

func (w *holdWorld) product(id uuid.UUID) catalog.Product {
	w.t.Helper()
	p, err := w.m.Catalog.Product(context.Background(), w.storeID, ids.From[ids.ProductID](id))
	w.must(err)
	return p
}

func (w *holdWorld) post(id uuid.UUID) social.Post {
	w.t.Helper()
	ctx := context.Background()
	st, err := w.m.Seller.Store(ctx, w.storeID)
	w.must(err)
	p, err := w.m.Social.MyPost(ctx, st, id)
	w.must(err)
	return p
}

func (w *holdWorld) draft() uuid.UUID {
	w.t.Helper()
	ctx := context.Background()
	if w.kind == contentkind.Product {
		return w.seed.product(w.storeID, w.accountID, catalog.StatusDraft, 1).ID.UUID()
	}
	st, err := w.m.Seller.Store(ctx, w.storeID)
	w.must(err)
	p, err := w.m.Social.CreatePost(ctx, st, social.CreatePostInput{Body: "草稿", ImageToken: stagedImage(w.t, w.m.Media, w.accountID)}, nil)
	w.must(err)
	return p.ID
}

func (w *holdWorld) image(id uuid.UUID, bits int) {
	w.t.Helper()
	h := w.hash
	for i := range bits {
		h[i/8] ^= 1 << (i % 8)
	}
	var asset ids.AssetID
	if w.kind == contentkind.Product {
		asset = w.product(id).Gallery[0].AssetID
	} else {
		w.must(w.d.Pool().QueryRow(context.Background(), `SELECT image_asset_id FROM social.posts WHERE id = $1`, id).Scan(&asset))
	}
	setFingerprint(w.t, w.d, asset, h, 80)
}

func (w *holdWorld) retitle(id uuid.UUID, title string) {
	w.t.Helper()
	ctx := context.Background()
	if w.kind == contentkind.Product {
		cur := w.product(id)
		in := catalog.ProductInput{Title: title, CategoryID: cur.CategoryID, Skus: []catalog.SkuInput{{Currency: "TWD", Price: 120, StockQty: 5}}}
		for _, g := range cur.Gallery {
			in.Gallery = append(in.Gallery, catalog.Image{AssetID: g.AssetID, Alt: g.Alt})
		}
		_, err := w.m.Catalog.UpdateProduct(ctx, w.storeID, media.Uploader{AccountID: w.accountID}, ids.From[ids.ProductID](id), cur.Version, in, nil)
		w.must(err)
		return
	}
	st, err := w.m.Seller.Store(ctx, w.storeID)
	w.must(err)
	_, err = w.m.Social.UpdatePost(ctx, st, social.UpdatePostInput{PostID: id, Version: w.post(id).Version, Body: &title}, nil)
	w.must(err)
}

func (w *holdWorld) replaceImage(id uuid.UUID) {
	w.t.Helper()
	ctx := context.Background()
	token := stagedImage(w.t, w.m.Media, w.accountID)
	if w.kind == contentkind.Product {
		cur := w.product(id)
		in := catalog.ProductInput{
			Title: cur.Title, CategoryID: cur.CategoryID, Skus: []catalog.SkuInput{{Currency: "TWD", Price: 120, StockQty: 5}},
			Gallery: []catalog.Image{{Token: token}},
		}
		_, err := w.m.Catalog.UpdateProduct(ctx, w.storeID, media.Uploader{AccountID: w.accountID}, ids.From[ids.ProductID](id), cur.Version, in, nil)
		w.must(err)
		return
	}
	st, err := w.m.Seller.Store(ctx, w.storeID)
	w.must(err)
	_, err = w.m.Social.UpdatePost(ctx, st, social.UpdatePostInput{PostID: id, Version: w.post(id).Version, ImageToken: token}, nil)
	w.must(err)
}

func (w *holdWorld) publish(id uuid.UUID) {
	w.t.Helper()
	ctx := context.Background()
	if w.kind == contentkind.Product {
		_, err := w.m.Catalog.SetProductStatus(ctx, w.storeID, ids.From[ids.ProductID](id), w.product(id).Version, catalog.StatusActive, nil)
		w.must(err)
		return
	}
	st, err := w.m.Seller.Store(ctx, w.storeID)
	w.must(err)
	_, err = w.m.Social.PublishPost(ctx, st, id, w.post(id).Version, nil)
	w.must(err)
}

func (w *holdWorld) withdraw(id uuid.UUID) {
	w.t.Helper()
	ctx := context.Background()
	if w.kind == contentkind.Product {
		_, err := w.m.Catalog.SetProductStatus(ctx, w.storeID, ids.From[ids.ProductID](id), w.product(id).Version, catalog.StatusArchived, nil)
		w.must(err)
		return
	}
	st, err := w.m.Seller.Store(ctx, w.storeID)
	w.must(err)
	_, err = w.m.Social.UnpublishPost(ctx, st, id, w.post(id).Version, nil)
	w.must(err)
}

func (w *holdWorld) published(bits int) uuid.UUID {
	w.t.Helper()
	id := w.draft()
	w.image(id, bits)
	w.retitle(id, "限量手作陶杯 現貨")
	w.publish(id)
	return id
}

func (w *holdWorld) ref(id uuid.UUID) contentkind.ContentRef {
	return contentkind.ContentRef{Kind: w.kind, ID: id}
}

func (w *holdWorld) source(bits int) (uuid.UUID, moderation.Measure) {
	w.t.Helper()
	id := w.published(bits)
	return id, w.takedown(w.storeID, w.ref(id))
}

func (w *holdWorld) visible(id uuid.UUID) bool {
	w.t.Helper()
	ctx := context.Background()
	if w.kind == contentkind.Product {
		_, err := w.m.Catalog.PublicProduct(ctx, ids.From[ids.ProductID](id), w.now)
		if err != nil && !errors.Is(err, catalog.ErrProductNotFound) {
			w.t.Fatal(err)
		}
		return err == nil
	}
	readable, err := w.m.Social.PubliclyReadablePosts(ctx, []uuid.UUID{id})
	w.must(err)
	return readable[id]
}

func (w *holdWorld) expectVisible(id uuid.UUID, want bool, label string) {
	w.t.Helper()
	if got := w.visible(id); got != want {
		w.t.Fatalf("%s：買家讀得到 = %v，預期 %v", label, got, want)
	}
}

func (w *holdWorld) holds(id uuid.UUID) int {
	if w.kind == contentkind.Product {
		return w.count(`SELECT count(*) FROM catalog.match_holds WHERE product_id = $1`, id)
	}
	return w.count(`SELECT count(*) FROM social.match_holds WHERE post_id = $1`, id)
}

func (w *holdWorld) reviews(id uuid.UUID, status string) int {
	return w.count(`SELECT count(*) FROM moderation.match_reviews WHERE content_id = $1 AND status = $2`, id, status)
}

func (w *holdWorld) takedowns(id uuid.UUID) int {
	return w.count(`SELECT count(*) FROM moderation.measure_contents WHERE content_id = $1 AND measure_status = 'ENFORCED'`, id)
}

func (w *holdWorld) screen(id uuid.UUID) {
	w.t.Helper()
	w.must(w.job.Screen(context.Background(), moderation.RepostArgs{ContentKind: w.kind, ContentID: id}))
}

func (w *holdWorld) resolve(id uuid.UUID, decision moderation.MatchReviewDecision) {
	w.t.Helper()
	var reviewID ids.MatchReviewID
	var version int64
	w.must(w.d.Pool().QueryRow(context.Background(), `SELECT id, version FROM moderation.match_reviews WHERE content_id = $1 AND status = 'OPEN'`, id).Scan(&reviewID, &version))
	in := moderation.ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(7), Action: "test.match_review.resolve"}, ReviewID: reviewID, ExpectedVersion: version, Decision: decision,
	}
	if decision == moderation.MatchReviewRelease {
		in.Correction = moderation.CorrectionInput{Reason: moderation.CorrectionNoViolation}
	}
	if decision == moderation.MatchReviewConfirm {
		in.Category = policy.Fraud
	}
	if decision == moderation.MatchReviewConfirm {
		in = chosenConfirmation(w.t, w.m.Social, w.m.Catalog, moderationOf(w.m), in)
	}
	_, err := moderationOf(w.m).ResolveMatchReview(context.Background(), in)
	w.must(err)
}

func (w *holdWorld) lastJob() int64 {
	w.t.Helper()
	var id int64
	w.must(w.d.Pool().QueryRow(context.Background(), `SELECT coalesce(max(id), 0) FROM river.river_job`).Scan(&id))
	return id
}

func (w *holdWorld) backfillJobs(after int64) int {
	return w.count(`SELECT count(*) FROM river.river_job WHERE kind = 'moderation.backfill_repost' AND id > $1`, after)
}

func (w *holdWorld) backfill(after int64) (pages int) {
	w.t.Helper()
	ctx := context.Background()
	last := after
	for {
		var args moderation.RepostBackfillArgs
		var id int64
		err := w.d.Pool().QueryRow(ctx, `SELECT id, args FROM river.river_job WHERE kind = 'moderation.backfill_repost' AND id > $1 ORDER BY id LIMIT 1`, last).Scan(&id, &args)
		if errors.Is(err, pgx.ErrNoRows) {
			break
		}
		w.must(err)
		w.must(w.job.Backfill(ctx, args))
		last, pages = id, pages+1
	}
	rows, err := w.d.Pool().Query(ctx, `SELECT args FROM river.river_job WHERE kind = 'moderation.screen_content' AND args ? 'measure_id' AND id > $1 ORDER BY id`, after)
	w.must(err)
	var queued []moderation.RepostArgs
	for rows.Next() {
		var args moderation.RepostArgs
		w.must(rows.Scan(&args))
		queued = append(queued, args)
	}
	w.must(rows.Err())
	for _, args := range queued {
		w.must(w.job.Screen(ctx, args))
	}
	return pages
}

func TestHighConfidenceRepostIsHeldFromSaveUntilTheTakedownReplacesTheHold(t *testing.T) {
	t.Parallel()
	forEachHoldKind(t, func(t *testing.T, kind contentkind.Kind) {
		w := newHoldWorld(t, kind)
		w.source(0)
		copied := w.published(highBits)
		w.expectVisible(copied, false, "背景工作前")
		w.screen(copied)
		if w.takedowns(copied) != 1 || w.reviews(copied, "OPEN") != 1 || w.holds(copied) != 0 {
			t.Fatalf("背景工作後：下架 %d、待審 %d、扣住 %d", w.takedowns(copied), w.reviews(copied, "OPEN"), w.holds(copied))
		}
		w.resolve(copied, moderation.MatchReviewRelease)
		w.expectVisible(copied, true, "人工放行後")
	})
}

func TestLowConfidenceRepostStaysPublicWhileUnderReview(t *testing.T) {
	t.Parallel()
	forEachHoldKind(t, func(t *testing.T, kind contentkind.Kind) {
		w := newHoldWorld(t, kind)
		w.source(0)
		copied := w.published(lowBits)
		w.expectVisible(copied, true, "儲存後")
		w.screen(copied)
		w.expectVisible(copied, true, "背景工作後")
		if w.reviews(copied, "OPEN") != 1 || w.takedowns(copied) != 0 {
			t.Fatalf("待審 %d、下架 %d", w.reviews(copied, "OPEN"), w.takedowns(copied))
		}
		w.withdraw(copied)
		w.publish(copied)
		w.expectVisible(copied, true, "待審中下架再上架")
	})
}

func TestUnmatchedContentIsNeverHeld(t *testing.T) {
	t.Parallel()
	forEachHoldKind(t, func(t *testing.T, kind contentkind.Kind) {
		w := newHoldWorld(t, kind)
		w.source(0)
		clean := w.published(cleanBits)
		w.expectVisible(clean, true, "儲存後")
		if got := w.holds(clean); got != 0 {
			t.Fatalf("沒命中的內容被扣住：%d", got)
		}
		w.screen(clean)
		if w.reviews(clean, "OPEN") != 0 || w.takedowns(clean) != 0 {
			t.Fatalf("沒命中的內容被處置：待審 %d、下架 %d", w.reviews(clean, "OPEN"), w.takedowns(clean))
		}
	})
}

func TestScreenReleasesTheHoldWhenItsOnlySourceWasRevoked(t *testing.T) {
	t.Parallel()
	forEachHoldKind(t, func(t *testing.T, kind contentkind.Kind) {
		w := newHoldWorld(t, kind)
		_, measure := w.source(0)
		copied := w.published(highBits)
		w.expectVisible(copied, false, "扣住")
		w.must(w.revoke(measure))
		w.screen(copied)
		w.expectVisible(copied, true, "來源撤銷、背景工作後")
		if got := w.holds(copied); got != 0 {
			t.Fatalf("扣住沒有解除：%d", got)
		}
	})
}

func TestScreenKeepsActingWhileAnotherSourceIsStillEnforced(t *testing.T) {
	t.Parallel()
	forEachHoldKind(t, func(t *testing.T, kind contentkind.Kind) {
		w := newHoldWorld(t, kind)
		_, first := w.source(0)
		w.source(0)
		copied := w.published(highBits)
		w.must(w.revoke(first))
		w.screen(copied)
		w.expectVisible(copied, false, "另一個來源仍有效")
		if got := w.takedowns(copied); got != 1 {
			t.Fatalf("下架 = %d，預期 1", got)
		}
	})
}

func TestResavingCleanContentReleasesAtOnceAndAStaleJobCannotReleaseANewHold(t *testing.T) {
	t.Parallel()
	forEachHoldKind(t, func(t *testing.T, kind contentkind.Kind) {
		w := newHoldWorld(t, kind)
		w.source(0)
		copied := w.published(highBits)
		w.expectVisible(copied, false, "扣住")
		w.image(copied, cleanBits)
		w.retitle(copied, "完全不同的內容")
		w.expectVisible(copied, true, "改成沒命中的內容")
		w.screen(copied)
		if w.reviews(copied, "OPEN") != 0 || w.takedowns(copied) != 0 {
			t.Fatalf("舊工作處置了乾淨的內容：待審 %d、下架 %d", w.reviews(copied, "OPEN"), w.takedowns(copied))
		}

		later := w.published(cleanBits)
		seen := w.identity(later)
		w.image(later, highBits)
		w.retitle(later, "改成相符的內容")
		w.expectVisible(later, false, "新的扣住")
		w.releaseHold(later, seen)
		w.expectVisible(later, false, "舊識別值的解除之後")
	})
}

func (w *holdWorld) identity(id uuid.UUID) string {
	w.t.Helper()
	match := w.m.Social.MatchContent
	if w.kind == contentkind.Product {
		match = w.m.Catalog.MatchContent
	}
	hit, err := match(context.Background(), contentkind.ContentRef{Kind: w.kind, ID: id}, ids.MeasureID{})
	w.must(err)
	return hit.Identity
}

func (w *holdWorld) releaseHold(id uuid.UUID, identity string) {
	w.t.Helper()
	release := w.m.Social.ReleaseHold
	if w.kind == contentkind.Product {
		release = w.m.Catalog.ReleaseHold
	}
	w.must(release(context.Background(), contentkind.ContentRef{Kind: w.kind, ID: id}, identity))
}

func (w *holdWorld) linkSamples(measure moderation.Measure, accountID ids.AccountID) {
	w.t.Helper()
	w.exec(`UPDATE contentmatch.bank_entries SET linked_account_ids = array_append(linked_account_ids, $2) WHERE measure_id = $1`, measure.ID, accountID)
}

func TestAdminTakedownBackfillsReviewsOverExistingContentOfTheSampleAccounts(t *testing.T) {
	t.Parallel()
	forEachHoldKind(t, func(t *testing.T, kind contentkind.Kind) {
		w := newHoldWorld(t, kind)
		sourceID := w.published(0)
		untouched := w.published(cleanBits)
		owner, store := w.accountID, w.storeID
		linkedAccount, linkedStore := w.store()
		w.accountID, w.storeID = linkedAccount, linkedStore
		linked := w.published(highBits)
		w.accountID, w.storeID = owner, store
		for range moreThanOnePage {
			w.published(cleanBits)
		}
		copied := w.published(highBits)
		marker := w.lastJob()
		measure := w.takedown(w.storeID, w.ref(sourceID))
		if got := w.backfillJobs(marker); got != 1 {
			t.Fatalf("後台下架排了 %d 個回掃工作", got)
		}
		w.linkSamples(measure, linkedAccount)

		if pages := w.backfill(marker); pages < 2 {
			t.Fatalf("超過一頁的內容只跑了 %d 頁", pages)
		}
		for name, id := range map[string]uuid.UUID{"翻頁後的既有內容": copied, "關聯帳號的內容": linked} {
			if w.reviews(id, "OPEN") != 1 || w.takedowns(id) != 0 || w.holds(id) != 0 {
				t.Fatalf("%s：待審 %d、下架 %d、扣住 %d", name, w.reviews(id, "OPEN"), w.takedowns(id), w.holds(id))
			}
		}
		w.expectVisible(copied, true, "回掃開待審後")
		if got := w.reviews(untouched, "OPEN"); got != 0 {
			t.Fatalf("不相符的內容被開待審：%d", got)
		}

		marker = w.lastJob()
		auto := w.published(highBits)
		w.screen(auto)
		if got := w.takedowns(auto); got != 1 {
			t.Fatalf("前提：自動下架 %d", got)
		}
		if got := w.backfillJobs(marker); got != 0 {
			t.Fatalf("自動下架排了 %d 個回掃工作", got)
		}
		w.resolve(auto, moderation.MatchReviewConfirm)
		if got := w.backfillJobs(marker); got != 1 {
			t.Fatalf("管理員確認自動下架的待審排了 %d 個回掃工作", got)
		}
		marker = w.lastJob()
		w.resolve(copied, moderation.MatchReviewConfirm)
		if got := w.backfillJobs(marker); got != 1 {
			t.Fatalf("管理員確認回掃待審排了 %d 個回掃工作", got)
		}
	})
}

func TestSavingPendingContentAsHighConfidenceReplacesTheReviewWithATakedown(t *testing.T) {
	t.Parallel()
	forEachHoldKind(t, func(t *testing.T, kind contentkind.Kind) {
		for name, open := range map[string]func(w *holdWorld) uuid.UUID{
			"低信心待審": func(w *holdWorld) uuid.UUID {
				w.source(0)
				id := w.published(lowBits)
				w.screen(id)
				return id
			},
			"回掃待審": func(w *holdWorld) uuid.UUID {
				sourceID := w.published(0)
				id := w.published(highBits)
				marker := w.lastJob()
				w.takedown(w.storeID, w.ref(sourceID))
				w.backfill(marker)
				return id
			},
		} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				w := newHoldWorld(t, kind)
				id := open(w)
				var old uuid.UUID
				w.must(w.d.Pool().QueryRow(context.Background(), `SELECT id FROM moderation.match_reviews WHERE content_id = $1 AND status = 'OPEN'`, id).Scan(&old))
				w.image(id, highBits)
				w.retitle(id, "限量手作陶杯 現貨！")
				marker := w.lastJob()
				w.screen(id)
				if got := w.count(`SELECT count(*) FROM moderation.match_reviews WHERE id = $1 AND status = 'VOIDED' AND closed_by_system_cause = 'CONTENT_MATCH'`, old); got != 1 {
					t.Fatalf("舊待審沒有作廢：%d", got)
				}
				if w.takedowns(id) != 1 || w.reviews(id, "OPEN") != 1 || w.holds(id) != 0 {
					t.Fatalf("下架 %d、待審 %d、扣住 %d", w.takedowns(id), w.reviews(id, "OPEN"), w.holds(id))
				}
				if got := w.count(`SELECT count(*) FROM preservation.holds WHERE holder_kind = 'MATCH_REVIEW' AND holder_id = $1`, old); got != 0 {
					t.Fatalf("舊待審仍保全 %d 筆", got)
				}
				if got := w.count(`SELECT count(*) FROM river.river_job WHERE kind = 'moderation.screen_content' AND id > $1`, marker); got != 0 {
					t.Fatalf("作廢舊待審又排了 %d 個比對工作", got)
				}
			})
		}
	})
}

func TestReleasedContentIsNotMatchedAgainUntilItChangesOrAnotherSourceMatches(t *testing.T) {
	t.Parallel()
	forEachHoldKind(t, func(t *testing.T, kind contentkind.Kind) {
		released := func(t *testing.T) (*holdWorld, uuid.UUID) {
			w := newHoldWorld(t, kind)
			w.source(0)
			copied := w.published(highBits)
			w.screen(copied)
			w.resolve(copied, moderation.MatchReviewRelease)
			return w, copied
		}

		w, copied := released(t)
		w.withdraw(copied)
		w.publish(copied)
		w.expectVisible(copied, true, "放行後原樣下架再上架")
		w.screen(copied)
		if w.holds(copied) != 0 || w.takedowns(copied) != 0 || w.reviews(copied, "OPEN") != 0 {
			t.Fatalf("放行過的內容又被處置：扣住 %d、下架 %d、待審 %d", w.holds(copied), w.takedowns(copied), w.reviews(copied, "OPEN"))
		}

		w.source(highBits)
		w.withdraw(copied)
		w.publish(copied)
		w.expectVisible(copied, false, "另一個新措施的樣本相符")

		other, edited := released(t)
		other.retitle(edited, "放行後改過的標題")
		other.expectVisible(edited, false, "放行後改標題")

		swapped, replaced := released(t)
		swapped.replaceImage(replaced)
		swapped.image(replaced, highBits)
		swapped.withdraw(replaced)
		swapped.publish(replaced)
		swapped.expectVisible(replaced, false, "放行後換了圖片")
	})
}

func TestReleaseCoversEverySourceKnownAtTheMatch(t *testing.T) {
	t.Parallel()
	forEachHoldKind(t, func(t *testing.T, kind contentkind.Kind) {
		w := newHoldWorld(t, kind)
		first, second := w.published(0), w.published(0)
		w.takedown(w.storeID, w.ref(first))
		w.takedown(w.storeID, w.ref(second))
		copied := w.published(highBits)
		w.screen(copied)
		w.resolve(copied, moderation.MatchReviewRelease)
		w.withdraw(copied)
		w.publish(copied)
		w.expectVisible(copied, true, "兩個來源都相符，放行後原樣再上架")
	})
}

func TestSourceAddedDuringAnOpenReviewIsCoveredByTheRelease(t *testing.T) {
	t.Parallel()
	forEachHoldKind(t, func(t *testing.T, kind contentkind.Kind) {
		w := newHoldWorld(t, kind)
		w.source(0)
		copied := w.published(lowBits)
		later := w.published(lowBits)
		w.screen(copied)
		marker := w.lastJob()
		w.takedown(w.storeID, w.ref(later))
		w.backfill(marker)
		if got := w.reviews(copied, "OPEN"); got != 1 {
			t.Fatalf("放行前的待審 = %d，預期只有原本那筆", got)
		}
		marker = w.lastJob()
		w.resolve(copied, moderation.MatchReviewRelease)
		w.backfill(marker)
		if got := w.reviews(copied, "OPEN"); got != 0 {
			t.Fatalf("放行時已存在的來源在放行後又開了待審：%d", got)
		}
		w.expectVisible(copied, true, "放行後")
	})
}

func TestTakedownReleaseHoldsContentThatNowCopiesAnotherSource(t *testing.T) {
	t.Parallel()
	forEachHoldKind(t, func(t *testing.T, kind contentkind.Kind) {
		w := newHoldWorld(t, kind)
		w.source(0)
		copied := w.published(cleanBits)
		var own moderation.Measure
		if kind == contentkind.Product {
			own = w.takedown(w.storeID, w.ref(copied))
			w.image(copied, highBits)
			w.retitle(copied, "下架期間改過")
		} else {
			evidence := w.freezePost(copied)
			w.image(copied, highBits)
			w.retitle(copied, "下架期間改過")
			own = w.takedownPostWithEvidence(copied, evidence)
		}
		w.exec(`DELETE FROM catalog.match_holds`)
		w.exec(`DELETE FROM social.match_holds`)
		w.must(w.revoke(own))
		if got := w.holds(copied); got != 1 {
			t.Fatalf("解除下架的交易沒有扣住：%d", got)
		}
		w.expectVisible(copied, false, "解除下架後、背景工作前")
	})
}

func (w *holdWorld) freezePost(id uuid.UUID) contentkind.EvidenceSnapshotRef {
	w.t.Helper()
	var frozen []social.EvidenceSnapshot
	w.must(w.d.InTx(context.Background(), func(ctx context.Context) error {
		var err error
		frozen, err = w.m.Social.FreezeEvidenceSnapshots(ctx, social.EvidenceFreezeInput{
			CaptureID: uuid.NewV7(), Holder: preservation.Holder{Kind: preservation.HolderMeasure, ID: uuid.NewV7()},
			AccountID: w.accountID, CapturedAt: w.now, Refs: []social.EvidenceRef{{Kind: contentkind.Post, ID: id}},
		})
		return err
	}))
	if len(frozen) != 1 {
		w.t.Fatalf("貼文要有一份證據：%d", len(frozen))
	}
	return contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerSocial, SnapshotID: frozen[0].ID}
}

func (w *holdWorld) takedownPostWithEvidence(id uuid.UUID, evidence contentkind.EvidenceSnapshotRef) moderation.Measure {
	w.t.Helper()
	out, err := moderationOf(w.m).CreateMeasure(context.Background(), moderation.CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(7), StoreID: w.storeID, Kind: moderation.MeasureContentTakedown, Statement: "詐騙訊息", Note: "內部紀錄",
		Violation: &moderation.ViolationBasis{Finding: &moderation.NewFinding{Category: policy.Fraud, Severity: moderation.SeverityLow}},
		Takedown:  &moderation.ContentTakedown{Contents: withImages(moderationOf(w.m), []moderation.TakedownContent{{ContentRef: w.ref(id), EvidenceRef: &evidence}})},
	})
	w.must(err)
	return out.Measure
}

func TestScheduledHighConfidencePostIsHeldWhenItPublishes(t *testing.T) {
	t.Parallel()
	w := newHoldWorld(t, contentkind.Post)
	ctx := context.Background()
	w.source(0)
	id := w.draft()
	w.image(id, highBits)
	st, err := w.m.Seller.Store(ctx, w.storeID)
	w.must(err)
	at := w.now.Add(social.MinScheduleLead * 2)
	scheduled, err := w.m.Social.SchedulePost(ctx, st, social.SchedulePostInput{PostID: id, Version: w.post(id).Version, PublishAt: at, By: social.ScheduledBy{Kind: social.ScheduleByOwner}}, nil)
	w.must(err)
	w.now = at.Add(time.Minute)
	w.must(w.m.Social.PublishScheduled(ctx, scheduled.Schedule.ID))
	if got := w.post(id).Status; got != social.StatusPublished {
		t.Fatalf("前提：排程發布後 status = %s", got)
	}
	if got := w.holds(id); got != 1 {
		t.Fatalf("排程發布沒有扣住：%d", got)
	}
	w.expectVisible(id, false, "排程發布後")
}
