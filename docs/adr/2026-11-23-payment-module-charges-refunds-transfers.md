# payment 模組的付款、退款與轉帳：一筆付款對 N 張訂單應收、退款可並行、補償由訂單方發起

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-11-23 至 2026-11-25 分次決定） |
| 領域 | payment |
| 日期 | 2026-11-23 |
| 影響範圍 | `backend/internal/modules/payment`、`backend/internal/platform/inbox`、`backend/internal/legacy/paymentserver`、`paymentrelay`、`api/hawkr/payment`、`api/hawkr/admin/payment`、website、buyer-app、seller-app、admin 的付款頁 |
| 相關 | 收款模式、付款介面、`CreatePayment`、幣別、結果不明、退款與收回順序在 `docs/adr/2026-11-13-payment-onboarding-provider-port-stripe.md`（D20、D64–D69），本檔不重複；本檔是 B2 執行計畫其餘決定的壓縮 |
| 執行計畫 | B2 計畫與附件（已刪除，取回：`git show 4d5af0c1d:./backend/docs/plans/2026-11-23-b2-payment.md`） |

## 脈絡

Java payment-service 改寫進單體的 payment 模組，付款從 PayUni 換成 Stripe（separate charges and transfers，Stripe ADR D20）。約束：

- external：Stripe SCT 下退款不會自動撤回轉帳，撤回要逐筆對 transfer 呼叫；一個 charge 可以拆成多筆帶 `source_transaction` 的轉帳；冪等鍵保留至少 24 小時，超過 24 小時文件要求新舊鍵都不重送（docs.stripe.com/connect/separate-charges-and-transfers、docs.stripe.com/error-low-level、docs.stripe.com/api/idempotent_requests；sandbox 實測 2026-11-23）。Search API 不保證寫後可讀（docs.stripe.com/search）。
- external：呼叫 payment 的 Java order、aftersales 與 Go invoice-service 活到 B8／B9，過渡期要有 legacy gRPC 與 RabbitMQ relay。
- external：多店一次結帳的 Go 版要等 B6 cart、B3 運費規則，B2 時都還沒開工。
- inherited，不再成立：Java 的「一筆付款只對一家店」來自 PayUni 一筆付款只能對一個商店代號；「已有進行中的退款就拒絕」（`REFUND_ALREADY_PROCESSING`）來自 PayUni 同步定案。SCT 下兩者都沒有外部理由。
- 系統未上線（根 `AGENTS.md`），不受資料搬移與舊契約相容約束；對舊 Java 的 REST 特性測試在付款換 provider 後沒有可比的對外行為。

## 考慮過的方案

| 題目 | 方案 | 代價 | 判定 |
|---|---|---|---|
| 付款粒度（D13） | **A 一筆付款對 N 張訂單應收（`payment_orders`），轉帳、退款、收回、退款上限以訂單應收為單位**；業界基準：一次結帳一個 charge、依店拆單各自轉帳（Stripe SCT 頁「split a single charge between multiple transfers」） | 多一張表；產品永遠只做單店結帳時是多一層間接 | ✓ |
| | B 一張訂單一筆付款，多店付 N 次 | 買家做 N 次 3DS 或錢包確認，中途失敗只付一部分 | ✗ |
| | C 每張訂單一個 PaymentIntent，由 client 串起來 | 同 B，另有跨 PaymentIntent 的部分成功狀態 | ✗ |
| 退款併發（D4） | **A 可並行，鎖付款列加總非失敗退款守累計上限，每筆帶呼叫端冪等鍵**（Stripe 支援多筆部分退款） | 上限要跨列加總，單列 CHECK 守不住，要定鎖順序 | ✓ |
| | B 沿用「有進行中退款就拒絕」 | 售後同時兩個案件時第二個失敗、要重試 | ✗ |
| 付款成功但訂單已不可付（D5） | **A 自動全額退款，由訂單擁有者判斷並發起，payment 只提供退款並標原因** | 過渡期判斷在 Java order 的 `AutoRefundWorker`，B8 搬進 ordering | ✓ |
| | A′ payment 自己讀訂單狀態後退款 | payment 依賴訂單狀態，補償由不擁有狀態的一方發起 | ✗ |
| | B 記異常交人工處理 | 錢卡在平台 | ✗ |
| 轉帳時機（D6） | **A B2 就做轉帳機制，Java `GrantPaymentWorker` 經 legacy gRPC 觸發，B8 改 in-process** | 多一支過渡 RPC | ✓ |
| | B 轉帳留到 B10 | B2 到 B10 之間賣家收不到錢 | ✗ |
| 結果不明的時間窗（D16） | **A 24 小時內同鍵重送；之後新舊鍵都不重送，以帶 `created` 下限的完整列表證明不存在才換新鍵，否則 `ANOMALY`** | 呼叫前要先記時間（測試守） | ✓ |
| | B 用 Search 查回 | 不保證寫後可讀，不能證明「不存在」 | ✗ |
| 401／403 分類（D16） | **A 維持「不明」同鍵重送，加告警** | 金鑰壞超過 24 小時才進 `ANOMALY` | ✓ |
| | B 改判「確定沒執行」換新鍵 | 文件沒寫認證失敗不執行，推論錯就重複搬錢 | ✗ |
| 賣家收入（D15） | **A 自做入帳帳本（入帳、扣回、補差額）RPC 與 seller-app 頁** | 多一組 RPC 與畫面 | ✓ |
| | B 賣家只看 Stripe dashboard | recipient 帳戶能否用未核對；刪舊歷程後畫面會壞 | ✗ |
| inbox 處理不了的事件（D17） | **A 死信終局：收到 7 天未處理標 `dead_at`、記 Error log、不再補掃** | 無後台頁，靠 log 與 `Inbox.Dead` 讀 | ✓ |
| | B 無限補掃 | 壞事件永遠佔補掃 | ✗ |
| 特性測試（D2） | **A Java integration 測試對照表加 Connect 端新測試，差異寫 `CARRYOVER.md`** | 對照表要逐列回填 | ✓ |
| | B 對舊 Java REST 錄特性測試 | provider 換掉，對外行為本來就不同 | ✗ |

## 決策

- 付款是一次結帳的群組，`payment_orders` 是每張訂單應收；有效轉帳唯一與退款上限都按訂單應收。B2 時 Java 一次只送一張（N=1），legacy gRPC 與事件仍以 `order_no` 為鍵、proto 不改；`CreatePayment` 收多張訂單，B8 多店結帳不改介面。
- 平台券跨店時由 ordering 依比例分攤到各店訂單，分攤後金額即訂單應收與退款上限；coupon 改鎖在結帳群組（D14，B8 做）。
- 退款可並行，同一 transaction `SELECT … FOR UPDATE` 付款列後加總非失敗退款；鎖順序付款列先於退款列（`backend/docs/modules/payment.md`）。
- 自動退款由訂單方發起；`AutoRefundCompleted` 保持沒有訂閱者，舊 `payment.rescue.refund_completed` 的買家通知不承接（D18）。
- 轉帳由訂單完成觸發，`GrantPayment` 重複呼叫在已有有效轉帳時回成功。
- 結果不明照上表 D16；401／403 發設定錯誤告警。
- 賣家入帳帳本與 admin 的 `ResolvePaymentAnomaly` 結案頁在刪舊服務前完成，術語表加金流用語（轉帳、收回、補差額、撥款）。
- inbox 死信照 D17；第一筆死信出現或上線前再做後台頁。
- PayUni 專屬流程（ATM、頁面版退款、對帳 rescue、重複付款、導轉表單）直接刪，由 webhook inbox 與冪等鍵取代。

## 理由

- 粒度：取捨是「現在多一張表」換「多店結帳時不必搬 transfer、refund、reversal 的鍵」。合併前改只是壓平 migration，拖到 B8 要搬全部鍵；Java 端支援多店是做完就丟的程式，所以只改 payment、不改 Java。
- 退款並行：Stripe 本來就允許多筆部分退款，要守的不變量是累計上限；拒絕併發只是 PayUni 的限制，代價是鎖付款列序列化同一筆付款的退款。
- 自動退款：saga 的補償由擁有狀態的一方發起，payment 不必知道訂單狀態；代價是過渡期邏輯在 Java，B8 要搬。不通知買家是接受「買家看到扣款後又退」沒有說明，換不為單一事件建通知型別。
- 查回：時間窗與 `created` 下限照 Stripe 文件；401／403 維持不明是寧可多一次查回也不冒重複搬錢的風險。
- 死信：取捨是「沒有後台頁」換「不為還沒出現過的事件建 UI」。

## 預期結果

- 一筆付款最多對每張訂單一筆有效轉帳，累計退款不超過訂單應收（integration 與 mutation：拿掉累計上限、轉帳唯一索引各自有測試失敗）。
- 結果不明的搬錢呼叫不會換鍵重做出第二筆（D16 的 integration 斷言）。
- B8 開放多店結帳時 payment 的 schema 與 `CreatePayment` 介面不必改。

## 結果（2026-11-25）

B2 完成：PR #473、#484、#489、#503、#504 合進 dev；dev `ad526d5db` 上 17 個 workflow 全 success；mutation run 45577634782（go 40/40、go-integration 10/10、admin 10/10）、45584850392（死信 6/6）全殺。Java payment-service 已刪。

## Followup

- B8：多店一次結帳（拿掉 Java `DIFFERENT_SELLER` 的等價限制，前提 B6、B3）、平台券分攤與 coupon 鎖結帳群組、結帳頁內嵌付款（Stripe deferred intent，付款頁只留重試入口）、`CloseForOrder` 在 N>1 時只關那一張訂單。已列進主計畫 B8。
- 上線前：Stripe 對平台持有資金的時間上限與代理收付法規前提（主計畫 B2 延後項）；live 網域的 Apple Pay `payment_method_domains` 註冊。

## 撤銷條件

- 產品確定永遠只做單店結帳：`payment_orders` 可收回成一付款一訂單。
- Stripe 文件或 sandbox 證明 401／403 一定在執行前失敗，且金鑰壞超過 24 小時常見：重議 401／403 分類。
- 上線後出現死信：做後台頁。

## 決定對照（計畫 D1–D18）

D1、D3、D7、D8、D9、D10、D11 → Stripe ADR D20、D64–D69；D2、D4、D5（含修訂）、D6、D13–D18 → 本檔；D12（3d、4、5 平行開發、合一個 PR）是執行方式，不是設計決定，依賴同意（`@stripe/react-stripe-js` 7.0.1、`@stripe/stripe-js` 10.2.1、`flutter_stripe` 14.2.0）見 lockfile。
