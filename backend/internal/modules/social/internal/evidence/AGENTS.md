# social/internal/evidence

貼文、留言與討論區留言（POST、COMMENT、FORUM_ENTRY）的證據快照 `evidence_snapshots`；設計與法源在 `backend/docs/plans/2026-11-24-b4-catalog/b4-5f1-retention.md`。

## 不變量

- 快照在措施當下（`OnMeasureCreated`，seller transaction 內）或檢舉當下（`FreezeEvidence`，呼叫方的 transaction）凍結，必須在 transaction 內（沒有 transaction 就失敗）。
- 內容寫入後不改；只有 `retain_until` 會設定：措施生效中是 NULL（保全中），撤銷時取現有值與申覆期（`platform/retention`）的較晚者。
- 帶 moderation 案件快照參照的對象（`MeasureCreated.CaseSnapshots`）不在措施當下凍結；這個過渡路徑在 B4-5f2 刪除。
- 每日 `cleanup_evidence_snapshots` 刪保存期限已過者；作者或店家清除只刪保全已過的快照，保全中的不動。
- 守門：`TestSocialTakedownSnapshotWrittenByOwnerInMeasureTransaction`、`TestSocialSnapshotSurvivesAuthorEdit`、`TestOwnerPurgeSkipsHeldSnapshot`、`TestRetentionUsesLatestApplicableReason`。
