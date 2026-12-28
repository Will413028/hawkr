# moderation/internal/repost

重刊比對的排程與處置：`moderation.screen_content`（儲存與回掃命中）與 `moderation.backfill_repost`（分頁回掃），商品與貼文共用，行為規格見模組規格 §9。

## 不變量

- 只訂閱內容變更事件，在發生端的交易內排 job，不鎖任何列。結案與撤銷後要不要重比由內容擁有者在解除快照保全的同一交易判斷，不延到 job：保全一解除快照就可能被清掉。守門：`TestReleasedReviewRescreensOnlyContentEditedWhileHidden`、`TestRevokedTakedownRescreensOnlyContentEditedWhileHidden`、`TestReleasedPostReviewIsRescreenedOnlyWhenTheContentChanged`。
- job 不設唯一鍵：它執行時才讀內容，任何內容鍵都可能把需要的 job 併進已讀到舊內容的 job。
- 命中後同一個交易：先 `seller.LockRepostParties`（鎖後回報來源處分是否仍有效，失效就不凍結），再由擁有者 `FreezeMatched` 以內容識別核對並凍結，最後 `seller.AssessRepostInTx`。放棄或 `AssessActionNone` 以哨兵錯誤整筆回滾，不留快照與 SECURE 副本列。守門：`TestProductEditedBetweenMatchAndFreezeIsLeftToItsOwnJob`、`TestPriceEditBetweenMatchAndFreezeStillOpensReview`、`TestRepostFromARevokedSourceLeavesNoSnapshotAndNoReview`、`TestRepostFromARevokedSourceNeverFreezesEvidence`、`TestProductionLifecycleEventsRespectLockOrder`。
- 內容識別是擁有者定義的不透明值，本套件不解讀、不比較。
