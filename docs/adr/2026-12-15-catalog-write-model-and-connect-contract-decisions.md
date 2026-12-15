# catalog 的寫入規則與 Connect 契約：內容上限、狀態切換、庫存調整、批次下架、Postgres 擴充清單

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-11-25 至 2026-11-28；結案時補寫成文，整合 D21–D25、D29） |
| 領域 | catalog |
| 日期 | 2026-12-15 |
| 影響範圍 | `api/hawkr/catalog/v1alpha1`、`backend/internal/modules/catalog`、`backend/internal/httpapi/catalog`、`backend/cmd/uitext-gen`、`backend/internal/platform/migrate`、`backend/docs/modules/catalog.md` §3、§5、§6、§9、`docs/conventions/api-design-guidelines-connect.md` |
| 相關 | ADR `2026-11-24-catalog-from-scratch-design.md`（D4、D15、D16）、`2026-12-10-delegated-access-same-resource-service.md`、`2026-12-11-single-store-scoped-idempotency-layer.md`、`2026-09-25-optimistic-concurrency-etag.md`；原 B4 計畫 D21–D25、D29（計畫已刪除，經 `git show 73f1ed967:./backend/docs/plans/2026-11-24-b4-catalog.md` 查歷史） |

## 脈絡

catalog 的 Connect 契約與寫入規則在實作前要定下列題目；從零設計時每個沿用的機制都先問「從零會怎麼做」。

- 外部：無（未上線）。
- 繼承：API 規範要求 service 名表示呼叫身分、並發用 etag、寫入以 `request_id` 冪等；內容上限在 Go 常數與 DB CHECK 各有一份、client 另寫；仍成立的是前兩者，後者（五份漂移）不成立。
- 繼承：模組 `schema.sql` 與 migration 由 Atlas 生成；Atlas 的 dev DB 與 `platform/migrate` 都要載入模組依賴的 Postgres 擴充（catalog 搜尋的 `pg_trgm`，ADR `2026-11-24-catalog-from-scratch-design.md` D15）。

## 考慮過的方案

| 方案 | 代價 | 判定 |
|---|---|---|
| **內容上限（D21）** 基準：上限是契約的一部分，由單一來源生成到各端 | 要新增 proto option 與三端生成器 | 採用：上限寫成 `api/` 的自訂 option，`uitext-gen` 生成 Go、TS、Dart 常數，DB CHECK 保留並加 drift test |
| 上限用 protovalidate | 新依賴、推翻先前不採用的決定；Dart runtime 有無未查證 | 否決 |
| 上限由伺服器 RPC 回傳 | 多一支 RPC 與快取；未上線沒有「不發版調整」需求 | 否決 |
| 上限維持 Go 常數、client 各寫 | 四端加 DB 共五份漂移 | 否決 |
| **狀態切換（D22）** DRAFT、ACTIVE、ARCHIVED 任意互切，ACTIVE 期間每次寫入至少 1 張主圖 | 每次寫入檢查不變式 | 採用；`first_published_at` 只在首次上架寫入、不清除 |
| 切換維持現狀（限制互切） | 已上架想藏起來重編只能 ARCHIVED，語意混淆，也沒保護任何不變式 | 否決 |
| 只在切換時檢查主圖 | ACTIVE 商品編輯時移除全部主圖仍公開 | 否決 |
| **Connect 形狀（D24）** 基準：依呼叫身分分 service、整體取代加 etag、`request_id` 冪等、庫存調整與商品 etag 分開 | 見各題 | 採用，逐題如決策 |
| **擴充清單（D25）** 平台層維護清單，`platform/migrate` 在模組 migration 前 `CREATE EXTENSION IF NOT EXISTS`，Atlas dev DB 套同一份 | 平台多一份清單 | 採用；必要條件：有模組依賴擴充（pg_trgm） |
| 擴充與索引改手寫 migration | 要改「由 Atlas 生成」規則 6，索引脫離 Atlas | 否決 |
| 維持手動建立擴充 | 技術債 | 否決 |
| **批次下架（D29）** `BatchUnpublishStoreProducts` 為原子批次（AIP-233、AIP-235 預設） | 一項衝突整批拒絕 | 採用 |
| 部分成功 | 需在 delegation 自造逐項冪等 | 否決 |
| 前端逐筆呼叫 | 每筆一則通知、無法分組；單體不接續 client 的 traceparent | 否決 |

## 決策

- **內容上限（D21）**：上限掛在商品寫入請求的真實欄位（`ProductInput`、`DescriptionBlock` 等寫入訊息一開始就定義，不留只掛選項的佔位訊息）；描述改整份總字數 3000（段落、清單、表格文字合計），其餘照現值。
- **狀態切換（D22）**：見上表。
- **賣家調整庫存（D23）**：`AdjustStock` 以有號增減量寫 ADJUST 帳本，帶冪等鍵、不為負；之後的 `SetStock`（預期值比對）見 ADR `2026-12-13-inventory-page-operational-stock-conflict-reason.md`。
- **Connect 契約細節（D24，Q1–Q14，全部照業界基準）**：
  - 公開讀取不依觀看者；收藏、追蹤移到 buyer（模組邊界是自訂選擇，理由是依賴方向）；不開 catalog 的買家 service。
  - 更新是整體取代加 etag，etag 在請求（偏離 AIP-134 的自選擇，因讀寫型別不同），etag 只涵蓋內容，不含庫存與計數（Shopify 商品與庫存分屬兩個資源）。
  - `CreateProduct`、`AdjustStock` 的 `request_id` 必填（後由單一冪等元件取代，見 ADR `2026-12-11-single-store-scoped-idempotency-layer.md`）。
  - 低庫存門檻每商品選填、預設 5，以 SKU 判斷、售完另算、只算 ACTIVE，計數 RPC 用通用的 `CountMyProducts(filter)`（對照 WooCommerce 與 BigCommerce 的每商品門檻）。
  - 後台列表用游標分頁，`total_size` 選填且可為估計值；列表與搜尋分開兩支、共用篩選。
  - ARCHIVED 商品公開可讀、不可購買（供貨狀態後來改為三值，見 ADR `2026-12-09-public-product-availability-states.md`），DRAFT、已刪除、店家不可曝光回 404；公開不暴露賣家狀態 enum；公開與賣家用兩組訊息。賣家清單加伺服器 `query`。
- **Postgres 擴充（D25）**：模組的 `schema.sql` 與 migration 不寫 `CREATE EXTENSION`，由守門測試擋。
- **批次下架（D29）**：一個 `request_id`、一筆 `PRODUCT_BATCH_UNPUBLISH` 稽核列記錄本批商品清單、一則賣家通知；任一項版本衝突整批拒絕並在錯誤細節列出衝突商品；已下架項視為成功。

## 後果

- 接受：上限要跑生成器才能改；描述上限改成整份總字數，與逐區塊上限相比賣家看到的錯誤較籠統。
- 接受：批次下架在衝突時整批重試，不能只重試衝突項。
- 重新評估：有副作用把 DRAFT 當「從未曝光」（改看 `first_published_at`）；搜尋 p95 超標（ADR `2026-11-24-catalog-from-scratch-design.md` D15）；需要不經部署調整上限（改伺服器回傳）。
