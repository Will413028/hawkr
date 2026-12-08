# social/internal/evidence

貼文、留言與討論區留言（POST、COMMENT、FORUM_ENTRY）的證據快照 `evidence_snapshots`；設計與法源在 `backend/docs/plans/2026-11-24-b4-catalog/b4-5f1-retention.md`。

## 不變量

- 快照依 `capture_id`、種類、對象與內容雜湊唯一；owner transaction 凍結內容，讀取以 snapshot ID 為鍵。
- social 以案件 ID 作 `capture_id`，並在凍結貼文、留言或討論區留言的同一 transaction 建 snapshot 與首個 `REPORT_CASE` preservation hold；措施引用再加 `MEASURE` hold。
- `internal/platform/preservation` 管理 holder 期限。結案與撤銷只更新各自 holder；seller 退場更新自己的 active measure holds，不縮短 `REPORT_CASE` hold。
- social snapshot 擁有自己的 SECURE copy；cleanup 依 preservation registry 判斷是否可清，並在同一 transaction 刪 snapshot、呼叫 `MarkDeleted`。建立滿 `UnheldGrace`（1 小時）才進清理：重刊篩選先凍結快照、另一個 transaction 才由 seller 開待審掛保全，中間的快照沒有 holder。守門：`TestUnheldScreenSnapshotSurvivesCleanupUntilGraceEnds`。
- 作者或店家 purge 跳過 active-held 快照。`OnStoreRetired` 仍排 social 內容 purge job，和 evidence hold lifecycle 分開；每日 sweep 為 backstop。
- 守門：`TestSocialTakedownSnapshotWrittenByOwnerInMeasureTransaction`、`TestSocialSnapshotSurvivesAuthorEdit`、`TestOwnerPurgeSkipsHeldSnapshot`、`TestCleanupDeletesOnlySnapshotsWithoutActivePreservationHolds`。
