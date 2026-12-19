# B8 步驟 2b5a3d2：根本修法簡報（legacy 付款邊界的金額、建立付款與退款的冪等鍵）

證據標記：**量**＝這次實際跑指令或抓文件看到；**讀**＝讀程式或文件得知、沒有執行；**推論**＝由量／讀推得；**估計**＝數量的粗估。同目錄的 `2b5a3d2-brief.md` 沒有拿來當依據。

## 0. 前提問題：要改的程式是否已排定重寫、搬走或刪除？

| 程式 | 排定 | 這步改了會被丟掉多少 | 排程屬性 |
|---|---|---|---|
| `backend/internal/legacy/paymentserver/server.go` 與 `backend/api/proto/payment/payment.proto`（舊的 gRPC 付款介面） | 是。計畫步驟 9「刪 Java order-service、aftersales-service；legacy `paymentserver` 剩下的 8 支」（讀） | 改成 Money 所動到的 proto、Go 伺服器、Java 呼叫端在步驟 9 **全部刪除，100% 丟掉**（推論） | 「步驟 9 才刪」本身是 SELF-IMPOSED（自己的計畫排序）；但提早刪的前提是步驟 6、7、8（訂單、結帳、售後搬進單體並有畫面）已完成，這個前提**現在做不到**，所以「Java 呼叫端在步驟 9 之前一定存在」是 REAL |
| Java 呼叫端（`PaymentGrpcClient` 的使用處） | 是，步驟 9 刪 | 正式程式碼 8 個呼叫點（order-service 5、aftersales-service 3），測試另約 10 處（量：`rg 'paymentGrpcClient\.\w*\('`）；全部在步驟 9 丟掉 | 同上 |
| payment 模組的冪等鍵（`charge/create.go`、`charge/refund.go`、`db/schema.sql`） | 否。這是單體裡長期保留的模組（讀） | 0；改了就是終局 | 不適用 |

結論：決策 1 的程式在 2b5a3d2 與步驟 9 之間是「短命且必刪」；決策 2 的程式是長期的，沒有「之後會重寫」的理由可以延後。

---

## 決策 1：legacy 付款邊界上的幣別與金額

### 現況（為什麼有這個機制）

- 舊 proto 的金額欄位是「新台幣元」的數字字串：`payment.proto` 有 6 行註明「新台幣元」（量：grep `新台幣`；派工說 10 個欄位，其餘未逐一核對，**未知**）。
- legacy 伺服器 `CreateRefund` 把字串解析成整數（`parseAmount`），回應用 `strconv.FormatInt` 輸出整數，**不帶幣別**（讀，`server.go` 122–186、280）。
- 單體這一側已不寫死幣別：`internal/app/payment_legacy.go` 透過 seller 模組的 `StoreCurrency` 查店家幣別，再交給 payment（讀；ADR `2026-12-18-payment-order-level-settlement-reconciliation.md` 第 65 行「legacy 付款路徑依店家取幣別，不寫死」）。
- 目前系統唯一支援的幣別是 TWD（`platform/money/money.go` 的幣別表只有 `"TWD"`，量）。所以今天每一筆經過這個邊界的金額實際上都是 TWD 整數元，不會算錯（推論）。

問題本質：這個介面只在「幣別表有第二個幣別」時才會出錯，而且出錯的方式是靜默的（把 USD 的數字當成元傳給 Java）（推論）。

### 業界基準

- **防腐層**（anti-corruption layer，在新舊系統之間放一層翻譯，讓舊模型不滲進新模型）：新系統內部用正確模型（Money＝金額＋幣別），翻譯只發生在邊界那一層，舊介面不必跟著改。來源：Microsoft Azure 架構中心「Anti-corruption Layer pattern」<https://learn.microsoft.com/en-us/azure/architecture/patterns/anti-corruption-layer>（**這次沒有抓取，內容依記憶，標為未知**）。
- **絞殺者模式**（strangler fig，逐步把舊系統的功能搬到新系統，最後刪掉舊的）：被替換中的舊介面不再投資演進，只維持到刪除。來源：Martin Fowler <https://martinfowler.com/bliki/StranglerFigApplication.html>（**未抓取，未知**）。
- 綜合兩者的通行做法（推論）：舊介面保持原形狀，翻譯層明確寫出它的假設（「只接受 0 位小數、且為某一個幣別」），假設不成立時**拒絕而不是猜**（fail closed，失敗時關閉）。

### 選項

| 選項 | 內容 | 什麼情況會出錯 | 可逆性 | 估計大小 |
|---|---|---|---|---|
| A. 照計畫把舊 proto 改成 Money | proto、Go 伺服器、Java 8 個呼叫點與其測試一起改 | 不會算錯，但步驟 9 全部丟掉；Java 端要重新生成 proto、跑 Java CI，工作量大於收益（推論） | 可逆但浪費 | proto ＋ Go 約 2 檔、Java 約 8 個正式檔＋10 個測試（估計） |
| B. **防腐層＋邊界守門（建議）** | 舊 proto 形狀不動；`paymentserver` 在進出兩方向檢查：訂單幣別必須是「舊介面可表示的幣別」（今天＝TWD，或者更精確地說「booking 小數位為 0 的唯一幣別」），否則回 `FailedPrecondition` 並寫 error log；把這個假設集中成一個函式，金額轉換只在這裡 | 若有人在步驟 9 之前加了第二個幣別，含該幣別店家的 Java 流程會被拒絕（明確失敗，不是算錯）。這正是想要的行為（推論） | 完全可逆；步驟 9 隨檔案一起刪 | Go 1–2 檔、1 個 integration 測試、1 個 mutant（估計） |
| C. 什麼都不做，靠「只有 TWD」 | — | 第二個幣別上線時靜默算錯（推論） | — | 0 |
| D. 調整順序：先刪 Java 呼叫端 | 把步驟 9 提前 | 做不到：步驟 9 被擋於 6、7、8（讀），刪了 Java 就沒有訂單與售後流程 | — | — |
| E. 把「幣別表加第二個幣別」綁定在步驟 9 之後 | 在 `money` 幣別表的守門（測試或 arch 檢查）加條件：legacy `paymentserver` 存在時幣別表只能有一個幣別 | 和 B 互補：B 守執行期，E 守開發期 | 可逆 | 1 個測試（估計） |

### 約束帳本

| 約束 | 推離基準的方向 | 屬性 | 來源 |
|---|---|---|---|
| Java 呼叫端在步驟 9 前必須存在 | 讓「提早刪」不可行 | REAL：前提是步驟 6–8 完成，現在做不到 | 計畫步驟 9「被擋於：步驟 6、7、8」 |
| 計畫文字寫了「legacy `paymentserver` 的對外金額改 Money」 | 推向選項 A | SELF-IMPOSED：自己的計畫範圍，可以改 | 計畫第 141 行 |
| 「和新 `api/` 的 Money 形狀一致」 | 推向 A | SELF-IMPOSED：一致性 | — |
| 上線前不受相容性約束 | 允許 B 直接拒絕非 TWD | 允許而非限制 | repo `AGENTS.md` |

### 建議

**B＋E**：舊 proto 不動，`paymentserver` 當防腐層，假設寫成一個函式並在不成立時拒絕；`money` 幣別表加守門，legacy 伺服器還在時不能加第二個幣別。從 2b5a3d2 範圍刪掉「legacy `paymentserver` 的對外金額改 Money」，驗收 mutation 改成「邊界收到非 TWD 訂單時沒有拒絕」要變紅。

- 終局與觸發：步驟 9 刪除 `paymentserver` 時守門一起刪；那時所有消費端都走 `api/` 的 Money。
- 什麼事實會推翻建議：如果步驟 9 之前**一定要**支援第二個幣別（例如有境外賣家要先上線），就要選 A，且 Java 端要真的讀幣別。目前計畫沒有這個需求（讀：deferred 清單把第二個幣別列為「觸發」條件）。

---

## 決策 2：建立付款與建立退款的冪等鍵

冪等鍵（idempotency key）：呼叫端為「同一件事」產生的唯一字串，金流商看到同一把鍵就回同一個結果，避免重送時重複扣款。

### 現況

| 動作 | 鍵存哪裡 | 被暫時性拒絕時 | 嘗試紀錄 |
|---|---|---|---|
| 建立付款（PaymentIntent） | `payments.create_idempotency_key`，**同時**複製進 `payment_attempts.idempotency_key`（唯一索引）（量：`EnsureEffectiveAttempt` 從 `payments.create_idempotency_key` 取值） | 三條路徑都在 `payments` 上原地換新鍵並清 `create_called_at`、`create_lookup_failures`：`RotateCreateKey`（被暫時性拒絕，`create.go` 187–200）、`RebindCreatingPayment`（換金流商，`store/payments.sql.go` 973–978）、`ResetPayment`（重設付款，`store/payments.sql.go` 1113–1115）（量：讀生成的 SQL） | 有 `payment_attempts`，且嘗試列已有自己的 `called_at`（`db/schema.sql` 164，量）；但 `payments.create_called_at` 又存一次呼叫時刻，`create_lookup_failures` 只存在 `payments`（`schema.sql` 79，量） |
| 建立退款 | `refunds.idempotency_key` | `RotateRefundKey` 原地換鍵（讀，`refund.go` 218、434） | **沒有**嘗試表；舊鍵被覆蓋後就消失（讀） |
| 轉帳、轉帳撤回（movements） | 鍵＝列 id | 被拒就寫新的一列（讀，`movement.go` 171–177） | 每列就是一次嘗試（只增不改） |

「暫時性拒絕」的定義：`ErrRetryableRefusal` 只在 HTTP 429（請求太多）或 `balance_insufficient`（餘額不足，4xx）時成立（量：`stripe.go` 56）。只在「這把鍵的第一次呼叫」被拒才換鍵（讀，`firstCall`）。

### 業界基準（Stripe 官方文件，這次已抓取）

來源：<https://docs.stripe.com/api/idempotent_requests>、<https://docs.stripe.com/error-low-level#idempotency>（量：2026-12-19 抓取）。

1. 「Stripe saves the status code and body of the first request made with a given idempotency key after endpoint execution begins」；參數驗證失敗或與同鍵的請求同時執行時「we don't save the idempotent result … You can retry these requests」。
2. 429 屬於「Errors that occur before execution begins, such as invalid parameters, an invalid API key, or rate limiting, don't cache a result」。→ **429 用同一把鍵重送就好，不需要換鍵**（推論）。
3. 執行開始後的 4xx（例如 `balance_insufficient`）會被快取：「Retrying a cached 400 response with the same key returns the same error」。→ 這種情況**一定要換鍵**才能再試（推論）。
4. 換鍵的條件：「If you need to change the request parameters, first establish that the original operation didn't succeed and isn't still executing. Use a new key for the corrected operation.」被快取的 4xx 就是「原操作沒成功」的證明（推論）。
5. 「If your application retries across separate SDK calls or process restarts, generate and persist a key for the operation and supply it to every attempt.」→ 鍵要先存再呼叫（讀）。
6. 5xx 與網路錯誤是結果不明，不能換新鍵，先查回對帳（讀）。現行 `callUnknown` 路徑符合（讀）。

成熟支付系統對「嘗試」的通行建模（推論，沒有單一官方來源，標為**未知**的業界共識）：業務請求（一筆付款、一筆退款）一列；每次對金流商的呼叫是一列只增不改的嘗試紀錄，鍵＝嘗試 id，嘗試列上記呼叫時刻、結果、外部 id；「換鍵」就是「關閉舊嘗試、插入新嘗試」，舊鍵永遠留著可以查回。本 repo 的 movements 已經是這個模型。

### 診斷：兩把鍵是不是重複的機制？

是（推論，依讀到的 schema 與查詢）：
- 建立付款的鍵有兩個存放處：`payments.create_idempotency_key` 是「目前有效嘗試的鍵」的複本，`payment_attempts.idempotency_key` 才是每次嘗試的紀錄。兩處要靠 `RotateCreateKey` 與 `SupersedeEffectiveAttempt`／`EnsureEffectiveAttempt` 在同一交易內一起改來維持一致——同一個事實存兩次。
- 呼叫時刻存了兩次（`payment_attempts.called_at` 與 `payments.create_called_at`），查回失敗次數 `create_lookup_failures` 卻只存在 `payments`、不在嘗試列上（量：schema）。所以每條換鍵路徑（`RotateCreateKey`、`RebindCreatingPayment`、`ResetPayment`）都必須回頭清 `payments` 的欄位。這是嘗試狀態一半放錯表的徵狀。
- 退款完全沒有嘗試表，舊鍵被覆蓋：如果換鍵之前那次呼叫其實有成功（理論上被快取的 4xx 不會，但分類錯一次就會），就再也找不到舊鍵去查回（推論）。

換鍵本身的語意是對的（Stripe 第 3、4 點），錯的是**存放模型**；另外 429 換鍵是多餘的（第 2 點）。補充（量：讀 `go.mod` 的 `stripe-go/v87 v87.2.0` 模組原始碼與本 repo 設定）：stripe-go 的自動重試只對 `lock_timeout` 的 429 用同一把鍵重送（`error.go` 459–469），一般限流的 429 不重試；而本 repo 設 `MaxNetworkRetries: 0`（`internal/platform/stripe/client.go` 92），SDK 完全不重試，429 全由我們的工作排程處理。movements 已把 429 歸為 `ErrThrottled`（`charge/stripe.go` 71；它之後是否同鍵重送、不寫新列沒有讀，推論），付款與退款卻歸為 `ErrRetryableRefusal`（換鍵）——同一個 429 在同一檔內兩種處理（量）。

### 選項

| 選項 | 內容 | 什麼情況會出錯 | 可逆性 | 估計大小 |
|---|---|---|---|---|
| A. 維持現狀 | — | 兩處存同一把鍵；退款舊鍵遺失；三種搬錢動作三套模型，審查與 mutation 都要各寫一份（推論） | — | 0 |
| B. 只修分類：429 不換鍵、同鍵重送 | `stripe.go` 的 `classifyMoney` 比照 `classifyMovement`，429 歸為限流（同鍵、稍後重送），只有快取的 4xx（`balance_insufficient`）才換鍵；SDK 的重試維持關閉（`MaxNetworkRetries: 0`），由工作排程負責退避 | 只減少一部分換鍵；存放模型的重複仍在 | 可逆 | 1 檔＋改寫 4–5 個測試（估計） |
| C. **統一為「嘗試列＝一把鍵」（根本修法，建議）** | 付款：鍵只存在 `payment_attempts`（鍵＝嘗試 id 或保留欄位但只在嘗試列），把 `create_called_at`、`create_lookup_failures` 搬到嘗試列；刪 `payments.create_idempotency_key`、`create_called_at`、`create_lookup_failures` 與 `RotateCreateKey`；`RebindCreatingPayment`、`ResetPayment` 不再改 `payments` 的鍵欄位，改成「關閉有效嘗試、插入新嘗試」（與換鍵共用同一個函式）。換鍵＝supersede＋insert。退款：新增 `refund_attempts`（refund_id、鍵＝id、called_at、lookup_failures、外部 id、結果），刪 `refunds.idempotency_key` 與 `RotateRefundKey`。加上 B 的分類修正 | 遷移時「有效嘗試唯一」的不變量要靠部分唯一索引守（已有 `payment_attempts_effective` 可比照）；查回（`FindPayment`／`FindRefund`）要改用嘗試列的鍵。上線前無資料遷移負擔（讀：repo `AGENTS.md`） | 可逆（純內部 schema，上線前） | 估計（依 `rg` 量到引用鍵欄位或換鍵查詢的檔）：schema＋新 migration 2 檔；queries `payments.sql`、`refunds.sql` 2 檔＋sqlc 生成（`payments.sql.go`、`refunds.sql.go`、`models.go`，以及 `admin.sql.go` 175、`orders.sql.go` 38 這兩個 `SELECT` 會讀到 `create_idempotency_key`、`create_called_at`、`create_lookup_failures`，量）約 5 檔；正式程式 `create.go`、`refund.go`、`attempt.go`、`anomaly.go`、`service.go`、`port.go`、`stripe.go`、`fake.go` 約 6–8 檔；測試：把「429 → 換鍵」寫死的 `converge_integration_test.go` 53、`converge_round3_integration_test.go` 16–26、`refund_integration_test.go` 256、278、`internal/charge/refund_test.go` 132 必須改寫，另 `charge_integration_test.go`、`payment_integration_test.go`、`charge_attempts_integration_test.go`、`stripe_test.go`、`fake_test.go`、`job_error_test.go` 可能要跟著改，約 8–11 檔；`internal/charge/AGENTS.md` 1 檔；mutation 清單 1 份。合計約 22–28 檔，模組只有 payment 一個 |
| D. 讓 movements 改成付款／退款的模型（反向統一） | movements 改成原地換鍵 | 丟掉已經正確的只增不改模型，與 Stripe 第 5 點及查回需求相反（推論） | 可逆 | 中 |

### 約束帳本

| 約束 | 推離基準的方向 | 屬性 | 來源 |
|---|---|---|---|
| Stripe 對快取 4xx 必須換鍵、429 不快取 | 定義正確語意 | REAL（外部系統） | Stripe 文件，量 |
| 「延到上線前再統一」 | 推向 A | SELF-IMPOSED：計畫排序，程式在我們邊界內 | 計畫第 50 行 deferred 清單 |
| 改動牽涉 2b5a3d1c 剛完成的程式與測試 | 推向 A／B | SELF-IMPOSED：改動大小 | — |
| 上線前不受相容性約束、無既有資料 | 允許 C 直接改 schema | 允許 | repo `AGENTS.md` |
| 「一步牽動超過 5 個模組就拆」 | 不受影響：C 只動 payment 一個模組 | — | `CLAUDE.local.md` |

沒有任何 REAL 約束推離基準。

### 建議

**C（含 B 的分類修正）**，作為 2b5a3d2 之前或之內獨立的子步驟（建議拆成 2b5a3d2a，契約 Money 的工作在 2b5a3d2b），因為兩者檔案幾乎不重疊、審查焦點不同（推論）。

- 驗收 mutation 建議：換鍵後舊嘗試列被改寫而不是新增；429 換鍵；快取 4xx 沒換鍵；查回用了非有效嘗試的鍵；退款換鍵後舊鍵查不到；`RebindCreatingPayment` 換金流商後沿用舊嘗試的鍵；`ResetPayment` 後沿用舊嘗試的鍵或沒有關閉舊嘗試——都要變紅。
- 終局：建立付款、建立退款、轉帳、撤回四種搬錢呼叫都是「嘗試列＝一把鍵、只增不改」；`D68`（`internal/charge/AGENTS.md` 第 9 行的換鍵規則）改寫為「429 同鍵重送；快取的 4xx 才關閉嘗試、新增嘗試」。
- 什麼事實會推翻建議：若查回必須依賴「業務列上的單一鍵」才查得到，C 的查回要多一層。讀過 `internal/platform/stripe/payment.go`：建立時把冪等鍵寫進 metadata 的 attempt id（`withAttempt(…, IdempotencyKey)`，127、219），`FindPaymentIntentByAttempt`（169–）與 `FindRefundByAttempt`（246–）比對的是 `Metadata[MetaAttemptID]`，也就是**鍵本身**（讀）。所以只要嘗試列的 id 就是鍵，查回不需要改語意（推論）。

---

## 3. 2b5a3d2 範圍內其他看起來建立在錯誤前提上的修補

1. **「legacy `paymentserver` 的對外金額改 Money」**（計畫第 141 行）：前提「舊介面要跟著新契約演進」與絞殺者模式相反，100% 在步驟 9 丟掉。見決策 1。
2. **deferred 清單把冪等鍵統一列為「最晚上線前」**（第 50 行）：程式是長期的、沒有 REAL 約束，延後只是累積技術債，違反 repo「不留技術債」。見決策 2。
3. **`internal/charge/AGENTS.md` 第 9 行的 D68 把 429 與餘額不足一起當「換鍵」**：與 Stripe「429 不快取、同鍵重送」不符，也與同一檔 `classifyMovement` 對 429 的處理不一致（量：文件；讀：`charge/stripe.go` 56、71）。
4. **範圍外的說明**：收款帳戶建立（`accounts.create_idempotency_key`，`db/schema.sql` 21）也有自己的鍵與換鍵查詢（`accounts.sql.go` 725），屬於 onboarding（開通收款帳戶）流程，不在 2b5a3d2 與這個決策的範圍；若之後要統一，另開評估（讀）。
5. **「消費端清單開工時用 2b5a 的搜尋收窄」**：不是錯誤前提，但沒有寫成可重跑的指令，驗收時無法證明沒有遺漏（推論）；建議把搜尋指令寫進驗收。
6. 未檢查（**未知**）：seller `net_amount`「兩種幣別」的語意（訂單幣別與入帳幣別）是否在模組規格 `backend/docs/modules/payment/*.md` 有唯一定義；這次沒有讀那些檔案。
