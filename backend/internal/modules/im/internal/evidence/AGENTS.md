# im/internal/evidence

聊天訊息（CHAT_MESSAGE）的證據快照 `evidence_snapshots`；決策與法源見 ADR `docs/adr/2026-12-14-evidence-snapshots-owner-module-and-preservation-registry.md`，保存期限表在 `backend/internal/platform/retention`。

## 不變量

- 快照依 `capture_id`、種類、對象與內容雜湊唯一；聊天訊息內容在 owner transaction 內凍結，讀取以 snapshot ID 為鍵。
- 聊天檢舉以案件 ID 作 `capture_id`；im 在同 transaction 建快照與首個 `REPORT_CASE` preservation hold。同案重報同版本共用 snapshot；措施引用時再加 `MEASURE` hold。
- `internal/platform/preservation` 管理期限。案件結案與措施撤銷更新各自 holder 的期限；owner purge 跳過 active-held 快照，作者與店家清除也跳過它們。
- im snapshot 擁有自己的 SECURE copy；cleanup 依 preservation registry 判斷是否可清，並在同一 transaction 刪 snapshot、呼叫 `MarkDeleted`；清理政策在 `internal/platform/evidence`，這裡只給 claim 與刪列的 SQL。不設 grace。
- `OnStoreRetired` 仍排聊天抹除 job；抹除會略過 active-held 快照，週期 sweep 保底補排。
- 守門：`TestImTakedownSnapshotWrittenByOwnerInMeasureTransaction`。
