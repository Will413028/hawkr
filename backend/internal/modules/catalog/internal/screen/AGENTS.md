# catalog/internal/screen

重刊比對的 catalog 端（B4-5g1c-4b）：上架或改內容後非同步篩選、`OPEN` 待審的上架閘門，規格見模組規格 §6、§10。

## 不變量

- 轉 `ACTIVE` 與非草稿 `UpdateProduct` 改了標題或圖片集合時，在寫入的 transaction 內排 `catalog.screen_product`，寫入回滾 job 也不存在。守門：`TestActivationAndContentEditsEnqueueScreenInTheWrite`、`TestScreenJobIsEnqueuedOnlyWhenTheWriteCommits`。
- worker 在 transaction 外讀商品、比對，命中後先在 catalog 自己的 transaction 凍結被計分的內容，再另開 transaction 呼叫 `seller.AssessRepostInTx` 並以 `EvidenceRef` 交出快照；不在呼叫 seller 前的同一 transaction 寫 catalog（鎖序）。守門：`TestProductionLifecycleEventsRespectLockOrder`、`TestScreenFreezesTheScoredContentEvenWhenEditedBeforeAssessment`。
- 未保全的快照在 `UnheldGrace` 後才被清理。守門：`TestUnheldScreenSnapshotSurvivesCleanupUntilGraceEnds`。
- 結案與撤銷依事件帶的快照判斷內容是否變過，沒變不重篩。守門：`TestReleasedHighConfidenceReviewDoesNotRescreenUnchangedContent`、`TestReleasedReviewRescreensOnlyContentEditedWhileHidden`。
- 有 `OPEN` 待審時 `SetProductStatus(ACTIVE)`（含重送）回 `ErrMatchReviewPending`，不寫入、不排 job。守門：`TestOpenMatchReviewBlocksActivationWithoutWrites`。
- 待審快照凍結各圖 PDQ；確認待審從快照登記指紋，不讀現況商品。守門：`TestScreenLowConfidenceRepostOpensReviewWithFrozenPDQAndHidesProduct`、`TestConfirmingReviewRegistersFrozenPDQEvenAfterImageChangeOrDeletion`。
