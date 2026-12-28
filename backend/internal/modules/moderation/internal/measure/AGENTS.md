# moderation/internal/measure

措施（處分）的建立與版本。規格：`backend/docs/modules/moderation/measures.md`、`backend/docs/modules/moderation/internals.md`。

## 不變量

- 措施版本只經 `InsertMeasure`／`AdvanceMeasureRevision`。守門：無。規格：§5。
- 本套件只處理店家主體：依帳號、措施 id 或措施種類讀寫的查詢都排除 `store_id IS NULL`。措施、版本、認定與申覆的新列經 `internal/ledger` 寫，它不判斷主體。守門：`TestBuyerSubjectRowsAreInvisibleToStoreMeasures`。
- 後台寫入方法（帶 `Action`）在同一個 transaction 最後寫 `adminaudit`；`CreateInTx` 由呼叫方記。守門：`TestAdminMeasureWritesLeaveOneAuditRecordEach`。
- 內容比對待審（`moderation.match_reviews`、`review_content_match(at)`）：逾期但仍 OPEN 仍出現在待辦且阻擋再次評估，唯一例外是沒掛措施的待審遇到高信心命中時作廢改開新的。撤銷／申覆接受自動 VOID 相關 OPEN 項目；撤銷中間內容下架（含申覆成立與待審放行）時，若命中其條目的衍生措施 Y 與來源根措施仍生效，重開 Y 的 CONFIRMED 項目並在同一次 `Release` 帶重開的 `ReviewOpening`，擁有者掛回證據保全。跨帳號操作依帳號 ID 升序鎖店家（含將被作廢的待審所屬帳號），措施與 review 列在內容之後才鎖；`Calendar`、`ContentMatch` 由呼叫端注入，`ResolveMatchReview` 同交易寫入 `Audit`。守門：`match_review_integration_test.go`、reviewqueue `TestContentMatchReviewsIncludeOverdueRowsAndExcludeClosedRows`。
- 直接措施在 owner transaction 建立證據快照與 `MEASURE` preservation hold；案件措施沿用案件 snapshot ID 並另加 hold。撤銷將 hold 設為撤銷時間加適用保存期；`StoreRetired` 將該店 active measures 的 hold 設為退場時間加 `STORE_CLOSURE`，不更新 `REPORT_CASE` holds。來函的保留經 `internal/retain`、措施與申覆的在本套件，都在交易最後寫。規格：`backend/docs/modules/moderation/internals.md`。
- 不帶案件的管理員直接處分店家（內容下架除外）在寫認定之前鎖該店進行中的 `STORE` 案件，寫 `LINKED`、版本加一（`TestADirectStoreMeasureLinksOnlyTheStoreCase`、`TestDecidingAStoreCaseConcurrentWithADirectMeasure`）。
- 帶案件的內容下架依 `TargetKind.TakedownOutsideDecision`（與 `Decide` 同一套）拒絕商品與店家案件，先於任何寫入；只有要拒絕時才鎖案件列，放行的下架要先鎖內容列（`TestProductAndStoreCasesRefuseATakedownMeasureButTakeStoreLevelOnes`）。
