# B8 步驟 8b：website 賣家報價畫面

畫面與第 8 節的決定由 Will 2026-12-23 同意（計畫 D61，ADR `docs/adr/2026-12-23-seller-quote-price-and-withdrawal.md`）。現況段落是 `8581b609b` 讀程式的結果，沒有實跑。

路徑縮寫：
- `proto` = `api/hawkr/procurement/v1alpha1/procurement.proto`
- `side/` = `backend/internal/modules/procurement/internal/sellerside/`
- `web/` = `website/`

## 0. 先看這幾件事（會影響設計）

1. **賣家不一定看得出「我成交了」。** 回應裡沒有「買家接受的是不是我」與訂單編號。停止寫入原因只回第一個成立的，「回覆期限已過」「買家已結束詢價」都排在「已有成交」前面（`side/sellerside.go:96`），所以成交的詢價過了回覆期限會顯示成「期限已過」。
2. **回覆期限過後，仍有效的報價收不回，買家卻還能接受。** 撤回受期限限制（`side/sellerside.go:248`），接受報價的判斷不看回覆期限（`backend/internal/modules/procurement/internal/quote/quote.go:78`、`:90`）。此時只有「婉拒」能擋住接受（程式推得，沒有實跑）。
3. **稅欄位的意思對不起來。** 伺服器一律要求總額 = 貨款 + 運費 + 稅（`side/input.go:138` 起），不論「含稅／未稅」；訂單的商品小計 = 貨款 + 稅（`backend/docs/modules/ordering/contract.md:156`）。買家比較頁卻把 `TAX_EXCLUDED` 顯示成「總額未含稅」。
4. **「能力沿用賣家訂單頁」不能照字面做。** 訂單頁是 `CAP_ORDER_FULFILL`（停權仍可用），詢價六支 API 是 `CAP_MARKETING`（停權、等待刪除時連讀都拒絕）（`side/sellerside.go:24`、`backend/internal/modules/seller/internal/model/capability.go:58`）。
5. **邀請通知沒有連結，也沒有 email。** `rfq_invited` 只有站內與推播，沒設 `DeepLink`（`backend/internal/modules/notification/internal/registry/governance.go:525`）。

## 1. 現況

### 1.1 賣家端 API（`proto:155` 起，共六支）

| 方法 | 輸入 | 回應重點 | 本版用不用 |
|---|---|---|---|
| `ListSellerPublications`（`proto:157`） | `page_size`（0=20，上限 50）、`page_token` | 每筆：`publication`（id、版本、hash、發布時間）、`seller_facing_payload`、`latest_response_status`、`has_draft`、`write_closed_reason`（`proto:1253`） | 用 |
| `GetSellerPublication`（`proto:162`） | `publication_id` | `publication`、`draft`、`latest_response`（只有最新版）、`seller_facing_payload`、`write_closed_reason`（`proto:1277`） | 用 |
| `UpsertSellerResponseDraft`（`proto:168`） | `expected_draft_version`、`draft` | 草稿與版本 | 刪除 |
| `SubmitSellerResponse`（`proto:176`） | `publication_id`、`client_request_id`（UUIDv4）、`expected_publication_version`、`expected_seller_facing_payload_hash`、`expected_seller_response_version`（首次空字串）、`quote`（`proto:1299`） | 新版本；重送回 `replayed=true` | 用（送出與修訂同一支） |
| `WithdrawSellerResponse`（`proto:181`） | `seller_response_id`、`expected_seller_response_version`、`reason_code`（選填 64 字） | 結案狀態；已撤回再撤回回原結果 | 用 |
| `DeclineRfqPublication`（`proto:185`） | `publication_id`、`reason_code` | 結案狀態；不可復原 | 建議用（題 3） |

排序固定為發布時間新到舊（`backend/internal/modules/procurement/db/queries/seller.sql:20`），沒有篩選、搜尋、各狀態筆數。

### 1.2 錯誤與狀態

停止寫入原因 `WriteClosedReason`（`proto:374`），依序回第一個（`side/sellerside.go:96`、`:114`）：

| 順序 | enum | 錯誤 reason | 擋送出 | 擋撤回 |
|---|---|---|---|---|
| 1 | `DECLINED` | `RFQ_DECLINED_BY_SELLER` | 是 | 是 |
| 2 | `REQUESTER_DELETED` | `RFQ_REQUESTER_DELETED` | 是 | 是 |
| 3 | `REQUEST_CLOSED` | `RFQ_REQUEST_CLOSED` | 是 | 是 |
| 4 | `DEADLINE_PASSED` | `RFQ_RESPONSE_DEADLINE_PASSED` | 是 | 是 |
| 5 | `ACTIVE_ACCEPTANCE` | `RFQ_CHECKOUT_ALREADY_ACTIVE`（賣家端不帶訂單編號） | 是 | 是 |
| 6 | `REQUEST_CHANGED` | `RFQ_REQUEST_CHANGED` | 是 | 否 |

其他錯誤：
- `ABORTED`／`VERSION_CONFLICT`，`conflictTarget` = `publication`、`seller_response`、`draft`。
- `INVALID_ARGUMENT` 帶欄位路徑 `quote.*`（`backend/internal/httpapi/sellerprocurement/app.go` 的 `paths`）。
- 同一 `client_request_id` 但內容不同：`INVALID_ARGUMENT`（`client_request_id`）。
- 幣別：報價幣別要等於店家幣別，也要等於買家價格範圍幣別，不換算（`side/submit.go:62`、`side/sellerside.go:78`）。
- `SELLER_SUSPENDED`、缺條件（`SELLER_REQUIREMENT_MISSING`）、`NOT_FOUND`。
- `RFQ_*` 與停權原因已有伺服器中英句子（`backend/internal/httpapi/rpc/internal/text/zh-TW.json:253` 起），畫面用 `errorText` 直接顯示。

回價版本狀態 `SellerResponseStatus`（`proto:364`）：`ACTIVE`、`SUPERSEDED`、`WITHDRAWN`、`EXPIRED`。賣家只拿得到最新版，實際會看到 `ACTIVE`、`WITHDRAWN`、`EXPIRED`。

「能不能做」的伺服器欄位只有 `write_closed_reason`。畫面推導規則：
- 可送出／修訂：`write_closed_reason == UNSPECIFIED`。
- 可撤回：原因是 `UNSPECIFIED`、`REQUEST_CHANGED` 或 `DEADLINE_PASSED`，且最新版狀態是 `ACTIVE`。
- 可婉拒：原因不是 `DECLINED`（伺服器不限制；畫面只在還有意義時顯示，見 §5）。

### 1.3 契約缺口

| # | 缺什麼 | 要加什麼 | 必要性 |
|---|---|---|---|
| G1 | 是否接受了我的報價、對應訂單 | `SellerPublicationListItem` 與 `GetSellerPublicationResponse` 各加 `optional SellerAcceptance acceptance = { string order_no; string seller_response_version; }`，只在本店的回價有進行中接受單時帶值（訂單取消後消失）。不受停止原因順序影響 | 必要 |
| G2 | 通知連結 | `rfq_invited` 加 `DeepLink` = `/seller-center/rfqs/{publication_id}`，更新 golden。不改 proto | 必要 |
| G3 | 清單看不到我報的金額、有效期、版本 | 清單項目加最新版摘要 | 不建議加：最小版點進詳情就看得到 |
| G4 | 清單分頁籤與篩選 | `status` 篩選與筆數 | 不建議加（見預設） |
| G5 | 店家未營業時仍可送報價，買家接受時才回 `RFQ_STORE_NOT_OPEN` | 無 | 只記錄，本版不處理 |

已有、不必加：買家需求全部欄位（`proto:799`）、高低於買家預算的旗標（`outside_buyer_requested_range`，送出後才有）、店家幣別（`hawkr/seller/v1alpha1` 的 `Store.currency_code`）。

## 2. 入口

- 側欄：「營運」群組、「訂單管理」之後加「買家詢價」（`web/features/seller-center/components/sellerNav.tsx:51`）。不叫「詢價」單一詞，也不放在「平台詢問」（`:110`）旁邊，避免混淆。`labelKey` 型別目前只收 `delegationActivity.navLabel`（`:17`），要放寬。
- 不加側欄數字（沒有伺服器筆數）。
- 網址：清單 `/seller-center/rfqs`，詳情 `/seller-center/rfqs/{publicationId}`（en 前綴 `/en`）。
- 能力宣告：`pageCapabilities.ts` 加 `{ prefix: "/seller-center/rfqs", capability: C.MARKETING }`（比照 `:34` 的優惠券）。
- 通知：站內清單只有 `deepLink` 非空才是連結（`web/features/account/screens/notifications/NotificationsClient.tsx:373`、`:418`），現在點邀請只會標已讀。G2 補上。
- 信件：目前沒有邀請信，本步加寄。
- iOS 收到新連結的行為：沒查到。

## 3. 清單畫面

```
買家詢價                                              [重新整理]
共載入 N 筆
┌────────────────────────────────────────────────────────────┐
│ 品項／規格          數量     送達地區      回覆期限   狀態        │
│ 帆布袋              50 件    桃園市中壢區  1/22       待報價  [查看] │
│  米白 40×35cm                                              │
│ 保溫瓶              20 組    台北市大安區  1/10       已報價  [查看] │
│ 紙箱                300 箱   台中市西屯區  1/02       期限已過 [查看] │
└────────────────────────────────────────────────────────────┘
                        [載入更多]
```

- 欄位：品項（下方一行規格，截斷）、數量＋單位、送達地區、回覆期限（日期）、狀態、查看。手機用 `SellerMobileDisclosureList`。
- 不做分頁籤、搜尋、排序選項。順序照伺服器（新到舊），每頁 20，「載入更多」（同訂單頁 `useInfiniteQuery`）。
- 狀態標籤（由上而下取第一個成立）：
  1. 有 `acceptance` → 已成交
  2. `DECLINED` → 已婉拒
  3. `REQUESTER_DELETED`、`REQUEST_CLOSED` → 買家已結束
  4. `ACTIVE_ACCEPTANCE` → 已由其他報價成交
  5. `latest_response_status == WITHDRAWN` → 已撤回
  6. `EXPIRED` → 報價已過期
  7. `DEADLINE_PASSED` 且沒有正式報價 → 期限已過
  8. `REQUEST_CHANGED` → 需求已變更
  9. `ACTIVE` → 已報價（清單拿不到版本號，不分「已修訂」）
  10. 其餘 → 待報價
- 空狀態：`SellerEmptyState` 新增 `rfqs` 變體：「目前沒有詢價／買家邀請你的店家報價時，會出現在這裡。」
- 讀取失敗：同訂單頁，`errorText` 加「重試」；第一頁失敗不顯示空表；載入更多失敗保留已載入列，重試只抓下一頁。
- 載入中：比照 `SellerOrdersSkeletonRows` 的骨架列。

## 4. 詢價內容與報價表單

獨立頁面（不用訂單頁的抽屜：表單長、要能從通知直接開）。

```
← 買家詢價                                             [狀態標籤]
[狀態橫幅：只有非「可報價」時出現]
┌ 買家需求 ──────────────────┐ ┌ 你的報價 ───────────────────┐
│ 品項  帆布袋（分類名稱）        │ │ 供貨數量 [50] 件                │
│ 規格  米白 40×35cm（純文字）    │ │ 貨款 NT$[      ]              │
│ 數量  50 件                 │ │   約 NT$180／件                 │
│ 參考圖 [▢][▢][▢]            │ │ 運費 NT$[      ]              │
│ 送達地區 桃園市中壢區          │ │ ─────────────              │
│ 希望到貨日 2027/1/30         │ │ 總金額        NT$ 9,200        │
│ 預算  每 1 件 NT$150–200     │ │ 付款後幾個工作日出貨 [   ]（1–30） │
│ 回覆期限 2027/1/22 23:59     │ │ 預計到貨日（選填） [日期]          │
│ 替代品 [只接受完全相符]         │ │ 報價有效 [14 天]                │
│ 補充說明 …                  │ │ 規格說明（選填） [        ] 0/1000 │
└─────────────────────────┘ │ 與需求的差異（選填）[      ] 0/1000 │
                              │ 交易條件（選填）[        ] 0/1000 │
                              │ [婉拒詢價]            [送出報價]     │
                              └──────────────────────────────┘
```

手機單欄：需求在上、表單在下。

### 4.1 買家需求欄位（`proto:799`）

| 顯示 | 欄位 | 缺值 |
|---|---|---|
| 品項 | `item`、`item_label` | — |
| 規格 | `spec`，純文字、網址不做連結 | 不顯示該列 |
| 數量、單位 | `quantity`、`unit`（用 `common.Unit` 目錄） | 未提供 |
| 參考圖 | `reference_images`，`AppImage`，點開放大；`image` 不帶值顯示「買家已移除」 | 空清單不顯示 |
| 送達地區 | `delivery_area`：國家、行政區、城市。有平台資料集的國家把代碼轉成名稱，其他國家直接顯示儲存的文字；沿用網站既有的地址顯示函式，不只處理台灣 | 未提供 |
| 希望到貨日 | `delivery_date` | 不顯示 |
| 預算 | `buyer_requested_range`（單價） | 不顯示 |
| 回覆期限 | `response_deadline`，用網站現行的日期顯示函式 | 不顯示 |
| 只接受完全相符 | `exact_match_required` | false 顯示「可提替代品」 |
| 補充說明 | `buyer_note` | 不顯示 |

### 4.2 輸入欄位

| 欄位 | 契約欄位 | 規則 | 預設（首次／修訂） |
|---|---|---|---|
| 供貨數量 | `offered_quantity` | 整數 1–1,000,000；單位沿用需求、不可改。與需求數量不同時欄位下提示 | 需求數量／上一版 |
| 貨款 | `goods_amount` | 整數元、必填、≥1（伺服器允許 0，本版畫面不開放） | 空／上一版 |
| 運費 | `shipping_amount` | 整數元、必填、可 0 | 空／上一版 |
| 總金額 | `total_amount` | 唯讀，前端加總 | — |
| 處理天數 | `handling_days` | 整數 1–30，必填 | 空／上一版 |
| 預計到貨日 | `promised_delivery_time` 改成日曆日 `promised_delivery_date`（`google.type.Date`，收件地的日期，沒有時區） | 選填，不早於今天 | 空／上一版 |
| 有效期 | `valid_until_time` 的輸入改成 `valid_days` | 必填，選 7、14、30、60、90 天，從送出那一刻起算，由伺服器算出到期時間；不靠任何時區的「當日」 | 14 天／14 天 |
| 規格說明 | `spec_note` | 選填 ≤1000 字 | 空／上一版 |
| 與需求的差異 | `deviation_disclosure` | 選填 ≤1000 字；「只接受完全相符」時欄位保留，上方提示 | 空／上一版 |
| 交易條件 | `terms_note` | 選填 ≤1000 字 | 空／上一版 |
| 回價方式 | `response_type` | 不顯示，固定 `MANUAL_QUOTE`（修訂沿用上一版） | — |

其他：
- 「約 NT$N／件」= 貨款÷供貨數量四捨五入（重用 `roundedUnitPrice`），不另存。
- 超出預算的提示用和伺服器相同的整數比較（`quote.go:108`），只提示、不擋。
- 總價只呈現一個「總金額」，下方注明「買家結帳時付這個金額」。
- 店家幣別與預算幣別不同：表單停用，顯示「報價的幣別與買家要求的價格範圍幣別不同，無法報價」。
- 欄位錯誤用 `submitError`／`fieldMessage` 掛到對應欄位（同 `ShipOrderDialog`）。

### 4.3 送出前確認

```
┌ 確認送出報價 ─────────────┐
│ 帆布袋  50 件              │
│ 貨款 NT$9,000（約 NT$180／件）│
│ 運費 NT$200               │
│ 總金額 NT$9,200           │
│ 付款後 5 個工作日內出貨        │
│ 有效至 2027/1/15 23:59     │
│ 買家可在有效期內直接接受並付款，   │
│ 你的訂單會隨即成立。           │
│        [返回修改] [確認送出]   │
└──────────────────────┘
```

修訂時標題「確認修訂報價」，加「舊版本會失效」。

### 4.4 送出結果不明

適用：連不到、逾時、`UNAVAILABLE`、`INTERNAL` 等無法確定伺服器有沒有寫入的錯誤。
- 鎖住表單，顯示「無法確認報價是否送出」。
- 「重新送出」：同一個 `client_request_id`、同一份請求（含當時的 `expected_*`）。已寫入時伺服器回原版本（`side/submit.go:126`）。
- 「查看目前狀態」：重讀詳情；版本號比送出前高就是已送出。仍沒有就解鎖表單、保留輸入，下次送出換新 id。
- 不必像結帳那樣把請求存起來跨重整：重整後詳情就是事實，且 `expected_seller_response_version` 會擋掉重複版本。
- 明確拒絕：停止原因 → 重讀詳情、顯示伺服器句子與橫幅；`VERSION_CONFLICT` → `useVersionConflict` 重讀、保留輸入、要賣家再按一次（契約要求不得靜默重送）。
- 撤回與婉拒是目標狀態方法，失敗直接重試。

## 5. 各狀態看到什麼、能按什麼

| 狀態 | 判斷 | 橫幅 | 表單／報價 | 按鈕 |
|---|---|---|---|---|
| 未報價 | 無 `latest_response`、原因 UNSPECIFIED | 無 | 空表單 | 送出報價、婉拒詢價 |
| 已報價 | 版本 1、`ACTIVE` | 「已送出報價，買家可在 {有效期} 前接受。」 | 唯讀摘要 | 修訂報價、撤回報價、婉拒詢價 |
| 已修訂 | 版本 >1、`ACTIVE` | 同上，加「第 N 版」 | 唯讀摘要 | 同上 |
| 已撤回 | `WITHDRAWN`、可寫 | 「你已撤回這份報價。」 | 唯讀摘要（上一版） | 重新報價、婉拒詢價 |
| 報價已過期 | `EXPIRED`、可寫 | 「報價已過有效期限。」 | 唯讀摘要 | 重新報價、婉拒詢價 |
| 買家已接受我 | 有 `acceptance` | 「買家已接受你的報價。」 | 唯讀，標接受的版本 | 查看訂單（`/seller-center/orders?focus={order_no}`） |
| 被別家成交 | `ACTIVE_ACCEPTANCE`、無 `acceptance` | 「買家已接受其他報價。若該訂單取消，這裡會重新開放。」 | 唯讀 | 無 |
| 期限已過、沒報價 | `DEADLINE_PASSED` | 「回覆期限已過，不能再報價。」 | 不顯示表單 | 無 |
| 期限已過、有效報價在外 | `DEADLINE_PASSED`、`ACTIVE` | 「回覆期限已過，不能修訂；買家仍可在 {有效期} 前接受，你也可以撤回。」 | 唯讀 | 撤回報價 |
| 需求已變更 | `REQUEST_CHANGED` | 「買家修改了需求，這份詢價暫時不能報價。畫面是當時發布的內容。」 | 唯讀 | 撤回報價（有 `ACTIVE` 時）、婉拒詢價 |
| 買家結束詢價／帳號已刪 | `REQUEST_CLOSED`、`REQUESTER_DELETED` | 伺服器句子同義的目錄句 | 唯讀 | 無 |
| 已婉拒 | `DECLINED` | 「你已婉拒這筆詢價。」 | 唯讀 | 無 |
| 店家停權 | 能力缺 `NOT_SUSPENDED` | 整頁 `SellerSuspendedNotice`，清單與詳情都看不到 | — | — |
| 等待刪除 | 能力缺 `NOT_PENDING_DELETION` | 同上機制 | — | — |
| 代行中 | 代行區 `/adm/{sessionId}` | 詢價不在代行範圍：代行區沒有這頁、側欄不出現。店主自己的畫面不受影響 | — | — |

撤回確認：「撤回後買家不能接受這份報價。之後仍可重新報價。」
婉拒確認：「婉拒後不能再對這筆詢價報價，已送出的報價也不能被接受。無法復原。」
`reason_code` 本版不提供輸入（伺服器只存不解析、沒有讀取處）。

修訂：按「修訂報價」就地把摘要換成帶入上一版的表單，有「取消」。
離開頁面時有未送出的輸入：本版沒有草稿，用瀏覽器離開提示（現有共用做法沒查到）。

## 6. 文案

規則（根目錄 `AGENTS.md`、`docs/conventions/ui-text-catalog.md`）：由 enum 決定的分支文字進共用目錄；一般頁面文字放 `web/messages/*.json` 的新命名空間 `sellerRfqs`。

### 6.1 已存在、直接用

- 單位 `common.Unit.*`。
- `RFQ_*`、`SELLER_SUSPENDED`、幣別不符的伺服器句子。
- 通知標題與內文 `rfq_invited.*`、偏好類別「詢價邀請」。
- 注意：伺服器句子用「回價期限」，畫面用「回覆期限」。建議把伺服器句改成「回覆期限」。

### 6.2 要進共用目錄（新增）

名詞 `procurement.SellerResponseStatus.*`：

| 值 | zh-TW | en |
|---|---|---|
| ACTIVE | 已報價 | Quoted |
| SUPERSEDED | 已被新版本取代 | Superseded |
| WITHDRAWN | 已撤回 | Withdrawn |
| EXPIRED | 報價已過期 | Quote expired |

`procurement.WriteClosedReason.seller_label.*` 與 `.seller_banner.*`（UNSPECIFIED 不能當 key，「待報價」「已成交」放頁面文案）：

| 值 | 標籤 zh / en | 橫幅 zh / en |
|---|---|---|
| DECLINED | 已婉拒 / Declined | 你已婉拒這筆詢價。 / You declined this request. |
| REQUESTER_DELETED | 買家已結束 / Closed by buyer | 買家已刪除帳號，這筆詢價不再收報價。 / The buyer deleted their account. This request no longer accepts quotes. |
| REQUEST_CLOSED | 買家已結束 / Closed by buyer | 買家已結束這筆詢價。 / The buyer closed this request. |
| DEADLINE_PASSED | 期限已過 / Deadline passed | 回覆期限已過，不能送出或修訂報價。 / The response deadline has passed. You can't send or revise a quote. |
| ACTIVE_ACCEPTANCE | 已由其他報價成交 / Another quote accepted | 買家已接受其他報價。若該訂單取消，這裡會重新開放。 / The buyer accepted another quote. This reopens if that order is cancelled. |
| REQUEST_CHANGED | 需求已變更 / Request changed | 買家修改了需求，目前不能報價。以下是發布當時的內容。 / The buyer changed the request, so you can't quote now. Shown below is the published version. |

有 `acceptance` 時不用 `ACTIVE_ACCEPTANCE` 的句子。期限已過但報價仍有效時另加一個含有效期參數的 variant。

### 6.3 頁面文案（`sellerRfqs`）

| key | zh-TW | en |
|---|---|---|
| navLabel / title | 買家詢價 | Buyer requests |
| loaded | 已載入 {count} 筆 | {count} loaded |
| columns.* | 品項、數量、送達地區、回覆期限、狀態、操作 | Item, Quantity, Delivery area, Respond by, Status, Actions |
| view / refresh / loadMore / retry | 查看、重新整理、載入更多、重試 | View, Refresh, Load more, Retry |
| pending | 待報價 | Awaiting quote |
| won | 已成交 | Accepted |
| wonBanner / viewOrder | 買家已接受你的報價。／查看訂單 | The buyer accepted your quote. / View order |
| emptyTitle | 目前沒有詢價 | No requests yet |
| emptyBody | 買家邀請你的店家報價時，會出現在這裡。 | Requests appear here when a buyer invites your store to quote. |
| requestTitle / quoteTitle | 買家需求／你的報價 | Buyer's request / Your quote |
| spec、referenceImages、imageRemoved | 規格、參考圖、買家已移除 | Specifications, Reference images, Removed by buyer |
| deliveryDate、budget、note | 希望到貨日、預算、補充說明 | Needed by, Budget, Notes |
| budgetValue | 每 1 {unit} {low}–{high} | {low}–{high} per {unit} |
| exactOnly / substituteOk | 只接受完全相符／可提替代品 | Exact match only / Substitutes allowed |
| notProvided | 未提供 | Not provided |
| quantity | 供貨數量 | Quantity offered |
| quantityDiffers | 買家需要 {count} {unit} | The buyer asked for {count} {unit} |
| goods / shipping / total | 貨款／運費／總金額 | Goods / Shipping / Total |
| totalHint | 買家結帳時付這個金額 | The buyer pays this amount at checkout |
| unitPrice | 約 {price}／{unit} | About {price} per {unit} |
| outsideBudget | 單價超出買家預算範圍 | Unit price is outside the buyer's budget |
| handlingDays | 付款後幾個工作日內出貨 | Business days to ship after payment |
| promisedDate | 預計到貨日（選填） | Expected delivery date (optional) |
| validDays / validUntil | 報價有效天數／報價有效至 | Quote valid for / Quote valid until |
| specNote / deviation / terms | 規格說明（選填）／與需求的差異（選填）／交易條件（選填） | Specification notes / Differences from the request / Terms (all optional) |
| exactHint | 買家只接受完全相符的品項 | The buyer only accepts an exact match |
| send / revise / resend / requote | 送出報價／修訂報價／重新送出／重新報價 | Send quote / Revise quote / Send again / Quote again |
| withdraw / decline | 撤回報價／婉拒詢價 | Withdraw quote / Decline request |
| version | 第 {n} 版 | Version {n} |
| quotedBanner | 已送出報價，買家可在 {time} 前接受。 | Quote sent. The buyer can accept it until {time}. |
| withdrawnBanner / expiredBanner | 你已撤回這份報價。／報價已過有效期限。 | You withdrew this quote. / This quote has expired. |
| confirmSendTitle / confirmReviseTitle | 確認送出報價／確認修訂報價 | Send this quote? / Send the revised quote? |
| confirmSendBody | 買家可在有效期內直接接受並付款，訂單會隨即成立。 | The buyer can accept and pay while the quote is valid, which creates an order. |
| confirmReviseExtra | 舊版本會失效。 | The previous version will no longer be valid. |
| confirmWithdraw | 撤回後買家不能接受這份報價。之後仍可重新報價。 | The buyer won't be able to accept it. You can quote again later. |
| confirmDecline | 婉拒後不能再對這筆詢價報價，已送出的報價也不能被接受。無法復原。 | You can't quote on this request again, and any quote you sent can't be accepted. This can't be undone. |
| back / confirm / cancel | 返回修改／確認送出／取消 | Back / Confirm / Cancel |
| unknownTitle / checkStatus | 無法確認報價是否送出／查看目前狀態 | We couldn't confirm the quote was sent / Check status |
| sent / withdrawn / declined（toast） | 報價已送出／報價已撤回／已婉拒詢價 | Quote sent / Quote withdrawn / Request declined |

`toast` 與標籤由 `latest_response_status` 決定分支時，用 6.2 的目錄名詞，不在頁面另寫。`quotedBanner` 等三句也是依狀態分支，實作時放目錄的 variant（`SellerResponseStatus.seller_banner.*`），表列在此只為給字面。

詞彙表要補：詢價、報價（契約與伺服器稱「回價」）、回覆期限、有效期限、貨款、撤回、婉拒。

## 7. 元件

重用：
- `SellerPageShell`、`SellerEmptyState`（加變體）、`SellerMobileDisclosureList`、`ScrollableTableRegion`、訂單頁的表格樣式
- `Dialog`、`Input`、`Textarea`、`DatePicker`、`Button`（`components/ui`）
- `AppImage`、`TruckSpinner`、`useNotificationToast`、`useVersionConflict`、`submitError`／`errorText`
- `roundedUnitPrice`、`formatTwdAmount`、`unit-label`（`features/procurement-assistant`）
- `formatTaipeiDateTime`（`lib/date/taipei.ts`，全站現行的時間顯示；依使用者時區顯示是計畫的延後項）
- `lib/connect/procurement.ts`（加賣家 client）

新建（都是功能元件，不是新的基礎元件）：清單頁、詳情頁、買家需求卡、報價表單、報價摘要、資料 hook。買家比較頁的明細綁買家型別與寫死中文，不直接重用。

## 8. 決定（Will 2026-12-23）

1. **稅**：賣家不填稅，畫面不寫含稅或未稅；契約、資料表、比價與結帳頁刪掉 `tax_amount`、`tax_inclusion_basis`，總額 = 貨款 + 運費。稅之後由平台在結帳時計算，不在本步。
2. **撤回**：不受回覆期限限制，有效且還沒被接受的報價都能撤回；期限仍限制送出與修訂。
3. **婉拒詢價**：做。
4. **草稿**：不做，並刪掉沒有畫面使用的草稿 API、資料與 `has_draft`。
5. **邀請 email**：加寄，與站內通知、推播並行，沿用詢價類別的通知偏好。

直接補的缺口：賣家看得出接受的是自己並連到訂單（G1）；通知連到那筆詢價（G2）。

### 其餘預設

- 側欄名稱「買家詢價」、放「營運」群組、不加數字。
- 詳情用獨立頁面。
- 清單不分籤、不搜尋，新到舊、載入更多。
- 有效期用天數選擇，預設 14 天；回價方式固定自行報價；不填原因代碼。
- 貨款畫面要求至少 1 元。付款最低金額（`PAYMENT_AMOUNT_TOO_SMALL`）對報價訂單的影響沒查到。
- 供貨數量可與需求不同，只提示。
- 不開放代行（A10 沒有詢價範圍）。
- 能力用 `CAP_MARKETING`（照後端現況，不沿用訂單頁的履約能力）。

## 9. 實作範圍估計

後端：
- `proto`：`SellerAcceptance`（G1）；刪稅與草稿；重生各端生成物。稅與草稿的 migration、回價 hash、訂單建立、買家比價與結帳頁一起改。
- `side/read.go`、`db/queries/seller.sql`（清單批次查本店接受單）、`internal/httpapi/sellerprocurement/convert.go`、`procurement/internal/model`。
- `notification/internal/registry/governance.go`：`DeepLink`、email 通道與信件文字。
- `uitext/catalog/zh-TW.json`、`en.json`，`make uitext`。
- `side/sellerside.go` 的 `checkWithdrawable`、`backend/docs/modules/procurement/seller-side.md`。
- 修正過時敘述（見文末）。

website：
- 新增 `app/[locale]/(seller)/seller-center/rfqs/page.tsx`、`rfqs/[publicationId]/page.tsx`、`features/seller-center/rfqs/*`、`lib/hooks/useSellerRfqs.ts`。
- 修改 `sellerNav.tsx`、`SellerCenterShell.tsx`（labelKey）、`pageCapabilities.ts`、`SellerEmptyState.tsx`、`lib/connect/procurement.ts`、`lib/query/keys`、`messages/{zh-TW,en}.json`、`styles/features/seller-center.css`。
- `docs/conventions/user-facing-terminology-glossary.md`。

單元測試要點與對應 mutation（`mutation/b8-8b.json`）：

| 行為 | mutant（要變紅） |
|---|---|
| 總金額與送出欄位換算 | 總額漏加運費；`offered_quantity` 改送需求數量 |
| 有效期由伺服器從送出時間起算 | 改用需求的回覆期限起算 |
| 結果不明的重送 | 重送換新的 `client_request_id` |
| 版本衝突 | 改成自動重送；清掉輸入 |
| 按鈕顯示 | `REQUEST_CHANGED` 不給撤回；停止寫入時仍顯示送出 |
| 狀態標籤優先序 | 有 `acceptance` 卻顯示期限已過 |
| 修訂帶 `expected_seller_response_version` | 送空字串 |
| 後端 G1 | 別家的接受單也帶出；取消後仍帶出 |
| 通知連結 | 拿掉 `DeepLink` |

e2e（Playwright、mock 回應，只在 CI）：
1. 清單 → 詳情 → 填表 → 確認 → 送出，檢查送出的請求內容。
2. 修訂與撤回。
3. 送出連線中斷 → 重新送出帶同一個 id。
4. 版本衝突保留輸入。
5. 各停止原因的橫幅與按鈕。
6. 停權看到停權告示、不打詢價 API。
7. 買家接著在比較頁看到並接受（沿用 `tests/e2e/quote-checkout.spec.ts` 與 `helpers/mock-procurement-rfq.ts`）。

限制：計畫驗收「賣家報價後，買家能在報價比較看到並接受」在 mock e2e 只能各自驗兩端畫面，跨角色的資料流要靠後端 integration 測試。

## 10. 讀到、和本草稿或彼此矛盾的地方

1. `backend/docs/modules/seller/lifecycle.md:27` 與 procurement 宣告說明寫「停權的店讀得到、寫不了」；程式與測試是讀也拒絕（`side/sellerside_integration_test.go:745`），同表的停權欄也是 ✗。
2. `proto` 的 `SubmitSellerResponse` 註解寫「幣別一律是 TWD，伺服器補上」；實際由請求的 `Money` 帶入並比對店家與預算幣別（`convert.go:68`、`side/submit.go:62`）。
3. `proto` 的 `TaxInclusionBasis` 註解（含稅／另計）和金額恆等式、訂單小計算法對不起來，隨欄位刪除消失。
4. 計畫 8b（`backend/docs/plans/2026-12-16-b8-ordering.md:310`）寫「能力與代行規則沿用賣家訂單頁」；能力不同、詢價也不在代行範圍。
5. `rfq-general-goods.md`「賣家報價」寫「稅、有效期不變」，結帳線框有獨立「稅」列：稅的部分由本檔取代。
6. `web/PRODUCT.md:28`、`:35` 仍寫 48 小時詢價、24 小時比較、含「包裝」欄位；現行是回覆期限預設 30 天、有效期上限 90 天、包裝已刪。
7. 買家比較頁把 `spec_note` 標成「驗貨說明」（`web/features/procurement-assistant/BuyerQuoteComparison.tsx` 約 `:108`），契約意思是「規格補充說明」；賣家畫面用「規格說明」的話兩邊要對齊（建議買家端改）。該頁的標籤多為寫死中文。
8. 伺服器句子用「回價期限」，買家與本草稿用「回覆期限」。
