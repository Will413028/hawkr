# social/internal/screen

重刊比對的 social 端（B4-5g1c-4c）：發布或改內容後非同步篩選，規格見模組規格 §1「重刊比對」。

## 不變量

- 建立即發布、發布、到點的排程發布，以及已發布貼文改內文或圖片時，在寫入的 transaction 內排 `social.screen_post`；草稿與只改標籤不排。守門：`TestPublishingWritesEnqueueScreenInTheWrite`。
- worker 在 transaction 外讀貼文、比對，命中後先在 social 自己的 transaction 凍結被計分的內容，再另開 transaction 呼叫 `seller.AssessRepostInTx` 並以 `EvidenceRef` 交出快照。守門：`TestProductionLifecycleEventsRespectLockOrder`、`TestScreenLowConfidenceRepostOpensReviewWithFrozenPDQAndHidesPost`。
- 凍結前先查貼文已有 `OPEN` 待審或生效下架就略過，不留沒人會掛保全的快照；seller 端的判斷仍是權威。守門：`TestScreenDoesNotFreezeWhenReviewIsAlreadyOpen`、`TestScreenDoesNotFreezeWhenPostIsTakenDown`。
- 結案與撤銷的訂閱者不鎖貼文，只排帶快照（`Args.Since`）的 job；worker 比對內文與圖和快照相同就不篩。守門：`TestScreenJobSinceSnapshotSkipsUnchangedPost`、`TestReleasedReviewRescreensOnlyPostsEditedWhileHidden`、`TestRevokedTakedownEnqueuesScreenSinceItsSnapshot`。
- 有 `OPEN` 待審時發布（含重送）與排程回 `CONTENT_MATCH_REVIEW_PENDING`，不寫入、不排 job。擋的是明確的呼叫；待審開立前就建好的排程到點照常發布，可見性由公開閘門擋（決定第 9 條 1A：狀態只表達意圖）。守門：`TestOpenMatchReviewBlocksPublishAndScheduleWithoutWrites`。
- 確認待審從凍結快照登記指紋，不讀現況貼文。守門：`TestConfirmingReviewRegistersFrozenPDQEvenAfterImageChangeOrDeletion`。
