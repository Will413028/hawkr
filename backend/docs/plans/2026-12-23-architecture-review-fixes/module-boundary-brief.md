# 決策簡報：模組重切的名稱、層級與切法（D4）

狀態：待 Will 決定。逐項去向在 `module-map.csv`。「讀碼」是讀程式推得，未實測。路徑省略 `backend/`。

## 先問前提

這些程式是否排定重寫或刪除？不是。階段 C 會壓 migration、換主鍵、把 `v1alpha1` 改成 `v1`，不會重寫模組。現在搬，每張表只在最終位置改一次。

重工量：計畫後面沒有步驟會丟掉這次搬動；階段 C 只重生 migration。

ADR 的撤銷條件（治理和店家身分有同交易規則，且不能以單一入口表達）沒有成立。讀碼找到四處同交易規則，都能改成往下呼叫或事件：

| 規則 | 現在 | 改成 |
|---|---|---|
| 處分生效就限制店家 | 能力判斷直接讀 `seller.measures`（`suspensions.sql:1`、`objects.sql:87`） | 上層往下寫 `seller` 的帳號限制 |
| 撤銷終止合作就重開店 | `measure/revoke.go:499` 呼叫 `closing.Reopen` | 上層往下呼叫 `seller.Reopen` |
| 關店就結束預告中的終止 | `closing.go:243-262` 寫 `measures` | 上層訂閱同交易的 `StoreClosed` 自己寫 |
| 店家退場就作廢比對審查、鎖住處分證據 | `purge/purge.go:128,165,208` | 上層訂閱同交易的 `StoreRetired` 自己寫 |

## 第二版（2026-12-24）：和業界比較後從零重想

第一版只決定現有設計怎麼切；這版連規則本身也重新檢查。由沒看過第一版的獨立設計者從零設計，再和一手文件核對。第一版的名稱（`trustsafety`、`storeclosure`）、「上架後才比對」與「package 跟著模組搬」作廢。`module-map.csv` 的去向在拍板後同步改。

### 1. 審查只有一個決定者，狀態留在被影響的一方

- 業界：Ozone 用同一種狀態物件管帳號、貼文與聊天，再呼叫資料主機執行（<https://raw.githubusercontent.com/bluesky-social/atproto/main/lexicons/tools/ozone/moderation/defs.json>）。Stripe 把暫停收款、暫停撥款的結果放在帳號上（<https://docs.stripe.com/connect/pausing-payments-or-payouts-on-connected-accounts>）。
- 做法：擴大現有的 `moderation`，收下檢舉、案件、處分、申覆、主管機關來函與待審比對。兩套案件合成一套，對象是內容、店家或帳號。店家限制留在 `seller`，帳號停權留在 `identity`，下架留在各內容模組。`accountsuspension` 沒有自己的表，刪除；「有店家就不能停權」的規則（`accountsuspension.go` 的 `requireNoStore`）改成買家限制與帳號停權兩種範圍。
- 會錯的情況：來函必須由權限隔離的團隊處理。

### 2. 關店改成「停止接單、走完訂單、再關閉」

- 現有規則：店主有未結訂單時直接拒絕；終止合作每小時重試；刪帳號另有等待狀態。三套做法。
- 業界：Etsy 可帶著未完成訂單關店，賣家仍能處理訂單，未結爭議與欠費會擋（<https://help.etsy.com/hc/en-us/articles/115015777088-How-to-Close-Your-Etsy-Shop>）。eBay 要求沒有進行中的交易，有近期交易時延後到最長約 60 天（<https://www.ebay.com/help/account/changing-account-settings/closing-account?id=4199>）。做法不一致；「停止接單和最終關閉是兩件事」是推論。
- 做法：店家新增「關閉中」狀態並記原因，取代「等待刪除」。進入後立刻不能接新訂單；未結訂單、售後期限、未完成的退款與撥款都走完才關閉。現在的查詢不含後面幾項（`ordering/db/queries/reads.sql` 的 `HasOpenStoreOrders`）。違禁或詐欺而終止的，未出貨訂單由平台取消並退款。
- `accountdeletion` 擴大成 `offboarding`，統一推進三種原因。模組數不增加。
- 會錯的情況：履約期很長的訂單會讓店家長期停在關閉中，要設期限。

### 3. 限制與保留都是「每個來源一列」

- 業界：Google Vault 的保留優先於清除，重疊的保留各自解除（<https://support.google.com/vault/answer/7664657>）。
- 店家限制：`seller` 一張表，帶決定識別、種類、起訖。`suspension_periods` 看起來可由它推得，刪除前要確認沒有別的用途。
- 依法保留：統一放 `preservation`，把對象從證據快照擴大到店家與帳號。第一版因為識別碼型別不合而另建一張表，那是拿現有程式當理由；欄位可以改。

### 4. 重複違規內容分級處理

- 業界：YouTube 對複本會嘗試直接阻止上傳，其他可能相符的交人判斷（<https://support.google.com/youtube/answer/10298392>）。Meta 的 HMA 只回報命中，動作由呼叫的系統決定（<https://github.com/facebook/ThreatExchange/blob/main/website/content/hma/architecture.md>）。
- 做法：高信心在發布當下擋下並可申請覆核；低信心照常發布並送人工；指紋還沒算好的由背景補比對；新增違規樣本時回掃既有內容。比對與分級集中在 `contentmatch`，內容模組不再各留一份流程。
- 會錯的情況：誤判率偏高。現有門檻沒有用真實圖片量過，上線前要量；偏高就全部送人工。

### 5. API 依使用者與對外概念分 package，不依內部模組

- 業界：AIP-121 指出 API 不該照資料庫結構設計（<https://google.aip.dev/121>）；套用到模組邊界是推論。
- 做法：檢舉合成一個入口；後台的案件、處分、來函放同一個後台審查 package；賣家看自己的處分與申覆留在賣家 package。只在對使用者更合理時搬，上線前做完。

### 6. 退款嘗試失敗，不等於不用退（F17）

- 業界：Stripe 退款失敗時錢回到平台餘額，平台要另外安排退款（<https://docs.stripe.com/refunds>）。Adyen 的部分失敗可以修正後重退，其餘要和買家商定別的方式（<https://docs.adyen.com/online-payments/capture/failure-reasons>）。沒有找到「結案前錢算誰的」的公開說明，下面是推論。
- 做法：`refunds` 代表欠買家的錢，只有 `refund_attempts` 有「失敗」。結案前只扣住這筆金額，不算賣家應得；現在的合計會排除 `FAILED`（`payment/db/queries/orders.sql` 的 `RefundTotals`），等於算回賣家。
- 後台動作：重新退款、登記已用其他方式退、確定不退（限買家已由銀行爭議拿回，或退款依據已撤銷）。執行前先查有沒有進行中的爭議，避免退兩次。
- 和 `failed-refund-brief.md` 的差別：重新退款不延後，因為把義務和嘗試分開後，重退就是多一次嘗試。

### 目標依賴

- `offboarding` → `ordering`、`payment`、`buyer`、`seller`、`identity`
- `moderation` → `catalog`、`social`、`review`、`im`、`buyer`、`seller`、`identity`、`media`、`contentmatch`、`preservation`
- `catalog`、`social` → `contentmatch`、`preservation`
- 「終止合作」由 `moderation` 讓 `seller` 進入關閉中；`offboarding` 由 `seller` 的狀態推進，兩個上層模組互不依賴。
- `shipping`、`prospect` 獨立成模組，瀏覽統計與補貨訂閱歸 `catalog`，和第一版相同。

處分交易的鎖順序：先鎖帳號與店家，不上鎖重讀處分狀態，往下呼叫並發事件，最後才鎖並寫自己的列。

## 不需要你決定的計畫修訂

- **步驟 11 排到 10 之前。** 終止合作生效與撤銷重開都要動店家（`termination.go:92`、`revoke.go:499`），關店先搬到上層，還在 `seller` 的處分就要往上呼叫。
- 本簡報六項由 Will 2026-12-24 全部採用，決定以兩份 2026-12-24 的 ADR 與計畫為準；「步驟 11 排到 10 之前」因步驟 10 併入 6a 而失效，下面 F18 的修法由步驟 6a 取代。

F18（讀碼，未實測）：查完未結訂單到真正關閉之間成立的訂單，會留在已關的店或已刪的買家名下。

- 查詢都在交易外：關店 `seller/internal/closing/closing.go:197`、終止 `termination.go:37`、刪帳 `accountdeletion/internal/request/request.go:146-148`。進交易後不重查。
- 結帳只鎖買家（`ordering/internal/checkout/checkout.go:384`），不鎖店家；接受報價有鎖（`procurement/internal/quote/accept.go:142`）。
- 修法：結帳在鎖買家之後、扣庫存之前，依（帳號、店家）順序用既有的 `seller.LockOpen` 鎖每家店，和 `seller/internal/stint/stint.go:132` 一致（現在結帳只依店家排序，照舊會死結）。關店、終止、刪帳在鎖住店家與買家之後，於同一個交易重查店家訂單與買家訂單。
- 過渡狀態：`seller`→`ordering` 這條反向查詢會暫時移進交易內。它唯讀、不上鎖，步驟 10 消除。

## 量測：單一交易鎖到幾個模組

整合測試跑出 348 個開交易的位置（CI run 51501371597，程式 `788732778`）。單一交易鎖到三個以上模組的有 24 個，逐一列在 `module-map.csv` 的 `transaction` 列：

| 類別 | 個數 | 判斷 |
|---|---|---|
| 父列狀態檢查多鎖的（`crm`、`im`、`notification`、回價預覽） | 9 | 步驟 12 拿掉 |
| 治理、處分、檢舉、店家退場 | 6 | 正是這次要重切的 |
| 訂單、庫存、券一起成敗 | 5 | 保留 |
| 刪帳號、撤銷角色的清理 | 4 | 保留，由編排模組發起 |

沒有發現計畫以外的切錯邊界。限制：只量到測試走過的路徑；模組自己的測試常用假的鄰居，所以實際數字只會更高。測試自己開的交易與 `pub_*` 函式裡的鎖不計。
