# catalog/internal/screen

重刊比對的 catalog 端（B4-5g1c-4b）：上架或改內容後非同步篩選、`OPEN` 待審的上架閘門，規格見模組規格 §6、§10。

## 不變量

- 轉 `ACTIVE` 與非草稿 `UpdateProduct` 改了標題或圖片集合時，在寫入的 transaction 內排 `catalog.screen_product`，寫入回滾 job 也不存在。守門：`TestActivationAndContentEditsEnqueueScreenInTheWrite`、`TestScreenJobIsEnqueuedOnlyWhenTheWriteCommits`。
- worker 在 transaction 外讀商品、比對，命中後在同一個 transaction 內先凍結被計分的內容、再呼叫 `seller.AssessRepostInTx` 並以 `EvidenceRef` 交出快照；凍結只做不鎖列的 INSERT（`catalog.evidence_snapshots`、media 副本列），不鎖 catalog 的列，鎖序檢查器不追蹤。守門：`TestProductionLifecycleEventsRespectLockOrder`、`TestScreenFreezesTheScoredContentEvenWhenEditedBeforeAssessment`。
- `AssessRepostInTx` 回 `AssessActionNone` 時整個 transaction 回滾（哨兵錯誤），不留快照與 SECURE 副本列；開待審時 `MatchReviewOpened` 訂閱者在同一 transaction 掛 `MATCH_REVIEW` hold，所以快照從提交起就有 holder，沒有 grace。守門：`TestScreenThatOpensNoReviewLeavesNoSnapshot`、`TestOpenedReviewHoldsItsSnapshotAgainstCleanup`。
- 結案與撤銷依事件帶的快照判斷內容是否變過，沒變不重篩。守門：`TestReleasedHighConfidenceReviewDoesNotRescreenUnchangedContent`、`TestReleasedReviewRescreensOnlyContentEditedWhileHidden`。
- 有 `OPEN` 待審時 `SetProductStatus(ACTIVE)`（含重送）回 `ErrMatchReviewPending`，不寫入、不排 job。守門：`TestOpenMatchReviewBlocksActivationWithoutWrites`。
- 待審快照凍結各圖 PDQ；確認待審從快照登記指紋，不讀現況商品。守門：`TestScreenLowConfidenceRepostOpensReviewWithFrozenPDQAndHidesProduct`、`TestConfirmingReviewRegistersFrozenPDQEvenAfterImageChangeOrDeletion`。
