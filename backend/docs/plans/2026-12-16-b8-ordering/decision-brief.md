# B8 決定簡報：D1–D7、D9–D11、D13

對象：Will 拍板。範圍：`backend/docs/plans/2026-12-16-b8-ordering.md`「決定」段，D8（RFQ 非目錄商品，要等步驟 3 查完事實）與 D12（畫面流程）不在本檔。起草者沒有參與先前的討論，計畫寫的「建議」只當作輸入，不當作預設答案。證據等級標在每句：「量測」是本次跑過指令或讀過程式碼，「文件」是讀過官方頁面，「推論」是由前兩者推出，「未驗證」是沒有查到原始來源。

## 結論（先講）

- D1 建單時機：A，送出結帳時就建「待付款」訂單、扣庫存、鎖券，再用 Stripe deferred intent 付款，逾時取消並歸還；和計畫的建議相同，但理由是 marketplace 的基準，不是「和現有不變量一致」。
- D2 訂單號：A，獨立 `UNIQUE` 的隨機碼（不含可推估量的序號），衝突時重試；日期前綴可有可無，建議不放。
- D3 狀態機：A，主狀態只有 `pending_payment → paid → shipped → completed`，加上 `cancelled`；售後是子實體。修正一點：「進行中售後」不另存旗標欄，從售後子表推導，鎖訂單列來序列化。
- D4 銷量：A，訂單完成時累計，取消與全額退款不計；catalog 的 `RecordSales` 本來就只能加不能減。
- D5 退貨期與轉帳：建議 C，和計畫的 A 不同。消保法 §19 給買家對賣家的 7 天解除權（從收受起算），A 讓這 7 天大多落在完成、轉帳之後，平台要靠反轉轉帳拿回錢；C 讓「完成」= 確認收貨後 7 天（沒確認時出貨後 14 天），7 天大多落在完成前，代價是賣家每張多等 7 天。這是量化取捨，不是合規與否；C 比只看確認收貨就完成的平台保守。
- D6 期限：未出貨取消 = 賣家處理天數（工作日，用 `platform/bizcalendar`）屆滿；買家確認收貨後 7 天完成；未確認時出貨後 14 天完成（7 天運送寬限＋7 天鑑賞期）；賣家回應退貨 3 天、逾期視為同意；買家 7 天未寄回視為撤回；「未收到」賣家 3 天未回應視為同意。
- D7 政策常數欄：刪除 `commerce`、`collection`、`invoice_model`、`policy_version`。
- D9 特性測試：A，情境只寫 Connect driver；REST driver 寫退場理由。修 Java 讓它能跑，是 100% 會被步驟 9 丟掉的工作。
- D10 0 元訂單：A，ordering 在結帳 transaction 內直接把訂單標成 paid，不建 payment 記錄；Stripe 不收 0 元的一次性付款，payment 模組也已經拒絕金額 ≤ 0。
- D11 admin 異常訂單與重試撥款：A，刪除 `orders/abnormal` 與 `retry_grant`；撥款重試歸 payment 的 job，異常改看 payment 已有的異常與失敗列表。
- D13 賣家取消：A，賣家只能取消還沒出貨的訂單，必填原因、全額退款；自動發補償券不建議預設做，交 Will 決定。
- D14 補償券功能的去留（D13 不發、售後主線也不發時才成立；擋住步驟 9、10、11）：A，刪 `IssueCompensation`、`SourceAftersalesCase` 與券、活動上的 `source_type`／`source_id` 欄位與 UNIQUE，改寫 B7 ADR D4、D15 與 Followup（建議：步驟 9 後沒有呼叫者，留著是死程式）；B，保留給將來的補償用途——沒有呼叫者的程式與欄位要一直維護與測試。

## 前提題

**被改的程式碼是否已排定要重寫、搬走或刪除？** 是。B8 要改或取代的舊系統全部排在步驟 9 刪除（ADR `docs/adr/2026-12-16-invoice-retirement-and-aftersales-in-ordering.md` D4），新的 ordering 從零設計。

| 排定刪除的程式 | 規模（量測） | 在這些程式上做的修補，到步驟 9 會丟掉多少 |
|---|---|---|
| Java order-service | 108 個主程式檔、11,513 行 | 100% |
| Java aftersales-service | 66 個主程式檔、6,738 行 | 100% |
| 單體內依賴 `legacy/orderservice` 的檔 | 16 檔 | 步驟 6 會改接這 16 檔；呼叫端程式保留，轉接部分刪除 |

量測指令（在 `backend/` 下執行）：

```bash
find services/java/order-service -name '*.java' -path '*main*' | wc -l
find services/java/aftersales-service -name '*.java' -path '*main*' | wc -l
rg -l 'legacy/orderservice"' internal cmd --type go | wc -l
```

（Java 行數取自計畫的「規模」表，這次只重跑了檔案數，結果相同：108、66、16。）

**這個排程算 REAL 還是 SELF-IMPOSED？** SELF-IMPOSED：Java 服務是我們自己的程式，「步驟 9 才刪」只是計畫自己的分期。所以任何「先修舊系統」的選項（D9 的 B、在 Java 上補 D-3、D-4 等缺陷）都只是會被丟掉的工作，不能當理由。反過來也一樣：新設計不需要配合 Java 現況（例如 D4 的「付款時累計」、D7 的政策常數欄），舊程式的做法本身不是限制。

**會影響本簡報、而且是 REAL 的外部限制：**

| 限制 | 來源 | 影響的題目 |
|---|---|---|
| Stripe 一次性付款有最低金額，不能付 0 元（只有訂閱可以） | [Stripe currencies：Minimum and maximum charge amounts](https://docs.stripe.com/currencies#minimum-and-maximum-charge-amounts)（文件） | D10 |
| 網購收受商品後 7 天內可以無理由解除（對賣家的權利），排除這條的約定無效；《合理例外情事適用準則》§2 的七類可以排除 | [消費者保護法第 19 條](https://law.moj.gov.tw/LawClass/LawSingle.aspx?pcode=J0170001&flno=19)（文件）。只約束「企業經營者」；賣家是否都算企業經營者是法律判斷，未驗證 | D5、D6 |
| 賣家自寄，沒有物流商回傳的送達時間 | ADR `docs/adr/2026-11-15-fulfillment-seller-managed-shipping.md` D1（已拍板） | D5、D6：伺服器不知道「收貨」是哪一天 |
| 收款是 Stripe separate charges and transfers；payment 模組已經有退款、轉帳、反轉轉帳（`ReversePaymentTransfer`）、補差額（`TopUpPaymentTransfer`） | ADR `docs/adr/2026-11-23-payment-module-charges-refunds-transfers.md`；`backend/internal/modules/payment/payment.go:422-438`（量測） | D5、D11 |

系統從未上線（`AGENTS.md`「上線前不受相容性約束」），所以不搬資料、也不需要相容窗口；「和現有程式一致」在下面每一題都算 SELF-IMPOSED。

## 業界基準

| 系統 | 做法 | 驗證 |
|---|---|---|
| Stripe deferred intent | 先在頁面上顯示 Payment Element，之後才建立 PaymentIntent；商家可以先在自己的系統建單、算好金額，再建立 intent 並確認 | [docs.stripe.com/payments/accept-a-payment-deferred](https://docs.stripe.com/payments/accept-a-payment-deferred)：頁面存在、標題「Collect payment details before creating an Intent」（文件）；內文細節未逐段讀 |
| Stripe 最低金額 | 非 0 的付款有最低金額；0 元只有訂閱可以 | [docs.stripe.com/currencies](https://docs.stripe.com/currencies#minimum-and-maximum-charge-amounts)（文件；列表沒有 TWD 這一列，TWD 的最低值未驗證） |
| Stripe separate charges and transfers | 轉帳可以綁 `source_transaction`；同一筆付款可以分多次轉帳，總和不超過付款；轉帳可以反轉 | [docs.stripe.com/connect/separate-charges-and-transfers](https://docs.stripe.com/connect/separate-charges-and-transfers.md?platform=web&integration=custom&ui=elements&api-integration=paymentintents)（文件）；平台能扣住資金多久的上限，這頁沒有寫，未驗證 |
| Shopify 訂單號 | `name`（#1001，依店流水號，跨店不唯一）、`confirmationNumber`（給顧客看的隨機英數，例如 `XPAV284CT`）、`id`（全域唯一） | [shopify.dev Order object](https://shopify.dev/docs/api/admin-graphql/latest/objects/Order)（文件） |
| Shopify 狀態 | 付款狀態、出貨狀態、退貨狀態是三個獨立欄位，不合成一個主狀態 | 同一頁有 `displayFinancialStatus`、`displayFulfillmentStatus`、`returnStatus`；未逐字引用（未驗證） |
| Shopify、Saleor、Medusa 的結帳 | 單一商家：先有 checkout／cart，付款授權後才轉成 order，請款可以晚一點；庫存在 checkout 階段預留 | 未驗證（Medusa 文件 URL 404，Saleor 未查）；計畫與 cart ADR 引用過同樣的說法 |
| 蝦皮（多賣家平台） | 送出就成立「待付款」訂單，逾時未付取消；鑑賞期結束後才「訂單完成」；退貨退款要在鑑賞期內、完成前申請；蝦皮物流的自動完成 = 收件後 7 天（商城 15 天） | 未驗證，只有二手報導，本簡報不拿它當推薦或推翻的依據：[TVBS 引述蝦皮官網](https://supertaste.tvbs.com.tw/hot/354479)（未驗證到蝦皮官方頁）；賣家回應退貨的天數沒有查到官方來源 |
| Amazon | 平台收款，依出貨後的結算週期付款給賣家；退貨窗口從送達起算 | 未驗證 |
| Characterization test（Michael Feathers） | 用來「固定要保留的既有行為」，再安全地重構 | 方法論常識，未附來源；作為 D9 的判準 |

## D1 建單與付款確認的先後

**現行機制為何存在：** Java 先 preview（價格快照放 Redis），confirm 時建 `PENDING_PAYMENT` 訂單並扣庫存，再交給 payment；掃描逾時的排程每 15 秒取消（`schedulers.csv`：`PaymentDeadlineScheduler`）。目的是付款前就扣住庫存，避免賣超。

**選項：**

| | 做法 | 失敗條件 | 可逆性與成本 |
|---|---|---|---|
| A（推薦） | 送出結帳時在一個 transaction 內建 N 張待付款訂單＋結帳群組、扣庫存、鎖券、扣購物車；再用 deferred intent 付款；付款期限逾時由 River job 取消並歸還 | 有人惡意大量下單不付款，把庫存佔住到期限結束（緩解：期限短，例如 30 分鐘；每位買家同時待付款的訂單數設上限） | 反悔改成 B 要改結帳 API 與 schema，中等成本；上線前做比較便宜 |
| B | 伺服器端結帳紀錄，付款成功後才建單扣庫存 | 付款成功但庫存已經沒了：Stripe 是自動請款，只能退款，賣超會成為常態路徑。要避免，得改成「先授權、之後才請款」（`capture_method=manual`），payment 模組的狀態機要重做 | 要動 payment 的資料模型（已拍板的 ADR），成本高 |

**限制帳：**

| 限制 | 分類 | 來源 |
|---|---|---|
| payment 已拍板為自動請款、一筆付款對 N 張訂單應收 | SELF-IMPOSED（我們自己的模組，可以改），但改它要推翻已拍板的 ADR | ADR 2026-11-23 |
| 多賣家：一次結帳拆成 N 張店訂單，每店的庫存、運費各自獨立 | REAL（產品範圍，已拍板） | 計畫「範圍」 |
| 「結帳在單一 transaction」不變量 | SELF-IMPOSED（計畫自己寫的）；不當作理由 | 計畫「不變量」 |

**推薦：** A。業界有兩種基準：單一商家的 Shopify／Saleor／Medusa 是「先授權、轉成 order 後才請款」（B 的完整版）；多賣家平台送出就成立待付款訂單（蝦皮，未驗證，不作依據）。決定性的理由在 hawkr 自己：payment 是自動請款（不是先授權後請款），B 會讓「付款後扣不到庫存就退款」成為常態路徑；A 不需要為了任何 REAL 限制偏離。D-14（快照在驗證前就刪除）、D-16（收斂時留下待付款訂單）、D-19（補償重疊）都會因為單一 transaction 而消失。

**終態與觸發：** A 就是終態。觸發重新評估的條件：上線後量到「待付款逾時取消」佔訂單的比例高到影響庫存可見度。

**會推翻推薦的事實：** 決定改成先授權後請款（例如要支援預購或出貨時才扣款）；那時 B 加上手動請款會是基準。

## D2 訂單號

**現行機制為何存在：** Java 用時間加隨機數，大約 10 億的空間，`UNIQUE` 衝突時直接回 500，沒有重試（`defects.md` D-15）。

**選項：**

| | 做法 | 失敗條件 | 可逆性與成本 |
|---|---|---|---|
| A（推薦） | 主鍵用內部 ID；`order_no` 是獨立 `UNIQUE` 欄，隨機 Crockford base32 約 10 碼，衝突時換一個重試（有次數上限） | 只有亂數來源壞掉時才會失敗；重試上限保證不會無限迴圈 | 格式之後可以改；只改產生器，舊號碼保留 |
| A'（日期前綴） | 和 A 一樣，前面加 `YYMMDD` | 會洩漏下單日期（風險小）；號碼變長 | 同 A |
| B | 資料庫序號格式化 | 競爭對手可以從號碼推估訂單量；和 Shopify 的 `name` 一樣跨店不唯一或要另外加前綴 | 改回隨機要換欄位 |

**限制帳：** `order_no` 已經是 payment 的鍵（`CreatePayment(buyerID, orderNos)`、`RefundRequest.OrderNo`）。REAL（已拍板的模組介面，但只要求它是字串）；不限制格式。Stripe 的 `description` 有長度上限，payment 已經會截斷（`charge/service.go` 的 `paymentDescription`，量測），所以不是限制。

**推薦：** A，不加日期前綴。對應 Shopify 給顧客看的 `confirmationNumber`（隨機英數，文件）。日期前綴的唯一好處是客服看號碼就知道日期，但詳情頁本來就顯示時間，屬於可有可無；Will 想要也可以，不影響其他題目。結帳群組也要一個對外的號碼時，用同一個產生器。

**終態與觸發：** A 就是終態。

**會推翻推薦的事實：** 客服流程確實需要看號碼判斷日期，就改成 A'。

## D3 狀態機

**現行機制為何存在：** Java 用 4 碼的 CodeMeta 狀態（含 `DELIVERED`、`DELIVERY_FAILED_NO_REFUND`），售後狀態由 aftersales-service 用 11 種事件暫停或恢復倒數（`schedulers.csv`：`AfterSalesCountdownConsumer`）。當時存在的理由是物流商會回傳送達或失敗，而售後是另一個服務，只能用事件同步。兩個前提都已經不在：物流已退場（B3），售後併入 ordering（ADR 2026-12-16 D3）。

**選項：**

| | 做法 | 失敗條件 | 可逆性與成本 |
|---|---|---|---|
| A（推薦） | 主狀態 `pending_payment → paid → shipped → completed`，加 `cancelled`；出貨狀態從出貨記錄推導；取消、退貨、「未收到」、退款請求都是子實體，各自有自己的狀態；「有進行中售後」從子表推導 | 要同時看主狀態與子實體才知道全貌，查詢與列表的篩選要寫 join 或 `EXISTS` | 加狀態容易，拆狀態難；A 是比較容易擴充的那一邊 |
| A 的變體：存旗標欄 | 和 A 一樣，但訂單列上存一個「進行中售後」布林欄 | 旗標和子表不同步，會重演 D-8（倒數暫停吞例外）那一類問題 | 之後拿掉要搬資料 |
| B | 售後狀態放進主狀態（例如 `return_requested`、`refunding`） | 狀態數量相乘；同一張訂單同時有「未收到」和部分退款就沒辦法表示 | 拆回 A 要搬資料、改所有查詢 |

**限制帳：** 物流退場、沒有送達事件（REAL，ADR 2026-11-15）；`DELIVERY_FAILED_NO_REFUND` 唯一的驅動來源已經不存在（量測：盤點 `codemeta.csv`、`defects.md` D-1）。其他沒有 REAL 限制。

**推薦：** A，計畫 D3 列的「售後以子實體與『進行中售後』旗標表示」改成「進行中售後」不存欄位，用 `EXISTS`（未結案的售後子實體）推導；自動完成、轉帳的 job 在同一個 transaction 先鎖訂單列（`FOR UPDATE`），開售後單時也先鎖訂單列，兩邊就序列化了，不需要旗標。這和 Shopify 把付款、出貨、退貨拆成獨立欄位的作法同方向（未逐字驗證）。退役 `DELIVERY_FAILED_NO_REFUND` 與 `DELIVERED`：沒有物流商回傳，「已送達」只能來自買家確認，它是完成倒數的起點（寫時間欄，不改狀態），`completed` 在倒數屆滿時才成立（見 D5），不需要獨立狀態。

**終態與觸發：** A 就是終態。重新評估的觸發條件：之後接物流商、能拿到送達事件時，加 `delivered` 狀態（是加狀態，不是重做）。

**拍板後計畫要改的地方：** 計畫「決定」段 D3 列刪掉「旗標」字樣；步驟 10 範圍「『進行中售後』旗標擋自動完成與轉帳」改成「未結案的售後子實體（`EXISTS`，鎖訂單列序列化）擋自動完成與轉帳」；步驟 10 驗收與 mutation 的「拿掉旗標檢查」改成「拿掉 `EXISTS` 檢查」與「開售後單不鎖訂單列」各一個 mutant（後者要用並行的 integration 測試抓）；步驟 5 的完成與轉帳 job 用同一個檢查。用詞依 D5：`completed` = 鑑賞期結束、可轉帳。

**會推翻推薦的事實：** 量到列表查詢的 `EXISTS` 太慢（要有 EXPLAIN 證據）時，才加去正規化的欄位，而且要由同一個 transaction 維護。

## D4 銷量口徑

**現行機制為何存在：** Java 在付款成功時發 `order.sales.accumulated`（`defects.md` D-6），可能只是因為當時沒有任何路徑會走到完成（D-1）。

**選項：**

| | 做法 | 失敗條件 | 可逆性與成本 |
|---|---|---|---|
| A（推薦） | 訂單完成時呼叫 `catalog.RecordSales`，取消、全額退款不會走到完成，所以不計 | 銷量更新會延遲（出貨後 7 到 14 天）；新商品的熱銷排序起步比較慢 | 要改口徑只要換呼叫的時機；已累計的數字要重算 |
| B | 付款時累計 | 取消、退款要扣回，catalog 沒有這個 API：`RecordSales` 只會加，用 `sales_orders` 去重（`backend/docs/modules/catalog.md` §7，量測），要新增扣減 API 和去重的反向紀錄 | 新增一條機制 |

**限制帳：** catalog 規格與 ADR 已經寫明「完成時累計」（`catalog.md:22`、`:79`）。SELF-IMPOSED（我們自己的規格），但它和基準一致。

**推薦：** A。排行用的銷量應該只算確定成交的；付款後才取消的訂單不該讓商品排上熱銷，這也是刷單成本最高的口徑。Amazon 的排行依實際售出（未驗證）。

**終態與觸發：** A 就是終態。如果之後要顯示「近 30 天銷量」，那是另一個指標，不改這個口徑。

**會推翻推薦的事實：** Will 想要「已付款」的即時熱度信號；那應該另建一個指標，不是改這個口徑。

## D5 退貨期與轉帳時機

**現行機制為何存在：** Java 有 aftersales 的 payout hold（撥款前的申訴窗口）：`GrantPaymentWorker` 撥款前先問 aftersales 有沒有 hold（`schedulers.csv`）。目的是轉帳給賣家前，留一段時間讓買家申請退貨。

**法條的範圍（文件）：** 消保法第 19 條第 1 項：「通訊交易或訪問交易之消費者，得於收受商品或接受服務後七日內，以退回商品或書面通知方式解除契約，無須說明理由及負擔任何費用或對價。但通訊交易有合理例外情事者，不在此限。」第 5 項：違反本條的約定無效（[J0170001 §19](https://law.moj.gov.tw/LawClass/LawSingle.aspx?pcode=J0170001&flno=19)）。合理例外見[《通訊交易解除權合理例外情事適用準則》第 2 條](https://law.moj.gov.tw/LawClass/LawAll.aspx?pcode=J0170012)（文件，摘要）：企業經營者已告知消費者不適用時，下列七類可以排除：易腐敗或保存期限短的商品、依消費者要求客製、報紙期刊雜誌、已拆封的影音或軟體、非以有形媒介提供且經同意立即提供的數位內容或一次完成的線上服務、已拆封的個人衛生用品、國際航空客運。

三點要先講清楚：
- 這個解除權是買家對**賣家**（企業經營者）的權利，不是對平台的權利；平台「完成」或轉帳的時間點不會讓權利消失。所以 A 不是「不合規」，問題在於訂單完成之後，買家行使權利時，平台內有沒有流程、錢在誰手上。
- 期間從「收受」起算，不是從出貨起算；hawkr 不知道收受日（自寄，沒有送達事件），只能用「買家確認收貨」或「出貨＋運送寬限」去估。
- 哪個平台怎麼做：蝦皮的流程只有二手報導，未驗證，不拿來當推薦或推翻的依據。C 比只看買家確認收貨就完成的平台保守（賣家拿錢比較慢）。

**選項（t = 出貨到買家收受的實際天數）：**

| | 做法 | 法定 7 天裡有幾天落在「完成前、平台內可退」 | 賣家從出貨到拿到轉帳 | 完成後的爭議怎麼處理 | 可逆性與成本 |
|---|---|---|---|---|---|
| A（計畫的建議） | 確認收貨即完成並轉帳；沒確認時出貨後 7 天完成 | 收貨當天就確認：0 天；沒確認：max(0, 7 − t) 天 | 最快 t 天，最慢 7 天 | 法定期間內的退貨常發生在完成之後：要開「完成後退貨」流程，退款走 payment 的 `CreatePaymentRefund`，從賣家拿回錢走 `ReversePaymentTransfer`（`payment.go:430`，量測）；賣家餘額不夠時反轉失敗，平台墊錢，hawkr 沒有催收流程 | 和 C 的資料模型相同，只差期限 |
| C（推薦） | 確認收貨後 7 天才完成；沒確認時出貨後 14 天完成；完成時轉帳；進行中的售後擋住完成 | 確認收貨在收貨當天：7 天（全部）；沒確認、t ≤ 7：7 天；t > 7：14 − t 天 | 最快 t + 7 天，最慢 14 天 | 只剩少數情況：晚於收受日才按確認（確認時間點往後延，所以仍在完成前）、t > 7、盜刷或 chargeback。處理方式和 A 一樣（退款＋反轉轉帳），但變成例外路徑 | 同上 |
| B | 完成後仍有 N 天退貨期，轉帳延到期滿（payout hold） | 和 C 一樣 | 和 C 一樣 | 和 C 一樣 | 「完成」和「可轉帳」變成兩個時間點，多一個狀態與排程，換不到額外的覆蓋 |
| D | 完成就轉帳，退貨一律用反轉轉帳拿回 | 和 A 一樣 | 和 A 一樣 | 和 A 一樣，而且是主要路徑 | 要建賣家負餘額的催收流程 |

**限制帳：**

| 限制 | 分類 | 來源 |
|---|---|---|
| 收受後 7 天無理由解除，約定排除無效；七類例外要先告知 | REAL（法規）；只約束企業經營者，作品集要不要以它為準由 Will 決定 | 消保法 §19、準則 §2（文件） |
| 沒有送達時間 | REAL | ADR 2026-11-15 D1 |
| 轉帳由訂單完成觸發 | SELF-IMPOSED（payment ADR），兩案都相容 | ADR 2026-11-23 |
| 不做平台介入裁決 | REAL（產品範圍，Will 2026-11-23） | 主計畫 B9 段 |
| 平台持有資金的時間上限 | 未驗證；Stripe 文件沒查到，主計畫已列上線前延後項 | ADR 2026-11-23「Followup」 |

**推薦：** C。理由是量化的取捨，不是「A 違法」：C 讓法定 7 天在大多數情況完整落在完成前（買家在平台內申請，錢還在平台手上），代價是賣家每張訂單多等 7 天才拿到轉帳。A 讓這 7 天大多落在完成後，平台要靠反轉轉帳拿回已經轉給賣家的錢，而且沒有賣家餘額不足時的流程。兩案資料模型相同，之後可以只改期限互換。

**終態與觸發：** C 就是終態。觸發條件：接物流商、拿得到送達時間時，「出貨後 14 天」改成「送達後 7 天」；商品上加「不適用鑑賞期」的類別（準則 §2 的七類，賣家要先告知）時，這類訂單可以確認收貨即完成。

**會推翻推薦的事實：**
- Will 決定作品集不以消保法為準，或認定賣家都不是企業經營者：用 A。
- 量到賣家等撥款的天數是賣家流失的主因：用 A，並且先建好反轉轉帳失敗時的墊付與催收流程。
- hawkr 的品類大多屬於準則 §2 的例外（例如生鮮）：例外品項用 A 的期限，其他用 C；那就要加商品層級的例外類別，以及在結帳時告知買家。

**C 對計畫的改動（拍板 C 時一併改）：**
- 步驟 3 schema：訂單或出貨記錄存 `shipped_at`、`receipt_confirmed_at`；完成期限不存常數欄，由「確認收貨＋7 天」或「出貨＋14 天」推導；「未收到」被賣家拒絕時存 `completion_restarted_at`，期限從它＋7 天起算。也就是完成期限有三種來源：確認收貨、出貨、拒絕「未收到」的時間點。
- 步驟 5：範圍裡「買家確認收貨」改成「確認收貨只記錄時間並把完成期限縮短為＋7 天，不直接完成」；「逾期自動完成」改成上述三種來源；驗收加三種來源各自的邊界（前一刻不動、後一刻完成並觸發轉帳一次）、確認收貨後 7 天內仍可申請退貨；mutation 加「確認收貨直接完成」要變紅。
- 步驟 11：退貨申請的前置條件是「未完成」（不是「未確認收貨」），驗收加「確認收貨後第 6 天可申請、完成後不可申請」；「未收到」拒絕後倒數重算用 `completion_restarted_at`。
- D3 的用詞對齊：`completed` 的意思是「鑑賞期結束、可以轉帳」，不是「買家已確認收貨」；買家確認收貨是事實欄位，不是狀態。

## D6 期限數值

**現行機制為何存在：** Java 沒有自動完成，也沒有逾期未出貨取消（`schedulers.csv` 的兩列「缺口」，量測）；數字只能從基準和法規推出。

**推薦數值與理由：**

| 期限 | 推薦 | 理由與證據 |
|---|---|---|
| 未出貨取消 | 賣家設定的處理天數（1–7 個工作日）屆滿當天結束時 | 處理天數是賣家自己承諾的期限（ADR 2026-11-15 D2 修訂）；工作日用既有的 `internal/platform/bizcalendar`（量測：模組存在，seller 已用來算工作日）。計畫寫的「再加 1 天」沒有來源；如果是為了時區或當天出貨的緩衝，「屆滿當天結束」就已經涵蓋 |
| 確認收貨後完成 | 7 天 | 消保法 §19 的 7 天從收受起算；確認收貨是收受日的估計（D5） |
| 沒有確認時，出貨後完成 | 14 天（7 天運送寬限＋7 天鑑賞期） | 沒有送達時間（REAL）；本島寄送的天數假設是推論，未驗證 |
| 賣家回應退貨 | 3 天，逾期視為同意 | 政策值，沒有可驗證的業界來源；沒有平台介入裁決，所以逾期必須有預設結果，偏向買家 |
| 買家同意退貨後寄回 | 7 天，逾期視為撤回，恢復完成倒數：售後單結案（撤回、賣家拒絕）時，完成期限 = max(原期限, 結案時刻 + 3 天)，避免原期限已過而立刻完成、買家來不及再申請 | 未驗證；和鑑賞期同一個量級 |
| 「未收到」賣家未回應 | 3 天，逾期視為同意並退款；賣家拒絕附理由時，完成倒數從拒絕當下重新起算 7 天 | 和退貨回應同一個數字，少一個常數 |

**限制帳：** 法規（REAL）、沒有送達時間（REAL）；其他數字都是政策，屬於 SELF-IMPOSED，隨時可以調整。

**可逆性：** 數字放在 ordering 的常數，改了只影響之後的訂單；成本低。期限要以「事件發生時間＋期限」存進列，job 只比對時間，這樣測試可以注入 clock，邊界也能測（前一刻不動、後一刻動）。

**會推翻推薦的事實：** 量到本島自寄的運送時間經常超過 7 天（出貨後 14 天要加長）；拿到可驗證的平台賣家回應期限，可以拿來校正 3 天。

## D7 政策常數欄

**現行機制為何存在：** Java 的 `OrderPolicyResolver` 會在每張訂單上寫 `commerce`、`collection`、`invoice_model`、`policy_version`，用來支援不同的商業模式或代收模式；目前恆為單一值（`summary.md` 第 7 題）。

**選項：** A 刪除（推薦）：失敗條件是之後真的出現第二種模式，那時要加欄位並帶預設值，上線前成本低，上線後就是一般的 expand migration。B 保留：每張訂單存一份沒有變化的值，`invoice_model` 指向已經退場的發票（ADR 2026-12-16 D1），是死欄位。

**限制帳：** 沒有 REAL 限制；保留的唯一理由是「和舊 schema 一致」，屬於 SELF-IMPOSED。

**推薦：** A。業界的訂單只存會變的事實（金額、運費、地址的快照），不存恆定的政策代號。`OrderPolicySnapshotPersistenceIT` 隨之退役，在盤點的 `tests.csv` 寫明理由。

**終態與觸發：** 觸發條件：出現第二種收款或代收模式時，加一個真的有兩個值的欄位。

**會推翻推薦的事實：** 有任何現存的畫面或報表讀這些欄位做分支（步驟 2 盤點時用 `rg -n -i 'invoice_model|policy_version|collection' website admin backend/internal` 確認）。

## D9 特性測試

**現行機制為何存在：** 主計畫要求搬遷前先替舊行為寫特性測試（REST driver 對舊服務、Connect driver 對新模組，比對兩邊一致），目的是搬遷時不要改到行為。

**前提：** 這個機制成立的條件是「舊行為就是要保留的行為，而且舊系統跑得起來」。兩個條件都不成立：舊結帳與確認收貨在本機已經壞了（`defects.md` D-2，量測自靜態閱讀）；而且新設計刻意改變行為（D1、D3、D4、D5，以及 D-1 到 D-19 的修正）。

**選項：**

| | 做法 | 失敗條件 | 可逆性與成本 |
|---|---|---|---|
| A（推薦） | 情境只寫 Connect driver，當作新規格的驗收；每個舊 REST／RPC 在盤點裡有「去向」，完成定義的 REST driver 寫退場理由 | 漏掉一個舊系統默默在做、而新設計沒列出的行為（緩解：步驟 2 要求每個 REST／RPC 列在設計書都有對應或刪除理由，design-review 再審一次） | 沒有要丟的工作 |
| B | 先修 Java（換掉 cart、media 的 gRPC）讓 REST driver 能跑，再比對 | 修好的程式會在步驟 9 被刪；比對出來的差異大多是刻意的改變，還要逐一標「預期不同」 | 修補的工作 100% 被丟掉（前提題） |

**限制帳：** 「主計畫要求特性測試」是 SELF-IMPOSED（我們自己的計畫）；Java 跑不起來是事實，但修它是我們自己可以做的，所以也不是 REAL。

**推薦：** A。Characterization test 是為了保留既有行為；這裡沒有要保留的行為，正確的工具是依新規格寫的驗收測試（integration＋mutation，計畫每步都已經列出）。

**終態與觸發：** A 就是終態。

**會推翻推薦的事實：** 步驟 2 的盤點發現某些舊行為是要保留、但只有舊程式能說明（例如運費或分攤的計算細節）；那就針對那一段寫單元層級的對照，用 Java 的純函式就可以，不需要讓整個服務跑起來。

## D10 0 元訂單

**現行機制為何存在：** Java 靠一個假的 `ZERO_AMOUNT` 付款事件把訂單推到已付款（`summary.md` 第 10 題、`defects.md` D-16：金額解析為 0 時事件被靜默拒絕）。

**選項：**

| | 做法 | 失敗條件 | 可逆性與成本 |
|---|---|---|---|
| A（推薦） | 應付為 0 的訂單在結帳 transaction 內直接成立為 `paid`，不呼叫 payment；完成時不觸發轉帳（沒有錢可以轉） | 平台券補貼到 0 元時，賣家那一份由誰付？如果賣家應該拿到平台補貼的部分，A 就少了一條撥款路徑（見下方「會推翻」） | 改成 B 只是多一次呼叫 |
| B | 仍建 payment 記錄 | Stripe 一次性付款不收 0 元（文件）；payment 已經拒絕：`orderRefusal` 在 `Amount <= 0` 時回「零元訂單不經金流商付款」（`backend/internal/modules/payment/internal/charge/service.go:316`，量測）。B 要在 payment 裡另開一條不經 Stripe 的路徑 | 新增一條機制 |

**限制帳：** Stripe 最低金額（REAL，文件）；payment 已拒絕 0 元（SELF-IMPOSED，但和 REAL 限制一致）。

**推薦：** A。一張多店結帳群組裡可能有部分訂單是 0 元、部分不是：只有非 0 的訂單交給 `CreatePayment`，整個群組都是 0 元時不建 PaymentIntent。

**終態與觸發：** A 就是終態。

**會推翻推薦的事實：** 平台券的分攤規則改成「平台出資、賣家照原價拿錢」。現行文件寫的是賣家負擔：payment ADR `docs/adr/2026-11-23-payment-module-charges-refunds-transfers.md:50`「平台券跨店時由 ordering 依比例分攤到各店訂單，分攤後金額即訂單應收與退款上限」，coupon B7 ADR D15「平台補貼特定店家要另做聯合出資」（文件）。如果 Will 要平台補貼賣家，那是 coupon／payment 的獨立決定，而且 0 元訂單也要有撥款；這不在本題範圍，但會改變 A 的「不觸發轉帳」。

## D11 admin 異常訂單與重試撥款

**現行機制為何存在：** `GET /api/v1/admin/orders/abnormal`（admin 的 anomalies 頁在用，`rpc.csv:33`）列出卡住的訂單；`POST …/retry_grant` 手動重試撥款，admin 和 website 都沒有呼叫方（`rpc.csv:32`，量測）。兩者都是為了補 Java 的任務表（`grant_payment_tasks` 失敗超過上限轉人工）。

**選項：**

| | 做法 | 失敗條件 | 可逆性與成本 |
|---|---|---|---|
| A（推薦） | 兩支都刪；撥款重試由 payment 的 River job（帶冪等鍵）負責；營運看 payment 已經有的異常與失敗列表（`ResolveAnomaly`、`ListPaymentTransfers`、`ExcessPaidPayments`，`payment.go:364-554`，量測）；admin anomalies 頁改指向 payment 的列表 | ordering 自己卡住（例如完成 job 一直失敗）沒有地方看。緩解：River 的失敗 job 本來就有重試與死信；ordering 的狀態機每一步都是同一個 transaction，不會有「一半」的狀態 | 之後要加訂單面的異常列表，是新增一個查詢 |
| B | 重新定義「異常訂單」清單 | 沒有具體的異常定義前做 UI，就是為了沒出現過的事件建畫面（payment ADR 對死信後台頁做過同樣的取捨） | 多一個 UI 與查詢 |

**限制帳：** 沒有 REAL 限制；保留的理由只有「舊後台有這個頁面」（SELF-IMPOSED）。

**推薦：** A。錢的異常歸擁有錢的模組（`AGENTS.md` 的不變量「一筆訂單的錢只經 payment 模組」）。Stripe 的作法也是轉帳失敗由系統重試，營運從 payment 的物件看狀態（推論）。

**終態與觸發：** 觸發條件：上線後第一次出現「訂單狀態卡住、payment 看不出來」的案例時，加訂單面的異常查詢。

**會推翻推薦的事實：** admin anomalies 頁除了訂單之外還有營運每天在用的資料（步驟 6 開工時讀 `admin/src/app/admin/anomalies/page.tsx` 確認）。

## D13 賣家取消

**現行機制為何存在：** 現有的 `seller_cancellations`（`rest.csv:9`）實際上是 aftersales 的 `CancelShipment`，賣家取消後由 aftersales 退款並經 `couponserver` 發補償券（ADR 2026-12-05 B7 D4 的補償來源）。

**選項：**

| | 做法 | 失敗條件 | 可逆性與成本 |
|---|---|---|---|
| A（推薦） | 賣家只能取消還沒出貨的訂單；原因必填（缺貨、無法出貨等，用 proto enum）；同一個 transaction 寫全額退款請求、歸還庫存、釋放券；賣家取消的次數可以之後當作賣家表現的指標 | 賣家用取消代替下架缺貨商品，買家體驗變差（緩解：記錄原因與次數） | 加限制或指標都是增量 |
| A＋補償券 | 同 A，再自動發補償券給買家 | 補償券的成本誰出？平台出就是平台替賣家的失誤付錢；賣家出要有扣款機制。必要條件沒有被證明 | 之後要加很容易（B7 的 `IssueCompensation` 已經有冪等鍵） |
| B | 不提供賣家取消 | 缺貨時賣家只能拖到逾期未出貨被自動取消，買家要多等處理天數 | 之後要加是新增功能 |

**限制帳：** 沒有 REAL 限制。補償券是「沿用」舊 aftersales 的機制（SELF-IMPOSED），依 `AGENTS.md`「沿用也是決策」要重新回答必要性。

**推薦：** A，不預設自動發補償券。平台讓賣家在出貨前取消並計入取消率（蝦皮、Amazon，未驗證，不作依據）；我找不到可驗證的來源說明「賣家取消自動補償買家」是業界預設。如果 Will 想要補償券，它的必要條件是「要用平台的錢彌補賣家的失誤，換取買家留存」，那就要一起決定由誰出資。計畫的步驟 10 目前寫了 `IssueCompensation`；如果採用本推薦，那一行要拿掉，B7 的補償來源只剩售後用途。

**`IssueCompensation` 的現況（量測）：** 非測試程式唯一的呼叫者是 `backend/internal/legacy/couponserver/server.go:209`（給 Java aftersales 用的轉接），而它在步驟 9 刪除；來源類型只有一個 `SourceAftersalesCase`（`backend/internal/modules/coupon/internal/model/model.go:65`）。指令：`rg -n 'IssueCompensation' backend --type go -g '!*_test.go'`、`rg -n 'SourceType = "' backend/internal/modules/coupon/internal/model/*.go`。所以採用本推薦、而且售後主線（步驟 11）也不發補償券時，步驟 9 之後 `IssueCompensation` 就沒有用途。

**拍板後計畫要改的地方：**
- 步驟 10 範圍刪掉「coupon `IssueCompensation`（`(source_type, source_id)`）」；驗收的「重送不重複」只留退款請求的冪等鍵。
- 步驟 2 設計書要回答售後主線（退貨、「未收到」）是否發補償券。如果也不發：B7 ADR `docs/adr/2026-12-05-coupon-b7-execution-decisions.md` D4（補償券冪等）與 Followup「B9：補償在售後 transaction 內呼叫 `IssueCompensation`」要標成被取代；`IssueCompensation`、`SourceAftersalesCase`、券與活動上的 `source_type`／`source_id` 欄位與 UNIQUE 一起刪（D14，見結論）；D15 說的「限店的平台發行只有系統補償」也要改寫。如果售後會發：保留 `IssueCompensation`，步驟 9 刪 `couponserver` 後由 ordering 直接呼叫，來源類型改成 ordering 的售後子實體。
- 計畫「決定」段 D13 列改成「全額退款，不發補償券」。

**終態與觸發：** 觸發條件：量到賣家取消率偏高時，加取消率指標或懲罰；有留存的數據支持時，再加補償券。

**會推翻推薦的事實：** Will 決定補償券是產品的差異化（例如「賣家取消必補償」的承諾），而且平台願意出資。

## 附：本次執行的量測與查證

```bash
find backend/services/java/order-service -name '*.java' -path '*main*' | wc -l
find backend/services/java/aftersales-service -name '*.java' -path '*main*' | wc -l
rg -l 'legacy/orderservice"' backend/internal backend/cmd --type go | wc -l
rg -n -i 'abnormal|retry_grant|retryGrant' backend/docs/plans/2026-12-16-b8-ordering/inventory/rest.csv backend/docs/plans/2026-12-16-b8-ordering/inventory/rpc.csv
sed -n 290,330p backend/internal/modules/payment/internal/charge/service.go
rg -n '^func \(m \*Module\) [A-Z]' backend/internal/modules/payment/payment.go
ls backend/internal/platform/bizcalendar
```

沒有跑測試、沒有起容器、沒有連 Stripe。標「未驗證」的業界說法要在拍板前補查，或者明確接受它們只是二手資料：蝦皮的期限、Shopify 狀態欄位的拆分、Medusa、Saleor 與 Amazon。

## 第 1 輪審查修正對照

| 編號 | 狀態 | 改了什麼 | 怎麼檢查 |
|---|---|---|---|
| R1-1 | fixed | 拿掉「C 是蝦皮的實際模型」與 D1、D13 拿蝦皮當依據的句子；業界基準表的蝦皮列標「未驗證，不作依據」；D5 寫明 C 比只看確認收貨就完成的平台保守 | `rg -n '蝦皮' decision-brief.md`：每一處都帶「未驗證」或「不作依據」 |
| R1-2 | fixed | D5 補 §19 第 1 項但書與《合理例外情事適用準則》§2 的七類（WebFetch J0170012），列進限制帳、終態觸發與「會推翻推薦的事實」 | `rg -n 'J0170012\|七類' decision-brief.md` |
| R1-3 | fixed | D5 改成量化取捨：法定 7 天落在完成前的天數 vs 賣家拿到轉帳的天數（用 t 表示）；寫明解除權是對賣家、從收受起算；A、C 兩案都寫了完成後爭議的處理（退款＋`ReversePaymentTransfer`，餘額不足沒有流程） | D5「選項」表的「完成後的爭議怎麼處理」欄 |
| R1-4 | fixed | D3 點名計畫 D3 列、步驟 10 範圍、驗收與 mutation 要改的字；D13 點名步驟 10、步驟 2、B7 ADR D4／D15／Followup、`couponserver` 刪除後的去向；查 `IssueCompensation`：唯一的非測試呼叫者是 `couponserver/server.go:209`，步驟 9 後零用途 | `rg -n 'IssueCompensation' backend --type go -g '!*_test.go'` 輸出 3 行（呼叫者 1、定義 2） |
| R1-5 | fixed | D5 末尾列出 C 對步驟 3、5、11 的改動：時間欄、完成期限的三種來源、邊界測試與 mutation；D3 用詞對齊 | D5「C 對計畫的改動」段 |
| R1-6 | fixed | D10 的平台券吸收者改引 payment ADR:50 與 B7 ADR D15，標「文件」 | `sed -n 50p docs/adr/2026-11-23-payment-module-charges-refunds-transfers.md` |

## 第 2 輪審查（主 session 修正）

| ID | 嚴重度 | 狀態 | 證明 |
|---|---|---|---|
| R2-1 | nit | fixed | D3 推薦段改為「確認收貨是完成倒數的起點，completed 在倒數屆滿」，與 D5 一致 |
| R2-2 | should | fixed | D6 表「寄回」列寫明結案時期限 = max(原期限, 結案 + 3 天)；步驟 11 驗收要加「原期限已過時不立即完成」的邊界測試 |
| R2-3 | should | fixed | 結論新增 D14，含選項、建議、擋住的步驟 |
