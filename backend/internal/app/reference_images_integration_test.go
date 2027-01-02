//go:build integration

package app

import (
	"context"
	"sync"
	"testing"
	"time"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type stagedAsset struct {
	token     string
	id        ids.AssetID
	objectKey string
}

func (w *quoteWorld) staged(name string) stagedAsset {
	w.t.Helper()
	if asset, ok := w.assets[name]; ok {
		return asset
	}
	var known []ids.ReferenceImageID
	w.must(w.d.Pool().QueryRow(w.ctx, `SELECT coalesce(array_agg(id), '{}') FROM media.assets`).Scan(&known))
	asset := stagedAsset{token: stagedImage(w.t, w.media, w.buyerAccount)}
	w.must(w.d.Pool().QueryRow(w.ctx, `SELECT id, object_key FROM media.assets WHERE id <> ALL($1)`, known).Scan(&asset.id, &asset.objectKey))
	if w.assets == nil {
		w.assets = map[string]stagedAsset{}
	}
	w.assets[name] = asset
	return asset
}

func (w *quoteWorld) uploads(names ...string) []procurement.ReferenceImageInput {
	w.t.Helper()
	out := make([]procurement.ReferenceImageInput, len(names))
	for i, name := range names {
		out[i] = procurement.ReferenceImageInput{StagedToken: w.staged(name).token}
	}
	return out
}

func (w *quoteWorld) activeRevision() ids.RequestRevisionID {
	w.t.Helper()
	var id ids.RequestRevisionID
	w.must(w.d.Pool().QueryRow(w.ctx, `SELECT id FROM procurement.request_revisions WHERE request_id = $1 AND status = 'ACTIVE'`, w.requestID).Scan(&id))
	return id
}

func (w *quoteWorld) attach(images ...procurement.ReferenceImageInput) error {
	w.t.Helper()
	_, err := w.procurement.SubmitAnswer(w.ctx, procurement.SubmitAnswerInput{
		BuyerID: w.buyerID, RequestID: w.requestID, Slot: procurement.SlotKey("SPEC"), ReferenceImages: &images, UploaderID: w.buyerAccount,
		ExpectedRevisionID: w.activeRevision(), ClientRequestID: uuid.NewV7(),
	})
	return err
}

func (w *quoteWorld) conversationID() ids.ProcurementConversationID {
	w.t.Helper()
	var id ids.ProcurementConversationID
	w.must(w.d.Pool().QueryRow(w.ctx, `SELECT id FROM procurement.conversations WHERE request_id = $1`, w.requestID).Scan(&id))
	return id
}

func (w *quoteWorld) deleteBuyer() {
	w.t.Helper()
	w.must(w.d.InTx(w.ctx, func(ctx context.Context) error {
		return w.procurement.OnBuyerDeleted(ctx, buyer.BuyerDeleted{BuyerID: w.buyerID})
	}))
	_, err := w.d.Pool().Exec(w.ctx, `UPDATE buyer.buyers SET status = 'CLOSED', deleted_at = coalesce(deleted_at, now()), erasable_at = coalesce(erasable_at, now()) WHERE buyer_id = $1`, w.buyerID)
	w.must(err)
	w.must(w.d.InTx(w.ctx, func(ctx context.Context) error {
		return w.procurement.OnBuyerErasable(ctx, buyer.BuyerErasable{BuyerID: w.buyerID})
	}))
	w.workClearJobs()
}

func (w *quoteWorld) publishedImageKeys() []string {
	w.t.Helper()
	detail, err := w.procurement.GetSellerPublication(w.ctx, w.storeID, w.publication.ID)
	w.must(err)
	keys := make([]string, len(detail.Payload.ReferenceImages))
	for i, image := range detail.Payload.ReferenceImages {
		keys[i] = image.ObjectKey
	}
	return keys
}

func (w *quoteWorld) wantImages(kept, deleted int) {
	w.t.Helper()
	gotKept := w.count("procurement.request_reference_images WHERE request_id = $1 AND deleted_at IS NULL", w.requestID)
	gotDeleted := w.count("procurement.request_reference_images WHERE request_id = $1 AND deleted_at IS NOT NULL", w.requestID)
	if gotKept != kept || gotDeleted != deleted {
		w.t.Fatalf("參考圖：保留 %d 張、刪除 %d 張，要 %d、%d", gotKept, gotDeleted, kept, deleted)
	}
}

func (w *quoteWorld) wantAssets(deleted bool, tokens ...string) {
	w.t.Helper()
	for _, name := range tokens {
		state, err := w.media.AssetState(w.ctx, w.staged(name).id)
		w.must(err)
		if gone := state == media.AssetDeleting || state == media.AssetDeleted; gone != deleted || !deleted && state != media.AssetActive {
			w.t.Fatalf("media 資產 %q 狀態 %s，要刪除 = %v", name, state, deleted)
		}
	}
}

func (w *quoteWorld) holdUploadClaims() (release func()) {
	w.t.Helper()
	config := w.d.Pool().Config().ConnConfig.Copy()
	config.Tracer = nil
	holder, err := pgx.ConnectConfig(w.ctx, config)
	w.must(err)
	for _, sql := range []string{
		`CREATE FUNCTION public.hold_upload_claim() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
	PERFORM pg_advisory_xact_lock(7322);
	RETURN NEW;
END $$`,
		`CREATE TRIGGER hold_upload_claim BEFORE INSERT ON media.upload_claims FOR EACH ROW EXECUTE FUNCTION public.hold_upload_claim()`,
		`SELECT pg_advisory_lock(7322)`,
	} {
		_, err := holder.Exec(w.ctx, sql)
		w.must(err)
	}
	release = sync.OnceFunc(func() {
		if err := holder.Close(context.Background()); err != nil {
			w.t.Error(err)
		}
	})
	w.t.Cleanup(release)
	return release
}

func (w *quoteWorld) waitForLockWaiters(want int, release func(), ended <-chan error) {
	w.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for w.count("pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'") < want {
		select {
		case err := <-ended:
			release()
			w.t.Fatalf("操作沒有停在鎖上就結束了：%v", err)
		default:
		}
		if time.Now().After(deadline) {
			release()
			w.t.Fatalf("等不到第 %d 個卡在鎖上的連線", want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func worldWithReplacedImage(t *testing.T) *quoteWorld {
	t.Helper()
	w := buildQuoteWorld(t, "PIECE", "first")
	w.must(w.attach(w.uploads("second")...))
	return w
}

func TestDeletingTheConversationDeletesEveryReferenceImage(t *testing.T) {
	w := worldWithReplacedImage(t)
	conversation := w.conversationID()
	for range 2 {
		w.must(w.procurement.DeleteConversation(w.ctx, w.buyerID, conversation))
		w.wantImages(0, 2)
		w.wantAssets(true, "first", "second")
	}
	if keys := w.publishedImageKeys(); len(keys) != 1 || keys[0] != "" {
		t.Fatalf("刪除後發布內容要保留這張圖的位置但沒有物件鍵：%q", keys)
	}
}

func TestDeletingTheBuyerDeletesEveryReferenceImage(t *testing.T) {
	w := worldWithReplacedImage(t)
	for range 2 {
		w.deleteBuyer()
		w.wantImages(0, 2)
		w.wantAssets(true, "first", "second")
	}
	if keys := w.publishedImageKeys(); len(keys) != 1 || keys[0] != "" {
		t.Fatalf("刪除帳號後發布內容不得還有物件鍵：%q", keys)
	}
}

func TestReferenceImagesOfAnAcceptedRequestAreKept(t *testing.T) {
	w := buildQuoteWorld(t, "PIECE", "first")
	w.accept(w.quote(defaultTerms))
	w.must(w.procurement.DeleteConversation(w.ctx, w.buyerID, w.conversationID()))
	w.wantImages(1, 0)
	w.deleteBuyer()
	w.wantImages(1, 0)
	w.wantAssets(true, "first")
	if n := w.count("procurement.request_reference_images WHERE request_id = $1 AND public_withdrawn AND asset_id <> $2", w.requestID, w.staged("first").id); n != 1 {
		t.Fatal("公開圖下架後，有成交的需求要留著私有副本")
	}
}

func TestPublishedReferenceImagesSurviveReplacementAndRewind(t *testing.T) {
	w := buildQuoteWorld(t, "PIECE", "first", "other")
	published := w.publishedImageKeys()
	if len(published) != 2 || published[0] != w.staged("first").objectKey || published[1] != w.staged("other").objectKey {
		t.Fatalf("發布內容的參考圖 = %q", published)
	}
	w.must(w.attach(w.uploads("second")...))
	_, err := w.procurement.Rewind(w.ctx, procurement.RewindInput{
		BuyerID: w.buyerID, RequestID: w.requestID, Slot: procurement.SlotKey("SPEC"), ExpectedRevisionID: w.activeRevision(), ClientRequestID: uuid.NewV7(),
	})
	w.must(err)
	if n := w.count("procurement.request_revisions WHERE id = $1 AND cardinality(reference_image_ids) = 2", w.activeRevision()); n != 1 {
		t.Fatal("倒回規格後現行版本要帶回替換前的兩張圖")
	}
	w.wantImages(3, 0)
	w.wantAssets(false, "first", "other", "second")
	if after := w.publishedImageKeys(); len(after) != 2 || after[0] != published[0] || after[1] != published[1] {
		t.Fatalf("倒回後舊版的圖要讀得到：%q", after)
	}
}

func TestChangingReferenceImagesMakesTheOldQuoteUnacceptable(t *testing.T) {
	w := newQuoteWorld(t)
	in := w.quote(defaultTerms)
	w.must(w.attach(w.uploads("late")...))
	_, err := w.procurement.AcceptSellerQuote(w.ctx, in)
	if apperr.KindOf(err) != apperr.KindVersionConflict {
		t.Fatalf("改了參考圖後接受舊回價 = %v，要版本衝突", err)
	}
	w.wantNothingCreated()
}

func TestAFourthReferenceImageIsRefused(t *testing.T) {
	w := newQuoteWorld(t)
	err := w.attach(w.uploads("a", "b", "c", "d")...)
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("4 張參考圖 = %v，要 INVALID_INPUT", err)
	}
	w.wantImages(0, 0)
	w.must(w.attach(w.uploads("a", "b", "c")...))
	w.wantImages(3, 0)
}

func TestAnotherRequestsReferenceImageIsRefused(t *testing.T) {
	w := newQuoteWorld(t)
	for _, owner := range []ids.BuyerID{w.buyerID, idfixture.OffsetBuyer(w.buyerID, 1000)} {
		request, image := uuid.NewV7(), ids.New[ids.ReferenceImageID](uuid.NewV7)
		w.exec(`INSERT INTO procurement.requests (id, buyer_id, status, created_at, updated_at) VALUES ($1, $2, 'CLARIFYING', $3, $3)`, request, owner, w.now)
		w.exec(`INSERT INTO procurement.request_reference_images (id, request_id, asset_id, object_key, upload_digest, created_at) VALUES ($1, $2, $3, 'public/x.jpg', sha256('x'), $4)`, image, request, uuid.NewV7(), w.now)
		err := w.attach(procurement.ReferenceImageInput{ID: image})
		if apperr.KindOf(err) != apperr.KindInvalidInput {
			t.Fatalf("帶別張需求（買家 %s）的參考圖 = %v，要 INVALID_INPUT", owner, err)
		}
	}
	if n := w.count("procurement.request_revisions WHERE request_id = $1 AND cardinality(reference_image_ids) > 0", w.requestID); n != 0 {
		t.Fatalf("被拒後仍有 %d 個版本帶圖", n)
	}
}

func TestDeletingTheConversationDuringAnUploadConfirmLeavesNoImage(t *testing.T) {
	w := newQuoteWorld(t)
	conversation := w.conversationID()
	revision := w.activeRevision()
	images := w.uploads("racing")
	gate := w.holdUploadClaims()
	attached, deleted := make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := w.procurement.SubmitAnswer(w.ctx, procurement.SubmitAnswerInput{
			BuyerID: w.buyerID, RequestID: w.requestID, Slot: procurement.SlotKey("SPEC"), ReferenceImages: &images, UploaderID: w.buyerAccount,
			ExpectedRevisionID: revision, ClientRequestID: uuid.NewV7(),
		})
		attached <- err
	}()
	w.waitForLockWaiters(1, gate, attached)
	go func() { deleted <- w.procurement.DeleteConversation(w.ctx, w.buyerID, conversation) }()
	w.waitForLockWaiters(2, gate, deleted)
	gate()
	w.must(<-attached)
	w.must(<-deleted)
	w.wantImages(0, 1)
	w.wantAssets(true, "racing")
}

func TestResendingAnUploadAnswerIsTheSameCommandOnlyForTheSameImage(t *testing.T) {
	w := newQuoteWorld(t)
	images := w.uploads("once")
	in := procurement.SubmitAnswerInput{
		BuyerID: w.buyerID, RequestID: w.requestID, Slot: procurement.SlotKey("SPEC"), ReferenceImages: &images, UploaderID: w.buyerAccount,
		ExpectedRevisionID: w.activeRevision(), ClientRequestID: uuid.NewV7(),
	}
	first, err := w.procurement.SubmitAnswer(w.ctx, in)
	w.must(err)
	again, err := w.procurement.SubmitAnswer(w.ctx, in)
	w.must(err)
	if string(first) != string(again) {
		t.Fatalf("同一份上傳重送要回原結果：%s / %s", first, again)
	}
	other := w.uploads("another")
	in.ReferenceImages = &other
	_, err = w.procurement.SubmitAnswer(w.ctx, in)
	if apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("同一個 client_request_id 換圖 = %v，要冪等衝突", err)
	}
	w.wantImages(1, 0)
}

func TestAnImageOnlyAnswerIsAMessageAndNotASkip(t *testing.T) {
	w := newQuoteWorld(t)
	images := w.uploads("a", "b")
	in := procurement.SubmitAnswerInput{
		BuyerID: w.buyerID, RequestID: w.requestID, Slot: procurement.SlotKey("SPEC"), ReferenceImages: &images, UploaderID: w.buyerAccount,
		ExpectedRevisionID: w.activeRevision(), ClientRequestID: uuid.NewV7(), Locale: uitext.ZhTW,
	}
	first, err := w.procurement.SubmitAnswer(w.ctx, in)
	w.must(err)
	if n := w.count("procurement.turns WHERE request_id = $1 AND buyer_message = '參考圖 2 張' AND NOT ('SPEC' = ANY(skipped_slots))", w.requestID); n != 1 {
		t.Fatalf("只附圖的回答要記成「參考圖 2 張」且不算略過：%d 筆", n)
	}
	in.Locale = uitext.EN
	again, err := w.procurement.SubmitAnswer(w.ctx, in)
	w.must(err)
	if string(first) != string(again) {
		t.Fatalf("換語系重送同一個回答要回原結果：%s / %s", first, again)
	}
}
