# payment 模組行為規格：信用卡爭議

模組規格索引：`backend/docs/modules/payment.md`。決定：ADR `docs/adr/2026-12-24-record-card-disputes-before-pii-purge.md`；計畫 `backend/docs/plans/2026-12-16-b8-ordering.md` 步驟 11f。

## 14. 爭議

payment 記住每筆 Stripe 爭議的現況，給訂單一方問「這些訂單有沒有未結束的爭議、最後一筆何時結束」。爭議不改變付款、退款、撥款與訂單狀態。

### Stripe 設定

付款的 webhook destination（`POST /webhooks/stripe-payments`，簽章密鑰 `STRIPE_PAYMENT_WEBHOOK_SECRET`）必須訂閱 `charge.dispute.created`、`charge.dispute.updated`、`charge.dispute.closed`、`charge.dispute.funds_withdrawn`、`charge.dispute.funds_reinstated`。

### 收斂

- **事件**：驗簽後寫 inbox，路由鍵是 `dispute/` 加爭議 ID（事件種類由本系統在收件時標明，不從 provider 的 ID 格式推斷；付款與退款的補掃對不到這種路由鍵，不動它）。inbox 只存路由鍵，不存事件本文（本文的舉證與帳單資料含買家個資；付款與退款事件也一樣）。handler 只依路由鍵排以爭議 ID 為唯一鍵的 `payment.dispute_sync`，不讀事件內容、不標記已處理。
- **同步**：job 在 transaction 外向 provider 重讀爭議，再於一個 transaction upsert `payment.disputes`、把讀取開始前收到的事件標為已處理；還有未處理事件時 job snooze 再讀。重送與亂序因此收斂到 provider 的現況。`fetched_at` 是讀取開始時刻，較舊的讀取不覆蓋較新的。守門：`TestAnOlderDisputeReadNeverOverwritesANewerOne`。
- **對回付款**：以爭議的 PaymentIntent ID 經 `payment_attempts` 對回付款（被取代的舊嘗試也對得到）。對不到任何付款時記 error log、不建列、事件標為已處理。
- **補掃**（`payment.dispute_sweep`，6 小時，啟動時也跑）：未結束且超過 6 小時沒讀過的爭議重排同步；provider 最近 3 年建立的爭議中，狀態不同的排同步（已結束後又重開的也在內），缺列的只在建立後 30 天內排（對不到付款的爭議不會一直重讀）；inbox 超過 1 分鐘未處理的爭議事件補排同步。掃描週期與閒置門檻都是 6 小時，漏送時同一筆爭議的實際重讀間隔最長約 12 小時。

### 狀態

- 只存狀態與時間，不存金額、幣別與原因：爭議的金額與幣別可能與原付款不同（部分爭議、匯率），不能因此擋掉紀錄；需要金額時（步驟 11g）再加。
- `status` 存 provider 的原字串，CHECK 只限格式與長度。
- 結束：`won`、`lost`、`warning_closed`、`prevented`。
- 未結束：`warning_needs_response`、`warning_under_review`、`needs_response`、`under_review`、`appeal_needs_response`、`appeal_under_review`，以及本程式不認得的狀態（清除個資不可復原，不認得就當未結束，並記 warn log）。守門：`TestAnUnknownDisputeStatusIsStoredAsIsAndCountsAsOpen`。
- `closed_at` 是本系統第一次讀到結束狀態的時刻（provider 沒有結束時間；比實際晚只會延後清除）。之後讀到相同的結束狀態時不變；換成另一種結束狀態時（中間的申訴沒讀到）重新記；回到未結束狀態（例如輸掉後申訴）時清空，再結束時重新記。

### 查詢

`DisputesByOrderNos(orderNos)`（一次至多 500 筆，一次 SQL）：每張有爭議的訂單回一列 `HasOpen`（任一爭議未結束）與 `LastClosedAt`（最後一個結束時間，沒有結束過是空值）；沒有爭議的訂單不在結果裡。爭議屬於付款，一筆付款的爭議影響它的每一張訂單（多店一次結帳）。
