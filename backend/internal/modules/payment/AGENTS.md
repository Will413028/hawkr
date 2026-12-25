# payment 模組

<!-- 只放改這個模組前要知道的規則，上限 6,000 bytes（根目錄 `.agentfile-lint.toml`）。行為規格與已知限制寫在模組規格（見職責段），理由寫在 ADR。 -->

## 職責

收款與付款。收款帳戶（ADR D28）：外部帳戶快取、建立與同步 job、輪詢、port 與 adapter、事件 handler、後台的讀取與重試，給 seller 與後台用。付款：PaymentIntent、同步與補掃、事件 handler、賣家款項的訂單層級對平（轉帳與收回合成移動）、退款。行為規格索引在 `backend/docs/modules/payment.md`。

## 擁有的資料

schema `payment`（`db/schema.sql`）：`accounts`（收款帳戶，擁有者鍵 `store_id`，不建跨 schema FK）。

付款表 `payments`（結帳群組）、`payment_orders`（訂單應收，D13）、`payment_attempts`、`movements`、`settle_queue`、`refunds`、`disputes`、退款嘗試、結案、重複待辦、收入明細 `earnings_entries`（UUIDv7 主鍵）、`earnings_mismatches`。

管理員的三個寫入（重試建立、重試關閉、刪除對應）在領域變更的同一個 transaction 內寫 platform 的 `adminaudit` 一筆（D62；`Deps.Audit` 必填）。守門：`TestRetryCreateAndRetryPurgeRecordOneRequestedEntryAndRollBackWithTheDomainChange`。view 與函式在 `db/objects.sql`。webhook inbox 由 platform 擁有（D29）。

## 發布的讀取介面

- `payment.pub_review_items(at)`：後台待辦的 payment 部分（種類見函式），帶店家 ID（多店爭議是空值）與 `order_no`，給 reviewqueue（契約在 `db/pub.sql`）。規格 §6。

## 模組內部結構

- 根套件只保留組裝、轉呼叫、型別別名、事件（`events.go`）與錯誤。
- `internal/account`：收款帳戶（規則見 `internal/account/AGENTS.md`）。`internal/charge`：付款（規則見 `internal/charge/AGENTS.md`），兩者互不 import。`internal/model`：對外型別與事件。`internal/store`：sqlc 生成，不得手改。`internal/text`：錯誤句（`make uitext`）；金流商回傳的原文只進 log。
- 依賴圖在 `internal/arch/modules.go`：payment 是葉節點，不 import 任何模組；擁有者的聯絡信箱經組裝點注入的 `Owners`（建立外部帳戶時才讀，不存副本）；店家是否關閉讀自己的副本 `closed_stores`。

## 不變量

- 外部呼叫不在 transaction 內（單體規則 5）。守門：fake provider 的 `Violations`（integration 測試）。規格 §2。
- 擁有者的 transaction 對 payment 只 INSERT 帳戶列（`ON CONFLICT DO NOTHING`）與排 job，不鎖、不改既有列；既有列只由本模組的 job 與後台指令寫（全域鎖順序 payment 先於 seller）。守門：integration 的 `lockorder` 檢查、`TestRequestKeepsAnExistingRow`。規格 §2、§7。
- 擁有者個資清理時先關閉外部帳戶、成功才刪本地列（從沒呼叫過 provider 的列直接刪；呼叫過沒有外部 ID 的列 7 天內重送同一把冪等鍵取回 ID、超過進終局，不列出帳戶，D55、D63）；job 先標每一列的 `purge_pending_at`，失敗留列，不被建立、不進同步輪詢，由週期掃描重排；永久拒絕、結果不明逾期或 7 天仍不成進終局（`purge_blocked_at`，後台待辦 `PAYMENT_ACCOUNT_PURGE_STUCK`，掃描不再重排）；ForgetOwners 的 transaction 仍只排 job。守門：`TestForgetOwnersClosesTheExternalAccountThenDeletesTheRow`、`TestAFailedCloseKeepsTheRowMarkedExcludedFromPollingAndRetriedByTheSweep`、`TestAPermanentCloseRefusalPutsTheRowInTheTerminalStateAndTheSweepStops`。規格 §2。
- 結果不明的建立（呼叫過、沒有外部 ID）：自動重送到 7 天為止，管理員重試在冪等鍵保存期內重送同一把鍵、超過才確認後換鍵（D63）。守門：`TestAnUnresolvedCreatePast7DaysReachesTheTerminalStateAndNothingIsEverReplayedPastTheRetention`。
- 「已建立」是第二步成功（`create_completed_at`），不是有外部 ID：半建立的列不可開通、不輪詢、不同步（D59）。守門：`TestTheFirstStepIDIsKeptWhenTheSecondStepFailsAndAHalfCreatedRowIsNotOnboardable`。規格 §2。
- 同步在寫快照的 transaction 內發 `PayoutAccountChanged`；payload 與明文 fingerprint 不寫 log、不保存。守門：`TestSyncPublishesPayoutAccountChangedInsideTheWrite`。規格 §3、§5。
- 改金額事實的 transaction 鎖付款列後呼叫 `moneyChanged`；對平規則見 `internal/charge/AGENTS.md`。守門：`TestEveryMoneyFactWriteGoesThroughTheSingleEntry`、`TestEveryPaymentQueryThatWritesAFactTableIsClassified`。規格 §10。
- 收入明細只增不改、不參與動錢決定；每日另一條 SQL 核對。守門：`TestEarningsEntriesCannotBeChangedOrDeleted`。
- 收款事件的 handler 只排同步、不標記已處理；同步只把讀取開始前收到的事件標為已處理。守門：`TestAnEventArrivingWhileTheAccountIsBeingReadIsNotLostWhenItsSyncIsCoalesced`。規格 §3。

## 不負責

- 開通閘門、防詐 hash、可曝光公告：seller（讀自存的副本）。
- inbox 的表、派送 job、補掃與清理：platform `internal/platform/inbox`。
- 驗擁有者：seller 的入口（D30）。

## 決策紀錄

沿用機制的判斷在同目錄的 `CARRYOVER.md`。相關 ADR：`docs/adr/2026-12-06-go-modular-monolith-consolidated.md`（D2／D5：seller 依賴 payment，inbox 由 platform 提供）、`docs/adr/2026-11-13-payment-onboarding-provider-port-stripe.md`（收款帳戶的擁有者、port 與 Stripe；Dn 編號見「決定編號」表）。
