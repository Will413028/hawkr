# im 模組行為規格

本文是單體 `im` 模組與它的對外服務 `ChatAppService`（`api/hawkr/chat/v1alpha1/chat.proto`）行為的唯一來源。實作的不變量與守門測試見 `backend/internal/modules/im/AGENTS.md` 與 `backend/internal/modules/im/internal/write/AGENTS.md`，從舊服務沿用的機制見 `backend/internal/modules/im/CARRYOVER.md`。產品政策見 ADR `docs/adr/2026-11-22-review-chat-crm-policy-in-monolith.md`，即時通道見 ADR `docs/adr/2026-11-22-im-realtime-delivery-connect-streaming.md`。

## 1. 範圍與身分

- 聊天是一位買家與一家店之間的一對一對話，一對買家與店家只有一個對話，在第一則訊息時建立。買家可以主動開啟；店家只能對付過款的買家開啟（§3.3，`docs/adr/2026-12-31-store-messages-need-a-prior-relationship.md`）。
- 呼叫者的身分由 session 推導，請求不帶寄件方。單一對話上的方法（`ListMessages`、`SendMessage`、`MarkConversationRead`）由對話的歸屬決定呼叫者是買家方或店家方；其餘方法分買家版與店家版，店家是呼叫者此刻的店。
- 對話不存在與呼叫者不是對話的一方，一律是 not_found，不區分原因。
- 店家版的方法在呼叫者沒有店或店家已關閉時是 not_found。停權與關閉中的店家可以讀取對話；能不能送出見 §3。

## 2. 對話與訊息

- 訊息只有文字與圖片。`seq` 是訊息在對話裡的序號，從 1 起連號、沒有空洞。
- 被下架或已抹除的訊息是墓碑：`hidden` 或 `erased` 為真，不帶文字與圖片，`seq` 保留。所有讀取路徑相同。
- 列表的 `preview` 由最後一則訊息推導，文字最多 100 個字元；墓碑沒有文字。伺服器不回顯示句子，「傳送了一張圖片」等文字由 client 取自共用文案目錄。
- 封鎖不隱藏對話。買家版帶店家卡片，店家從沒公開過時不設；店家版帶買家的名稱與頭像，買家已刪除時只有 `deleted` 為真。

### 2.1 列表與分頁

- `ListConversations`、`ListStoreConversations`：最後訊息時間新的在前，相同時依對話 ID 由大到小。不回總數。
- `GetStoreConversationByBuyer`：沒有店、店家已關閉、買家不存在、兩者沒有對話，都是 not_found。
- `ListMessages`：預設與 `before_seq` 由新到舊，只列 `seq` 小於它的；`after_seq` 由舊到新，只列 `seq` 大於它的，給斷線補洞。兩者同時給或給負數是 invalid_argument；`before_seq` 明確給 0 是空頁。回應帶對方當下的已讀游標。
- `page_size` 不設是 20，超過 100 以 100 計，負數是 invalid_argument。

## 3. 送出訊息

`SendMessage` 對既有對話送出；`SendMessageToStore`、`SendMessageToBuyer` 對對方送出，沒有對話時建立。`SendMessageToBuyer` 只在雙方已有對話，或這家店有這位買家付過款的訂單（付款時間不為空，之後取消或退款也算）時送出（`docs/adr/2026-12-31-store-messages-need-a-prior-relationship.md`）。

### 3.1 內容

- 文字去掉頭尾空白後 1 到 4096 個字元，不能有 NUL 或無效的 UTF-8。
- 圖片是 media 上傳後拿到的 staged token，必須由寄件方的帳號上傳，只能用一次。送出失敗時圖片不會被取用。

### 3.2 冪等

- `request_id` 必填，是 UUIDv4；範圍是（對話, 寄件方, `request_id`）。
- 重送回第一次寫入的那則訊息，不再檢查 §3.3，所以之後才發生的封鎖不影響重送。同時送出兩個相同的請求只寫入一則。
- 同一個 `request_id` 但種類不同，或文字去掉頭尾空白後不同，是 invalid_argument。圖片只比對種類；原訊息已抹除時文字也只比對種類。

### 3.3 拒絕

對方不存在是 not_found，`SendMessageToBuyer` 的買家已刪除時也是（用 `SendMessage` 對既有對話送出則依下表）；買家與店家是同一個帳號是 invalid_argument 與 `SELF_MESSAGE_NOT_ALLOWED`。`SendMessageToBuyer` 沒有對話也沒有付過款的訂單時，回和買家不存在完全相同的 not_found，在下表之前判斷，所以這樣的買家在任何狀態下都和不存在相同；查詢訂單失敗是 unavailable（`docs/adr/2026-12-31-store-messages-need-a-prior-relationship.md`）。之後依下列順序判斷，第一個成立的就是回應（買家寄件另外受 `buyer` 的買家限制，見表後）：

| 順序 | 條件 | 回應 | 有進行中訂單時 |
|---|---|---|---|
| 1 | 寄件的店家被停權 | permission_denied 與 `SELLER_SUSPENDED` | 放行 |
| 2 | 店家已關閉（任一方送出） | failed_precondition 與 `STORE_CLOSED` | 照樣拒絕 |
| 3 | 任一方封鎖另一方 | failed_precondition 與 `CHAT_BLOCKED` | 放行 |
| 4 | 收件方已刪除或已退場 | failed_precondition 與 `RECEIVER_DELETED` | 照樣拒絕 |
| 5 | 文字命中髒字詞典 | invalid_argument，指向內容，不帶 reason | 照樣拒絕 |

- 寄件方是買家且買家受限（`backend/docs/modules/buyer.md` §6a）時回 `PERMISSION_DENIED` 與 `BUYER_RESTRICTED`，有進行中訂單也一樣；在寫入 transaction 內、上表之後檢查。店家寄件不受影響，重送已寫入的訊息仍回原訊息。
- 店家已退場時，買家送出回 `RECEIVER_DELETED`，不回 `STORE_CLOSED`；寄件方自己已刪除或已退場是 failed_precondition，不帶 reason。
- 停權的店家仍能收到買家的訊息。店家關閉中時雙向都能聊；買家申請刪帳後、關閉前也能聊。
- 「進行中訂單」是雙方之間任一張已付款（`PAID`）、已出貨（`SHIPPED`）或有未結案售後的訂單；待付款不算。
- 身分、封鎖或訂單查詢失敗時是 unavailable，不放行。

## 4. 已讀與未讀

- 每一方在每個對話有一個已讀游標，未讀數是最後一個 `seq` 減自己的游標。送出訊息會把自己的游標推到該則。
- `MarkConversationRead` 只往前推，超過最後一個 `seq` 以最後一個計，負數是 invalid_argument。讀取方法不會標成已讀。
- `MarkAllRead`、`MarkAllStoreRead` 把該方全部對話標成已讀。
- 墓碑仍計入未讀。

## 5. 在線狀態

- 對方有任何一條開啟的事件串流就是在線；沒有最後上線時間。連線異常中斷後最多 60 秒才變成離線。
- 任一方向有封鎖、對方已刪除或已退場時一律回離線。
- 一次 1 到 50 個對話，依請求的順序回。其中一個不是呼叫者的對話，整個請求是 not_found。

## 6. 即時事件串流

`StreamEvents`（買家）與 `StreamStoreEvents`（店家）只下行，送出訊息用 §3。串流是提示，不保證送達；client 以 `seq` 偵測缺口，並用 `ListMessages` 的 `after_seq` 補。

### 6.1 事件

| 事件 | 意義 |
|---|---|
| `Ready` | 補洞後的第一個狀態：總未讀數、心跳間隔、這條串流的實際最長壽命 |
| `MessageEvent` | 新訊息；`updated` 為真是同一個 `seq` 的可見度改變，client 以 `seq` 取代手上的那則 |
| `UnreadChanged` | 呼叫者的總未讀數 |
| `PeerRead` | 對方在某個對話的已讀游標前進 |
| `Resync` | 要求 client 重新取一個對話或全部對話 |
| `Heartbeat` | 閒置時每 15 秒一個；client 超過兩倍間隔沒收到任何事件就重連 |

- `cursors` 是 client 手上每個對話最後的 `seq`，最多 50 個，超過是 invalid_argument。伺服器先送出缺的訊息再送 `Ready`；不屬於呼叫者的對話靜默忽略。
- 一個對話補了 200 則仍有剩時，改送該對話的 `Resync`。積壓過多或伺服器的通知連線中斷過，也以 `Resync` 要求重取。

### 6.2 結束

| 原因 | 結束方式 |
|---|---|
| 到最長壽命（15 分鐘，上下 10% 抖動） | 正常結束，client 以最後的 `seq` 重連 |
| session 失效或帳號已刪除 | unauthenticated |
| 串流進行中店家關閉 | failed_precondition 與 `STORE_CLOSED` |
| 伺服器關閉、寫入逾時、重新驗證連續失敗 3 次 | unavailable，client 依 backoff 重連 |
| 同一個身分已有 10 條串流 | 開啟時 resource_exhausted |

- 每 60 秒重新驗證 session 與身分。停權不結束串流。

## 7. 下架

- 訊息下架是 `moderation` 的 `CONTENT_TAKEDOWN` 措施：買家寄的訊息（後台稱隱藏內容，見 `moderation.md` §3.1）與店家寄的訊息都寫 `content_takedowns`，措施撤銷後恢復顯示。
- 可見度改變時，雙方的串流收到 `updated` 的 `MessageEvent`。
- 檢舉聊天訊息時，moderation 取被檢舉的訊息與前後文；檢舉人必須是對話的一方，已隱藏或已抹除的訊息是 not_found。流程見 `backend/docs/modules/moderation.md`。

## 8. 刪帳與退場

- 買家刪帳只隱藏：關閉時（`BuyerDeleted`）排 `im.hide_buyer`，他寄出的訊息在所有讀取路徑與清除後一樣回墓碑，內容仍在；圖片改指向加密副本，公開檔標記刪除。
- 內容在 `BuyerErasable` 或店家退場後才抹除：清空文字與圖片，訊息列與 `seq` 保留，圖片標記刪除。對方寄出的訊息不動，對話仍在對方的列表裡。
- 對話任一方（買家帳號、店家或店主帳號）有未到期保留時，那一筆訊息不抹，只撤下公開圖片，由補清 job 重試。
- `im.hide_sweep`（每 15 分鐘）重排已關閉買家中還有圖片沒下架（`messages.image_withdrawn`）的人；它只列出並排隱藏工作，不抹任何資料。
- 申請刪帳時不隱藏也不抹除，等帳號真正關閉。
- 抹除由背景 job 分批執行，每批最多 200 則；每 15 分鐘補排可清除買家（`buyer.pub_erasable_buyers()`）與退場店家中仍有訊息的對象。
- 檢舉或措施保全中的證據快照不受抹除影響，保全結束後才清除。
