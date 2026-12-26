# catalog/internal/restock

補貨訂閱與通知（D26）：偵測 SKU 由不可買變可買、寫進佇列表，週期 worker 重新確認後分批通知訂閱者；買家的訂閱、清單與清除。行為規格見 `backend/docs/modules/catalog.md` §7。

## 不變量

- 偵測與排入和庫存、狀態寫入同一個 transaction（`db.InTx` 加入呼叫方的）；通知只在 worker 內、由 worker 自己開的 transaction 發布。守門：`TestRestockIsEnqueuedInTheCallersTransaction`。
- 可買是庫存大於 0 ∧ SKU 未刪 ∧ 商品 ACTIVE 且未刪 ∧ 店家可曝光；排入時與 worker 執行時各確認一次，執行時不可買就刪列、不通知。店家恢復曝光不觸發（Will 決定不做）。守門：`TestRestockRechecksPurchasabilityWhenItRuns`。
- `restock_queue` 每個 SKU 最多一列：沒被認領就合併（保留較早的 `due_at` 與原本的 `seq`），被認領（`claimed_until` 非空）就把 `seq` 加一；worker 完成只在 `seq` 與 claim token 都沒變時才刪，否則重新排（`due_at` 設成現在加 `Delay`、`attempts` 保留）。守門：`TestRestockTransitionWhileTheRowIsClaimedIsNotLost`、`TestRestockTransitionsWithinTheWindowCoalesceIntoOneNotification`。
- 切成 ACTIVE 對商品每個沒刪除的 SKU 都排，不讀庫存：與另一個 SKU 的 0 到正庫存並行時雙方的 transaction 互相看不到對方。守門：`TestActivationEnqueuesEveryLiveSkuRegardlessOfStock`。
- 認領用 `FOR UPDATE SKIP LOCKED` 寫租約（`Lease`）與每批的 claim token，crash 後租約過了重新處理；政策（迴圈、租約、退避、次數）在 `platform/workqueue`，本套件只供 SQL 與設定。守門：`TestRestockClaimedRowIsReprocessedOnlyAfterTheLeaseExpires`。
- 失敗在同一列 `attempts` 加一、`due_at` 指數退避（`Backoff`）、記 `last_error`；到 `MaxAttempts` 設 `failed_at` 停手，之後的新請求重置它。守門：`TestRestockNotifierFailureBacksOffAndStopsAtMaxAttempts`。
- 一批一個 transaction，刪訂閱列與發事件原子提交；沒有進展回錯誤。守門：`TestRestockNotificationBatchesCommitSeparatelyWithTheirEvents`、`TestRestockBatchWithoutProgressFails`、`TestRestockNotifiesEverySubscriberExactlyOncePerSKU`。
- 已關閉的買家不通知、清單回空、不能訂閱或取消。守門：`TestClosedBuyersAreNeitherNotifiedNorListedAndCannotSubscribe`。
- 訂閱不鎖 SKU；已刪 SKU 的列不顯示、不通知，由每日清掃分批刪除並略過依法保留的買家。守門：`TestASubscriptionThatRacesTheSKUDeleteIsHiddenAndSwept`（`internal/app`）、`TestDeletedSKUSubscriptionsAreHiddenAtOnceAndRemovedBySweepUnlessHeld`、`TestDeletedSKUSweepGoesPastABatchOfHeldSubscriptions`。
- 買家放行後清除訂閱，保留中不刪，補掃接住遺失的 job 與晚寫入的列。守門：`TestErasableBuyerSubscriptionsArePurgedUnlessHeld`、`TestBuyerPurgeSweepCatchesLostJobsAndRowsWrittenAfterClosing`、`TestReleasingADeletedBuyerPurgesTheirRestockSubscriptions`（`internal/app`）。
