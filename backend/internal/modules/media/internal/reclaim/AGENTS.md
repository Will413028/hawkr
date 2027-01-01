# media/internal/reclaim

擁有者的刪除請求、套用 job、GC 與實體刪除（B1-D25）。

## 不變量

- `MarkDeleted` 只 INSERT `asset_deletion_requests`（只對有 `CONFIRMED` 認領的資產，冪等），不 Enqueue、不更新列；`ApplyDeletions`（River `media.apply_deletions`，`ApplyInterval`）才把資產標 `DELETING`，同一個 job 再做三段式實體刪除與 settle。物理 `DELETING` 的已確認資產一定有刪除請求。守門：`TestMarkDeleted_RequestsOnlyConfirmedAssetsAndEnqueuesNothing`、`TestOrphanDeletingInvariantHoldsAndTheCheckIsNotVacuous`、`TestApplyDeletionsIdempotent`。
- 未完成的 `asset_copy_requests` 會延後來源資產的刪除請求套用；複製完成或失敗後，下輪才可套用。這確保非同步複製仍可讀到來源，不建立媒體保全表或 API。待處理複製延後來源刪除的守門：media 模組根目錄 `../../copy_integration_test.go`。
- GC 與 Confirm 以 `upload_claims.upload_id` 的唯一鍵互斥；GC 每列一個 transaction 並 `SET LOCAL lock_timeout`（`GCLockTimeout`），撞上擁有者未提交的認領就跳過、下一輪再試，所以多 token 的擁有者 transaction 不會與 GC 死結或被拖住。守門：`TestConfirmFieldsAndGCNeverDeadlockOrStall`、`TestConfirmAndGC_ConcurrentOnlyOneSucceeds`。SECURE upload 不進 GC 的守門在 media 模組根目錄 `../../copy_integration_test.go`。
- `deleteUpload`、`deleteAsset` 直接依已提交的 `DELETING` 列在 transaction 外刪除物件；media 沒有 hold gate，也不在刪物件前鎖列重查。每一步仍冪等，物件刪除失敗時列維持 `DELETING` 以供下一輪重試。
- 認領列不刪：物理刪除完成的同一個 transaction 把 `CONFIRMED` 改成 `RECLAIMED`、刪掉請求列、已確認的暫存列轉 `DELETED`。認領列要一直佔著唯一鍵，否則語句開始得早、還看到 `READY` 的 Confirm 會在清理完成後再認領一次；守門：`TestLateConfirmCannotClaimAReclaimedUpload`。media 對 `assets`、`staged_uploads` 只做不改主鍵的 UPDATE，與擁有者 FK 檢查的 `FOR KEY SHARE` 相容。
- `orphan_objects`：複製中途放棄時，刪不掉的物件無資產生命週期可再清理；`deleteCopyObjects` 將物件記入遺留清單，`DeleteAssets` 先確認沒有 `secure_chunks` 引用再刪物件。已確認 SECURE copy 的段由 `secure_chunks` 引用，不得被遺留清單刪除。放棄複製的孤兒重試與 referenced SECURE chunk 保護測試在 media 模組根目錄 `../../copy_integration_test.go`。
