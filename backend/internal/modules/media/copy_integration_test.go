//go:build integration

package media_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/storage"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func deleteAll(t *testing.T, f *fixture) {
	t.Helper()
	applyDeletions(t, f)
	if _, err := f.m.DeleteAssets(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func requestApplied(t *testing.T, f *fixture, assetID ids.AssetID) bool {
	t.Helper()
	return count(t, f, `SELECT count(*) FROM media.asset_deletion_requests WHERE asset_id = $1 AND applied_at IS NOT NULL`, assetID) == 1
}

func hasAll(f *fixture, keys []string) bool {
	for _, key := range keys {
		if !f.store.has(key) {
			return false
		}
	}
	return true
}

func publicSource(t *testing.T, f *fixture) (media.ConfirmedAsset, []byte) {
	t.Helper()
	res, err := f.m.PutPublic(t.Context(), owner, bytes.NewReader(pngBytes(t)))
	if err != nil {
		t.Fatal(err)
	}
	src, err := confirmInTx(f, owner, res.Token)
	if err != nil {
		t.Fatal(err)
	}
	rc, err := f.store.Get(t.Context(), src.ObjectKey)
	if err != nil {
		t.Fatal(err)
	}
	return src, readAll(t, rc)
}

func requestCopy(t *testing.T, f *fixture, sourceID ids.AssetID) ids.AssetID {
	t.Helper()
	var copyID ids.AssetID
	err := f.d.InTx(t.Context(), func(ctx context.Context) error {
		var err error
		copyID, err = f.m.CopyToSecure(ctx, owner, sourceID)
		return err
	})
	if err != nil {
		t.Fatalf("CopyToSecure：%v", err)
	}
	return copyID
}

func TestCopyToSecureProducesIndependentSecureCopy(t *testing.T) {
	f := setup(t)
	src, want := publicSource(t, f)
	copyID := requestCopy(t, f, src.ID)
	if _, _, err := f.m.ReadSecure(t.Context(), copyID); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("複製完成前讀副本 = %v，預期 NotFound", err)
	}
	if got, err := f.m.CopyStatus(t.Context(), copyID); err != nil || got != media.CopyPending {
		t.Fatalf("複製前 CopyStatus = %q, %v，預期 PENDING", got, err)
	}
	if n, err := f.m.ProcessCopies(t.Context()); err != nil || n != 1 {
		t.Fatalf("ProcessCopies = %d, %v", n, err)
	}
	if got, err := f.m.CopyStatus(t.Context(), copyID); err != nil || got != media.CopyCompleted {
		t.Fatalf("複製後 CopyStatus = %q, %v，預期 COMPLETED", got, err)
	}
	rc, ct, err := f.m.ReadSecure(t.Context(), copyID)
	if err != nil {
		t.Fatalf("ReadSecure 副本：%v", err)
	}
	if got := readAll(t, rc); !bytes.Equal(got, want) || ct != src.ContentType {
		t.Fatalf("副本內容或型別與來源不同：%d 位元組、型別 %s", len(got), ct)
	}
	if physicalAssetState(t, f, copyID) != "STAGED" || assetState(t, f, copyID) != "ACTIVE" {
		t.Fatalf("副本狀態 = %s／%s", physicalAssetState(t, f, copyID), assetState(t, f, copyID))
	}
	var visibility string
	if err := f.d.Pool().QueryRow(t.Context(), `SELECT visibility FROM media.assets WHERE id = $1`, copyID).Scan(&visibility); err != nil || visibility != "SECURE" {
		t.Fatalf("副本可見性 = %q，err=%v", visibility, err)
	}
	if err := markDeletedInTx(f, src.ID); err != nil {
		t.Fatal(err)
	}
	deleteAll(t, f)
	if f.store.has(src.ObjectKey) {
		t.Fatal("來源原圖照一般流程刪除，物件不該還在")
	}
	rc, _, err = f.m.ReadSecure(t.Context(), copyID)
	if err != nil {
		t.Fatalf("原圖刪除後讀副本：%v", err)
	}
	if got := readAll(t, rc); !bytes.Equal(got, want) {
		t.Fatal("原圖刪除後副本內容改變")
	}
	if calls := f.store.callsInTx(); len(calls) != 0 {
		t.Fatalf("這些儲存呼叫的 ctx 帶著 transaction：%v", calls)
	}
}

func TestCopyToSecurePendingRequestDefersSourceDeletion(t *testing.T) {
	f := setup(t)
	src, _ := publicSource(t, f)
	copyID := requestCopy(t, f, src.ID)
	if err := markDeletedInTx(f, src.ID); err != nil {
		t.Fatal(err)
	}
	if n, err := f.m.ApplyDeletions(t.Context()); err != nil || n != 0 {
		t.Fatalf("複製請求待處理時 ApplyDeletions = %d, %v，預期保留原圖", n, err)
	}
	if got := physicalAssetState(t, f, src.ID); got != "STAGED" || !f.store.has(src.ObjectKey) {
		t.Fatalf("複製完成前原圖狀態 = %s、物件在 = %v，預期 STAGED 且物件在", got, f.store.has(src.ObjectKey))
	}
	if requestApplied(t, f, src.ID) {
		t.Fatal("複製完成前不應套用來源刪除請求")
	}
	if n, err := f.m.ProcessCopies(t.Context()); err != nil || n != 1 {
		t.Fatalf("ProcessCopies = %d, %v", n, err)
	}
	deleteAll(t, f)
	if got := physicalAssetState(t, f, src.ID); got != "DELETED" || f.store.has(src.ObjectKey) {
		t.Fatalf("複製完成後原圖狀態 = %s、物件在 = %v，預期 DELETED 且物件已刪", got, f.store.has(src.ObjectKey))
	}
	if _, _, err := f.m.ReadSecure(t.Context(), copyID); err != nil {
		t.Fatalf("副本讀不到：%v", err)
	}
}

func TestCopyToSecureAbandonsTheRequestWhenTheOriginalIsGone(t *testing.T) {
	f := setup(t)
	src, _ := publicSource(t, f)
	copyID := requestCopy(t, f, src.ID)
	if err := f.store.Delete(t.Context(), src.ObjectKey); err != nil {
		t.Fatalf("測試前置刪除原圖物件：%v", err)
	}
	if n, err := f.m.ProcessCopies(t.Context()); err != nil || n != 1 {
		t.Fatalf("ProcessCopies = %d, %v", n, err)
	}
	if _, _, err := f.m.ReadSecure(t.Context(), copyID); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("放棄的副本讀取 = %v，預期 NotFound", err)
	}
	if n := count(t, f, `SELECT count(*) FROM media.asset_copy_requests WHERE asset_id = $1 AND failed_at IS NOT NULL`, copyID); n != 1 {
		t.Fatal("複製請求要標為失敗")
	}
	if got, err := f.m.CopyStatus(t.Context(), copyID); err != nil || got != media.CopyFailed {
		t.Fatalf("放棄後 CopyStatus = %q, %v，預期 FAILED", got, err)
	}
	if n := count(t, f, `SELECT count(*) FROM media.asset_deletion_requests WHERE asset_id = $1`, copyID); n != 1 {
		t.Fatalf("放棄的副本資產沒有被請求刪除，刪除請求 %d 筆", n)
	}
	if got := assetState(t, f, copyID); got == "ACTIVE" {
		t.Fatalf("放棄的副本資產仍是 %s", got)
	}
	deleteAll(t, f)
	if got := physicalAssetState(t, f, copyID); got != "DELETED" {
		t.Fatalf("放棄的副本資產走完刪除流程後 = %s，預期 DELETED", got)
	}
}

func TestCopyStatusOfUnknownCopyIsAssetNotFound(t *testing.T) {
	f := setup(t)
	if _, err := f.m.CopyStatus(t.Context(), ids.New[ids.AssetID](uuid.New)); !errors.Is(err, media.ErrAssetNotFound) {
		t.Fatalf("不存在的副本 CopyStatus = %v，預期 ErrAssetNotFound", err)
	}
}

func TestProcessCopiesReachesALaterRequestPastAFailingHead(t *testing.T) {
	f := setup(t)
	src, _ := publicSource(t, f)
	now := f.clock.Now()
	if _, err := f.d.Pool().Exec(t.Context(), `WITH a AS (
			INSERT INTO media.assets (id, visibility, object_key, content_type, size_bytes, state, kek_id, wrapped_dek, chunk_count, created_at, updated_at)
			SELECT gen_random_uuid(), 'SECURE', 'secure/crafted-' || g || '/', 'application/pdf', $1, 'STAGED', 'no-such-kek', '\x01'::bytea, 1, $2, $2
			FROM generate_series(1, 100) AS g RETURNING id)
		INSERT INTO media.asset_copy_requests (asset_id, source_asset_id, requested_at) SELECT id, $3, $2 - interval '1 hour' FROM a`,
		src.SizeBytes, now, src.ID); err != nil {
		t.Fatal(err)
	}
	copyID := requestCopy(t, f, src.ID)
	n, err := f.m.ProcessCopies(t.Context())
	if n != 1 || err == nil {
		t.Fatalf("ProcessCopies = %d, %v，預期完成排在後面的 1 筆並回報前面失敗的錯誤", n, err)
	}
	if got, err := f.m.CopyStatus(t.Context(), copyID); err != nil || got != media.CopyCompleted {
		t.Fatalf("排在後面的請求 CopyStatus = %q, %v，預期 COMPLETED", got, err)
	}
}

func TestReclaimSkipsReferencedSecureCopyChunks(t *testing.T) {
	f := setup(t)
	src, _ := publicSource(t, f)
	copyID := requestCopy(t, f, src.ID)
	if n, err := f.m.ProcessCopies(t.Context()); err != nil || n != 1 {
		t.Fatalf("ProcessCopies = %d, %v", n, err)
	}
	keys := chunkKeys(t, f, copyID)
	if len(keys) == 0 || !hasAll(f, keys) {
		t.Fatal("測試前提：副本的段物件要在")
	}
	if n := count(t, f, `SELECT count(*) FROM media.upload_claims WHERE asset_id = $1 AND kind = 'CONFIRMED'`, copyID); n != 1 {
		t.Fatalf("SECURE 副本必須已有 CONFIRMED 認領，實際為 %d", n)
	}
	if _, err := f.d.Pool().Exec(t.Context(), `INSERT INTO media.orphan_objects (object_key, recorded_at) VALUES ($1, $2)`, keys[0], f.clock.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.DeleteAssets(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !hasAll(f, keys) {
		t.Fatal("已被 secure_chunks 引用的物件被待刪清單刪掉了")
	}
	if n := count(t, f, `SELECT count(*) FROM media.orphan_objects`); n != 0 {
		t.Fatalf("被引用的物件的待刪記錄要移除，還有 %d 筆", n)
	}
	if _, _, err := f.m.ReadSecure(t.Context(), copyID); err != nil {
		t.Fatalf("副本讀不到：%v", err)
	}
}

func TestCopyToSecureRefusesNonPublicOrUnconfirmedSources(t *testing.T) {
	f := setup(t)
	secureResult := uploadSecure(t, f, owner, pngBytes(t))
	secureAsset := confirmSecure(t, f, owner, secureResult.Token)
	res := ready(t, f, owner)
	_, _, unconfirmed := uploadKeys(t, f, res.ID)
	for name, id := range map[string]ids.AssetID{"機敏": secureAsset.ID, "未確認": *unconfirmed, "不存在": ids.New[ids.AssetID](uuid.New)} {
		err := f.d.InTx(t.Context(), func(ctx context.Context) error {
			_, err := f.m.CopyToSecure(ctx, owner, id)
			return err
		})
		if apperr.KindOf(err) != apperr.KindNotFound {
			t.Fatalf("%s來源 = %v，預期 NotFound", name, err)
		}
	}
	if n := count(t, f, `SELECT count(*) FROM media.asset_copy_requests`); n != 0 {
		t.Fatalf("被拒的請求留下 %d 筆複製請求", n)
	}
}

func TestCopyToSecureAbandonsWhenTheCopyIsDeletedMidCopy(t *testing.T) {
	f := setup(t)
	src, _ := publicSource(t, f)
	var copyID ids.AssetID
	err := f.d.InTx(t.Context(), func(ctx context.Context) error {
		var err error
		copyID, err = f.m.CopyToSecure(ctx, owner, src.ID)
		return err
	})
	if err != nil {
		t.Fatalf("CopyToSecure：%v", err)
	}
	prefix := storage.SecurePrefix(copyID)
	var once sync.Once
	f.store.setAfterPut(func(key string) {
		if !strings.HasPrefix(key, prefix) {
			return
		}
		once.Do(func() {
			if err := markDeletedInTx(f, copyID); err != nil {
				t.Error(err)
			}
			deleteAll(t, f)
		})
	})
	if _, err := f.m.ProcessCopies(t.Context()); err != nil {
		t.Fatalf("ProcessCopies：%v", err)
	}
	if got := physicalAssetState(t, f, copyID); got != "DELETED" {
		t.Fatalf("複製中被刪除的副本狀態 = %s，預期 DELETED", got)
	}
	if n := count(t, f, `SELECT count(*) FROM media.secure_chunks WHERE asset_id = $1`, copyID); n != 0 {
		t.Fatalf("已刪除的副本被記了 %d 段", n)
	}
	keys, err := f.store.List(t.Context(), prefix)
	if err != nil || len(keys) != 0 {
		t.Fatalf("放棄後副本前綴下還有物件 %v，err=%v", keys, err)
	}
	if n := count(t, f, `SELECT count(*) FROM media.asset_copy_requests WHERE asset_id = $1 AND failed_at IS NOT NULL AND completed_at IS NULL`, copyID); n != 1 {
		t.Fatal("複製請求要標為失敗")
	}
}

func TestCopyToSecureAbandonRecordsObjectsItCouldNotDeleteAndGCRetries(t *testing.T) {
	f := setup(t)
	src, _ := publicSource(t, f)
	var copyID ids.AssetID
	err := f.d.InTx(t.Context(), func(ctx context.Context) error {
		var err error
		copyID, err = f.m.CopyToSecure(ctx, owner, src.ID)
		return err
	})
	if err != nil {
		t.Fatalf("CopyToSecure：%v", err)
	}
	prefix := storage.SecurePrefix(copyID)
	var once sync.Once
	var leaked string
	f.store.setAfterPut(func(key string) {
		if !strings.HasPrefix(key, prefix) {
			return
		}
		once.Do(func() {
			if err := markDeletedInTx(f, copyID); err != nil {
				t.Error(err)
			}
			deleteAll(t, f)
			leaked = key
			if err := f.store.Fake.Put(t.Context(), storage.PutInput{Key: key, Body: bytes.NewReader([]byte("late")), Size: 4, ContentType: "application/octet-stream"}); err != nil {
				t.Error(err)
			}
			f.store.setDeleteFailure(key, errors.New("object store down"))
		})
	})
	if _, err := f.m.ProcessCopies(t.Context()); err != nil {
		t.Fatalf("ProcessCopies：%v", err)
	}
	if got := physicalAssetState(t, f, copyID); got != "DELETED" {
		t.Fatalf("副本狀態 = %s，預期 DELETED", got)
	}
	if !f.store.has(leaked) {
		t.Fatal("測試前提：刪除失敗後物件應還在")
	}
	if n := count(t, f, `SELECT count(*) FROM media.orphan_objects WHERE object_key = $1`, leaked); n != 1 {
		t.Fatalf("刪不掉的物件要記入待刪清單，有 %d 筆", n)
	}
	f.store.setDeleteFailure(leaked, nil)
	if _, err := f.m.DeleteAssets(t.Context()); err != nil {
		t.Fatalf("DeleteAssets：%v", err)
	}
	if f.store.has(leaked) {
		t.Fatal("回收 job 要刪掉待刪清單裡的物件")
	}
	if n := count(t, f, `SELECT count(*) FROM media.orphan_objects`); n != 0 {
		t.Fatalf("刪除成功後待刪清單還有 %d 筆", n)
	}
}

func TestReclaimSkipsExpiredConfirmedSecureCopyUpload(t *testing.T) {
	f := setup(t)
	src, _ := publicSource(t, f)
	copyID := requestCopy(t, f, src.ID)
	if n, err := f.m.ProcessCopies(t.Context()); err != nil || n != 1 {
		t.Fatalf("ProcessCopies = %d, %v", n, err)
	}
	if n := count(t, f, `SELECT count(*) FROM media.upload_claims WHERE asset_id = $1 AND kind = 'CONFIRMED'`, copyID); n != 1 {
		t.Fatalf("SECURE 副本需要 CONFIRMED claim，實際為 %d", n)
	}
	if got := count(t, f, `SELECT count(*) FROM media.assets WHERE id = $1 AND visibility = 'SECURE'`, copyID); got != 1 {
		t.Fatalf("副本 visibility = SECURE 的列數為 %d", got)
	}
	if got := count(t, f, `SELECT count(*) FROM media.staged_uploads WHERE asset_id = $1 AND state = 'CONFIRMED'`, copyID); got != 1 {
		t.Fatalf("SECURE 副本 upload state = CONFIRMED 的列數為 %d", got)
	}
	if _, err := f.d.Pool().Exec(t.Context(), `UPDATE media.staged_uploads SET expires_at = $2 WHERE asset_id = $1`, copyID, f.clock.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	now := f.clock.Now()
	candidates, err := store.New(f.d.Pool()).ListReclaimableUploads(t.Context(), store.ListReclaimableUploadsParams{
		Now: now, UploadedBefore: now.Add(-media.StuckUploadGrace), MaxRows: 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, candidate := range candidates {
		if candidate.ID == uploadIDForAsset(t, f, copyID) {
			t.Fatal("過期的 SECURE 副本 upload 不得列入 GC 認領")
		}
	}
	result, err := f.m.CollectGarbage(t.Context())
	if err != nil || result.Claimed != 0 || result.Deleted != 0 {
		t.Fatalf("GC 對過期 SECURE 副本 = %+v, %v，預期不認領、不刪除", result, err)
	}
	if got := physicalAssetState(t, f, copyID); got != "STAGED" || assetState(t, f, copyID) != "ACTIVE" {
		t.Fatalf("GC 後 SECURE 副本狀態 = %s／%s，預期保留", got, assetState(t, f, copyID))
	}
	if _, _, err := f.m.ReadSecure(t.Context(), copyID); err != nil {
		t.Fatalf("GC 後 SECURE 副本讀不到：%v", err)
	}
}

func uploadIDForAsset(t *testing.T, f *fixture, assetID ids.AssetID) ids.UploadID {
	t.Helper()
	var id ids.UploadID
	if err := f.d.Pool().QueryRow(t.Context(), `SELECT id FROM media.staged_uploads WHERE asset_id = $1`, assetID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
