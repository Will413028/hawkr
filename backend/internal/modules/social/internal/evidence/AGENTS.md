# social/internal/evidence

貼文、留言與討論區留言（POST、COMMENT、FORUM_ENTRY）的證據快照 `evidence_snapshots`；設計與法源在 `backend/docs/plans/2026-11-24-b4-catalog/b4-5f1-retention.md`。

## 不變量

- 快照依 `capture_id`、種類、對象與內容雜湊唯一；owner transaction 凍結內容，讀取以 snapshot ID 為鍵。
- 建快照與第一個 `REPORT_CASE` hold 同 transaction 提交；同案件重報同版本重用快照。案件措施另加 `MEASURE` hold；直接措施以 measure ID 作 `capture_id`。
- `internal/platform/preservation` 管理 holder 期限。結案與撤銷只更新各自 holder；seller 退場更新自己的 active measure holds，不縮短 `REPORT_CASE` hold。
- 快照圖片副本複製後即有一個 indefinite media hold；只有 cleanup 在刪除快照的 transaction 內 `ReleaseHold` 並 `MarkDeleted`。Cleanup 無 grace，所有 hold 到期或釋放後即可用 `FOR UPDATE SKIP LOCKED` 刪除。
- 作者或店家 purge 跳過 active-held 快照。`OnStoreRetired` 仍排 social 內容 purge job，和 evidence hold lifecycle 分開；每日 sweep 為 backstop。
- 守門：`TestSocialTakedownSnapshotWrittenByOwnerInMeasureTransaction`、`TestSocialSnapshotSurvivesAuthorEdit`、`TestOwnerPurgeSkipsHeldSnapshot`、`TestCleanupDeletesOnlyUnheldSnapshotsAndReleasesMedia`。
