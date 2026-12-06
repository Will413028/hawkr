# seller/internal/measure

措施（處分）的建立與版本。規格：`backend/docs/modules/seller/measures.md`、`backend/docs/modules/seller/internals.md`。

## 不變量

- 措施版本只經 `InsertMeasure`／`AdvanceMeasureRevision`。守門：無。規格：§5。
- 直接措施在 owner transaction 建立證據快照與 `MEASURE` preservation hold；案件措施沿用案件 snapshot ID 並另加 hold。撤銷將 hold 設為撤銷時間加適用保存期；`StoreRetired` 將該店 active measures 的 hold 設為退場時間加 `STORE_CLOSURE`，不更新 `REPORT_CASE` holds。規格：§18。
