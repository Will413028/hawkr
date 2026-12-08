# B3 fulfillment：賣家運費設定進 seller 模組，刪除 Java shipping 與 PayUni 物流

**Goal：** `internal/modules/seller` 擁有賣家運費設定（固定運費、免運門檻、處理天數）與純函式報價，經 Connect 對外；Java shipping-service、`payuni-webhook-service`、Uber 程式、Java 與 Go 舊服務裡依賴它們的程式、gateway 物流路由、CodeMeta 物流值域與 client 的超商／標籤／開通／異常介面全部刪除；`modules.go` 沒有 `fulfillment`。出貨記錄與含出貨的訂單狀態機在 B8 ordering 交付。驗收見步驟 8。

**上層：** `2026-09-24-go-modular-monolith.md` 的 B3（全域約束與「模組完成的定義」在該檔）。ADR `docs/adr/2026-11-15-fulfillment-seller-managed-shipping.md`（含 2026-11-24 修訂）。

**附件：** `2026-11-24-b3-fulfillment/`（快照 dev `496b048e2`）：`interface-inventory.md`（Java shipping）、`caller-inventory.md`（呼叫端）、`client-inventory.md`（client）、`premise-review.md`（P1–P6，已決）、`decision-brief.md`（v1 簡報；D1–D6、D9、D15 已被 P1–P6 取代，其餘題目在下方「決定」重列）。

## 前提（開工時核對過，2026-11-24）

- 會改到或取代的既有部署是否在線：不在線，系統從未上線（根 `AGENTS.md`），不受相容性窗口、資料搬移與 App 舊版相容約束；回滾就是 revert。
- 出貨只做賣家自寄；出貨歸訂單（B8）、運費設定歸 seller、物流 port 延後（ADR 2026-11-15 與其 2026-11-24 修訂，Will；已確認）。
- B3 到 B8 之間 Java 訂單停在已付款、結帳運費固定 0；訂單完成、轉帳觸發、crm 的 `order.completed` 與有已付款訂單的賣家關店在這段期間不會發生（P3，Will 2026-11-24；已確認）。
- Java 端依賴 shipping 的程式一律刪除，不留回空的 stub、不寫轉接（P3；已確認）。
- gateway `shipping_ambient.go` 與配送溫層（`deliveryTemp`、`ShippingTemperature`）歸 B4／B6，B3 不碰（Will 2026-11-24；已確認）。
- B6 cart 依賴本計畫的報價函式（Will 2026-11-24；已確認）。
- B4 D10 已依 P6 修訂：catalog 不存配送方式、重量尺寸，不依賴運費設定（`db9d2e5d4`，Will 2026-11-24；已確認）。
- 設計書 69 已刪，主計畫與 ADR 的引用過期（`caller-inventory.md` §6；已確認）。主計畫假日段的 4 支匯入 RPC 不存在（`interface-inventory.md` D6；已確認）。

**驗收基線：** 未跑；步驟 0 建立。Java shipping-service 沒有整合測試（`interface-inventory.md` §0）。不寫特性測試：新設計裡沒有任何 Java 出貨或運費端點保留同一語意（運費模型與出貨擁有者都換了），主計畫「開工前先有特性測試」的對象在本階段是空集合；出貨的特性測試責任移到 B8。

## 本階段依賴的不變量

| 不變量 | 依賴它的機制 |
|---|---|
| 運費報價只有一個純函式，結帳把結果快照進訂單 | seller 模組的報價函式；B6 cart 預覽、B8 ordering 結帳 |
| 運費設定只有 seller 一個擁有者 | seller 的運費設定表；catalog 不存運費或配送方式（P6） |
| 沒有模組反向讀出貨狀態；出貨下游由訂單擁有者呼叫 | `backend/internal/arch/modules.go`（無 `fulfillment`）；B8 的 ordering→invoice、ordering→payment |
| 依賴方向依 `modules.go` | cart、ordering → seller（既有邊，`modules.go:24,26`） |

## 規模

| | Java shipping | payuni-webhook-service | Java 其他服務的 shipping 依賴 | gateway | client | 產生計數的位置 |
|---|---|---|---|---|---|---|
| 量 | 144 檔、52 RPC、19 表、9 排程 | 27 主程式檔 | 19 處 gRPC 呼叫、3 個 client（order、aftersales、product）＋ Go invoice-service | 31 路由、openapi 30 path | website 161、admin 19、buyer-app 83、seller-app 105 檔（含順帶提到） | 三份盤點 §0 |

## 範圍

- 做：seller 運費設定與報價（schema、Connect、賣家設定畫面）；刪 Java shipping、`payuni-webhook-service`、Uber、Java order／aftersales／product 與 Go invoice-service 依賴 shipping 的程式、gateway 物流路由與 openapi、CodeMeta 物流值域（溫層除外）、MQ topology 的 shipping 部分、client 的超商／標籤／開通／異常介面；`modules.go` 刪 `fulfillment`；文件改寫與 ADR superseded。
- 不做：出貨記錄、出貨狀態機、賣家出貨與買家確認收貨畫面（B8，P1）；退貨物流（B9）；物流 port 與模擬 adapter（延後，P5）；超商、門市地圖、標籤、追蹤自動查詢、即時運費（ADR D4）。
- 延後（收尾時搬回主計畫）：
  - B8 ordering：出貨記錄（0..N 筆）、含出貨的訂單狀態機、逾期取消（用運費設定的處理天數）、自動完成、確認收貨、「未收到」回報、承運商清單（v1 D7）、client 出貨與收貨畫面（v1 D12 第 2、3、7 組）、ordering→invoice 的開票呼叫。觸發：B8 開工。
  - B9 aftersales：退貨物流（買家自寄回填）。觸發：B9 開工。
  - 物流 port 與真實 adapter。觸發：決定上線並簽物流合約。
  - 溫層欄位與 `shipping_ambient.go`（B4／B6）。
  - B6 cart：結帳契約拿掉溫層（`deliveryTemp`、`deliveryTempIntersection`、`TEMP_ZONE_INCOMPATIBLE`、Java 溫層交集，牽動 proto、Java order／aftersales／cart、gateway、openapi、website、buyer-app，R9）。觸發：B6 開工；必須在 B4 D10 刪商品配送方式之前完成，否則新商品結不了帳。
  - 主計畫 B1 延後項裡的託運單 `PutSecure` 接線：託運單隨物流商退場不存在，這個觸發作廢（步驟 1 改主計畫文字）；shipping 的 `MediaGrpcClient` 隨步驟 4 刪除。

## 步驟

檔案變動類型：步驟 2、3 是新增（seller 模組與 client 設定畫面內）與修改；步驟 4、5、6 是刪除（步驟 4 另修改 Java 結帳為固定 0 運費）；步驟 0、1、7 是修改。

**並行軌道（2026-11-24 重排）：** 步驟之間只剩下列相依，四條軌道可各開一個 session 同時做，每個 session 由主 session 派 Sonnet 實作、各用自己的 worktree（`<repo>/.worktrees/<branch>`），合進 dev 時後到者 rebase：

| 軌道 | 步驟 | 開工條件 | 主要檔案範圍（避免撞檔） |
|---|---|---|---|
| A 後端刪除 | 0 → 4 → 5（4、5 必須連著做、同一批合進 dev：gateway import 步驟 4 要刪的 `pkg/proto/shipping`） | 現在 | `backend/services`、`backend/gateway`、`backend/pkg`、`backend/internal/{arch,platform,legacy,modules/notification}`、`api/proto`、compose、`.github` |
| B seller 運費 | 2 → 3（3 要 Will 看過線框） | 現在 | `backend/internal/modules/seller`、`api/hawkr/seller`、生成物；website 與 seller-app 的賣家設定 |
| C client 刪除 | 6 | 現在（呼叫端先刪、伺服器後刪，符合「呼叫端遷完再刪舊」；系統未上線，順序反過來也不壞） | website、admin、buyer-app、seller-app 的物流畫面（不含 B 軌道的設定頁） |
| D 文件 | 1 + 7（同一個 session） | 現在 | `backend/docs`（不含 `plans/`）、`docs/adr` |

- 撞檔點：步驟 4 刪 notification 分類與步驟 6 刪 client 開關要同一批合進 dev（步驟 4 已寫）；步驟 3 與步驟 6 都改 seller-app 上手清單，6 只刪「物流設定」步驟、3 加「運費設定」步驟，後到者 rebase；主計畫檔只由 D 軌道改。
- `third-party-integrations/payuni-official-logistics-api-overview.md`、`uber-direct-api-overview.md` 被 `PayUniInboundWireContractTest`、`UberInboundWireContractTest` 讀取，改由步驟 4 與這兩個測試同一個 commit 刪除（Will 2026-11-24，讓 D 軌道先合）；D 軌道已拿掉它們在 `_sidebar.md`、`index.md` 的條目。
- 步驟 8 在四條軌道都完成後做。

- [x] **0. 基線**（軌道 A 第一件事；被擋於：無）
  - 範圍：在當下 dev 重跑三份盤點 §0 的計數指令，差異補進附件；跑 backend 的 CI 等價檢查，記既有失敗。B、C、D 軌道開工時各自跑自己會碰到的檢查當基線，記在進度表。
  - 驗收：進度表記錄基線與計數差異。
- [x] **1. 文件前置**（被擋於：R4）
  - 範圍：主計畫 B1、B3、B6、B8、B9 條目依 ADR 2026-11-24 修訂改寫（B8 加出貨、B6 報價來源、B9 退貨物流、B1 的託運單觸發作廢）；對設計書 69 的引用改指 ADR 修訂；假日段修正。
  - 驗收：`rg -n '設計書 ?69' backend/docs docs` 只剩歷史紀錄；`python3 scripts/check-doc-paths.py` 綠。
- [x] **2a. seller 運費設定與報價**（被擋於：R2、R6）
  - 範圍：seller 模組加運費設定表（atlas migration；`store_id` 為主鍵、固定運費 TWD `>= 0`、免運門檻可空且有值時 `> 0`、處理天數 1–7 必填（賣家表單初始值 3），CHECK 約束）；純函式報價（輸入設定與商品小計，回運費與距免運差額；小計 `>=` 門檻免運，沒有門檻時不回差額）；根套件提供載入並報價的方法，沒有設定的店家回 failed_precondition；根套件提供「店家是否已設定運費」供 catalog 上架檢查（2b）；Connect：`SellerAppService` 加 `GetMyShippingFee`（讀，`CAP_ACCOUNT_SELF_READ`，區分未設定）與 `SaveMyShippingFee`（寫，`CAP_STOREFRONT_WRITE`，R6）；`GetMyOnboarding` 加伺服器推導的「運費設定」任務（已設定即完成；不併入開通閘門 `Complete`，R6）；報價不開對外 RPC（P4）；生成 Go／TS／Dart；文字走模組 `internal/text`；`backend/docs/modules/seller.md` 補運費設定。
  - 消費端：`rg -n 'SellerAppService|OnboardingTaskId' website admin buyer-app seller-app packages -g '!**/gen/**' -g '!node_modules'`；B6、B8 計畫（尚未開工）。
  - 不能動：seller 既有 RPC 與表；`CapShippingSetup` 與 proto enum 值 14（2c 才刪）；`MissingExposure` 與公開上架規則（R6）。
  - 驗收：`gofmt -l`、`make lint-monolith`、`GOWORK=off go vet -tags integration ./...`、`buf lint`、三端生成無 drift；單元測試覆蓋報價邊界（小計等於門檻、門檻空、運費 0）；integration（本機 Postgres 與 CI）覆蓋設定讀寫、未設定、CHECK 拒絕、停權與等待刪除不能寫、上手任務狀態；mutation `mutation/b3-2a.json`（門檻 `>=` 改 `>`、門檻空時當 0、處理天數 CHECK 拿掉、寫入改用不檢查停權的能力、未設定回報為已設定），本機複本全數 KILLED，CI 為準。
- [x] **2b. 商品上架要求店家已設定運費**（被擋於：2a、R6）
  - 範圍修訂（2026-12-08，基準 `origin/dev` `fc25f2ca7`，B4-5g1c-4a/4b/4c 已合併）：`product.Create` 一律寫 `DRAFT`，轉 ACTIVE 只剩 `internal/product/product.go` 的 `setStatus` 一個入口（賣家 `SetProductStatus` 與代行上架 `actor != nil` 共用；`UnpublishMany` 只寫 ARCHIVED）；Flutter App 已刪（repo ADR 2026-12-06），client 只剩 website。業界對照與決定見決定表 R6b。
  - 範圍：catalog `Deps` 加必要的 `ShippingFeeConfigured`（缺少就 panic），`setStatus` 在 `to == ACTIVE` 且 `from != to` 時於同一個 transaction 檢查，未設定回 failed_precondition＋既有 `ErrorReason` `SHIPPING_FEE_NOT_CONFIGURED`（55，賣家讀運費設定時已用；句子在 catalog `internal/text` 的 `product.shipping_fee_required`，zh-TW／en），不寫入、不排 screen job、不發事件；重送（`ProductPublishRepeated`）不受影響。接線在 `backend/internal/app/catalog.go`（`modules.go` 不動）。seller devseed 與 `sellerfixture.ExposableStoreNamed` 補運費設定。website：商品列表與編輯頁在上手任務 `SHIPPING_FEE` 為 `ACTION_REQUIRED` 時顯示伺服器的任務句子與「設定運費」連結（文字來自伺服器與共用文案目錄，不寫後備句）；上架失敗時重新讀取上手狀態，讓提示出現。結帳運費不在本步：寫進主計畫 B8 的驗收。
  - 消費端：`rg -n 'catalog\.Deps\{|StatusActive|SetProductStatus|ReasonShippingFeeNotConfigured' backend/internal`；`rg -n 'useMyOnboarding|ShippingFeePrerequisite' website/features/seller-center/products`。
  - 不能動：catalog 其他狀態轉換、可見性定義（運費不進可見性與 `MissingExposure`）；`modules.go`；seller 運費表與 `ShippingFeeConfigured` 的語意。
  - 驗收：`gofmt`、`make lint-monolith`、`go vet -tags integration`、`./internal/...` integration；website `pnpm run lint`、相關 unit；mutation `mutation/b3-2b.json`（拿掉檢查、檢查套到重送、接線寫死 true、拿掉 reason 都要變紅）。
- [x] **2c. 刪除 `CAP_SHIPPING_SETUP`**（被擋於：2a、步驟 4–5 合進 dev；兩者已合併：PR #571、#575）
  - 範圍修訂（2026-12-07）：dev 已刪 Flutter App 與 Dart 套件（repo ADR 2026-12-06），seller-app 消費端作廢；website 的 `shippingGateOf` 已不存在，上手清單在步驟 3 已改讀 2a 的 `EDIT_SHIPPING_FEE` 任務，website 只剩 e2e mock 與 fixture 測試。
  - 範圍：seller 刪 `CapShippingSetup` 與其條件（`capability.go`、`onboarding.go`、`seller.go` 的引用）；proto 刪 `SELLER_CAPABILITY_SHIPPING_SETUP` 並 `reserved 14` 與名稱，重新生成 Go／TS；gateway `authz/capability.go` 的 token 與 `seller_guard_behavior_test.go`、`gatewayproxy/business_identity_test.go` 的案例刪除；`capability_test.go`、`onboarding_test.go`、`exposure_integration_test.go`、`httpapi/seller` 測試裡依賴它的斷言改寫（「需要 ONBOARDING_COMPLETE 的只剩 PUBLIC_LISTING」）；website `tests/e2e/helpers/mock-gateway.ts` 與 `tests/seller-e2e-fixtures.test.ts` 移除這個能力；`backend/docs/modules/seller/lifecycle.md` 更新；ADR `docs/adr/2026-09-18-seller-capability-authorization.md` 加修訂段（依 R6），`2026-09-29-…`、`2026-11-23-…` 兩份 ADR 正文不改。
  - 範圍補充（Will 2026-12-07）：步驟 7 留下的 CodeMeta 物流值域（`business-type-codes.md`、`business-status-codes.md`、`error-codes.md` 裡的物流商配送方式、物流狀態碼、Uber 售後錯誤碼）一併刪除，從來源 md 改起、以 `generate.sh` 重新生成；仍被程式引用的值停下回報。
  - 實際刪除範圍（2026-12-08）：只屬於已退場服務（shipping、settlement、payment）的值域整組刪除：`LedgerOwnerType`／`LedgerAccountCode`／`LedgerTxnType`（含 `SELLER_PAYABLE`、`PAYOUT_FEE` 等非物流科目）、`LogisticsReceivableStatus`、`ResponsibilityCause`、`FulfillmentExceptionCategory`、`FulfillmentCaseResolutionType`、`OnboardingStatus`、`OnboardingLogAction`／`OnboardingLogResult`、`PayUniSubmitStatus`、`PayUniAuditDirection`，以及物流履約段沒有引用的錯誤碼（含撥款、帳本、發票義務的 9541、9543、9544、9551、9554、9557、9558）；`ShippingMethod`、`ShippingType`、`OrderStatus`、`OrderEventType`、售後值域只刪沒有引用的物流列。`ShippingStatus` 因 website `shippingStatusText` 仍以它為後備文字而保留。責任歸屬 ADR 加修訂註記。
  - 已記錄、不在 2c 修（code-review 2026-12-08）：
    - `OrderStatus.DELIVERY_FAILED_NO_REFUND`（54）的唯一驅動事件已隨物流退場不存在，值仍在 order-service 引用；觸發：B8 重建出貨時決定保留或退役。
    - order-service 的 `chk_orders_fulfillment_mode` 仍允許、V14 回填過 `PLATFORM_LOGISTICS`，Java `FulfillmentMode` 已刪該值；觸發：步驟 4 未決的「order-service 一律 `SELLER_MANAGED`」由 Will 確認時一併寫 forward migration。
    - 刪除 KYC 相關測試後，沒有 integration 測試從資料庫推導的條件走 `ActingStore` → FailedPrecondition＋`missingRequirements` metadata；觸發：下一次改 seller 授權路徑時補一條等待刪除店家的案例。
  - 消費端：`rg -n -i 'SHIPPING_SETUP|ShippingSetup|shippingGate' backend api website admin packages -g '!**/gen/**' -g '!node_modules' -g '!backend/services/**' -g '!backend/docs/plans/**'`
  - 不能動：其他能力的條件；`MissingExposure` 與公開上架規則；2a 的上手任務與運費 RPC。
  - 驗收：上列 `rg` 只剩 `reserved` 行與 ADR 歷史段；`TestCapabilityTokensMatchGateway` 綠；`gofmt -l`、`make lint-monolith`、`GOWORK=off go vet -tags integration ./...`、`buf lint`、`buf breaking`（刪值加 reserved 預期為 breaking 需比對 dev 規則）、Connect／TS 生成無 drift；gateway `go test ./...`；seller、httpapi 受影響套件以本機 Postgres 跑 integration；website lint、`test:unit` 與 vitest unit；mutation：無新增行為（純刪除），以 `mutation/*.json --validate` 確認沒有清單引用被刪的字串。

- [x] **3. 運費設定畫面**（被擋於：2a、R1 第 4 組）
  - 線框：Will 2026-12-05 同意（website 沿用 `/seller-center/me/shipping` 路由，表單三欄：固定運費、免運門檻選填、處理天數預填 3；seller-app 設定頁同欄位；上手清單 `EDIT_SHIPPING_FEE` 導向此頁）。
  - 合併：2a 與步驟 3 同一批合進 dev（2a 的上手任務沒有畫面就會讓賣家卡住，code-review F1）。
  - seller-app：dev 已依 2026-12-05 的 iOS-only Swift 決策刪除 Flutter App 與 Dart 套件，步驟 3 的 seller-app 畫面與 Dart 生成物隨 rebase 捨棄，只交付 website；本計畫其餘 seller-app、buyer-app 的範圍同樣失效。
  - 範圍：website 賣家設定與 seller-app 設定加「運費設定」（固定運費、免運門檻、處理天數）；先交線框取得 Will 同意；在上手清單取代「物流設定」步驟。
  - 消費端：`client-inventory.md` §4。
  - 驗收：website `pnpm` lint、typecheck、unit；seller-app analyze、format、custom_lint、生成檢查與改到的測試檔（完整 `flutter test` 交 CI）；mutation：送出不帶處理天數、錯誤不顯示伺服器文字，各自要有測試失敗。
- [x] **4. 刪 Java shipping 與依賴它的後端程式**（被擋於：步驟 0、R3、R5）
  - 範圍：
    - 刪 Java shipping-service（含 `HolidayService`、`holidays`）、`payuni-webhook-service`、Uber 全部（主計畫 B3 清單）。
    - Java order：刪 `ShippingEventConsumer`、`AutoCompleteScheduler`、`ShippingFeeGrpcFetcher`、`ShipmentCreationBackstopScheduler`、shipping gRPC client 與它的呼叫點（訂單列表、詳情的物流欄位一起刪）；結帳運費固定 0、配送選項移除。
    - Java aftersales 刪 shipping client 與退貨物流呼叫；product-service 刪 shipping client 的 3 支呼叫。
    - Go invoice-service 刪 `internal/client/shipping`、`internal/grpc/shipment_status.go` 與依賴它們的流程。
    - notification 依 R3 處理賣家新訂單推播。
    - MQ topology 刪 `hawkr.shipping` 與 `shipping.*` queue；CodeMeta 物流值域（溫層除外）與 bizcode 9024；`sellerserver` 的 `MerId` 與 `GetSellerShippingProfile`；compose、`.env.template`、CI 路徑；`modules.go` 刪 `fulfillment` 與指向它的全部邊（含 catalog→fulfillment，與 B4 協調見 R5），同步刪 `internal/platform/lockorder/lockorder.go` 的 `fulfillment`（`internal/arch` 的 lockorder 測試要求兩者一致）。
    - Java `common-core` 的物流碼值 enum 與 helper、`java-proto` 的 `shipping.proto`、`backend/pkg/proto/shipping` 與 `backend/api/proto/shipping`、`pkg/proto/order` 裡只服務 shipping 的欄位；contract golden 隨之更新。
    - `backend/docs/third-party-integrations/payuni-official-logistics-api-overview.md`、`uber-direct-api-overview.md`（從步驟 7 移來，見並行軌道段）。
    - 舊種子 `06-shipping.sql`；seller `CARRYOVER.md` 重新評估 `store_code` 的一般格式：說明公開店面識別的必要性，並將已刪除的賣家開通階段 PayUni MerID 綁定視為失效前提。
    - notification：單體的 `CategoryShipment`、`CategoryShipmentAnomaly` 與舊服務的偏好、`shipment.delivered`／`shipment.anomaly.*` 模板刪除（配送異常不再存在；出貨通知在 B8 隨出貨重建），與步驟 6 刪 client 開關同一批合進 dev。proto `NOTIFICATION_CATEGORY_SHIPMENT`／`SHIPMENT_ANOMALY` 一併刪除並重新生成；步驟 6 為了過渡在 client 濾掉這兩類的程式（website `lib/notifications/filters.ts`、`PreferencesClient.tsx`，buyer-app 與 seller-app 的 `notification_settings_screen.dart`）同批移除（步驟 6 審查 F7）。
    - 搬遷清單裡 shipping 與 payuni-webhook 的 RPC、事件、副本填 `disposition`（單體規則 8）。
  - 消費端：`rg -n 'ShippingServiceGrpc|shippingGrpcClient|client/shipping|hawkr\.shipping|shipment\.' backend --glob '!**/target/**' --glob '!**/gen/**' --glob '!backend/docs/**'`
  - 不能動：`shipping_ambient.go`；溫層值域；Java order 的其他狀態轉換與 payment 呼叫（B2 的轉接依賴它們）。
  - 驗收：`backend-java-tests.yml`、`backend-go-checks.yml`、`backend-monolith.yml`、`backend-migration-inventory.yml` 等價檢查綠（`python3 scripts/check-migration-inventory.py`）；上列消費端 `rg` 的命中只剩「步驟 4 開工時列出的允許清單」：已套用的 migration（只能往前，不改）、步驟 5 才刪的 gateway 檔與測試、步驟 7 的文件；允許清單寫進進度表，每項附理由；Java order 的單元測試斷言結帳運費為 0 且不呼叫任何 shipping client；mutation：結帳運費改成非 0 常數要變紅。
  - 完成後的狀態：Java 訂單不會離開已付款（P3）。
- [x] **5. gateway 與 openapi**（被擋於：步驟 4、R5；與步驟 4 連著做，同一批合進 dev）
  - 範圍：刪 gateway shipping 路由與 handler、`routes_webhook_simulator.go`、`routes_payment.go` 的 PayUni 物流代理（與 B2 協調：先到者刪）、`reverse_proxy.go` 的 `payuni-webhook` 項、openapi 對應 path；對 `shipping_ambient.go` 的引用隨 handler 刪除，檔案本身留給 B4（R5）。
  - 消費端：`rg -n -i 'shipping|shipment|store_map|payuni-webhook' backend/gateway --glob '*.go' -g '!shipping_ambient.go'`
  - 驗收：`backend-gateway-json-contract.yml` 等價檢查（`scripts/gateway-json-contract-check.py`、`openapi_coverage_test.go`）；上列 `rg` 只剩溫層相關。
- [x] **6. client 刪除**（被擋於：R1、R2，已決）
  - 範圍：R1 第 1、5、6 組與第 4 組的刪除部分（R8）——超商取貨、門市地圖與地址簿門市分頁、購物車與結帳的配送方式分組（溫層改取 validate 回應的 `deliveryTempIntersection`；賣家端 SKU 配送方式設定保留，R9）、物流開通頁與設定畫面、標籤列印與黑貓／叫車／7-11 對話框、異常看板與 badge、admin `shipping` tab、通知偏好的配送異常開關、商品即時報價；訂單畫面的物流貨態區塊刪除（B8 再加出貨資訊）；3003 守門測試：被測分派失去所有呼叫端才連同測試刪；仍有呼叫端（例如售後退貨物流，B9）的保留。
  - 消費端：`client-inventory.md` §1–§6。
  - 不能動：溫層欄位與它所在的邏輯（B4／B6）；同檔衝突依 R5。
  - 驗收：同步驟 3 的 client 檢查；`rg -n 'store_map|storePickup|store-pickups|shipment_anomaly|shipping_quotes|shipping_onboarding' website admin buyer-app seller-app -g '!node_modules' -g '!.next' -g '!**/gen/**' -g '!**/after-sales/**' -g '!**/after_sale*' -g '!**/AfterSale*' -g '!**/tool/coverage_baseline.json'` 為 0（售後退貨物流屬 B9 保留；coverage 基準待 CI 重算）；e2e 交 CI。
- [x] **7. 文件**（被擋於：R4，已決；與步驟 1 同一個 session）
  - 範圍：設計書 65、06、20–23 改寫（自寄、出貨歸訂單、運費設定歸 seller）；03、09、29、36、58 刪物流商與 Uber 段落；`backend/docs/runbooks/uber-quote-retention*` 刪；R4 列出的 ADR 標 superseded。
  - 範圍補充：`backend/docs/dev-guidelines/` 裡描述物流商的段落刪除；`backend/docs/third-party-integrations/` 的 7-ELEVEN、黑貓、PayUni 物流總覽整份刪除（整合不存在；PayUni 物流與 Uber 兩份移到步驟 4 刪）；R4 名單外仍提到物流商的 ADR 只在文末加一行「物流商已依 ADR 2026-11-15 退場」，不改正文。
  - 驗收：`python3 scripts/check-doc-paths.py`、`python3 scripts/check-payuni-residue.py` 綠；`rg -l -i 'Uber|黑貓|7-ELEVEN|超商取貨' backend/docs docs` 的命中（不計步驟 4 才刪的兩份總覽）只在 `docs/adr/`（superseded 或加了退場註記的 ADR）與 `backend/docs/plans/`（計畫與盤點的歷史紀錄）。
- [x] **8. 收尾**（被擋於：步驟 1–7）：主計畫「模組完成的定義」逐項核對（seller 運費設定部分）；design-review skill 跑在累積 diff；延後項附觸發條件搬回主計畫 B1、B8、B9；需要 Will 做的事列出。驗收：各 workflow 每個 job 綠、`mutation` CI job 綠、主計畫勾選。

## 決定

前提重審 P1–P6：已決 2026-11-24 Will（照建議），內容見 `premise-review.md` 與 ADR 修訂。

v1 題目的去向：D1–D6、D9、D15 被 P1–P6 取代；D7（承運商清單）延後到 B8；D8（退貨物流歸 B9）隨 P1 成立，延後到 B9；D3（cart 依賴邊）不需要（P4）。剩下要拍板的：

| # | 問題 | 建議 | 狀態 | 擋住 |
|---|---|---|---|---|
| R1 | UI 改動（v1 D12 的第 1、4、5、6 組在 B3；第 2、3、7 組移到 B8） | 全同意；第 4 組的運費設定新畫面先交線框 | 已決 2026-11-24 Will（照建議） | 3、6 |
| R2 | 配送方式從契約拿掉（v1 D10） | 拿掉；3005 交給 procurement 自己表達；B6、B8 的契約不帶配送方式 | 已決 2026-11-24 Will（照建議） | 2、6 |
| R3 | 賣家新訂單推播（v1 D11） | 改綁 `order.paid`（過渡期由 Java order 發），不再依賴 `shipment.created` | 已決 2026-11-24 Will（照建議） | 4 |
| R4 | 文件與 ADR superseded（v1 D13） | 設計書依步驟 7 改寫；4 份 Uber ADR、`free-shipping-subsidy-attribution`、`logistics-finance-domain-ownership`、`shipping-fee-cache-no-warmup-no-scheduler`、`checkout-free-shipping-and-degradation` 標 superseded | 已決 2026-11-24 Will（照建議） | 1、7 |
| R6 | seller 既有 `SELLER_CAPABILITY_SHIPPING_SETUP`（`CapShippingSetup`，上手清單的「物流設定」能力） | 改成「運費設定已填」：賣家建好運費設定才算完成這個能力，名稱改為 `SHIPPING_FEE_SETUP`；運費設定的寫入以既有賣家身分檢查（只寫自己的 `store`）；或刪掉這個能力、不擋上手流程 | 已決 2026-11-24 Will（照建議） | 2、3 |
| R7 | 結帳與購物車的配送方式、門市與溫層（步驟 6 執行時發現：`deliveryTemp` 只來自買家選的配送選項，gateway `checkout.go:330-353` 要求 `shippingMethod`／`deliveryTemp` 必填，步驟 4、5 未涵蓋） | R1 第 1 組整組移到 B6，與溫層、購物車契約一起重做 | 已決 2026-11-24 Will；**被 R8 取代**（2026-12-05） | 6 |
| R8 | R7 的前提在步驟 4、5 分支（`b3-a2-backend-delete`）不成立：gateway 結帳已不收不回 `shippingMethod`、配送選項與超商欄位（`checkout_no_shipping_fields_test.go` 守門），`deliveryTemp` 仍必填，validate 回應提供 `deliveryTempIntersection` | 撤回 R7：R1 第 1 組回到步驟 6，client 跟隨步驟 4、5 的結帳契約，三者同批合進 dev | 已決 2026-12-05 Will（照建議） | 6 |
| R9 | SKU 配送方式設定刪不刪（Java 結帳以 SKU `shippingMethods` 的溫層取交集，全刪則新商品結不了帳；簡報 `2026-11-24-b3-fulfillment/sku-shipping-temperature-brief.md`） | A：保留賣家端 SKU 配送方式設定（只刪即時報價）；結帳拿掉溫層寫成 B6 的一步，且須在 B4 D10 刪商品配送方式之前完成 | 已決 2026-12-05 Will（照建議） | 6 |
| R5 | 與 B4 的刪除次序（v1 D14） | B3 刪 gateway handler 時帶走對 `shipping_ambient.go` 的引用，檔案本身由 B4 刪；誰先合進 dev，後者 rebase | 已決 2026-11-24 Will（照建議） | 4、5 |
| R10 | 收尾時比對業界：運費不分目的地、Java 訂單的履約模式欄位與 `PLATFORM_LOGISTICS` | 只寄本島，B8 結帳擋離島；不補 Java migration，B8 訂單表不建履約模式欄位（ADR 2026-11-15 的 2026-12-08 修訂；主計畫 B8） | 已決 2026-12-08 Will（照建議） | 8 |

既有缺陷（`interface-inventory.md` §12，24 條）：全部隨 Java 刪除消失；出貨相關的 D1、D2、D4、D7、D10 在 B8 設計出貨時當反例參考。拍板 R1–R5 時一併確認。

R1–R6 已決 2026-11-24 Will（照建議；R6 選「改成運費設定已填、改名 `SHIPPING_FEE_SETUP`」）。既有缺陷處置一併確認。

**R6 修訂（2026-12-05 Will，照建議）：** 不改名，刪除 `CAP_SHIPPING_SETUP`（它的「開通完成」條件來自 PayUni 物流建店，已隨 PayUni 物流退場）；寫入用 `CAP_STOREFRONT_WRITE`（業界：Shopify、Etsy 不要求收款完成即可設運費）；上手清單加伺服器推導的「運費設定」任務；商品上架要求店家已設定運費（Etsy 以商品為單位），不併入店家公開上架規則（`MissingExposure` 由 discovery、catalog、結帳與舊 view 共用）；不建預設運費（平台猜的金額會讓賣家不知情地吸收運費）。拆成 2a、2b、2c；2c 等步驟 4–5 合進 dev 再一次刪除，期間不留半套改名。前提重審由獨立審查者批判 1 輪（findings 9，blocking 3；修 8、駁回 1）。

**R6b（2026-12-08 Will，照建議）：** 業界（Etsy、eBay）三層：介面事先提示缺的前提並給連結、伺服器在上架時擋、結帳照設定收費；Shopify 讓商品上架、結帳才發現沒有運送方式，較差；Amazon 的平台預設範本已被 R6 排除。本步做前兩層（商品頁提示用上手任務 `SHIPPING_FEE`，錯誤沿用 `SHIPPING_FEE_NOT_CONFIGURED`）；第三層寫進 B8 驗收，不改即將被 B8 取代的 Java 結帳（系統未上線，收 0 元沒有實際損失）；devseed 補運費設定。設計簡報由獨立審查者批判 1 輪。

計畫審查（v2，2026-11-24）：findings 7（blocking 1）；修 6、升為決定題 1（F3→R6）、駁回 0。

## 進度

狀態值：未開始／進行中／程式完成待驗收／完成。

| 步驟 | 狀態 | 已跑的驗收 | 未跑的驗收與原因 | commit |
|---|---|---|---|---|
| 盤點與前提重審 | 完成 | 三份盤點（快照 `496b048e2`）；v1 計畫審查 2 輪；前提重審批判 1 輪 | v2 計畫審查 1 輪，修正後未再審（只改驗收文字與補範圍） | `3d8ef0bc0`、`b1bb27a92` |
| 0 基線 | 完成 | dev `d38a0af90`。`check-migration-inventory.py`、`gateway-json-contract-check.py`、`mutation/*.json --validate` 通過。計數見「步驟 4 交接（2026-12-04 重做盤點）」 | Java／Go 完整測試與單體測試待各批補跑 | |
| 1 文件前置 | 完成 | 基線：`check-doc-paths.py` 綠；完成後 `rg -n '設計書 ?69' backend/docs docs` 只剩本計畫與附件 | 無 | 分支 `b3-d-docs` |
| 2b 上架要求運費設定 | 完成（PR #603，merge `fa715ded1`） | 本機：`gofmt`、`lint-monolith`（0 issues）、`go vet -tags integration`、`go test ./internal/...`、`local-testdb` integration `./internal/...` 全綠；website `pnpm run lint`、seller-center 與 hooks unit（585）；`mutation/b3-2b.json` 4/4 KILLED；`/code-review` findings 5（blocking 0），修 5。CI（PR #603）26 job 全綠，含 `mutation (go-integration)`、`integration test（testcontainers）` | 無。合併後 dev `website e2e` 首次紅：新提示沿用的 `WarningNotice` 色票 warning-700 × warning-50 只有 4.41:1（axe color-contrast），PR #605 調成 `#846c2c`（4.60:1）並把 700×50 對比接進 `contrast:check`，`2c7d7cf7e` 更新 ui-kit 雜湊；dev `2c7d7cf7e` 的 `website e2e`、`website CI` 全綠 | `41f6581d0`、`25c876857` |
| 4 刪 Java shipping | 完成（PR #575，merge `050beb197`；e2e 修正 PR #576、#577） | 本機：`gofmt`、`lint-monolith`（0 issues）、`go vet -tags integration`、`backend/pkg` 測試、`invoice-service` vet／測試、`assistant`／`sellerserver`／`notification`／`arch`／`lockorder`／`uitext`（含 `local-testdb` integration）全綠；Java 10 模組 `./mvnw -B -fae test` `BUILD SUCCESS`；`check-migration-inventory.py`（補齊 60 列）、`check-doc-paths.py`、`check-payuni-residue.py`（32 檔 242 筆未超基準）、`codemeta generate.sh --diff`（157 相同）、`mutation/*.json --validate` 通過；步驟 4 消費端 rg 允許清單：`notification/CARRYOVER.md:32`（歷史刪除記錄）、`admin_capability_test.go:45`（無效字串負面測試）、`code_meta.go:3156`／`ShipmentAnomalyType.java:7`（既有註解）、`OrderEventType.java:22-23`（order 事件）、`aftersales V9`／`order V1` migration（已套用不改）。CI（`33d6fba91`，14 支 workflow）：`backend monolith`（4 job）、`backend Go checks`、`backend integration tests`、`backend migration inventory`、`backend db proto checks`、`backend proto generated diff`、`API contract`、`ui-text generated diff`、`TS packages`、`Dart packages`、`repo hygiene`、`backend Java tests` unit、`mutation`（`go`／`go-integration`／`go:backend/gateway`／`ts-package:hawkr-api-ts`／`dart-package:hawkr_api`／`admin`／`website`）全綠 | 1. 尚待步驟 6 一起合進 dev（notification 分類移除造成 CI `mutation` 的 `flutter:buyer-app`／`flutter:seller-app` 編譯失敗：`notification_settings_screen.dart` 仍引用 `NOTIFICATION_CATEGORY_SHIPMENT(_ANOMALY)`）。<br>2. `backend Java tests` 的 `integration tests (testcontainers)` 僅 `SellerOrderFilterIT`（9 errors：`product_id` uuid vs bigint），屬 `origin/dev` 既有基線失敗（dev run `47360595934` 同錯，本分支未改該檔）。<br>3. `order-service` 一律 `SELLER_MANAGED`／欄寬／新訂單寫 NULL 尚待 Will 確認<br>合併後（dev `050beb197`，20 支 workflow）：17 綠；`backend Java tests` 紅＝`SellerOrderFilterIT` 既有基線（dev `5b779e7b8` run `47492188289` 同錯，非本次 merge 造成）；`supply chain` 紅＝OSV 新 advisory（`cross-spawn` 7.1.0 HIGH、`glob` 9.3.5／12.0.0、`minimatch` 11.0.8），`pnpm-lock.yaml` 在 `cc4651a2b..050beb197` 無變更，非 merge 造成，待處理；`website e2e` 紅（run `47606268392`）：`protected-static-routes` 賣家路由 32→31（`shipments/anomalies` 已刪）、`protected-dynamic-routes` 訂單詳情仍驗「取貨門市」（desktop＋mobile）、`cart-seller-selection` 無運費列後小計＝應付金額使 locator 命中 2 個、`Cart.browser.test.tsx` 地址替身按鈕不換行；修正 PR #576、#577 後 dev `f5c17d46c` 的 `website e2e`（8 shard＋元件 browser 測試）全綠 | 分支 `b3-a2-backend-delete`：`d0c3d43ab`、`30bd78e65`、`491e9cf66`、`f4fdf3c26`、`33d6fba91`；PR #575 merge `050beb197` |
| 5 gateway 與 openapi | 完成（PR #575，merge `050beb197`；e2e 修正 PR #576、#577） | 本機：`backend/gateway` `gofmt`、`go build`、`go vet`、`go test ./... -count=1` 全綠；`gateway-json-contract-check.py` 通過（Check A 26 舊名；Check B 30 支）；`maxRESTOperations` 降為 `178`（步驟 4–6 合併時重算）；`shipping_ambient.go` 與 `CapShippingSetup` 未動；步驟 5 消費端 rg 只剩溫層、`CapShippingSetup`、保留的訂單／售後／商品契約、logger 遮蔽清單與 `checkout_no_shipping_fields_test.go`。CI（`33d6fba91`）：`backend gateway JSON contract`、`mutation (go:backend/gateway)` 綠 | 同步驟 4，待步驟 6 一起合進 dev<br>合併後 CI 見步驟 4 列 | 分支 `b3-a2-backend-delete`：`f26c25e88`；PR #575 merge `050beb197` |
| 7 文件 | 完成 | 2026-12-08 在 dev `84e0a38cb` 重跑（`108ae6714` 刪 CodeMeta 物流值域之後）：`check-doc-paths.py` 綠、`check-payuni-residue.py` 38 檔 190 筆未超基準；`rg -l -i 'Uber|黑貓|7-ELEVEN|超商取貨' backend/docs docs`（不含 plans、ADR）剩 4 檔，允許清單：`codemeta/business-type-codes.md`（`ShippingMethod` `TAQBIN`、`ShippingType` `HOME_DELIVERY`、`CollectionModel` `PROVIDER_COLLECTED`：仍被 website `codemeta/enums.ts`、Java `ShippingType`／`CollectionModel` 引用）、`codemeta/business-status-codes.md`（`ShippingStatus` 整組：website `shippingStatusText` 後備文字與 Java `ShippingStatus` 仍引用，2c 決定保留）——依步驟 2c 範圍補充「仍被程式引用的值」保留，隨主計畫 CodeMeta 退場的最後一個消費者刪；`52`／`58` 詳細設計：`kubernetes` 子字串誤中 | 無 | `a06a27d49`、`108ae6714` |
| 8 收尾 | 完成 | 完成定義（seller 運費設定部分）：沿用盤點補 3 列（`carryover/core-5.md`：分級運費改固定運費、`CapShippingSetup` 刪除、CodeMeta 物流值域去向）；ADR 2026-11-15 加 2026-12-08 修訂（R10）。design-review 累積 diff 1 輪：findings 3（blocking 0），修 2（盤點表、「預設 3」改成表單初始值）、記 1（報價 API 簽章在 B8 重審）、交 Will 0、駁回 0；另比對業界得出 R10。延後項搬回主計畫 B3「B3 收尾後的延後項」與 B8。dev CI：`84e0a38cb`／`2c7d7cf7e`／`9aec4ca2f` 各 workflow 最新 run 除 `backend Java tests` 外全綠，含 `mutation`、`backend monolith`（4 job） | `backend Java tests` 的 `integration tests (testcontainers)` 紅＝`SellerOrderFilterIT` 既有基線（步驟 4 列已記，非 B3 造成，隨 B8 刪 Java order-service 消失） | 本 commit |
| 6 client 刪除 | 完成（PR #575，merge `050beb197`；e2e 修正 PR #576、#577） | 基線＝改前 dev：website `store-key.unit.test.ts` reviews tab 一項既有失敗（乾淨 dev 同樣失敗）。完成後：website lint、`test:unit` 2026 過、Vitest unit 3075 過 1 失敗（同基線）；admin lint、test 1195 過；buyer-app format、analyze、custom_lint 綠，order／notification／architecture 測試 142 過；seller-app format、analyze、custom_lint、deadcode、han、gen-l10n 綠，相關測試 1500 過；`shipment_anomaly\|shipping_quotes\|shipping_onboarding` 四個 client 0 命中，門市相關命中只剩 R7 延後的結帳與地址簿 | e2e、完整 `flutter test` 交 CI；code review 未跑完前不算完成；須與步驟 4 同批合進 dev（通知類別）<br>合併後 CI 見步驟 4 列 | 分支 `b3-c-client-delete-v2`；PR #575 merge `050beb197` |

### 步驟 4 交接（2026-12-04 重做盤點，基準 `origin/dev` `d38a0af90`）

對照舊分支 `b3-a-backend-delete`（`2372d460f`）與目前 `origin/dev`（`d38a0af90`），消費端 rg 快照：步驟 4 `backend` 1772 命中、步驟 5 `backend/gateway` 1214 命中。三類分流：

- **(i) dev 已完成**：`backend/services/notification-service`、`backend/api/proto/notification/notification.proto`、`backend/gateway/internal/handler/notification_preference.go`（notification 已單體化）；`backend/services/ai-service`（由 `internal/modules/assistant` 取代）；`backend/gateway/internal/router/{routes_payment.go,routes_webhook_simulator.go}`、`gateway/internal/realtime/seller_workspace_channel.go`、`reverse_proxy.go` 的 `payuni-webhook` 項（已在 B2／dev 刪除）；計畫步驟 1 與步驟 7。
- **(ii) dev 已搬移或改名**：Java 共用模組移至 `backend/services/java/shared/{common-core,java-proto,payuni-java-client}`；檢查腳本移至 `backend/scripts/{check-migration-inventory.py,gateway-json-contract-check.py,gateway-json-contract-baseline.json}`；整合總覽移至 `backend/docs/third-party-integrations/{payuni-official-logistics-api-overview.md,uber-direct-api-overview.md}`；CodeMeta 文件改英文檔名；`openapi_coverage_test.go` 的 `maxRESTOperations` 目前為 `228`。
- **(iii) 仍需處理**：Java `shipping-service`／`payuni-webhook-service` 刪除與 `order`／`aftersales`／`product` 呼叫端移除；`shared/common-core` 物流碼值／MQ 物流常數／webhook verifier／providercall；MQ topology 與 monitoring；compose／env／dev.sh／`06-shipping.sql` 與 2 份整合總覽；`invoice-service`、`sellerserver`、`arch/modules.go` 與 `lockorder.go`、`seller/CARRYOVER.md`；公開 notification proto 與 `internal/modules/notification`（`CategoryShipment`／`CategoryShipmentAnomaly`）＋ `uitext`／TS／Dart 生成物＋`mutation/a8-1a.json`；gateway 路由／handler／`openapi.yaml`／`maxRESTOperations`＋`mutation/b1-4-5.json`；`pkg/mq`、`shared/payuni-java-client`、CodeMeta 物流與 webhook 值域、搬遷盤點 disposition、step 4 mutation 清單與 PayUni residue 基線。

order-service 的設計（沿用 2026-11-24 交接；一律 `SELLER_MANAGED`／欄寬／寫 NULL 仍待 Will 確認）：

- 結帳：`CheckoutShippingFee`、`GetUberQuoteForCheckout`、`GetOrderForShipping` 三支 RPC 與其訊息刪除；`CheckoutValidate` 不回 `available_shipping_options`（`AvailableShippingOption` 刪除），保留溫層交集與整單錯誤（`ALL_SHIPPING_EXCEEDED` 刪）；preview／confirm 不收配送方式與超商欄位、運費固定 0、沒有免運判定，preview 回應的 `shipping_method`、`shipping_label`、`shipping_fee_payer`、免運兩欄刪除（欄號 reserved）。溫層欄位留給 B4／B6。
- `OrderPolicyResolver.resolve()` 不再收配送方式，一律 `SELLER_MANAGED`（賣家自寄）；confirm 的政策漂移比對隨之刪除。RFQ 建單同一支。
- 收件人姓名與地址長度改以 `orders` 欄寬（`recipient_name` 50、`shipping_address` 255）為上限，不再用 `PayUniShippingConstraints`；地址一律必填。
- `CreateOrderParams` 刪 `shippingMethod`、`feePayer`、`cvsStoreId／Name`、`shippingArea`、`senderCity／District`、`dimensionSum`；新訂單這些欄位寫 NULL（欄位可空，`chk_orders_fulfillment_mode_consistent` 對 NULL 成立）。DB 欄位本身留給 B8。
- 刪：`ShippingGrpcClient`、`ShippingUberQuoteAssessor`、`UberOrderEligibilityGuard`、`ShippingFeeCacheClient`、`ShippingFeeGrpcFetcher`、`ShipmentCreationBackstopScheduler`、`AutoCompleteScheduler`、`ShippingEventConsumer` 與其 queue、只服務它們的 `OrderShippingProgress`；`OrderGrpcService` 列表與詳情的物流欄（`shipping_status`、`label_*`、`partner_id`、`odno`、`validation_no`、`shipment_photo_keys`、`processing_deadline`）從 proto 刪除。
- `internal/modules/assistant` 與其 `testdata/legacy/*.json` 隨 `order.proto` 移除被刪欄位。
| 2a seller 運費 | 完成 | gofmt、lint-monolith、vet、buf lint；seller integration（本機 Postgres）；mutation `b3-2a` 10/10；code-review 3 輪；PR #570 CI 全綠 | 無 | PR #570 |
| 3 運費畫面 | 完成 | website lint、tsc、unit（vitest 730、node:test 2037）；mutation `b3-3` 5/5（website）；code-review 3 輪；PR #570 CI 全綠 | Playwright e2e 只在 push dev 後跑（`website-e2e.yml` 對 PR→dev 跳過），合併後看；seller-app 已刪除 | PR #570 |
| 2c 刪 `CAP_SHIPPING_SETUP` 與 CodeMeta 物流值域 | 完成（PR #591，merge `0633da75d`） | 本機：`gofmt`、`make lint-monolith` 0 issues、`go vet -tags integration`、`go build`；seller／httpapi／gatewayproxy unit 與 integration（本機 Postgres）、gateway `go test ./...`；`buf lint`、`buf breaking`；Connect／TS 生成與 `generate.sh --diff`（137 相同）無 drift；Java `./mvnw -fae test`；website tsc、lint、vitest 3101、node:test 2026；admin tsc、lint、test；`check-doc-paths.py`、`check-payuni-residue.py`（基準 238→217）、`adr_index.py --check`、`mutation --validate`。審查：`/code-review` findings 10（blocking 0），fixed 6、recorded 4（見 2c 範圍下「已記錄」）、raised 0、rejected 0。ADR `2026-09-18-seller-capability-authorization` 修訂達 4 段，整合為 `2026-12-08-seller-capability-authorization-consolidated.md`。CI（PR #591 head）：34 pass、7 skipped、0 fail | 純刪除，無 mutation 清單；website e2e 只在 push 到 dev 後跑 | 分支 `b3-b-2c-drop-shipping-cap`；PR #591 merge `0633da75d` |
