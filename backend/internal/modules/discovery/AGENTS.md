# discovery 模組

## 職責

推薦賣家排行（`SuggestRecommendedSellers` 的後端）：排程重算每家合格店家的分數並存成快照，讀取時依分數取出、再即時檢查曝光資格。另管理首頁區塊版面（有序、最多 20 段）。行為規格的唯一來源是 `backend/docs/modules/discovery.md`。

## 擁有的資料

schema `discovery`（`db/schema.sql`）：`seller_scores`（一家合格店家一列）、`recompute_state`（每個排程工作一列）、`home_layout_state`（整份版面的單一版本）、`home_blocks`（最多 20 段、有序版面）。`collection_id` 是 catalog 集合 UUID，不建跨 schema FK。`store_id` 是 Java 期間的店家 ID，不建 FK。讀取模型：`seller_scores` 本身，由排程整批重建，不由事件維護。

## 發布的讀取介面

無。沒有 `pub_*`。Go 公開 API 有 `RecommendedSellers(ctx, limit)` 與 `HomeLayout(ctx)`；`HomeLayout` 只回依 position 排序的版面，商品由 HTTP 層組裝。見 `backend/docs/modules/discovery.md` §7。

## 模組內部結構

- 根套件只保留 `Module`、`New`、轉呼叫方法、port 與型別別名；port（`Orders`、`Products`、`Reviews`、`Stores`）由 discovery 定義，在 `internal/ranking/ports.go`，根套件 `ports.go` 轉出。
- `Collections` port 由 discovery 定義，在 `internal/home/ports.go`，只驗證集合存在，由 `internal/app/discovery.go` 注入。
- `internal/model` 是排行公式與共用型別（純函式，沒有 I/O）；`internal/ranking` 是排行重算、讀取與 River job；`internal/home` 是版面讀寫；`internal/store` 是 sqlc 的查詢套件。
- 依賴圖的唯一來源是 `internal/arch/modules.go` 的 `InternalDependencies`。依賴的模組只有 seller；order 的 legacy client 與 catalog、review 模組由 `internal/app/discovery.go` 注入，模組不 import `internal/legacy`、catalog 或 review。

## 不變量

- 快照整批取代，且只有開始時間晚於目前快照那次的重算能寫入。守門：`TestAnOlderRunFinishingLaterDoesNotOverwriteANewerSnapshot`。規格：`backend/docs/modules/discovery.md` §3。
- 任何上游失敗都不進入取代，上一份快照不變。守門：`TestUpstreamFailureKeepsThePreviousSnapshot`。規格：§6。
- 沒有靜默預設值：失敗的評價不會變成 0；上游給不合法的數值或沒被問的店家，整次重算失敗。守門：`TestFailedRatingIsNeverTurnedIntoZero`、`TestReviewReturningAnUnaskedStoreFailsTheRun`、`TestComputeRejectsBadUpstreamData`。規格：§6。
- 讀取是同一份快照，重算在分頁之間提交也不重複、不漏。守門：`TestReadSeesOneSnapshotEvenWhenARecomputeCommitsBetweenPages`。規格：§5。
- 曝光資格讀取時即時問 seller，停權立即生效；seller 失敗時讀取失敗。守門：`TestStoreSuspendedAfterTheRunIsFilteredAtReadTime`、`TestEligibilityErrorAtReadTimeFailsTheRead`。規格：§5。
- `limit` 必須是 1 到 50。守門：`TestLimitMustBeBetweenOneAndFifty`。規格：§5。
- 每個成分在 0 到 1，總分是有限值，DB 不寫死權重。守門：`TestSchemaChecksComponentsAndFiniteScoreButNotTheFormulaWeights`。規格：§4。
- 新店加分從第一次可公開曝光起算。守門：`TestNewnessCountsFromTheFirstExposableDay`。規格：§4。
- 沒有訂單與評價時順序由新店加分、`published_at DESC`、`store_id DESC` 決定，沒有補位路徑。守門：`TestZeroDataRanksByNewnessThenPublishedAt`、`TestEqualScoresOrderByPublishedAtThenStoreIDDescending`。規格：§4。
- 評價與資格各自分批呼叫（評價每批至多 100 家，資格每批至多 `seller.MaxBatchSize`）。守門：`TestRatingsAreFetchedInBatchesOfAtMostOneHundredAndEveryCandidateIsAskedOnce`、`TestEligibilityIsAskedInBatchesOfAtMostMaxBatchSize`。規格：§3。
- 重算排程每 15 分鐘、啟動即跑，逾時短於間隔。守門：`TestPeriodicConfiguration`。規格：§3。
- 首頁版面以 singleton 版本列做 etag；replace 只接受預期版本，版面、版本與一筆稽核（detail 只記版本與 `{kind, collection_id?}`）同一 transaction 提交。守門：`TestReplaceHomeLayoutChecksVersionAndRecordsOrderedAudit`、`TestTwentyBlockHomeLayoutAuditFits`。規格：§7。

## 不負責

- 店名、logo、粉絲數等推薦店家顯示欄位：`internal/httpapi/discovery` 用 seller 的 `StoreCards`、buyer 的 `SubscriberCounts` 組裝；卡片的評分取本模組回傳的快照值，不另查 review。
- Connect API 與 `max_results` 預設值（10，0 的語意）：傳輸層（`internal/httpapi/discovery` 的 `DefaultMaxResults`）。
- 「可公開曝光」的規則：seller 的 `ExposableStores`；「有公開商品」：catalog 的 `StoresWithPublicProducts(at)`；訂單統計的口徑：order 端。
- 商品集合內容與可見性：catalog 擁有；本模組只使用 catalog 公開讀取，不另行篩選。
- 首頁商品的組裝、各段失敗隔離與 `partial`：`internal/httpapi/discovery`（§7）。
- 新鮮度告警：單體對 River job 狀態的監控。

## 決策紀錄

從 seller-service 沿用的每個機制、當時的決定與理由，以及與 seller-service 的差異在同目錄的 `CARRYOVER.md`；改動或移除沿用的機制前，先讀那一列。相關 ADR：`docs/adr/2026-10-03-recommended-sellers-scoring.md`（資格、分數公式、定期重算與快照；文末修訂：評分由店家卡片提供）。
