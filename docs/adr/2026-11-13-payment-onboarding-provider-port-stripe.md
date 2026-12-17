# 賣家收款開通：經 provider 中立的 payment port，作品集接 Stripe Connect 測試模式

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-10-29 至 2026-11-14 分次決定；各決定的日期在決策段） |
| 領域 | payment |
| 日期 | 2026-11-13 |
| 影響範圍 | `internal/modules/payment`（port、adapter、`payment.accounts`）、`internal/platform/stripe`、`internal/platform/inbox`、`internal/modules/seller`（開通閘門、`GetMyOnboarding`）、`internal/modules/reviewqueue`、`api/hawkr/payment`、`api/hawkr/seller`、`api/hawkr/admin/payment`、`api/hawkr/identity`、website、admin、seller-app |
| 相關 | 收款帳戶歸 payment、webhook inbox 由 platform 提供，已寫在 `2026-09-24-go-modular-monolith.md` 文末 2026-11-06 修訂，本檔只指過去；平台審核、防詐身分比對、入駐同意與個資保留見 `2026-11-13-seller-platform-review-and-identity-matching.md`；文案分界見 `2026-10-17-multi-locale-architecture.md` |
| 路徑基準 | `backend/` |

## 脈絡

賣家要先通過平台審核，再讓金流商開通收款帳戶，店家才能公開曝光。公司時期的做法是平台自己收身分證號、銀行帳號與證件，審核後以 PayUni 代理商 API 建子商店。單體搬遷時要決定收款開通怎麼放；作品集既拿不到 PayUni 測試帳號，也不能在台灣示範任何在地金流。

約束：
- 外部：沒有 PayUni 測試帳號，代理商 API 要簽約才開通（Will 2026-10-29 決定不簽）；PayUni 程式因此無法對真實 sandbox 驗證。
- 外部：Stripe 不接受台灣的平台帳號，Connect 跨境撥款只開給平台在 US、UK、EEA、CA、CH；沒有台灣的超商代碼、ATM、LINE Pay、街口（https://stripe.com/global、https://docs.stripe.com/connect/cross-border-payouts、https://docs.stripe.com/payments/payment-methods/payment-method-support，2026-10-29 核對）。Stripe adapter 因此只示範機制。
- 外部：平台自己收款再轉給賣家可能落入《電子支付機構管理條例》的代理收付（第 3、5 條；第三方轉載，未在全國法規資料庫核對，未確認）。只影響真實上線。
- 外部：Stripe v2 有 `configuration.recipient` 的帳戶必須帶 `contact_email`（sandbox 實測，兩種 dashboard 都回 400）；v2 的 Account Link 在一般測試模式不能建，要用 sandbox。
- 外部：webhook 會重送、不保證順序（https://docs.stripe.com/webhooks）。
- 外部：Stripe v2 的冪等鍵保存 30 天；v2 失敗的請求不重播，同一把鍵改對內容後可以成功（sandbox 實測）。
- 繼承：系統從未上線，沒有相容性與資料搬移約束（根 `AGENTS.md`）；現在仍成立，上線後失效，之後的改動要走 expand-contract。
- 繼承：外部呼叫不在 transaction 內、webhook 先寫 inbox（`backend/AGENTS.md` 單體規則 5）；仍成立：transaction 內打外部 API，失敗時會留下半成品。
- 繼承：可曝光公告與 social 的可見性在 SQL 端直接讀 view `seller.store_requirement_flags`，不能呼叫 Go；仍成立：它們是資料庫函式。
- 繼承：使用者面文字依目錄分界（`2026-10-17-multi-locale-architecture.md`）；仍成立。
- 繼承：已套用的 migration 不得修改（`backend/AGENTS.md` 單體規則 6）；仍成立，但只在分支新增、尚未併入 `dev` 的 migration 沒有已套用的對象，可在合併前壓平。
- 不再成立而拿掉：平台先收身分證號、銀行帳號、證件再送金流商，以及「平台與 PayUni 兩關都過才能收單」。理由：平台持有最多個資，沒有業界基準支持。

## 考慮過的方案

「基準」是同樣條件下、假設還沒有程式碼時的業界做法；標「推測」的是沒有核到官方出處。未採方案的理由在決策段。

| 決定 | 基準（業界做法與來源） | 採用 | 未採 |
|---|---|---|---|
| 收款 adapter | 平台把開通交給 connected account 的 provider（Stripe Connect recipient 帳戶，https://docs.stripe.com/connect/accounts-v2） | Stripe Connect 測試模式，PayUni adapter 刪除 | PayUni adapter 留在 port 後面；簽 PayUni |
| port 的兩軸 | Stripe 分開「誰收資料」與「用什麼介面」（https://docs.stripe.com/connect/onboarding、https://docs.stripe.com/connect/hosted-onboarding） | 收件方式是 port 的軸（預設金流商收件）；session 的形狀由帳戶列的收件方式與呼叫端宣告的內嵌能力決定，不是第二個軸 | 預設平台收件；平台自建表單再送出 |
| 內嵌元件的使用者驗證 | 平台負責補件的帳戶可關掉 Stripe 登入視窗，代價是平台承擔負餘額（https://docs.stripe.com/connect/get-started-connect-embedded-components?platform=web） | 關掉 | 維持預設 |
| 測試平台國別 | 平台與 connected account 在支援的國別組合內（脈絡的外部約束） | US | SG、JP、US 平台跨境撥到台灣 |
| Stripe API 與 client | 新整合用 Accounts v2，事件用 thin events 並重讀物件，client 用官方 SDK（https://docs.stripe.com/connect/accounts-v2、https://docs.stripe.com/webhooks） | v2、官方 stripe-go v87.1.0 釘的 API 版本、收到後一律重讀 | 手寫 HTTP client 加釘 preview 版本；舊 preview；v1 Accounts；信任事件內容 |
| 狀態模型 | 完成看 `stripe_transfers.status`，行動方看 `status_details` 的 `resolution`（https://docs.stripe.com/connect/marketplace/tasks/onboard） | 5 值，由 `stripe_transfers` 推導 | 加 `ONBOARDING`；自創「已送出」；只存原始 JSON |
| 閘門與收款模式 | capability 加 requirements 當授權依據（`2026-09-18-seller-capability-authorization.md` 2026-10-08 修訂）；付款時還不能轉帳（等履約）且平台承擔負餘額時用 separate charges and transfers（https://docs.stripe.com/connect/charges、https://docs.stripe.com/connect/separate-charges-and-transfers） | 平台審核核准且轉帳能力 active；separate charges and transfers | 只看平台審核；看 `charges_enabled`；destination charges；destination charges 加手動撥款 |
| 建立時點、冪等與分步 | 隨機 v4 UUID 當冪等鍵，v2 鍵期限 30 天（https://docs.stripe.com/api/idempotent_requests、https://docs.stripe.com/api-v2-overview#idempotency） | 核准後建立，保存的 UUID 當鍵，先寫本地列；建立請求內容固定，信箱與設定另以更新寫入 | 送出即建；首次收款才建；每次新鍵；管理員補件；冪等鍵與信箱一起存、原樣重送 |
| 聯絡信箱 | 用平台已有的使用者信箱建帳戶，持有人可在開通頁面改（https://docs.stripe.com/connect/marketplace/quickstart、https://docs.stripe.com/connect/hosted-onboarding） | 帳號層級，建立外部帳戶的當下讀取，不存副本 | 直接用登入信箱；KYC 申請欄位；客服信箱；電話；核准時快照到收款帳戶列 |
| 快取不倒退 | 事件不保證順序，收到後重讀（https://docs.stripe.com/webhooks）；寫入條件沒有統一名稱（推測） | 讀取開始時間不早於 `fetched_at` 才寫 | 排 job 並等結果；整列覆寫不比時間 |
| 開通狀態與下一步 | 伺服器整理 requirements，平台只呈現（https://docs.stripe.com/connect/onboarding）；讀取方法無副作用（https://google.aip.dev/131）；下一步由伺服器決定、狀態靠 webhook 與自動重讀、動作只在一個設定頁執行（Will 2026-11-14 與業界做法比較時的描述，未逐項核出處） | 伺服器推導，下一步只讀任務的 `action`；唯讀 `GetMyOnboarding` 加寫入類 `RefreshMyPaymentAccount`，client 自動呼叫 | client 各自推導；共用 client 函式庫；讀取帶 `refresh`；賣家端手動重新整理按鈕 |
| 文案歸屬 | 同一個 enum 的對照表只寫一份（`2026-10-17-multi-locale-architecture.md`） | 標題與狀態句由伺服器，說明與標籤進目錄 | 伺服器送說明；兩端各寫 |
| 模組歸屬 | 資源的 API 在擁有者的 service，擁有者驗證留在上層入口（`internal/modules/payment/CARRYOVER.md`） | 賣家端 RPC 留 seller，後台 RPC 在 payment | 全搬 payment；全留 seller |
| App 內開通 | Stripe 有 iOS、Android 的 account onboarding 元件（https://docs.stripe.com/connect/supported-embedded-components） | 外部瀏覽器加 website 靜態頁，回前景重讀 | App 內嵌 SDK；deep link |
| 個資清理與外部帳戶 | 計畫沒有記業界基準 | 清理先關閉外部帳戶、成功才刪本地列 | 只刪本地對應、關閉延後到上線前 |
| 開通 session 的內容 | 計畫沒有記業界基準 | session 帶 provider 與公開金鑰，金鑰由後端一處設定 | website 的 build 設定放金鑰，延後到接第二家金流商 |
| 回跳網址 | 計畫沒有記業界基準 | client 傳目的地 enum 與語系，伺服器用 `PUBLIC_WEB_ORIGIN` 組網址 | client 傳完整網址 |
| 契約刪欄位與 `reserved` | `reserved` 防的是已發佈的 client 與已存的資料 | `v1alpha1` 不留，改名 `v1` 之後才留 | 維持現況，上線前也留 |
| fake provider 的環境 | 計畫沒有記業界基準 | 只能在 dev 環境選到，不成立時啟動失敗 | （計畫沒有列未採方案） |
| 分支內 migration | 計畫沒有記業界基準 | 分支新增、尚未併入 `dev` 的 migration 在合併前壓平，對 `dev` 的任何合法資料都能套用 | 照現況合併；只刪「種子資料會違反」的列；一句都不刪 |

## 決策

賣家收款開通只經 provider 中立的 payment port。作品集的 adapter 是 Stripe Connect 測試模式，預設由 Stripe 收件加託管頁面，平台收件的帳戶在能承載內嵌元件的 client（website）用內嵌元件、其餘用託管頁面；平台不收身分證號、銀行帳號與證件；PayUni adapter 刪除。店家公開曝光要平台審核核准且轉帳能力 active，狀態、任務清單、下一步與閘門由伺服器從同一組來源欄位推導，client 只呈現。

**收款 adapter**（Will 2026-10-29、2026-11-02）：Stripe Connect 測試模式，單體的 PayUni adapter 刪除。付款、退款與轉帳已由單體計畫 B2 搬進 payment 模組，經 provider port 呼叫 Stripe，Java payment-service 與 PayUni 程式已刪（ADR `docs/adr/2026-11-23-payment-module-charges-refunds-transfers.md`）；物流改賣家自寄（`docs/adr/2026-11-15-fulfillment-seller-managed-shipping.md`），由 B3 搬。
- 未採：PayUni adapter 留在 port 後面當第二個 adapter：沒有測試帳號無法驗證，會隨 port 演進失真；git 找得回。
- 未採：簽 PayUni：測試帳號要簽約，作品集要展示國際標準。

**port 的能力描述與 session 的形狀**（Will 2026-10-29、2026-11-02；2026-11-14 改為 D58）：port 的能力描述有 `requirement_collection`（`provider` 金流商收件、`platform` 平台收件，帳戶列上也存；行程設定只決定新列寫入的值）與 `embedded_runtimes`（provider 能開內嵌 session 的執行環境，Stripe 是 `STRIPE_CONNECT_JS`，fake 沒有）。開通 session 的形狀不是 port 的第二個收件軸：由 `account.ChooseSession` 唯一決定，條件是列保存的收件方式是平台收件，而且 provider 支援的與呼叫端宣告的內嵌執行環境有交集才回內嵌（Account Session），其餘一律回託管連結（Account Link；平台收件的帳戶走託管連結可行，sandbox 實測）。預設是金流商收件加託管頁面。port（`Provider`）的方法是 `Name`、`Capabilities`、`AcquireAccount`、`ConfigureAccount`、`CreateOnboardingSession`、`FetchAccount`、`CloseAccount`、`ParseEvent`，沒有 `SubmitKYC`，平台不自建 KYC 表單，也不再收身分證號、銀行帳號與證件；統編是市集登記資料，仍由平台收。這修訂了先前的「介面由收件方式決定」（D2）。
- 未採：預設平台收件：沿用舊畫面最多，但平台持有的個資最多。
- 未採：兩種收件都由平台自建表單再送出：兩邊重複收個資。
- 防詐訊號改用銀行帳號 fingerprint 與統編的雜湊，細節在平台審核 ADR。觸發重建：決定接台灣金流商。

**內嵌元件關掉 Stripe 使用者驗證**（Will 2026-11-03）：平台收件的 Account Session 帶 `disable_stripe_user_authentication`。賣家已用 Google 或 LINE 登入，平台收件的目的就是賣家留在平台頁面完成。代價：平台承擔負餘額；本平台的帳戶本來就由平台承擔損失（`losses_collector=application`），所以代價已在。託管頁面不受影響。
- 未採：維持預設：賣家每次開通都要另外登入或註冊 Stripe。

**測試平台帳號是 US**（Will 2026-11-02）：US 平台，沿用不改。
- 未採：SG：平台收件的帳戶卡在 `proof_of_liveness`，沒有 API 參數可繞。
- 未採：JP：KYC 欄位與文件以日文為主。
- 未採：US 平台跨境撥到台灣：台灣只能開 transfers，離上線情境更遠。

**Stripe API 與官方 SDK**（Will 2026-11-02、2026-11-03；改用 SDK 2026-11-13）：帳戶用 Accounts v2（configuration `recipient`，capability `stripe_transfers`）。client 用官方 `github.com/stripe/stripe-go/v87` v87.1.0（`internal/platform/stripe` 在 SDK 之上只加錯誤分類、429 退避與總逾時），所有呼叫（v2 帳戶、Account Link，以及 v1 的 Account Session 與外部銀行帳號列表）都用 SDK 釘的 API 版本 `2026-10-28.endive`，不逐次覆寫 `Stripe-Version`。當初為了 capability 的 `rejected` 狀態與 Account Link 不帶 `configurations` 而釘 preview，這兩項都已進 GA；sandbox 實測此版本下建立、Account Link、讀取、兩支 v1 呼叫與關閉都成功。webhook 只收平台自己的 `v2.core.account` 開頭的 thin events：簽章用 SDK 驗，之後只讀事件 id、type 與相關物件，收到後一律重讀帳戶，不信事件內容；驗過簽章但不處理的事件回 2xx，不寫 inbox。
- 未採：手寫 HTTP client 並把理由（釘 preview、不新增依賴）記成沿用：手寫的必要條件是沒有官方 SDK，對 Stripe 不成立。
- 未採：v87.0.0 加 `2026-09-30.endive`：拿不到 87.1.0 對 webhook secret 與重試的修正。
- 未採：v87.1.0 逐次覆寫回舊的兩個版本：每個呼叫都與 SDK 型別的版本不一致。
- 未採：舊 preview：被拒狀態要從 `status_details` 推斷、升級時重做。
- 未採：v1 Accounts：只有台灣只收轉帳的帳號需要，US 碰不到。
- 未採：信任事件內容：事件不保證順序，重讀才是最新。

**收款帳戶的狀態模型**（Will 2026-11-02，2026-11-03 改依 v2）：5 值 `NOT_CREATED`、`UNDER_REVIEW`、`ACTION_REQUIRED`、`ENABLED`、`DISABLED`，由 `account.StatusOf` 從轉帳能力的快照推導：無外部 ID 是 `NOT_CREATED`；`active` 是 `ENABLED`；任何一筆細節要賣家行動（含 `pending`）是 `ACTION_REQUIRED`；其餘 `pending` 是 `UNDER_REVIEW`；`rejected`、`unsupported`，以及 `restricted` 加平台處理或無解法，是 `DISABLED` 並存原因碼；不認得的值與 `restricted` 卻沒有細節是 `UNDER_REVIEW` 並記警示。細節多筆時賣家能行動的優先，但 `rejected`、`unsupported` 是終態，優先於補件。建立外部帳戶後、第一次同步前的列是 `ACTION_REQUIRED`。快取（`payment.accounts`）存推導後的 `status`、`status_reason`（provider 原因碼，只給後台）、`transfers_active`、`payouts_active`、`requirements` 原始 JSON、`fetched_at`；不另存 capability 的 status 與 resolution。`payouts` 受限不進閘門，只顯示。
- 沒有 `ONBOARDING`：v2 沒有「已送出」訊號，新帳戶一開始就是 `restricted`＋`requirements_past_due`＋`provide_info`、原因全是 `routine_onboarding`（`internal/platform/stripe/testdata/retrieve_provider_new.json`），賣家動作與補件相同；賣家端文案不得把這時的 past_due 寫成逾期停用。
- 未採：以 requirements 計數造「已送出」、以 `routine_onboarding` 推 `ONBOARDING`、以賣家有沒有開過連結判斷：都是自創語意。
- 未採：只存原始 JSON 讓 client 判讀：補漏輪詢要以狀態篩選（索引 `accounts_poll`），後台要列表。
- 未採：不認得的值猜成拒絕：Stripe 可以解除限制，掉了 webhook 時只有輪詢補得到。

**開通閘門與收款模式**（Will 2026-10-29、2026-11-02）：店家通過閘門要平台審核核准且轉帳能力 active。view `seller.store_requirement_flags` 輸出 `kyc_approved` 與 `transfers_active`，`onboarding_complete` 是兩者的 AND；`transfers_active` 讀 seller 自存的副本（`seller.payout_capabilities`，由 payment 發的 `PayoutAccountChanged` 經 seller 的同 transaction 訂閱者更新）。收款模式是 separate charges and transfers（2026-11-23 Will 改，原為 destination charges）：買家付款進平台帳戶，付款帶 `transfer_group`（訂單 ID）；訂單完成時才建立帶 `source_transaction` 的 transfer 轉給賣家；完成後的退款先撤回轉帳，賣家餘額不足時由平台吸收。理由：一筆付款只對一家店，但錢要等履約完成才給賣家，destination charges 付款當下就轉；本平台 `losses_collector=application`，符合 Stripe 建議 SCT 的條件。比較與出處：`git show 4d5af0c1d:./backend/docs/plans/2026-11-23-b2-payment/charge-model-brief.md`。代理收付的法規前提未確認，只影響上線。
- 未採：只看平台審核：店家可能在金流商未開通時曝光卻收不了款。
- 未採：看 `charges_enabled`：v2 的 recipient 帳戶沒有這個欄位，轉帳能力才是平台轉帳給賣家的前提。
- 未採：destination charges：付款當下就轉給賣家，賣家可能在出貨前提領，完成前的取消要向賣家追回。
- 未採：destination charges 加賣家手動撥款：錢已在賣家帳戶，只是凍結；Stripe 明說不是託管，提領時機要另外管。推翻條件：Stripe 對平台持有資金有短於「完成期限加售後期限」的上限。

**建立外部帳戶的時點、冪等與分兩步建立**（時點與冪等 Will 2026-11-02；分兩步 2026-11-14）：平台審核核准後才建立。核准的 transaction 內只 INSERT「建立中」的列（`external_account_id` 為空，`create_idempotency_key` 是寫列時產生並保存的 UUID，`ON CONFLICT DO NOTHING`）並排以 `store_id` 為唯一鍵的建立 job；外部呼叫在 transaction 外，同一家店的每次重試都用列上的鍵。一店一個外部帳戶，關店再開沿用。建立失敗由 River 退避重試，用完記 `create_failed_at`，進後台待辦 `PAYMENT_ACCOUNT_CREATE_FAILED`；管理員只有「重新整理」與「重試建立」，缺件由賣家經新的開通連結補。
建立分兩步，都在 Stripe adapter 內：第一步只帶不會變的內容（`metadata.store_id` 與 `metadata.hawkr_namespace`，後者來自每個環境不同的必填設定 `STRIPE_ACCOUNT_NAMESPACE`，D61），用列上的冪等鍵，本文固定，同一把鍵永遠得到同一個帳戶；第二步用更新寫入當下的聯絡信箱、recipient 設定、責任歸屬、identity 與 dashboard，可重複送出。第一步拿到外部 ID 就寫進帳戶列（不等第二步），第二步成功才記 `create_completed_at`，「已建立」「可開通」「輪詢」「同步」都看它，不看有沒有外部 ID（D59，2026-11-14 修訂「兩步都成功才寫外部 ID」）；port 因此拆成「取得 ID」（`AcquireAccount`）、「完成設定」（`ConfigureAccount`）（D63 刪除了曾加的只找不建的 `ResolveAccount`：結果不明的列改由同一把冪等鍵在 7 天內重送了結，不列出帳戶）。原因：第 2 輪設計審查指出，兩步都成功才寫 ID、列上又分不出「從沒呼叫」與「結果不明」，且會過期（30 天）的冪等鍵被當成查詢鍵，沒有外部 ID 又問不到 provider 的列被直接刪、丟掉唯一能找回外部帳戶的鍵；現在呼叫前先記 `create_called_at`，從沒呼叫過的列直接刪，呼叫過的列由週期掃描以同一把鍵重送取回 ID，7 天（小於冪等鍵保存期 30 天）仍了結不了就進終局交管理員，不列出帳戶（D63，2026-11-14 修訂 D59 的列出對帳）。原因（兩步本身）：聯絡信箱改成每次嘗試讀當下的值之後，冪等鍵與請求內容不再是一個單位：第一次請求結果未知而信箱又變了，Stripe 回 `idempotency_error`，後台重試沿用同一把鍵，永遠建不出來。sandbox 實測：只帶 `metadata` 建立成功；更新寫入信箱與設定成功、重送成功；更新之後才建得出 Account Link；失敗的請求不重播，同一把鍵改對內容後成功。
- 未採：申請送出就建：被退回的申請也會留下外部帳戶。
- 未採：賣家第一次要收款才建：要改建立 job、輪詢與後台重試。
- 未採：每次呼叫產生新鍵：重試會建第二個帳戶；關店再開另建帳戶：賣家要重新開通，外部帳戶變兩個。
- 未採：管理員重新綁定或補件：管理員沒有可補的資料。
- 未採：把冪等鍵與這次用的信箱一起存在列上、結果未知時原樣重送：信箱副本會留到管理員處理，還要定義哪些錯誤算明確拒絕。
- 未採：後台重試時換鍵：第一次已建成時留下沒人知道的帳戶。
- 結果不明的列只用持有的冪等鍵了結（D63，取代 D59 的列出對帳）：Stripe v2 的帳戶列表不能依 `metadata` 篩選、最終一致，列出全平台帳戶在約 1000 個帳戶以上失效，所以不列出帳戶、不換新鍵。週期掃描對每一筆「呼叫過、沒有外部 ID」的列在保存期內以同一把鍵重送取回 ID；標成結果不明後 7 天（小於保存期 30 天）仍了結不了就進終局。管理員「重試建立」：保存期內以同一把鍵重送；超過保存期等於聲明金流商那邊沒有這家店的帳戶，要明確確認（`acknowledge_no_provider_account`）才換新鍵，並寫後台紀錄（D62）。`metadata.store_id` 與 `metadata.hawkr_namespace` 照寫，之後做全平台孤兒帳戶稽核不必回填（D61：兩個資料庫可能共用同一個 Stripe 帳號，所以命名空間每個環境不同）。推翻條件：Stripe 為 v2 帳戶提供 `metadata` 篩選，或同鍵重送拿不回原帳戶。未採：維持逐列掃描加列出對帳；排程的全平台對帳（觸發：出現第一筆因逾期進終局的列，或上線前要做孤兒帳戶稽核）；靠 `v2.core.account.created` 事件認領 ID（與同鍵重送重複，事件會遺失）。

**聯絡信箱在建立外部帳戶的當下讀取**（Will 2026-11-03；改為建立當下讀取 2026-11-13）：信箱在帳號層級：provider 驗證過的 `email` 優先，沒有才用自填的聯絡信箱（`api/hawkr/identity` 的 `GetContactEmail`、`SetContactEmail`；自填的未驗證，只在沒有可用的已驗證信箱時可設）。賣家送審要求帳號有其中之一（`CONTACT_EMAIL_REQUIRED`）；核准不再檢查信箱。payment 不存信箱：建立 job 在呼叫金流商的當下經 `Owners` 的 `OwnerContactEmail` 讀取（由組裝點以 seller 與 identity 的公開 API 實作），讀不到時不呼叫金流商、記成建立失敗。核准之後賣家改了信箱，建立時用新的。快照到收款帳戶列是帳戶還在 seller 時的形狀；payment 成為獨立模組之後建立 job 已能向上讀，下層不存上層個資的副本。
- 未採：直接用登入信箱：LINE 可能沒有信箱，賣家也改不了。
- 未採：KYC 申請上的獨立欄位：client 契約拿不到登入信箱，同一人有兩個來源。
- 未採：客服信箱（公開地址）、電話（Stripe 仍要求信箱）。
- 未採：維持核准時快照、把「再次核准不更新信箱」記成延後項。

**快取不倒退**（Will 2026-11-11）：同步寫快取時，只有這次讀取的開始時間不早於已存的 `fetched_at`（NULL 一律寫）才寫；被擋下的那次不標記 inbox 事件已處理、不發 `PayoutAccountChanged`（較晚開始的讀取已涵蓋它）。條件的存在理由是有 job 以外的同步呼叫（賣家與後台的重新整理），「一個帳戶同一時間一個同步」只剩 River 唯一鍵保證；那個呼叫拿掉時，條件一起拿掉。
- 未採：RPC 排 job 並等結果：handler 要多一套等待與逾時機制。
- 未採：整列覆寫不比時間：較早開始的讀取可能蓋掉較新的快取與 seller 的副本。

**開通狀態與下一步由伺服器推導**（Will 2026-11-05、2026-11-10、2026-11-11、2026-11-13）：`GetMyOnboarding` 唯讀（NO_SIDE_EFFECTS），回依序的必要任務（`PROFILE`、`PLATFORM_REVIEW`、`PAYMENT_ACCOUNT`）與 `complete`；每項有任務 id、只供分支的狀態、下一步 `action` 與伺服器產生的句子。任務清單與閘門讀同一組來源欄位（view 的 `kyc_approved`、`transfers_active`），不是同一個 Go 函式，因為 SQL 端不能呼叫 Go；兩邊一致由 integration 測試鎖住（兩項任務都完成，等於 view 的 `onboarding_complete`，等於能力沒缺 `ONBOARDING_COMPLETE`）。單一來源讀取失敗只讓該項 `UNKNOWN`；停權與關店不列為任務，由公告頁處理。
- 下一步只有一個來源：website 與 seller-app 的認證頁、錢包面板與閘門橫幅都只讀 `PAYMENT_ACCOUNT` 任務的 `action`（2026-11-13）；按鈕文字只在共用文案目錄的 `seller.OnboardingAction.button.*`。
- 重讀是獨立的寫入類 `RefreshMyPaymentAccount`：同一帳戶 10 秒內不重打 Stripe；名額在呼叫 Stripe 前占用（失敗與並行的都算）；間隔內若名額之後快取已更新就回成功，否則回 `resource_exhausted` 加 `RetryInfo`，不以舊快取回成功。後台的 `RefreshPaymentAccount` 走同一條同步重讀（同一個時間條件與名額），回應帶最新帳戶，admin 沒有輪詢（2026-11-13）。後台 `GetStoreOnboarding` 回與賣家端同一個 message。
- 未採：client 各自組 `GetMyKYC`、`GetMyPaymentAccount`、`GetMyStore`：實測兩端對「平台審核完成」的定義已不一致。
- 未採：共用 client 函式庫：TS 與 Dart 兩份，閘門仍是第三份。
- 未採：Go 算完寫回欄位：寫入時機要與 KYC、副本的更新同步，機制較重。
- 未採：讀取方法帶 `refresh`：讀取帶寫入，停權帳號連讀都被拒；保留 `OTHER_REQUIREMENT` 當保險：七個公開條件都已有任務或公告頁，改用單元測試守住對應。
- 未採：不限頻率或只算成功的讀取：重讀由賣家觸發外部呼叫，連點與 Stripe 故障時的重試都會打到 Stripe；以舊快取回成功：client 對 `unavailable` 自動重試，回成功會蓋掉錯誤。

**收款帳戶的下一步**（Will 2026-11-14）：進行中的收款任務 `action` 是 `NONE`；`OnboardingAction` 沒有「重新整理」，賣家端不再有「重新整理」按鈕，按鈕與說明句只讀任務，徽章讀帳戶狀態。三項：
- `RefreshMyPaymentAccount` 保留，由 client 在進入認證頁、從開通流程返回、App 回前景時自動呼叫（必要條件：返回時 webhook 可能還沒到）；自動呼叫失敗（含 `resource_exhausted`、停權的 `permission_denied`）不顯示，照常讀 `GetMyOnboarding`。未採「刪掉 RPC、由 `GetMyOnboarding` 重讀」：它不重讀，而且停權的店家可以讀它但不能觸發外部呼叫。
- 「開始設定」在每個 client 都能執行：App 送空的內嵌能力清單，一律拿託管連結並開外部瀏覽器；「到網頁完成」的提示與路徑刪除（修訂 D56 第 2 項：原本回網站認證頁、賣家要在網頁再登入一次，現在平台收件的賣家在 App 看到 Stripe 品牌的託管頁，Will 2026-11-14 接受）。未採：App 自己判斷介面只顯示提示（沒有出口）、讀摘要時帶 client 能力。
- 入口頁（網站的閘門橫幅、錢包面板，以及 seller-app 的錢包面板）不讀 `action`，未完成時固定顯示「前往商家認證」連到認證頁。伺服器句子「收款帳戶的狀態正在更新，請稍後重新整理。」因按鈕刪除改成「請稍後再查看。」（英文 `Please check back later.`）；共用文案目錄與後台的重新整理成功訊息跟著改。
- 做法依據：開工前逐分支比對伺服器的 `paymentAccountTask` 與兩個 client 的分支，再與業界做法（下一步由伺服器決定、狀態靠 webhook 與自動重讀、動作只在一個設定頁執行）比較後決定。

**開通 session 帶金流商與公開金鑰**（Will 2026-11-13；形狀改為 oneof 2026-11-14）：內嵌是中立的介面，client 要知道載入哪一家的元件；內嵌 session 以 `embedded` 的 `oneof provider` 分支表示金流商（目前只有 `stripe`，帶 `client_secret` 與 `publishable_key`，初始化元件的公開金鑰，不是 secret），不再有字串型的 `provider` 欄位；金鑰由後端設定 `STRIPE_PUBLISHABLE_KEY` 一處維護：設了 `STRIPE_SECRET_KEY` 卻沒有它，啟動失敗，與收件方式無關（行程設定改成金流商收件後，既有的平台收件帳戶仍會開內嵌 session）。website 依分支選元件，不認得的分支顯示既有的錯誤狀態；website 的 build 設定不再放金鑰。
- 未採：延後到接第二家金流商時再做，維持 website 的 build 設定放金鑰。

**回跳網址由伺服器組**（Will 2026-11-13；語系改走 `Accept-Language` 2026-11-14）：`CreatePaymentOnboardingSessionRequest` 的 client 不傳網址，只傳回跳目的地的 enum（`OnboardingReturnDestination`：網站的認證頁、App 的回跳頁）；語系不再是請求欄位，伺服器取 rpc interceptor 協商 `Accept-Language` 的結果（`uitext.LocaleFrom(ctx)`），修訂了先前的 `locale` 欄位（D49-2：它是語系 ADR 之外的第二條通道）。伺服器以 `PUBLIC_WEB_ORIGIN` 組成完成與過期兩個網址，網站路徑與語系前綴只在 `internal/httpapi/rpc/web_origin.go` 一處，測試確認每個目的地的路徑在 website 的路由存在（`TestOnboardingReturnPagesExistInTheWebsiteRoutes`）。seller-app 與 website 刪掉各自的網站來源設定。
- 未採：維持 client 傳完整網址：網站路徑與語系前綴要在 website 與 seller-app 各寫一份；搬到伺服器後只在一處。

**開通 session 的契約是兩支 `oneof`**（Will 2026-11-14，D58）：第 2 輪設計審查指出回應是型態欄位加攤平欄位，會出現「內嵌介面但網址是網站認證頁」的第三種組合，賣家端帳戶上的開通介面欄位與 session 的介面來源不同，`locale` 是語系 ADR 之外的第二條通道。與業界做法比較（Stripe、Adyen 都是託管回網址、內嵌回 token 兩種資源；Stripe 的內嵌元件不能放 App 的 web view，沒有原生元件時連到瀏覽器）後決定：請求分開帶回跳目的地與呼叫端能承載的內嵌執行環境清單（`embedded_runtimes`，空表示不能內嵌；enum `EmbeddedOnboardingRuntime` 目前只有 `STRIPE_CONNECT_JS`），回應是 `oneof session`（`hosted` 託管連結、`embedded` 內嵌，內嵌再以 `oneof provider` 分金流商），賣家端帳戶上的開通介面欄位與那個介面列舉刪除。伺服器的決定表只在 `account.ChooseSession`（只看帳戶列保存的收件方式、provider 經 port 宣告支援的內嵌執行環境與呼叫端宣告，不比 provider 名稱），fake provider 不支援任何內嵌執行環境，一律回託管連結。語系走 `Accept-Language`（rpc interceptor 協商）。修訂：D2「介面由收件方式決定」、D53 的回應形狀、D56 第 2 項「到網站完成」、D49-2 的 `locale`。推翻條件：平台收件的帳戶在託管頁面走不完開通（2026-11-14 在 sandbox 實測走得完，sandbox 實測）。
- 未採：三支 `oneof`（保留 App 到網站再登入；是實測不成立時的退路）；記錄並延後（留著違反 API 設計規範的型態欄位加攤平欄位）。

**賣家端移除沒有消費端的欄位，列舉搬到擁有者**（Will 2026-11-13）：賣家端 `PaymentAccount` 刪除 `requirement_collection`、`transfers_active`、`requirements`，`CreatePaymentOnboardingSessionResponse` 刪除 `expire_time`（沒有 client 讀；後台的 message 不動），`PaymentAccount` 也刪除開通介面欄位（D58）。`PaymentAccountStatus`、`RequirementCollection` 與呼叫端宣告用的 `EmbeddedOnboardingRuntime` 定義在 payment 擁有的 proto package `hawkr.payment.v1alpha1`，seller 與 admin payment 的 message 都 import 它；共用文案目錄的鍵跟著搬到 `payment.PaymentAccountStatus.*`、`payment.RequirementCollection.*`。
- 未採：只刪欄位、列舉搬家留到付款模組搬進來時；全部延後（計畫沒有寫理由）。

**`v1alpha1` 不留 `reserved`**（Will 2026-11-13）：`api/hawkr/**/v1alpha1` 刪掉欄位或 enum 值時不留 `reserved`，欄位編號與 enum 值連續重編；`reserved` 防的是已發佈的 client 與已存的資料，系統未上線時沒有保護對象，改名 `v1` 之後才留，刪除的編號與名稱都要留。規則寫在 `api-design-guidelines-connect.md`。
- 未採：維持現況，在 API 設計規範寫明上線前也留。

**文案歸屬**（Will 2026-11-05、2026-11-11）：任務標題與狀態句由 seller 模組的 `internal/text` 產生，隨回應以 `LocalizedMessage` 送出，client 與共用文案目錄都不寫；任務說明、面板文字與欄位標籤進共用文案目錄（`seller.OnboardingTaskId.*`、`payment.PaymentAccountStatus.*`）；純畫面文字留在各 client。分界見 `2026-10-17-multi-locale-architecture.md`。
- 未採：任務加 `description` 由伺服器送出：要改契約與三端生成物。
- 未採：兩端各寫說明表：同一個 enum 的兩份對照表，`scripts/check-enum-text-cross.sh` 擋下；拿掉說明文字：畫面文案變動。

**模組歸屬**（Will 2026-11-06）：收款帳戶歸 payment，inbox 由 platform 提供（見 2026-11-06 修訂）。賣家端的 `GetMyPaymentAccount`、`CreatePaymentOnboardingSession`、`RefreshMyPaymentAccount` 留在 seller 的 service：seller 確認店家擁有者後呼叫 payment 的公開 API，因為 payment 是葉節點，不能向上讀 seller 驗證擁有者。後台 3 支（`GetPaymentAccount`、`RefreshPaymentAccount`、`RetryPaymentAccountCreate`）在 `PaymentAdminService`，權限 `payment.accounts.*`。
- 未採：賣家端 RPC 全搬 payment：要讓 payment 收已驗證的擁有者參照，website 與 App 都要改。
- 未採：後台 RPC 全留 seller：後台讀收款帳戶仍掛在 seller。

**App 內不做 Stripe 內嵌開通**（Will 2026-11-03、2026-11-05）：seller-app 開通一律開外部瀏覽器：託管頁面的 `return_url` 與 `refresh_url` 指向 website 的免登入靜態頁（`website/app/[locale]/(public)/seller-app/payment-return/`），App 回到前景時重讀；平台收件的內嵌元件只在 website；App 送空的內嵌能力清單，對平台收件的帳戶也拿到託管連結。這是不新增依賴的選擇，不是 Stripe 的限制。
- 未採：App 內嵌 SDK：要新增依賴與原生設定；deep link：要新增 App 端的路由與平台設定。
- 觸發：App 的開通完成率偏低，或平台收件成為主要模式。

**個資清理時關閉外部帳戶**（Will 2026-11-13）：身分與銀行資料在金流商的帳戶上，只刪本地對應等於清理只做一半。擁有者個資清理時，seller 的清理 transaction 呼叫 payment 的 `ForgetOwners`，只排「關閉後刪除」的 job（唯一鍵 `store_id`，外部呼叫在 transaction 外）：先標 `purge_pending_at`（呼叫金流商之前，之後任何錯誤都有週期掃描接手），關閉成功才刪本地列。關閉冪等：Stripe 對已關閉的帳戶再關回 403，adapter 讀取帳戶，已關閉才視為成功；關閉要帶帳戶實際的 `applied_configurations`（先讀回：已完成設定的是 `recipient`，只做完第一步的空帳戶是 `[]`，傳錯是 400 `configs_must_match_to_close`，sandbox 實測，D60）；不存在的帳戶是永久錯誤。從沒呼叫過 provider 的列直接刪；呼叫過、沒有外部 ID 的列（建立請求可能其實已成功）7 天內以同一把冪等鍵取得外部帳戶、超過進終局（D63，不列出帳戶），先把 ID 存回列、再關閉刪除。關閉失敗用完重試時本地列留著（保住 `store_id` 與外部 ID 的對應），排除在建立與同步輪詢之外，由週期掃描重排。列的 provider 與目前設定不同、或沒有設定 provider 時不關也不刪，記警示 log，等設定回來再處理（刪掉就永遠找不到外部帳戶）。**清理有終局（D59、D60，2026-11-14 修訂「只記警示 log」）**：金流商明確拒絕關閉，或標成等待清理 7 天仍關不掉、問不到 provider，列標 `purge_blocked_at` 與原因進終局，掃描不再重排，進後台待辦 `PAYMENT_ACCOUNT_PURGE_STUCK`（標題「處理無法關閉的收款帳戶」）；管理員「重試關閉」（清除終局、期限重算）或「已在金流商處理，刪除對應」（需要權限 `payment.accounts.delete_mapping`，同一個 transaction 寫一筆 platform 的後台紀錄（D62，2026-11-14 改：原本是 payment 自有的 `payment.account_mapping_deletions`，改成 `adminaudit.records`，見 `2026-11-14-platform-admin-audit-log.md`）並刪列，不呼叫金流商）。7 天：既有重試是單一 job 8 次約 80 分鐘、掃描每 15 分鐘，7 天涵蓋金流商故障與金鑰設定修正。紀錄用新表而不沿用 seller 的 `decided_by_admin_id`：那個欄位寫在被審的列上，列刪了就不見。未採：列不刪、改標「已人工處理」（推翻 D52、列永遠留著）。有餘額時關閉的錯誤形狀沒有量到（未完成開通的帳戶收不到轉帳）：照文件處理，非預期的拒絕進終局。
- 未採：延後到上線前：現在只有測試模式的帳戶。

**fake provider 只在 dev 環境**（Will 2026-11-13）：`PAYMENT_PROVIDER=fake` 只在 `requireDevEnvironment` 成立時選得到（有 `DEV_AUTH_KEY_FILE` 而且沒有 Cloudflare Access 設定），不成立就啟動失敗，`readPayment` 的每個呼叫點都適用。fake 回報所有帳戶轉帳能力已啟用，在非 dev 環境選到等於不經金流商就通過開通閘門。

**分支內的 migration 在合併前壓平**（Will 2026-11-13、2026-11-14）：本分支新增的 migration 只在本分支、診斷分支、本機與 CI 的拋棄式資料庫套用過，「已套用的 migration 不得修改」保護的對象還不存在，所以在併入 `dev` 之前壓成各模組的淨差異；併入之後就不能改，`dev` 已有的 migration 一律不動。壓平後的 migration 對 `dev` 的任何合法資料都能套用：舊 schema 下合法、新約束會拒絕的列全部先刪（手寫的 seller `seller_payment_onboarding_drop_objects`），並保留一個在 `dev` 的 schema 狀態插入資料再套用的 migration 測試（`TestPaymentOnboardingSquashedMigrationDeletesRetiredRowsAndKeepsTheRest`）。`atlas migrate diff` 只起一次性的生成容器，可以在本機執行。規則寫進 `backend/AGENTS.md` 單體規則 6。
- 未採：照現況合併：建了又刪的表永久留在歷史裡。
- 未採：只留「種子資料會違反」的刪除：操作過 KYC 或停權過種子店家的 `dev` 資料庫會在收緊約束時失敗，留下的刪除也沒有測試。
- 未採：一句刪除都不留（計畫沒有寫理由）。

**買家付款介面**（Will 2026-11-23）：web 用 Payment Element、兩支 App 用 `flutter_stripe` 的 PaymentSheet，都對平台自己的 PaymentIntent（帶 `transfer_group`、不帶 `on_behalf_of`）付款。這是 Stripe SCT 文件的標準寫法（docs.stripe.com/connect/separate-charges-and-transfers，Payment Intents＋Elements 版本）；錢包（Apple Pay、Google Pay）由 Stripe 處理，PayUni 的 Apple Pay 商家驗證刪除。代價是 client 要新增依賴（各自取得同意）、App 要處理 3DS。與開通不同（D24 讓 App 開外部瀏覽器）：開通一次性、可以跳出，付款在每張訂單的主流程上，跳出瀏覽器會掉轉換。sandbox 實測見 `git show 4d5af0c1d:./backend/docs/plans/2026-11-23-b2-payment/spikes.md`。
- 未採：三端都用 Checkout 託管頁（App 開外部瀏覽器）：不加依賴、程式最少，但付款流程跳出 App、回 App 靠回跳頁重讀。

**建立付款何時回 client_secret**（Will 2026-11-23）：`CreatePayment` 在 transaction 內寫付款列與 job，提交後有上限地等 job 建好 PaymentIntent 再回 client_secret；逾時回 pending，client 以 `GetPayment` 重讀。外部呼叫仍在 transaction 外（D5 的單體規則），買家正常情況一次往返。

修訂（Will 2026-11-23，B2 步驟 3 開工時的設計審查）：不等 job。transaction 寫付款列與補做 job，提交後在請求內、transaction 外帶冪等鍵直接建立 PaymentIntent 並回 client_secret（Stripe accept-a-payment 的標準做法，同 `CreateOnboardingSession`）；失敗或逾時回 pending，由 job 以同一把冪等鍵補做，client 以 `GetPayment` 重讀。捨棄原案的理由：「請求內等 job 完成」要新增輪詢或 River 完成訂閱的機制，而直接呼叫已符合「外部呼叫在 transaction 外」。
- 未採：一律先回 pending、client 輪詢：最單純，但每次付款都多一段等待畫面與輪詢。
- 未採：在請求內直接呼叫 Stripe（業界常見的同步寫法）：違反「外部呼叫不在 transaction 內、先寫 intent」，中途失敗會留下 Stripe 有、資料庫沒有的 PaymentIntent。

**付款嘗試歷程**（Will 2026-11-23）：一張訂單一個 PaymentIntent，重試在同一張上（Stripe 自己保留每次嘗試）；只留買家 `GetPayment` 與後台查詢，賣家看訂單的付款狀態，刪 seller-app 的付款歷程呼叫與遮蔽個資的賣家版。
- 未採：保留買家歷程與賣家版：歷程是 PayUni 每次重試一筆交易才需要的，賣家只需要「付了沒」。

**付款與轉帳的幣別**（Will 2026-11-23）：Stripe adapter 以 USD 收款與轉帳，訂單的整數金額照搬成 cent，不做匯率；port 與資料模型不帶幣別，幣別是 adapter 的設定。事實（sandbox 實測）：US 平台以 USD 入帳，TWD 收款後轉帳幣別必須是 USD，TWD 轉帳被拒；現有契約沒有幣別欄位。理由：本檔已定 Stripe 只示範機制、台灣上線換金流商（後果段），匯率與捨入在那時不存在。代價：demo 畫面金額（NT$100）與 Stripe 端（US$1.00）不一致。
- 未採：以 TWD 收款、轉帳依入帳的 USD 淨額按比例換算：畫面正確，但轉帳、撤回都要處理匯率與捨入，付款表要多存入帳幣別與金額。
- 未採：契約與訂單全面加幣別（多幣別市集的業界做法，例如 Stripe 的 `amount`＋`currency` 成對）：改到訂單、商品與四個 client 的契約，超出 B2，台灣單一幣別上線也用不到。
- 觸發重審：決定以 Stripe 上線或支援多幣別。

### 搬錢呼叫的結果不明：三分結果、查回才收斂

付款、退款、轉帳、撤回呼叫 provider 的結果只分三種：成功、確定失敗、不明。確定失敗再分可重試（provider 已拒絕、未執行，例如平台餘額不足）與終局。不變量：**換新的冪等鍵之前，必須以強一致的查回證明上一次嘗試在 provider 不存在**；時間不能把「不明」推斷成「失敗」。

- 已知拒絕：換新鍵重試（Stripe 連 4xx 也保存結果，同鍵只會拿回同一個錯誤），不計結果不明的期限。
- 不明：同一把鍵重送，直到鍵保存期的下限（Stripe 至少 24 小時）之前；之後改用查回。每次嘗試在 provider 物件寫入自己的 metadata（嘗試 ID），查回依它比對：轉帳以 `transfer_group` 列出後比對（Transfers 不在 Search API）、撤回列出該轉帳的 reversals、退款依 PaymentIntent 列出、PaymentIntent 用 retrieve 或 list，不用 Search（最終一致）。「查無」要過最短等待時間才算確定不存在，之後才可以換新鍵重建。
- 異常：provider 與本地紀錄不符、前置條件不成立、或查回連續失敗，進 `ANOMALY`：佔住唯一性（一筆付款最多一筆有效轉帳、退款額度）、補掃不再重試、發告警；由後台人工結案，附 provider 物件 ID 為證據。
- 取代 3a 原先「呼叫過、沒有外部 ID 超過 12 小時進終局」的做法：那個做法只在「不明的物件沒有搬錢」時安全，建立 PaymentIntent 尚可，轉帳、撤回、退款不成立；四種呼叫統一用本模型。
- 考慮過：不明一律進「待人工核對」（每次網路抖動都要人處理，賣家撥款會卡住）；維持期限後失敗並只補文件（違反一筆付款最多一筆有效轉帳）。業界基線：Stripe 文件 Idempotent requests 與 Error handling、Airbnb 的付款系統 Orpheus（轉述：不明的結果當作可能成功）、一般的對帳例外佇列做法。
- 決定：Will 2026-11-23（D68）。

### 退款先退買家、再向賣家收回；轉帳金額在送出時才算

修訂本檔「開通閘門與收款模式」的 separate charges and transfers 寫法「完成後的退款先撤回轉帳」。業界基線：Stripe SCT 文件寫明退款從平台餘額出、不影響轉帳，平台以「減少之後的轉帳」或「撤回轉帳」收回（docs.stripe.com/connect/marketplace/tasks/refunds-disputes）；爭議款也是收回跟在退錢之後。

- 轉帳金額在第一次送出時，於同一個 transaction 鎖付款列、以「付款金額減非失敗退款」計算並與呼叫時刻一起寫入；同一把冪等鍵的金額不變，只有換新鍵（D68 的可重試拒絕）時才重算。轉帳送出前的退款不必撤回。
- 轉帳送出後的退款先退給買家；provider 接受退款（任何非失敗狀態，含 `pending`）時才建立撤回，撤回金額以轉帳已撤回之外的剩餘額為上限，人工結案的轉帳以 provider 核實的金額為準。不等退款成功，避免平台餘額不足時退款 `pending` 與撤回互等。
- 撤回記在退款列的欄位，不另開表；必要條件（一筆退款撤回多次，或沒有退款也要撤回，例如爭議款）成立時再開表。
- 接受後才失敗的退款，已撤回的款項留在平台並發 `MoneyAnomaly`，由後台處理（Will 2026-11-24）；撤回永久失敗由平台吸收並發 `MoneyAnomaly`。
- 平台餘額在「接受退款到撤回落地」之間暫時變低，別的賣家的轉帳以可重試拒絕延後（D68），不另設保留餘額；觸發重審：上線後轉帳的可重試拒絕出現在告警或指標。
- 未採：先撤回再退款（原 D1；轉帳進行中退款只能拒絕、撤回後退款失敗時賣家被扣）；賣家帳本淨額從下次撥款扣（要跨付款帳本與對帳，等於重做已退場的 B10）。
- 比較：`git show 4d5af0c1d:./backend/docs/plans/2026-11-23-b2-payment/refund-recovery-brief.md`。決定：Will 2026-11-24（D69）。

## 後果

- 本機的物流端到端在物流模組搬進單體前不通：`internal/legacy/sellerserver` 回給 Java 的物流 `MerId` 是空值（Stripe 的 `acct_` 不是商店代號）。付款已在 B2 改走 payment port，以外部帳戶 ID 取代 `payuni_mer_id` 這個接縫（舊契約欄位仍回空字串）；物流改綠界後恢復建店與出貨（Will 2026-10-29、2026-11-12 接受）。修訂（Will 2026-11-15）：物流不改綠界，B3 改成賣家自寄主線加模擬 adapter（ADR `docs/adr/2026-11-15-fulfillment-seller-managed-shipping.md`），物流 `MerId` 隨 Java shipping 退場刪除。
- Stripe adapter 不示範台灣情境（沒有 TWD、台灣 KYC、超商與 ATM）。決定在台灣上線時，先確認法規（代理收付）與合約，再寫台灣金流商 adapter，並重新評估兩軸 port 的設計（平台收件是否要重建自建 KYC）與收款模式。
- live mode 的銀行帳號 fingerprint 是否跨 connected account 一致，只在測試模式驗過；上線前核對範圍，防詐比對靠它。
- 撥款模型與手續費（代理商費反推）未決定：付款與撥款搬進 payment 時重審（B2、B10 開工）。
- 賣家端沒有「管理收款帳戶」入口，也沒有 `account_update` 連結；觸發：賣家要求改資料，或上線前的設定頁需求。
- 沒有存收款帳戶的首次啟用時間與補件期限（Stripe 回報的 requirements 摘要裡最早的期限），也沒有期限前提醒；觸發：開通結果通知（A8）開工。
- 自填聯絡信箱未驗證；觸發：A8 的 email 管道上線時加驗證碼，並把帳號信箱變更同步到 Stripe。A8 只寄已驗證的信箱。
- 平台承擔負餘額；要上線且改變損失歸屬時重新評估內嵌元件關掉使用者驗證的決定。
- 沿用機制與延後項的觸發條件（輪詢沒有上限、inbox 沒有終局狀態（同步讀到已關閉的帳戶已在 9g 處理：列標 `DISABLED`、原因碼 `closed`，不再輪詢，D61）、`provider` 欄位在換 provider 時舊列的去向；清理的終局已在 9g 處理）寫在 `internal/modules/payment/CARRYOVER.md` 與 `docs/modules/payment.md` §8。

## 決定編號（D1–D69）

其他文件與程式註解引用的 `收款開通 ADR Dn` 指這裡的編號。表列的是目前狀態；被後來的決定推翻的部分已註明。

| 編號 | 一句結論 | 所在 ADR 與章節 |
|---|---|---|
| D1 | 作品集的金流 adapter 是 Stripe Connect 測試模式，不簽 PayUni | 本檔「收款 adapter」 |
| D2 | port 支援金流商收件與平台收件；「介面由收件方式決定」被 D58 推翻，介面由 `account.ChooseSession` 決定 | 本檔「port 的能力描述與 session 的形狀」 |
| D3 | 防詐身分雜湊與 KYC 個資分開保存 5 年（來源 stint 關閉起算），明文 184 天清；種類後來縮成統編與銀行 fingerprint（D38） | `2026-11-13-seller-platform-review-and-identity-matching.md`「身分比對與比對 hash」；`2026-10-19-seller-kyc-payuni-consolidated.md`「修訂：防詐身分雜湊獨立保存 5 年，關聯帳號納入銀行帳號」 |
| D4 | 共用銀行帳號列入關聯帳號，只列出、不自動處分；提醒的形式後來由 D45 決定 | `2026-10-18-seller-governance-consolidated.md`「修訂：關聯帳號納入銀行帳號命中，只列出」 |
| D5 | 只做單體的收款開通；付款、退款、撥款、物流留給 B2、B3、B8–B10 | 本檔「收款 adapter」與「後果」 |
| D6 | 單體的 PayUni adapter 刪除（git 可找回） | 本檔「收款 adapter」 |
| D7 | Stripe 預設金流商收件加託管頁面，平台收件用內嵌元件示範 | 本檔「port 的能力描述與 session 的形狀」 |
| D8 | 測試平台帳號是 US，沿用不改 | 本檔「測試平台帳號是 US」 |
| D9 | 平台審核只管市集政策與統編，身分與銀行帳號由金流商驗證；送給金流商的欄位清單作廢（D22） | `2026-11-13-seller-platform-review-and-identity-matching.md`「身分比對與比對 hash」「核准與收款開通分開」 |
| D10 | 開通閘門是平台審核核准且 `stripe_transfers` active；不看 `charges_enabled` | 本檔「開通閘門與收款模式」 |
| D11 | `PAYUNI_TERMS` 刪除、不轉換舊紀錄；入駐只記 `SELLER_TERMS` 與 `KYC_PRIVACY_NOTICE` | `2026-11-13-seller-platform-review-and-identity-matching.md`「入駐同意紀錄」 |
| D12 | 防詐訊號只用銀行帳號 fingerprint 與統編的雜湊 | `2026-11-13-seller-platform-review-and-identity-matching.md`「身分比對與比對 hash」 |
| D13 | 狀態模型 5 值（無 `ONBOARDING`），由 `account.StatusOf` 從轉帳能力快照推導 | 本檔「收款帳戶的狀態模型」 |
| D14 | 刪重新綁定與補件；管理員只有「重新整理」與「重試建立」，建立失敗用完重試進待辦 `PAYMENT_ACCOUNT_CREATE_FAILED` | 本檔「建立外部帳戶的時點、冪等與分兩步建立」 |
| D15 | 賣家端狀態拆成平台審核與收款帳戶兩條；`NOT_STARTED` 值被 D35 推翻 | `2026-11-13-seller-platform-review-and-identity-matching.md`「核准與收款開通分開」「申請、草稿與審核」 |
| D16 | 平台審核核准後才建立外部帳戶 | 本檔「建立外部帳戶的時點、冪等與分兩步建立」 |
| D17 | 身分欄位鎖與店名鎖刪除，店名不同步給金流商 | `2026-11-13-seller-platform-review-and-identity-matching.md`「核准與收款開通分開」 |
| D18 | 舊事件 `merchant.verification.*` 與 PayUni 審核通知停發；通知留給通知模組 | `2026-11-13-seller-platform-review-and-identity-matching.md`「核准與收款開通分開」 |
| D19 | 一店一個外部帳戶，關店再開沿用；冪等鍵是寫列時產生並保存的 UUID | 本檔「建立外部帳戶的時點、冪等與分兩步建立」 |
| D20 | 收款模式是 separate charges and transfers（2026-11-23 由 destination charges 改），閘門看 `stripe_transfers`；代理收付法規前提未確認；退款與收回的順序由 D69 修訂 | 本檔「開通閘門與收款模式」 |
| D21 | 分支內完成才進 `main`、不留新舊並存：開發流程決定，已執行，沒有持續規則 | 無（已合併的流程決定；migration 部分見 D48） |
| D22 | 平台自建 KYC 個資管線退場，不收身分證號、銀行帳號與證件；統編仍由平台收；觸發重建：接台灣金流商 | `2026-11-13-seller-platform-review-and-identity-matching.md`「身分比對與比對 hash」；本檔「port 的能力描述與 session 的形狀」 |
| D23 | 聯絡信箱在帳號層級：provider 驗證過的優先，否則自填；送審要求有信箱（`CONTACT_EMAIL_REQUIRED`） | 本檔「聯絡信箱在建立外部帳戶的當下讀取」 |
| D24 | App 一律開外部瀏覽器、回跳到 website 免登入靜態頁；內嵌元件只在 website（`@stripe/connect-js`）；App 內不做 Stripe 內嵌 | 本檔「App 內不做 Stripe 內嵌開通」 |
| D25 | 平台收件的 Account Session 帶 `disable_stripe_user_authentication`，代價是平台承擔負餘額 | 本檔「內嵌元件關掉 Stripe 使用者驗證」 |
| D26 | 開通狀態由伺服器推導：`GetMyOnboarding` 回任務清單、`action` 與伺服器產生的句子；「同一個 Go 函式」被 D31 改為同一組來源欄位加 integration 測試 | 本檔「開通狀態與下一步由伺服器推導」 |
| D27 | 任務標題與狀態句由 seller 的 `internal/text` 產生，欄位標籤進共用文案目錄，純畫面文字留 client | 本檔「文案歸屬」 |
| D28 | 新建 payment 模組擁有收款帳戶；seller 依賴 payment，以 `PayoutAccountChanged` 更新閘門副本 | 本檔「模組歸屬」；`2026-09-24-go-modular-monolith.md`「修訂：payment 模組先只擁有收款帳戶、webhook inbox 由 platform 提供」 |
| D29 | webhook inbox 由 platform 提供，入口驗簽後先寫 inbox 再回 2xx | `2026-09-24-go-modular-monolith.md`「修訂：payment 模組先只擁有收款帳戶、webhook inbox 由 platform 提供」 |
| D30 | 賣家端三支收款帳戶 RPC 留在 seller（驗證擁有者後呼叫 payment），後台 3 支在 `PaymentAdminService` | 本檔「模組歸屬」 |
| D31 | `GetMyOnboarding` 只回必要任務（`PROFILE`、`PLATFORM_REVIEW`、`PAYMENT_ACCOUNT`）；閘門與任務讀同一組來源欄位，一致由 integration 測試鎖住 | 本檔「開通狀態與下一步由伺服器推導」 |
| D32 | 同步寫快取只有讀取開始時間不早於已存的 `fetched_at` 才寫 | 本檔「快取不倒退」 |
| D33 | `GetMyOnboarding` 唯讀，重讀是獨立的 `RefreshMyPaymentAccount`（同帳戶 10 秒內不重打 Stripe）；拿掉 `OTHER_REQUIREMENT` | 本檔「開通狀態與下一步由伺服器推導」 |
| E1 | 帳戶用 Stripe Accounts v2，webhook 只收 thin events 並一律重讀；API 版本釘在 SDK 的 `2026-10-28.endive`（原 preview 版本已被取代） | 本檔「Stripe API 與官方 SDK」 |
| D34 | 任務說明、面板標題與說明進共用文案目錄（`seller.OnboardingTaskId.*`），兩端讀目錄 | 本檔「文案歸屬」 |
| D35 | `KYCFlow` 與 `KYCFlowStatus` 刪除，沒有申請以欄位不帶值表示；已核准的申請不能重送 | `2026-11-13-seller-platform-review-and-identity-matching.md`「申請、草稿與審核」 |
| D36 | 有 KYC 讀取權限就能讀公司補充文件，每次讀取留 `kyc_document_accesses`；刪顯示全文與限時授權 | `2026-11-13-seller-platform-review-and-identity-matching.md`「後台讀公司補充文件」 |
| D37 | 個人身分欄位全刪；個人賣家的證書持有人比對留給 B4 | `2026-11-13-seller-platform-review-and-identity-matching.md`「身分比對與比對 hash」 |
| D38 | 身分證號、負責人身分證號、平台自收銀行帳號三種雜湊刪除，保存只剩統編與銀行 fingerprint | `2026-11-13-seller-platform-review-and-identity-matching.md`「身分比對與比對 hash」 |
| D39 | 店家聯絡欄位：地址與客服信箱必填、審核中與已核准時不能清掉，聯絡人姓名與手機選填 | `2026-11-13-seller-platform-review-and-identity-matching.md`「店家聯絡欄位」 |
| D40 | 步驟 8 的文案與版面對照：實作層決定，沒有獨立的決策段，結果在各 client 的文案資源與共用文案目錄 | 本檔「文案歸屬」（分界） |
| D41 | `reserved` 的允許清單補列；被 D54 取代（`v1alpha1` 不留 `reserved`） | 本檔「`v1alpha1` 不留 `reserved`」 |
| D42 | 關聯帳號的雜湊比對只連防詐保存表（`account_identity_hashes`） | `2026-11-13-seller-platform-review-and-identity-matching.md`「身分比對與比對 hash」 |
| D43 | 平台審核退回與核准的通知事件一起停發，留給通知模組重做 | `2026-11-13-seller-platform-review-and-identity-matching.md`「核准與收款開通分開」 |
| D44 | 物流用的商店代號與 `payuni_mer_id` 回空字串，本機付款與物流端到端暫不通 | `2026-11-13-seller-platform-review-and-identity-matching.md`「核准與收款開通分開」；本檔「後果」 |
| D45 | 共用銀行帳號提醒是 seller 的 SQL 推導出的後台待辦，不儲存，只存「已檢視」的處置 | `2026-11-13-seller-platform-review-and-identity-matching.md`「身分比對與比對 hash」；`2026-10-18-seller-governance-consolidated.md`「修訂：身分命中的定義與共用銀行帳號提醒」 |
| D46 | 命中在讀取端併入受處分帳號目前的雜湊，處分之後才同步進來的 fingerprint 與統編仍命中 | `2026-11-13-seller-platform-review-and-identity-matching.md`「身分比對與比對 hash」；`2026-10-18-seller-governance-consolidated.md`「修訂：身分命中的定義與共用銀行帳號提醒」 |
| D47 | 「帶身分效果的處分」的規則只寫在 SQL（`identity_effect_measures`），快照寫入也讀它，Go 不判斷 | `2026-11-13-seller-platform-review-and-identity-matching.md`「身分比對與比對 hash」；`2026-10-18-seller-governance-consolidated.md`「修訂：身分命中的定義與共用銀行帳號提醒」 |
| D48 | 分支內的 migration 在併入 `dev` 之前壓平，`dev` 已有的 migration 不動 | 本檔「分支內的 migration 在合併前壓平」 |
| D49 | 五項修正：下一步只讀 `OnboardingTask.action`；回跳網址由伺服器組；後台重讀與賣家端共用；刪賣家端無消費端的欄位；收款帳戶 enum 搬到 payment 的 proto package（第 2 項的 `locale` 被 D58 推翻） | 本檔「開通狀態與下一步由伺服器推導」「回跳網址由伺服器組」「賣家端移除沒有消費端的欄位，列舉搬到擁有者」 |
| D50 | 聯絡信箱在建立外部帳戶的當下經 `Owners` 讀取，payment 不存信箱副本 | 本檔「聯絡信箱在建立外部帳戶的當下讀取」 |
| D51 | Stripe 改用官方 `stripe-go/v87` v87.1.0 | 本檔「Stripe API 與官方 SDK」 |
| D52 | 個資清理時先關閉外部帳戶、成功才刪本地對應 | 本檔「個資清理時關閉外部帳戶」 |
| D53 | 開通 session 帶金流商與公開金鑰（`STRIPE_PUBLISHABLE_KEY`）；回應形狀被 D58 改為 `oneof` | 本檔「開通 session 帶金流商與公開金鑰」 |
| D54 | `v1alpha1` 刪欄位或 enum 值不留 `reserved`，編號連續重編，改名 `v1` 之後才留 | 本檔「`v1alpha1` 不留 `reserved`」；`api-design-guidelines-connect.md` |
| D55 | 外部帳戶分兩步建立（只帶 `metadata` 建立，再更新寫入設定）；「兩步都成功才寫外部 ID」被 D59 推翻 | 本檔「建立外部帳戶的時點、冪等與分兩步建立」 |
| D56 | 進行中的收款任務 `action` 是 `NONE`，`OnboardingAction` 沒有重新整理；`RefreshMyPaymentAccount` 由 client 自動呼叫；第 2 項「到網頁完成」被 D58 推翻 | 本檔「收款帳戶的下一步」 |
| D57 | 壓平後的 migration 對 `dev` 的任何合法資料都能套用，並有 `dev` schema 狀態的 migration 測試；`atlas migrate diff` 可在本機跑 | 本檔「分支內的 migration 在合併前壓平」 |
| D58 | 開通 session 契約是兩支 `oneof`（託管連結或內嵌），App 一律拿託管連結，語系走 `Accept-Language` | 本檔「開通 session 的契約是兩支 `oneof`」 |
| D59 | 第一步拿到外部 ID 就寫、呼叫前先記 `create_called_at`；清理有終局；列出對帳被 D63 推翻 | 本檔「建立外部帳戶的時點、冪等與分兩步建立」「個資清理時關閉外部帳戶」 |
| D60 | 清理期限 7 天、終局進待辦 `PAYMENT_ACCOUNT_PURGE_STUCK`；「刪除對應」的專用紀錄表被 D62 取代 | 本檔「個資清理時關閉外部帳戶」 |
| D61 | `STRIPE_ACCOUNT_NAMESPACE` 必填並寫 `metadata.hawkr_namespace`；同步讀到已關閉的帳戶標 `DISABLED`、原因 `closed`；多帳戶關閉被 D63 推翻 | 本檔「建立外部帳戶的時點、冪等與分兩步建立」「後果」 |
| D62 | 後台動作的紀錄放平台層 `internal/platform/adminaudit`，同一個 transaction 內寫一筆 | `2026-11-14-platform-admin-audit-log.md`；`2026-10-18-seller-governance-consolidated.md`「修訂：後台動作的紀錄放在平台層」 |
| D63 | 結果不明的列只用同一把冪等鍵在 7 天內重送了結，不列出帳戶、不換新鍵（超過保存期的重試要確認） | 本檔「建立外部帳戶的時點、冪等與分兩步建立」 |
| D64 | 買家付款介面：web Payment Element、App `flutter_stripe` PaymentSheet；刪 Apple Pay 商家驗證 | 本檔「買家付款介面」 |
| D65 | `CreatePayment` 提交後在請求內帶冪等鍵建立 PaymentIntent 回 client_secret，失敗由 job 補做、client 以 `GetPayment` 重讀（2026-11-23 修訂） | 本檔「建立付款何時回 client_secret」 |
| D66 | 一張訂單一個 PaymentIntent；只留買家 `GetPayment` 與後台查詢，刪賣家版付款歷程 | 本檔「付款嘗試歷程」 |
| D67 | Stripe adapter 以 USD 收付，訂單整數金額照搬成 cent；port 與資料模型不帶幣別 | 本檔「付款與轉帳的幣別」 |
| D68 | 搬錢呼叫的結果三分；換新鍵前以強一致查回證明上一次不存在；異常進 `ANOMALY` 佔位告警、後台人工結案；取代 12 小時後進終局 | 本檔「搬錢呼叫的結果不明：三分結果、查回才收斂」 |
| D69 | 退款先退買家、provider 接受後才撤回轉帳；轉帳金額在送出時鎖付款列計算；修訂 D20 的「先撤回再退款」 | 本檔「退款先退買家、再向賣家收回；轉帳金額在送出時才算」 |

## 修訂：D67 的資料模型部分由幣別 ADR 取代（2026-12-17）

D67「port 與資料模型不帶幣別」不再成立：金額帶幣別，見 ADR `docs/adr/2026-12-17-shipping-profiles-seller-zones-money.md` S4 與其修訂。Stripe adapter 怎麼換算幣別，在 B8 計畫步驟 2b5a3 另行決定，在那之前維持現狀。

## 修訂：Stripe 以訂單幣別收款、入帳幣別轉帳（Will 2026-12-17）

取代 D67 的「以 USD 收付、訂單整數金額照搬成 cent」。Stripe adapter 以訂單幣別收款與退款（金額用 adapter 自己的 Stripe 小數位表換算，不用平台幣別表：Stripe 對 TWD 的收款金額是兩位小數的表示法）；收款成功後讀 balance transaction，記下入帳幣別與金額；轉帳、撤回、補款以入帳幣別計。這是跨幣別市集在 Stripe 上的標準做法。

- 未採：port 帶幣別但 Stripe 把 TWD 標成 `usd`、面額照搬：帳上只有一種幣別、工作量小，但 Stripe 端不是真的訂單幣別，Stripe 用於正式環境時要重做。
- 未採：Stripe 只接受等於入帳幣別的訂單：沒有換匯，但要先開放美國賣家（地址 ADR A2 另案）。
- 代價：payment 的轉帳、撤回、補款、收入與 admin payment 都有第二種幣別；分攤與捨入、退款匯差的歸屬、賣家收入的呈現幣別，在 B8 計畫步驟 2b5a3c 依 sandbox 實測另行決定。

比較見 `backend/docs/plans/2026-12-16-b8-ordering/payment-currency-brief.md` P1。

## 修訂：跨幣別結算的手續費負擔、收入呈現與一筆付款的幣別（Will 2026-12-17）

約束：Stripe 測試平台是 US、以 USD 入帳，轉帳必須是入帳幣別（external；sandbox 實測 `backend/docs/plans/2026-12-16-b8-ordering/stripe-cross-currency-spike.md` F3）。平台手續費與對帳報表不做（inherited：主計畫 B10，Will 2026-11-23；仍成立，沒有營運人員對帳）。

- **手續費與換匯費由平台吸收**：轉帳金額＝賣家應得金額（訂單金額減退款，訂單幣別）× 該筆收款的匯率，以入帳毛額為基數，付款成功、讀到入帳金額後算一次並存下來。同一筆付款的轉帳合計不得超過入帳毛額減已退款的入帳金額（實測超過會被拒），捨入規則在 B8 計畫步驟 2b5a3c 定。
  - 業界基準：向賣家或商家收換匯費（Etsy 2.5%，help.etsy.com/hc/en-us/articles/360000336747；Shopify，help.shopify.com/en/manual/international/pricing/refunds）。未採的理由：B10 已定不收平台手續費，賣家端沒有費用明細可呈現。代價：每筆付款的處理費（2.9% 加 30 分）與換匯費（毛額 1%）由平台餘額負擔，退款時不退還（實測 F4）。要收時在轉帳金額計算加一個費率。
  - 未採：以入帳淨額為基數（手續費轉嫁賣家）：等於開始收費，但沒有費率決定與明細。
- **賣家收入以店家幣別呈現**，另外顯示實際轉出的入帳幣別金額。業界基準：每一列存店家幣別與另一種幣別兩組金額（Shopify `MoneyBag`，shopify.dev/docs/api/admin-graphql/latest/objects/MoneyBag）。未採：只顯示入帳幣別（賣家的定價與訂單都是店家幣別，對不起來）。
- **入帳事實跟著金流商回報的列存**：付款、退款、轉帳各列存入帳幣別、金額、手續費、匯率，由 adapter 回報；不另建分錄表（必要條件是平台收費或對帳，B10 已定不做）。金流商以訂單幣別入帳時這些值等於訂單金額。
- **一筆付款一種幣別**：`CreatePayment` 遇到訂單幣別不一致就拒絕。業界基準：Stripe PaymentIntent、Adyen payment 都是一筆付款一種幣別。未採：換成買家幣別一次收款（Etsy 的做法；要匯率來源與報價鎖定，幣別表只有 TWD，必要條件不成立）。代價：出現第二種店家幣別時，不同幣別的店要分開結帳。
- 未決：退款匯差的歸屬。Stripe 退款用哪個匯率還沒量到（同一工作階段匯率不變），2b5a3c 開工時實測後再定。
- 觸發重審：決定收平台手續費；幣別表加入第二種幣別。

比較見 `backend/docs/plans/2026-12-16-b8-ordering/payment-currency-brief.md` P3 至 P5。

## 修訂：退款匯差照金流商實際扣的金額算、最低收款額（Will 2026-12-18）

取代上一段修訂的轉帳算式「賣家應得金額 × 該筆收款的匯率」與「未決：退款匯差的歸屬」；「手續費與換匯費由平台吸收」「以入帳毛額為基數」不變。

約束：Stripe 退款以退款當下的匯率從平台餘額扣入帳幣別的金額，買家一律拿回原幣別原金額（external；sandbox 實測 `backend/docs/plans/2026-12-16-b8-ordering/stripe-cross-currency-spike.md` F6，文件 docs.stripe.com/payments/currencies/localize-prices）。以收款為來源的轉帳上限是入帳毛額減已退款的入帳金額減已轉帳金額，整筆收款共用；不帶來源的轉帳要平台有可用餘額（external；實測 F3）。撤回上限是該筆轉帳尚未撤回的金額（external；實測 F5）。不收平台手續費（inherited：主計畫 B10；仍成立，沒有營運人員對帳），所以平台餘額沒有收入來源。

- **退款匯差由賣家負擔，照金流商實際扣的金額算**：付款的入帳毛額在讀到時以最大餘數法分給各訂單（合計等於毛額，之後不重算）。轉帳的入帳金額＝訂單分到的入帳毛額 − 這張訂單已算進去的各筆退款的入帳金額；轉帳後的退款，撤回＝該筆退款的入帳金額，上限是轉帳剩餘。賣家以店家幣別看到的收入仍是訂單金額減退款，匯差只出現在附帶的入帳幣別金額。
  - 業界基準有兩邊。商家負擔：Shopify 的退款以當下匯率換成商家入帳幣別，商家可能多付或少付（help.shopify.com/en/manual/international/pricing/refunds）；Stripe 分開收款再轉帳的文件寫退款從平台餘額出、平台以減少之後的轉帳或撤回收回（docs.stripe.com/connect/marketplace/tasks/refunds-disputes）。平台負擔：Stripe destination charge 的 `reverse_transfer` 撤回轉帳金額的同比例（同一份文件），套到本系統的模式是類推。
  - 未採：平台吸收（賣家一側照收款時的比例算）。與「手續費由平台吸收」同方向，賣家兩種幣別的數字成比例；但應轉金額會超過來源額度（匯率上升時；匯率不變時多筆部分退款各自捨入也會，實測 F4 三筆合計 1006 對毛額 1005），超過的部分要新增不帶來源的補足轉帳，而它需要的可用餘額在不收手續費之下沒有來源。
  - 未採：轉帳以來源額度為上限但撤回照比例（轉帳前後兩種結果）；撤回取同比例與實際金額的較小值（平台只賠不賺）。
  - 代價：賣家退一筆款被收回的入帳幣別金額可能比當初為它收到的多或少，沒有費用明細解釋；全額退款且匯率上升時，超過已轉出金額的部分收不回，落在平台。手續費由平台吸收、匯差照實際金額，兩者的分界是「金流商收走的費用」與「匯率變動」。
  - **別張訂單的退款吃掉來源額度時，轉帳以額度為上限**：同一筆付款裡，一張訂單在轉帳前的退款扣款超過它分到的入帳毛額時，超出的部分會從其他訂單的來源額度扣掉。其他訂單的轉帳以來源額度（入帳毛額 − 各退款的入帳金額 − 已轉帳金額，由平台算出）為上限，轉帳列記應轉與實轉，差額發 `MoneyAnomaly` 交後台。未採：平台以不帶來源的轉帳補足（其他賣家不受影響；但要平台為金流商餘額存入資金，Will 2026-12-18 表明不存）。代價：跨店結帳且匯率上升時，一家店的退款會讓同一筆付款的其他店少收，金額隨匯率與訂單大小放大，靠後台人工處理。
- **入帳事實的欄位**（修訂上一段的「各列存入帳幣別、金額、手續費、匯率」）：手續費只存在付款列（退款的手續費恆為 0，實測 F4；轉帳沒有手續費），匯率只存在付款列與退款列（轉帳與撤回不換匯，實測 F5）；沒有值可存的欄不建。匯率只記錄與呈現，不參與金額計算。
- **低於金流商最低收款額的付款**：金流商的拒絕（Stripe `amount_too_small`，換算後不到 US$0.50，實測 F1）對外給專屬的錯誤原因，不另設平台的最低金額表。未採：平台幣別表加每種幣別的最低訂單金額、建立訂單時就擋（提早告知；但它是第二個來源，門檻隨匯率變動仍會漏，換金流商要重訂，買家常撞到下限這個必要條件沒有證據）。代價：買家要到送出付款才知道。
- 觸發重審：決定收平台手續費並提供費用明細（匯差列進明細）；平台願意固定為金流商餘額存入資金（差額改由平台補足；要賣家的入帳幣別收入與訂單嚴格成比例時再改平台吸收）；轉帳被來源額度擋住的 `MoneyAnomaly` 多到後台處理不完；商品價格顯示相當比例的訂單低於最低收款額（加結帳前的提示）。

比較與兩輪審查的清單見 `backend/docs/plans/2026-12-16-b8-ordering/cross-currency-settlement-design.md`。
