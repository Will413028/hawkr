# RFQ 成交訂單：訂單以來源區分、明細存快照，收件地址在詢價時確定

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will 2026-12-16）；收件地址快照、個資清除、「選地址的時機」與 QUOTE 小數數量由 `docs/adr/2026-12-23-rfq-general-goods-and-accept-through-checkout.md` 取代 |
| 領域 | fulfillment |
| 日期 | 2026-12-16 |
| 影響範圍 | 未來的 `backend/internal/modules/ordering`（`orders`、`order_items`、`CreateFromAcceptance`）；`backend/internal/modules/procurement`（詢價修訂、報價、接受報價、建單 worker 與 reconciler）；`api/` 的 procurement 契約；website 的詢價元件 |
| 相關 | 計畫 `git show 92354b7f5:./backend/docs/plans/2026-12-16-b8-ordering.md` 決定 D8；延伸 `docs/adr/2026-12-16-ordering-b8-checkout-lifecycle-decisions.md`（D1、D4、D6）；地址模型見 `docs/adr/2026-12-16-international-postal-address-model.md` |

## 脈絡

詢價（RFQ）成交的品項不在商品目錄：買家描述需求，賣家報價，數量是小數加單位（例如 12.5 公斤），賣家在報價時就承諾了數量。B8 讀碼（2026-12-16）確認：procurement 建單只送品名、金額與運費（`procurement/internal/provisioning/provisioning.go` 的 `Command`），Java order-service 把明細的 `sku_id` 存成 NULL（`OrderService.java:265`，`V17` 放寬 NOT NULL）。詢價單只有 `delivery_city`，所以 RFQ 訂單沒有收件地址，賣家也是在不知道確切目的地的情況下報運費。

約束：
- inherited，不再成立：Java 的 `order_items` 形狀、procurement 的 `Command` 與 tx 外的建單 worker。B8 取代整個 order-service，procurement 是我們的模組，系統未上線（AGENTS.md「上線前不受相容性約束」）。
- inherited，仍成立：D1 送出即扣庫存；D4 完成時累計銷量；D6 未出貨取消以工作日處理天數計（`internal/platform/bizcalendar`）；N6 售後為整單。
- external：catalog 沒有隱藏商品的概念，procurement 自己用 `ListPublicProducts` 搜商品；review 已把「訂單明細沒有商品」當合法狀態（`REVIEW_ITEM_HAS_NO_PRODUCT`）。

業界基準（作者記憶，未逐一查證）：commercetools 分 `LineItem`（指向商品型號、受庫存管理）與 `CustomLineItem`（只有名稱與金額）；Shopify 的明細 `variant_id` 可空，是否追蹤庫存是型號的屬性；SAP Ariba、Coupa 的詢價帶 ship-to，報價針對該目的地；詢價內容有實質變更時，既有報價作廢、要求重新報價。

## 考慮過的方案

| 題目 | 方案 | 代價 | 判定 |
|---|---|---|---|
| 明細模型 | **C 基準：明細一律存快照；訂單帶 `source_kind`（`CATALOG`／`QUOTE`），CHECK 決定 `sku_id`、`checkout_id`、`quote_acceptance_id` 誰必填** | 庫存與銷量的呼叫端只送 `CATALOG` 明細，篩選有型別依據 | ✓ |
| | A 建單時建專屬隱藏 SKU | catalog 的列表、搜尋、排行、補貨訂閱、低庫存計數、評價聚合、admin 都要排除；庫存須假造；RFQ 品項可能沒有分類 | ✗ |
| | B `sku_id` 可空 | null 分不出是 RFQ 還是資料壞了，新路徑忘記判斷就出錯 | ✗ |
| 收件地址 | **詢價時從地址簿選，詢價修訂存地址快照；建單沿用** | procurement schema、契約、website 表單與詢價 agent 的欄位都要改 | ✓ |
| | 接受報價時選，城市須等於 `delivery_city` | 價格定案後才換目的地，運費與交期不可信 | ✗ |
| | 先建單、付款時補 | 地址欄可空，出貨前多一條檢查 | ✗ |
| 改地址後的舊報價 | **詢價實質變更就產生新修訂，舊報價作廢；接受時報價依據的修訂必須是現行修訂** | 賣家要重新報價 | ✓ |
| | 舊報價仍可接受 | 貨寄到舊發布凍結的地址 | ✗ |
| QUOTE 單出貨期限 | **報價必填處理天數（工作日），付款後以 `bizcalendar` 算 `handling_due_at`** | 報價表單多一個必填欄 | ✓ |
| | 用 `promised_delivery_at` | 可空、語意是送達、不扣假日，接受在承諾前一刻就會立刻逾期取消 | ✗ |

## 決策

- `orders.source_kind` ∈ {`CATALOG`, `QUOTE`}。`QUOTE` 單必有 `quote_acceptance_id`（UNIQUE，冪等鍵）且無 `checkout_id`，`CATALOG` 相反；`CATALOG` 明細必有 `sku_id`，`QUOTE` 明細沒有。CHECK 在 DB 守。
- 明細存快照：品名、數量、單位、金額。`QUOTE` 明細的數量存報價原值（小數）加單位，金額存整筆貨款含稅，不套「單價×數量」。
- 扣庫存、還庫存（取消與付款逾時）與 `RecordSales` 只送 `CATALOG` 明細；SKU 銷量只計 `CATALOG`，店家營收計全部。
- `CreateFromAcceptance` 與接受報價在同一個 transaction（`backend/docs/modules/ordering.md` §8），取代 tx 外的建單 worker 與 reconciler；procurement 的 `ORDER_FAILED` 原因、`order_ref`、`order_job_id` 隨之退場。
- 收件地址：詢價修訂存地址快照（地址模型依上述地址 ADR），`orders` 的地址欄對兩種來源都必填。報價期間賣家只看得到國家、行政區與城市；完整地址與收件人在建單後才給得標賣家，測試守住。
- 詢價的實質變更（含地址）產生新修訂，舊報價標成已被取代；接受報價時，報價依據的修訂不是現行修訂就拒絕。
- `QUOTE` 單運費快照 = 報價的運費；出貨期限 = 付款時間 + 報價的處理天數（工作日），與 `CATALOG` 單同一條 D6 規則。
- 個資：詢價 agent 只看得到國家、行政區與城市；收件人、電話、地址明細不進 agent 可見的欄位。買家刪除帳號時，以及詢價結案未成交時，清除詢價修訂上的收件人與地址明細；成交後只留在訂單。

## 後果

- 取捨：選 C 不選 A，代價是庫存與銷量的呼叫端要依 `source_kind` 篩選；換來的是 catalog 不出現非商品資料。收件地址前移，代價是 procurement 已遷完的模組要再改一次。
- 已知限制：賣家只依粗粒度位置估運費，得標後沒有重新議價的路徑。
- 重新評估：出現多地點詢價（一份詢價送多個地點）時，改成每個送貨地點各一份報價；RFQ 成交須從賣家目錄庫存出貨時，改成報價時選定既有 SKU。

## Followup

- 計畫 `git show 92354b7f5:./backend/docs/plans/2026-12-16-b8-ordering.md` 的 procurement 子步驟：詢價地址、修訂作廢報價、報價處理天數、同 tx 建單與舊機制退場、個資清除、website 詢價元件與 e2e mock。

## 修訂：取消後解鎖、結案的推導、作廢判斷與選地址的時機（2026-12-22，Will 決定）

脈絡：開工盤點（讀碼，2026-12-22）發現本 ADR 沒寫的缺口。接受單只有 `ACTIVE`、`ORDER_FAILED`，procurement 沒有處理 `ordering.OrderCancelled`，付款逾時後需求會一直鎖住；需求沒有結案狀態，`response_deadline` 選填、`valid_until` 沒有上限，「結案未成交」沒有觸發點；需求的每次變更都產生新修訂，包括賣家看不到的 `budget_per_unit` 與搜尋時分類失效的系統改版。約束都是 inherited（自己的程式），系統未上線，沒有 external 約束。

業界基準（搜尋摘要，未逐頁細讀）：commercetools 的 Quote 須為 Pending 且未過 `validTo` 才能建單（`https://docs.commercetools.com/api/projects/quotes`），文件沒寫訂單取消後報價的去向；Adobe Commerce 下單後報價鎖定，買家加上收件地址後要重新審議（`https://experienceleague.adobe.com/en/docs/commerce-admin/b2b/quotes/quotes`）；eBay 未付款取消後可重新上架（`https://www.ebay.com/help/writing/getting-paid/resolving-unpaid-items?id=4137`）。

| 題目 | 決定 | 不採用與代價 |
|---|---|---|
| 訂單出貨前被取消 | procurement 同 tx 訂閱 `ordering.OrderCancelled`，接受單轉 `CANCELLED` 並解除 live 鎖；買家可再接受仍有效的同一份或別家報價。取捨：買家可以反覆接受不付款，量到濫用再加次數限制 | 該報價作廢（只是付款超時也要重走一輪）；需求直接結案（其他有效報價一起浪費） |
| 結案的定義 | 由期限推導，不存狀態：沒填 `response_deadline` 時伺服器在發布預覽補當天起 30 天（核准的 hash 才涵蓋它），`valid_until` 上限為送出後 90 天；期限已過、沒有仍有效的報價、沒有進行中的訂單就由每日 job 清除收件人與地址明細；未發布的需求閒置 30 天清除；買家刪除對話或帳號時立即清除；成交的詢價在訂單出貨後清除，出貨前保留供取消後再接受（取代上方「成交後只留在訂單」的時機）。30 與 90 天是自訂值，沒有外部依據 | 買家手動結案（多一個動作，忘記按就一直留著）；只在刪除時清（未成交的個資無限期保留） |
| 舊報價作廢的判斷 | 接受時以現行修訂重算賣家可見內容的 hash，並比對完整收件地址，任一不同就拒絕。取代上方決策「報價依據的修訂不是現行修訂就拒絕」 | 只比修訂 ID（改預算或系統改版也讓所有賣家重新報價） |
| 選地址的時機與畫面 | 地址是需求的必填欄位，搜尋供應商前由問題卡從地址簿選，不接受文字回答；買家在對話打的城市不當成地址 | 發布前才選（搜尋時不知道目的地） |
| 分類失效時的報價 | 不加特例：系統清掉分類名稱也算賣家可見內容有變，重選前不能接受；重選後內容相同就恢復可接受。取捨：買家沒改需求也可能失去報價，只在平台動到該分類時發生 | 忽略系統造成的差異（多一條特例，買家改選別的分類時還要另外判斷） |
| QUOTE 訂單的付款期限 | 30 分鐘，與 `CATALOG` 同一條規則；逾時取消後需求解鎖，可再接受。取捨：需要內部確認的採購可能要重複接受 | 12 小時（Java 現行）或 24 小時（兩種期限，期間賣家不能改報價、買家不能改接受別家） |
| 報價處理天數的值域 | 必填，1–30 個工作日，取代 `lead_time_days`。30 是自訂值，沒有外部依據。取捨：假日曆要涵蓋更遠的日期 | 1–7（客製與大量備料無法如實報價）；1–60（買家等逾期取消近三個月） |
| 買家自填回覆期限的上限 | 當天起 90 天，超過就拒絕；連同報價有效期，明細最長約保留 180 天。90 是自訂值。取捨：更長的詢價要重新發布 | 不設上限（買家填多久就留多久，期限推導失效）；30 天（備標時間較長的採購放不下） |
| 刪除對話後賣家看到的停止原因 | 新增 `RFQ_REQUEST_CLOSED`「買家已結束這筆詢價」，不透露是刪除對話 | 沿用 `RFQ_REQUESTER_DELETED`（它說的是買家已刪除帳號，不是事實） |

重新評估：同一買家 30 天內有 3 張以上接受單因付款逾時轉 `CANCELLED`（查 `buyer_quote_acceptances`；門檻是自訂值）；法規或隱私政策對保存天數有要求時改 30／90 天。

明細存在獨立的不可變快照表 `procurement.request_ship_tos`，修訂存參照：明細的保存期限與可見範圍和修訂不同，複製在每筆修訂會讓賣家端查詢讀到整列、清除要改不可變的修訂。
