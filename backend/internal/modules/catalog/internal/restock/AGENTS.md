# catalog/internal/restock

補貨訂閱與通知（D26）：週期工作找出有訂閱而且可買的 SKU、寫進佇列表，週期 worker 重新確認後分批通知訂閱者；買家的訂閱、清單與清除。行為規格見 `backend/docs/modules/catalog.md` §7。

## 不變量

- 通知由現況推導：`Run` 每次先從訂閱找可買的 SKU 排入，庫存與狀態寫入不呼叫本套件；通知只在 worker 自己開的 transaction 發布。守門：`TestRestockIsNotifiedAfterStockReturnsByEveryPath`、`TestRestockIsNotifiedOnceTheProductIsVisibleAgain`。
- 可買只有 `ListSkuRestockStates` 一個定義（庫存大於 0 ∧ SKU 未刪 ∧ 商品 ACTIVE 且未刪、未下架、未扣住 ∧ 店家可曝光）；排入時與每批通知時各確認一次，不可買就不通知、訂閱保留。守門：`TestRestockRechecksPurchasabilityWhenItRuns`、`TestRestockSoldOutDuringFanOutKeepsTheRemainingSubscribers`。
- `restock_queue` 每個 SKU 最多一列，已在佇列的不重排。守門：`TestRestockQueuedRowKeepsItsDueTime`。
- 認領用 `FOR UPDATE SKIP LOCKED` 寫租約（`Lease`）與每批的 claim token，crash 後租約過了重新處理；政策（迴圈、租約、退避、次數）在 `platform/workqueue`，本套件只供 SQL 與設定。守門：`TestRestockClaimedRowIsReprocessedOnlyAfterTheLeaseExpires`。
- 失敗在同一列 `attempts` 加一、`due_at` 指數退避（`Backoff`）、記 `last_error`；到 `MaxAttempts` 設 `failed_at` 停手，滿 `FailedRetryAfter` 才重置。守門：`TestRestockNotifierFailureBacksOffAndStopsAtMaxAttempts`。
- 一批一個 transaction，刪訂閱列與發事件原子提交；沒有進展回錯誤。守門：`TestRestockNotificationBatchesCommitSeparatelyWithTheirEvents`、`TestRestockBatchWithoutProgressFails`、`TestRestockNotifiesEverySubscriberExactlyOncePerSKU`。
- 已關閉的買家不通知、清單回空、不能訂閱或取消。守門：`TestClosedBuyersAreNeitherNotifiedNorListedAndCannotSubscribe`。
- 訂閱不鎖 SKU；已刪 SKU 的列不顯示、不通知，由每日清掃分批刪除並略過依法保留的買家。守門：`TestASubscriptionThatRacesTheSKUDeleteIsHiddenAndSwept`（`internal/app`）、`TestDeletedSKUSubscriptionsAreHiddenAtOnceAndRemovedBySweepUnlessHeld`、`TestDeletedSKUSweepGoesPastABatchOfHeldSubscriptions`。
- 買家放行後清除訂閱，保留中不刪，補掃接住遺失的 job 與晚寫入的列。守門：`TestErasableBuyerSubscriptionsArePurgedUnlessHeld`、`TestBuyerPurgeSweepCatchesLostJobsAndRowsWrittenAfterClosing`、`TestReleasingADeletedBuyerPurgesTheirRestockSubscriptions`（`internal/app`）。
