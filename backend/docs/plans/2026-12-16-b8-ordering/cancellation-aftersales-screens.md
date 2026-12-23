# 步驟 10、11 的流程與畫面（Will 2026-12-23 同意）

規則與理由見 ADR `docs/adr/2026-12-23-aftersales-limits-without-platform-ruling.md`；與本檔不一致時以 ADR 為準。

## 1. 流程與狀態

### 訂單主狀態
```
待付款 ──付款──> 待出貨 ──賣家出貨──> 已出貨 ──期限到且無未結案售後──> 已完成（撥款）
  └──取消──────────┴──取消──> 已取消
```

### 取消
| 情況 | 誰 | 結果 | 自動 |
|---|---|---|---|
| 待付款 | 買家／停權／逾時 | 同次結帳待付款單一起取消，還庫存與券 | 30 分鐘未付款 |
| 待出貨 | 買家免原因（詢價訂單付款後不行）；賣家必填原因 | 全額退款、還庫存與券 | 超過出貨期限自動取消 |
| 已出貨以後 | 不可取消 | 走售後；賣家可主動退款 | — |

### 退貨
| 狀態（顯示文字） | 買家能做 | 賣家能做 | 期限到了 |
|---|---|---|---|
| 等待賣家回覆 REQUESTED | 撤回 | 同意退貨、免寄回直接退款；`CHANGE_OF_MIND`、`OTHER` 可拒絕 | 3 天→視為同意 |
| 請寄回商品 APPROVED | 填寄回物流 | — | 7 天→逾期未寄回 |
| 寄回中 SHIPPED_BACK | 看進度 | 確認收貨並填退款額（最少 50%）；「還沒收到」可延長一次 14 天 | 寄回＋最長配送天數＋7 天→視為收到、全額退款 |
| 已退款 RECEIVED | — | — | 終態 |
| 賣家已拒絕 REJECTED | 完成前可再申請 | — | 完成期限＝max(原期限, 結案＋3 天) |
| 已撤回 WITHDRAWN／逾期未寄回 LAPSED | 完成前可再申請 | — | 同上 |

### 未收到
| 狀態 | 買家能做 | 賣家能做 | 期限到了 |
|---|---|---|---|
| 等待賣家回覆 REPORTED | 撤回；確認收貨時自動撤回 | 同意退款、拒絕附理由 | 3 天→視為同意、全額退款 |
| 已退款 APPROVED | — | — | 終態 |
| 賣家已拒絕 REJECTED | 完成前可再報 | — | 完成期限＝max(原期限, 拒絕＋7 天) |

### 退款結果（各種來源共用，只向 payment 讀）
| 顯示 | 條件 |
|---|---|
| 退款處理中 / Refund in progress | 已產生退款但查不到，或 PENDING／REFUNDING |
| 已退款 {金額} / Refunded {amount} | SUCCEEDED |
| 退款未完成，請聯絡客服 / Refund not completed. Please contact support. | FAILED／ANOMALY |

全額退款後訂單仍是「已出貨」直到期限到（N5）。畫面加「已退款」標籤並隱藏「確認收貨」。


## 2. 畫面

版面沿用步驟 8 的訂單頁；按鈕與標題用 `Button`、`Dialog`、`Textarea`、`Dropdown`、`Input`；所有錯誤走 `errorText`／`actionErrorText`。enum 文字進共用文案目錄。

### 共用狀態（每個送出動作都適用，下面各畫面只列差異）
| 狀態 | 中文 | English |
|---|---|---|
| 處理中（按鈕 loading、Dialog 不可關） | 送出中… | Submitting… |
| 狀態已變 `AFTER_SALE_STATUS_INVALID`／`ORDER_STATUS_INVALID` | 這筆訂單的狀態已經改變，已為你重新整理。 | This order has changed. We've refreshed it. |
| 結果不明（逾時、斷線） | 無法確認是否送出成功。請重新整理查看，再決定要不要重送。[重新整理] | We couldn't confirm the result. Refresh before trying again. |
| 讀取中 | 載入中… | Loading… |
| 讀取失敗（`ErrorState`） | 讀取失敗 [重試] | Couldn't load. [Retry] |

「結果不明」要安全重送，新增的寫入方法都要冪等（重送回第一次結果，同 `ConfirmReceipt`）。

### 2.1 買家取消（`Dialog`，仿 `ConfirmReceiptDialog`）
入口：訂單詳情橫幅（`OrderDetailClient` 的 `StatusBanner`）與 `OrderQuickActionDrawer`。
```
┌ 取消訂單？ ─────────────────────────┐
│ 款項 NT$ 660 會全額退回原付款方式。 │
│ 取消後無法復原。                    │
│              [先不要]  [取消訂單]   │
└─────────────────────────────────────┘
```
| 狀態 | 中文 | English |
|---|---|---|
| 已付款內文 | {金額} 會全額退回原付款方式。取消後無法復原。 | {amount} will be refunded to your original payment method. This can't be undone. |
| 待付款內文（多店） | 同一次結帳中尚未付款的訂單會一併取消。 | Unpaid orders from the same checkout will also be cancelled. |
| 剛好已出貨 | 賣家已經出貨，無法取消。收到後可申請退貨。 | The seller has shipped this order, so it can't be cancelled. |
| 剛好逾時／已取消 | 訂單已經取消。 | This order is already cancelled. |
| 已付款的詢價訂單 | 這是依你的需求報價的訂單，付款後請聯絡賣家取消。[聊聊] | This is a made-to-quote order. Ask the seller to cancel it. [Chat] |
| 空 | 不適用 | — |

賣家取消（同一個 `Dialog` 樣式，加必填 `Textarea` 500 字）：
標題「取消這筆訂單？」/ Cancel this order?；欄位「取消原因（買家看得到）」/ Reason (visible to the buyer)；空值「請填寫取消原因」/ Enter a reason.；說明「會全額退款給買家。」/ The buyer gets a full refund.

### 2.2 買家申請（改寫 `ReturnClient`，路由 `/account/orders/[orderNo]/return`）
詳情橫幅下加次要按鈕「有問題？」/ Problem with this order?
```
申請售後   O7K…
┌ 發生什麼事？ ─────────────────────────┐
│ ( ) 我還沒收到包裹                    │
│ (•) 我收到了，想退貨退款              │
└───────────────────────────────────────┘
┌ 退貨原因 [商品有瑕疵 ▾]               │
│ 補充說明（選填） [_________ 0/2000]   │
│ 照片（最多 3 張，送出後不能補） [+][+]│
└───────────────────────────────────────┘
整筆訂單退貨。賣家 3 天內沒回覆視為同意。
                 [返回]  [送出申請]
```
元件：`AfterSalePhotoUploader`（上傳要改用 `SECURE` 私有資產；現在預設走公開圖片，證據照可能含地址個資）、`Dropdown`、`Textarea`。選「未收到」時只留說明欄。舊版「說明最少字數」拿掉（N6 選填）。

| 原因 | 中文 | English |
|---|---|---|
| DEFECTIVE | 商品有瑕疵或損壞 | Damaged or defective |
| WRONG_ITEM | 寄錯商品 | Wrong item sent |
| NOT_AS_DESCRIBED | 與描述不符 | Not as described |
| CHANGE_OF_MIND | 不想要了 | Changed my mind |
| OTHER | 其他 | Other |

| 狀態 | 中文 | English |
|---|---|---|
| 不能申請（空狀態，`EmptyStatePanel`）`AFTER_SALE_NOT_ALLOWED` | 這筆訂單目前不能申請售後。 | This order isn't eligible for a return or claim. |
| 逾期（已完成） | 申請期限已過。仍有問題請聯絡賣家。 | The request window has closed. Contact the seller. |
| 已有未結案 `AFTER_SALE_ALREADY_OPEN` | 這筆訂單已有處理中的申請。[查看] | A request is already open. [View] |
| 照片超過 | 最多 3 張照片 | Up to 3 photos |
| 照片上傳失敗 | 照片上傳失敗，請重試 | Upload failed. Try again. |
| 未收到、未到可回報日 | 預計 {日期} 前送達，之後仍未收到才能回報。 | You can report it after {date}. |

### 2.3 買家看進度與填寄回物流（沿用 `account/after-sales/[id]`）
```
退貨申請   [請寄回商品]
AfterSaleProgress: 申請 ─ 賣家同意 ─ 寄回 ─ 退款
┌ 請在 12/30 前寄出（剩 6 天） ────────┐  ← ShipBackDeadlineCountdown
│ 寄到：王小明 0912… 100 台北市… [複製]│
│ 運費：賣家負擔（附退貨單 [下載]）    │
│ 物流公司 [▾]  追蹤號碼 [__________]  │  ← 欄位同 ShipOrderDialog；有退貨單時不顯示
│                        [我已寄出]    │
└──────────────────────────────────────┘
有退貨單（Will 2026-12-23 同意，ADR 2026-12-23-seller-paid-return-label）：「運費：賣家負擔」、[下載退貨單]、退貨單的物流公司與追蹤號，只留 [我已寄出]。沒有退貨單時顯示「運費：買家負擔」並照舊填物流。
你的申請：原因、說明、照片（AfterSaleEvidenceGrid）
[撤回申請]（只在賣家回覆前）
```
| 狀態 | 中文 | English |
|---|---|---|
| 等待回覆（瑕疵、寄錯、與描述不符） | 賣家要在 {時間} 前回覆，逾時將直接全額退款，不用寄回。 | The seller has until {time} to reply, or you're refunded in full and keep the item. |
| 等待回覆（改變心意、其他） | 賣家要在 {時間} 前回覆，逾時視為同意，寄回運費由你負擔。 | The seller has until {time} to reply, or the request is approved and you pay return shipping. |
| 等待回覆（未收到） | 賣家要在 {時間} 前回覆，逾時視為同意。 | The seller has until {time} to reply, or the request is approved. |
| 被拒 | 賣家拒絕了申請：{理由}。訂單完成前可以再申請。 | The seller declined: {reason}. You can request again before the order completes. |
| 寄回中 | 賣家要在 {時間} 前確認收貨，逾時將全額退款。 | If the seller doesn't confirm by {time}, you'll be refunded in full. |
| 逾期未寄回 | 超過寄回期限，申請已取消。 | The return deadline passed and the request was closed. |
| 撤回 | 你已撤回申請。 | You withdrew this request. |
| 部分退款 | 已退款 {金額}。賣家說明：{理由} | Refunded {amount}. Seller's note: {reason} |
| 追蹤號空白 | 請輸入追蹤號碼 | Enter a tracking number |
| 撤回確認框 | 撤回這次申請？訂單完成前仍可再申請。 | Withdraw this request? |

未收到的進度頁同版型，少寄回區塊。

### 2.4 賣家處理
列表：`SellerOrdersPage` 加第四個分頁「售後」/ Returns & claims（`orderTabs.ts`），首頁計數連到這裡。空：「目前沒有待處理的售後」/ No open requests.
```
| 訂單 | 買家 | 類型 | 狀態         | 回覆期限 | 操作   |
| O7K… | 王…  | 退貨 | 等待你回覆   | 剩 2 天  | [處理] |
```
處理放在訂單詳情抽屜（`SellerOrderDetailDrawer`＋詳情頁）新增一個區塊：
```
┌ 退貨申請（請在 12/26 前回覆） ───────┐
│ 原因：商品有瑕疵  說明…  [照片][照片]│
│        [拒絕]  [免寄回直接退款] [同意退貨]
└──────────────────────────────────────┘
同意退貨 Dialog：
  退貨地址 [帶入店家地址，可改]   寄回運費 (•)我負擔 ( )買家負擔
  退貨單（只在賣家負擔時；三類賣家責任原因固定賣家負擔）
    由你付運費，請附上已付款的退貨單，買家會用它寄回。不想附的話，可以改選「免寄回直接退款」。
    [上傳退貨單（圖片或 PDF）]  物流公司 [▾]  追蹤號碼 [______]   三者必填
  （Will 2026-12-23 同意，ADR 2026-12-23-seller-paid-return-label）
已同意後的區塊：[下載退貨單]、退貨單物流公司與追蹤號；代行者看不到檔案連結；退貨單不列入照片。
拒絕 Dialog：
  拒絕原因（必填，買家看得到）[______ 0/500]
寄回中：
┌ 買家已寄出：黑貓 1234（12/27） ──────┐
│ 請在 {時間} 前確認，逾時全額退款     │
│ [還沒收到]        [確認收到]   │
└──────────────────────────────────────┘
確認收到 Dialog：
  退款金額 [ 660 ] / 最多 NT$ 660     (•)全額 ( )部分
  扣款原因（少於全額必填）[______]  檢查照片 [+]
                         [取消] [確認並退款]
```
| 狀態 | 中文 | English |
|---|---|---|
| 狀態字 | 等待你回覆／等待買家寄回／寄回中，待你確認／已退款／已拒絕／買家已撤回／買家逾期未寄回 | Needs your reply / Waiting for return / In transit, confirm receipt / Refunded / Declined / Withdrawn / Not returned in time |
| 拒絕原因空白 | 請填寫拒絕原因 | Enter a reason |
| 同意地址空白 | 請填寫退貨地址 | Enter a return address |
| 金額超過上限 | 不能超過 {金額} | Can't exceed {amount} |
| 低於下限 | 最少要退 {金額} | Refund at least {amount} |
| 部分退款無原因 | 請填寫扣款原因 | Explain the deduction |
| 送出前二次確認 | 將退款 {金額} 給買家，無法復原。 | {amount} will be refunded. This can't be undone. |
| 待回覆說明（瑕疵、寄錯、與描述不符） | 請在 {時間} 前回覆，逾時將直接全額退款，買家不用寄回。 | Reply by {time}, or the buyer is refunded in full and keeps the item. |
| 待回覆說明（改變心意、其他） | 請在 {時間} 前回覆，逾時視為同意，寄回運費由買家負擔。 | Reply by {time}, or the request is approved and the buyer pays return shipping. |
| 回覆期限已過（瑕疵、寄錯、與描述不符） | 超過回覆期限，系統已全額退款，買家不用寄回。 | The deadline passed. The buyer was refunded in full and keeps the item. |
| 回覆期限已過（其他情況） | 超過回覆期限，系統已視為同意。 | The deadline passed, so the request was approved. |
| 缺退貨單 | 請上傳退貨單 | Upload a return label |
| 確認期限已過 | 超過確認期限，系統已全額退款。 | The deadline passed. The buyer was refunded in full. |
| 停權帳號 | 帳號停權中，無法處理；期限仍會照常計算。 | Your account is suspended. Deadlines still apply. |

未收到：同區塊，按鈕 `[拒絕]`、`[同意全額退款]`；顯示出貨追蹤號。拒絕提示「請說明寄送狀況」/ Describe the delivery status.

主動退款（Will 2026-12-23 同意）：賣家訂單詳情（詳情頁與抽屜），訂單已出貨、未完成、沒有未結案售後、可退金額大於 0 且不是代行時，顯示次要按鈕「退款給買家」/ Refund buyer。視窗沿用「確認收到」Dialog 的元件與樣式：
```
退款給買家
  退款金額 [ 660 ] / 最多 {金額}     (•)全額 ( )部分
  退款原因（買家看得到）[____ 0/500]
  買家不需要寄回商品。退款後無法復原。
                         [取消] [確認退款]
```
金額大於 0，不設下限（賣家主動補償）；上限是剩餘可退金額（扣掉先前的退款）。同一次開啟內重送沿用同一個 `request_id`，改了金額或原因換新。其他狀態照「共用狀態」；已有未結案售後與超過可退金額時顯示既有錯誤文字並重新整理。

| 狀態 | 中文 | English |
|---|---|---|
| 標題與按鈕 | 退款給買家 | Refund buyer |
| 說明 | 買家不需要寄回商品。退款後無法復原。 | The buyer keeps the item. This can't be undone. |
| 原因欄位 | 退款原因（買家看得到） | Reason (visible to the buyer) |
| 原因空白 | 請填寫退款原因 | Enter a reason |
| 超過上限 | 不能超過 {金額} | Can't exceed {amount} |
| 確認按鈕 | 確認退款 | Refund |

### 2.5 訂單列表與詳情的狀態顯示
主狀態標籤不變（五個），旁邊最多一個售後標籤（`AfterSaleStatusBadge`，傳 `label`）。
| 情況 | 買家標籤 | 賣家標籤 |
|---|---|---|
| 未結案 | 售後處理中 / Return or claim open | 待回覆（剩 N 天）/ Reply needed |
| 退款進行中 | 退款處理中 / Refund in progress | 同左 |
| 全額已退 | 已退款 / Refunded | 同左 |
| 部分已退 | 部分退款 / Partially refunded | 同左 |
| 退款失敗 | 退款未完成 / Refund not completed | 同左 |

詳情時間軸下放一張摘要卡（類型、狀態、下一步期限、[查看]）；`StatusBanner` 在有未結案時改顯示「售後處理中，訂單暫不自動完成。」/ A request is open, so the order won't complete yet. 已取消沿用現有取消區塊，加退款結果一行。
舊 `AfterSaleRefundBanner`、`AfterSaleCaseCard` 吃舊型別，要改 props；`AfterSaleArbitrationCard` 刪。

### 2.6 後台訂單詳情售後段（唯讀，N7；只有 zh-TW）
沿用 `Section`＋`data-table`＋`StatusBadge`；現表補欄：
```
售後
| 類型 | 狀態 | 原因 | 申請時間 | 下一步期限 | 寄回物流 | 退款金額 | 退款結果 |
▸ 展開：說明、拒絕理由、扣款原因、回應／寄回／收貨／結案時間、證據照片
```
空：「沒有售後紀錄」。錯誤：整頁錯誤與重試。處理中：「退款處理中」。逾期：期限欄標紅「已逾期（等待系統處理）」。結果不明：「退款異常，待人工處理」，連到退款異常清單。證據照片是否讓後台看到、要不要留查閱紀錄：步驟 11 照收件資料揭露的做法：預設不顯示，揭露必選理由並留紀錄。
`/admin/disputes`（列表、詳情、側欄「售後爭議」）建議刪除：打的 API 已不存在。


## 3. 其他已同意的預設

1. 3 天回覆、7 天寄回都算日曆天。
2. 每筆訂單最多申請退貨 2 次、回報「未收到」2 次；已全額退款的不再受理。
3. 全額退款後隱藏「確認收貨」，訂單照走到完成，不可評價。
4. 證據照片用私有資產，清除訂單個資時一併刪除。
5. 賣家取消不計瑕疵分數。
6. 同意退貨時存退貨地址快照；逾期視為同意時用店家地址。店家缺完整地址時，逾期視為免寄回全額退款。
7. 售後通知：賣家收申請、撤回、寄回；買家收同意、拒絕、確認、逾期、主動退款。
8. 整單退，不選品項。
9. 文案不寫「已通知客服」，改寫「請聯絡客服」。
10. 刪除後台售後爭議頁與舊的仲裁元件，改寫說明頁。
