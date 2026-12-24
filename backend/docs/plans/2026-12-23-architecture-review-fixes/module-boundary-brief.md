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

## 建議的模組表

依賴由下往上。「依賴」只列新模組與有變動的。

| 模組 | 內容 | 依賴 | 誰依賴它 |
|---|---|---|---|
| `contentmatch`（從 platform 搬出） | 內容指紋比對庫，2 張表 | 無 | `catalog`、`social`、`trustsafety` |
| `preservation`（從 platform 搬出，併入 `evidence`） | 保存期限登記，1 張表 | 無 | 有證據的內容模組、`buyer`、`trustsafety` |
| `seller`（縮小） | 店家、KYC、條款、封鎖名單、收款能力、帳號限制、店家保留登記 | `identity`、`media`、`payment` | 不變 |
| `prospect`（新） | 潛在賣家名單，4 張表 | `seller` | 無 |
| `shipping`（新） | 運送設定與運費報價，5 張表 | `seller` | `catalog`、`cart`、`ordering` |
| `catalog`（變大） | 加上補貨訂閱與瀏覽統計，3 張表 | 加 `shipping`、`contentmatch`、`preservation` | 加 `notification`（補貨事件改由它發） |
| `storeclosure`（新，沒有自己的表） | 關店、終止、刪帳三個入口共用的關店流程 | `identity`、`seller`、`ordering` | `trustsafety`、`accountdeletion` |
| `trustsafety`（新，併入 `moderation`） | 檢舉、來函、處分、內容比對，30 張表 | `identity`、`media`、內容模組、`seller`、`buyer`、`storeclosure`、`accountsuspension`、`contentmatch`、`preservation` | `reviewqueue`、`notification` |

鎖順序：`contentmatch` 與 `preservation` 沒有依賴，卻在交易最後才寫。規則寫成「沒有任何依賴、也不發事件的模組可以排在最後」，由測試檢查，不是逐一豁免。

搬動時的硬規則：

- **處分的每個交易都照同一個形狀。** 先鎖帳號與店家，再不上鎖重讀措施狀態（已撤銷就停），接著往下呼叫並發事件，最後才鎖並寫自己的列。同一帳號的處分寫入都先鎖店家，所以重讀的狀態不會再變。現在建立、撤銷、申覆、比對審查、終止都是先鎖措施再發事件（例如 `measure/revoke.go:233`、`closing/termination.go:62`），搬到上層後就是鎖倒退。步驟 11 逐一改，由執行期的鎖追蹤驗收。
- **訂閱者的順序。** `trustsafety` 對 `StoreClosed` 的訂閱排在 `delegation` 之後；店家退場改成一家店一個交易，否則第一家寫完保存期限後，第二家又要往下鎖 `catalog`。
- **`closing` 讀寫措施的部分和處分同一步搬走**（`closing.go:243-262`、`termination.go:52-105`），否則 `seller` 會往上讀。步驟 11 到 10 之間，關店動作與查未結訂單仍在 `seller`，由 `trustsafety` 往下呼叫；步驟 10 再搬到 `storeclosure`。
- **店家清個資的保留條件不往上讀。** `trustsafety` 把「申覆中」與「來函保存」寫進 `seller` 的保留登記（見決定 3）；終止後的申覆期讀帳號限制。重開店只認申覆，由 `trustsafety` 自己判斷。

## 決定 1：名稱

建議 `trustsafety`、`storeclosure`、`shipping`、`prospect`。業界稱這個領域 Trust & Safety。另一個選項是沿用 `moderation` 裝全部，少改一個名字；它在主機關來函和賣家終止合作上名不副實時就會失敗。

推翻條件：你要保留 `moderation` 這個對外名稱。可以反悔，代價是改 import、schema 名與 migration；上線後變貴。

## 決定 2：關店流程要不要併入 `accountdeletion`

| 選項 | 取捨 | 什麼情況會失敗 |
|---|---|---|
| 2A 獨立的 `storeclosure`（建議） | 一份規則，三個入口往下呼叫 | 將來只剩一個入口時，它就是多餘的一層 |
| 2C 不設模組，三個入口各自鎖店、查訂單、關店 | 少一個模組；三個入口遇到未結訂單的處理本來就不同（拒絕、維持限制、等待刪除） | 賣家自行關店這個入口沒有地方放：入口層不寫業務規則，`seller` 不能往上問 `ordering` |
| 2B 併入 `accountdeletion` | 少一個模組 | 處分的終止合作也要關店，`trustsafety` 得依賴刪帳號模組；刪帳號日後要通知或查詢處分時就成環 |

業界做法：Medusa 把跨模組流程放在模組之上的 workflow，不塞進其中一個模組（<https://docs.medusajs.com/resources/commerce-modules/fulfillment>）。模組只提供「鎖店、同交易查訂單、關店」，遇到未結訂單怎麼辦由各入口決定。推翻條件：賣家不能自行關店。可以反悔，它沒有資料，併掉只改呼叫端。

## 決定 3：`seller` 怎麼保存「被限制」

計畫原本只留 `suspension_periods`，這不夠：它以店為單位，帳號沒有開著的店時不會有列（`suspension.go:97`），所以表達不了「被終止的帳號不能再開店」。

| 選項 | 取捨 | 什麼情況會失敗 |
|---|---|---|
| 3A 新增 `seller.account_restrictions`（建議） | 帳號、種類、生效起訖、原因碼、是否影響身分比對、來源識別；只有 `trustsafety` 經一個方法寫；受限制帳號的身分雜湊（`measure_identities`）改掛在它下面，KYC 才能繼續在 `seller` 內比對 | 處分改了卻沒呼叫這個方法，兩邊就不一致；要有測試比對 |
| 3B 能力判斷往上問 `trustsafety` | 不多一份狀態 | 每個店家判斷都變成反向呼叫，違反 D1 |

3A 還包含第二張小表：店家保留登記（店家、原因、保留到何時、來源）。清個資在 `seller`，決定保留的在上層，所以要有一份往下寫的登記。不能借用 `preservation`：它的識別碼是 UUID，店家是整數（`preservation/db/schema.sql:5`）。

新表的必要條件是「判斷者在下層、決定者在上層」，已由上面兩個讀取點證實。業界做法：Stripe 把受限原因存在帳號上（`requirements.disabled_reason`），使用方讀帳號，不查審查案件（<https://docs.stripe.com/connect/handling-api-verification>）。推翻條件：限制改成只針對單一店家。反悔要改表與所有能力判斷，上線後還要搬資料。

## 決定 4：內容比對的流程歸誰

現在 `catalog`、`social` 在自己的交易裡呼叫 `AssessRepost`，往上建立處分（`catalog/internal/screen/screen.go:152`、`social/internal/screen/screen.go:125`）。治理搬到上層後，這會變成新的反向寫入。計畫沒有寫到這點。

| 選項 | 取捨 | 什麼情況會失敗 |
|---|---|---|
| 4A 比對工作整個搬到 `trustsafety`（建議） | 內容模組只發「內容已送出」事件；`trustsafety` 排 job，往下取指紋、凍結證據、下架。事件要在現在每個排比對的位置發（商品上架與改標題或圖片、貼文三處、撤銷後的重新比對），並帶內容版本；凍結時版本不符就重比 | 某個內容要求發布前同步擋下時，事件來不及 |
| 4B 內容模組比對並凍結證據後發事件，`trustsafety` 排 job 決定處分 | 搬動較少，不違反規則 4 | 比對規則留兩份（`catalog`、`social`），加一種內容再多一份；決定不處分時證據已經提交，要另外清（現在會整筆回滾，`screen.go:164-166`） |

業界做法：Bluesky 的審查是獨立服務，內容端只執行下架（<https://docs.bsky.app/blog/blueskys-moderation-architecture>）。推翻條件：產品要求發布當下就擋。可以反悔，比對庫與證據表都不動，只搬工作程式。

## 決定 5：proto package 要不要跟著搬

| 選項 | 取捨 | 什麼情況會失敗 |
|---|---|---|
| 5A 跟著搬（建議） | 檢舉、治理、審查、潛在賣家、運送的 service 移到對應的 package，RPC 內容不變；同一步改完 admin、website、iOS | 模組邊界再改一次時要重做 |
| 5B 不動，留到 `v1alpha1` 改 `v1` 時一起改 | 每步較小 | 上線前漏做就永久留下；契約與模組名長期對不上 |

業界基準：Google 的 API 指引規定每個 API 只在一個 package 定義，屬於它的 proto 都放在那裡（<https://google.aip.dev/191>、<https://google.aip.dev/215>）；「service 跟著擁有的模組走」是由此推論。約束：上線後不能改 package，是真限制；「每步要小」是自訂，不拿來限縮。推翻條件：上線日早於步驟 11 完成。上線前可以反悔，代價是再改一次所有用戶端。手寫程式裡提到這些 service 的檔案：admin 59、`internal/httpapi` 29、website 2（`rg -l`，不含生成碼與運送的部分）。

## 不需要你決定的計畫修訂

- **步驟 11 排到 10 之前。** 終止合作生效與撤銷重開都要動店家（`termination.go:92`、`revoke.go:499`）。關店先搬到上層，還在 `seller` 的處分就要往上呼叫。
- **新增步驟 6a：修 F18，不等搬遷。**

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
