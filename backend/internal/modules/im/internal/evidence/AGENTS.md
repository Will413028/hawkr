# im/internal/evidence

聊天訊息（CHAT_MESSAGE）的證據快照 `evidence_snapshots`；設計與法源在 `backend/docs/plans/2026-11-24-b4-catalog/b4-5f1-retention.md`。

## 不變量

- 快照依 `capture_id`、種類、對象與內容雜湊唯一；聊天訊息內容在 owner transaction 內凍結，讀取以 snapshot ID 為鍵。
- 建快照與第一個 `REPORT_CASE` hold 同 transaction 提交；同案件重報同版本重用快照。措施引用案件快照時另加 `MEASURE` hold；直接措施以 measure ID 作 `capture_id`。
- `internal/platform/preservation` 管理期限。案件結案與措施撤銷更新各自 holder 的期限；owner purge 跳過 active-held 快照，作者與店家清除也跳過它們。
- 快照圖片副本複製後即有一個 indefinite media hold；只有 cleanup 在刪除快照的 transaction 內 `ReleaseHold` 並 `MarkDeleted`。Cleanup 無 grace，所有 hold 到期或釋放後即可用 `FOR UPDATE SKIP LOCKED` 刪除。
- `OnStoreRetired` 仍排聊天抹除 job；抹除會略過 active-held 快照，週期 sweep 保底補排。
- 守門：`TestImTakedownSnapshotWrittenByOwnerInMeasureTransaction`。
