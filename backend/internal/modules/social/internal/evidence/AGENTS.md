# social/internal/evidence

貼文、留言與討論區留言（POST、COMMENT、FORUM_ENTRY）的證據快照 `evidence_snapshots`；決策與法源見 ADR `docs/adr/2026-12-14-evidence-snapshots-owner-module-and-preservation-registry.md`，保存期限表在 `backend/internal/platform/retention`。

## 不變量

- 快照依 `capture_id`、種類、對象與內容雜湊唯一；owner transaction 凍結內容，讀取以 snapshot ID 為鍵。
- social 以案件 ID 作 `capture_id`，並在凍結貼文、留言或討論區留言的同一 transaction 建 snapshot 與首個 `REPORT_CASE` preservation hold；措施引用再加 `MEASURE` hold。
- `internal/platform/preservation` 管理 holder 期限。結案與撤銷只更新各自 holder；seller 退場更新自己的 active measure holds，不縮短 `REPORT_CASE` hold。
- social snapshot 擁有自己的 SECURE copy；cleanup 依 preservation registry 判斷是否可清，並在同一 transaction 刪 snapshot、呼叫 `MarkDeleted`；認領、略過有 hold 的、`MarkDeleted`、刪列與 River job 的政策在 `internal/platform/evidence`，這裡只給 claim 與刪列的 SQL。不設 grace：重刊比對的快照與待審、`MATCH_REVIEW` hold 在同一 transaction 一起提交，不開待審就整筆回滾。守門：`internal/app` 的 `TestRepostFromARevokedSourceLeavesNoSnapshotAndNoReview`、`TestOpenedReviewHoldsItsSnapshotAgainstCleanup`。
- 作者或店家 purge 跳過 active-held 快照。`OnStoreRetired` 仍排 social 內容 purge job，和 evidence hold lifecycle 分開；每日 sweep 為 backstop。
- 守門：`TestSocialTakedownSnapshotWrittenByOwnerInMeasureTransaction`、`TestSocialSnapshotSurvivesAuthorEdit`、`TestOwnerPurgeSkipsHeldSnapshot`、`TestCleanupDeletesOnlySnapshotsWithoutActivePreservationHolds`。
