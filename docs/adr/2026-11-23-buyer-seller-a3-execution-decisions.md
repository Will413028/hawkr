# buyer、seller 遷移 A3 的執行決定：先 buyer 後 seller、入口帶業務身分、追蹤留在 buyer、外部依賴拿掉而不接替代

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-09-29 至 2026-11-23 分次決定） |
| 領域 | buyer |
| 日期 | 2026-11-23 |
| 影響範圍 | `backend/internal/modules/{buyer,seller,accountdeletion,agent,discovery,identity}`、`backend/internal/httpapi`、`backend/internal/legacy`、`api/hawkr/{buyer,seller,identity,common,agent,discovery}`、`packages/*`、website、admin、buyer-app、seller-app |
| 相關 | 停權與業務身分 header：`2026-09-29-seller-suspension-and-business-identity-in-monolith.md`（決定 2、步驟 1、8a 宣告表、10c 能力前置條件 `SHIPPING_SETUP`）；買家刪除：`2026-09-30-account-deletion-module.md`（決定 4）；建帳建買家與 W5「買家不是角色」：`2026-09-30-account-created-provisions-buyer.md`；KYC、PayUni、GCIS、食品業者登錄、KYC 逐項退回、同意紀錄：`2026-10-19-seller-kyc-payuni-consolidated.md`（決定 5、7c、10a T3–T4、10b D1、10c D2–D3、10d D3、10e 2b）；治理、措施、申訴、補正、終止、通報、詢問、行事曆：`2026-10-18-seller-governance-consolidated.md`（7b、10c 第 4 刀、10e 措施與 2c、3c、10f）；vendor portal：`2026-10-03-vendor-portal-invite-scoped-access.md`（決定 6）；推薦排行：`2026-10-03-recommended-sellers-scoring.md`（決定 8、10a T2）；公開店家：`2026-10-03-public-store-identity-and-visibility.md`（8c、10 B3）；曝光給 Java：`2026-10-05-store-exposure-to-legacy.md`（步驟 9）；媒體引用：`2026-10-03-media-references-owner-side.md`（8b 後、8f-1）；地址代碼：`2026-10-04-address-town-code.md`（7a、8j）；瀏覽數：`2026-09-18-product-view-stats-ownership-and-storage.md`（7c）；商家名單：`2026-10-04-prospect-contact-points-and-matching.md`（8h-1）；後台角色：`2026-10-04-admin-roles.md`（8f-2）；視角：`2026-10-07-connect-without-perspective.md`（10a T5）；SEO：`2026-10-09-store-seo-platform-generated.md`（10e）；多語系與文案目錄：`2026-10-17-multi-locale-architecture.md`（labels、i18n、L′；格式 `docs/conventions/ui-text-catalog.md`）；社群互動者：`2026-10-17-social-actor-identity.md`（10d 3a）；後台待辦：`2026-10-20-admin-review-queue.md`（10e 3c、3d）；A7 拆出的社群決定：`2026-11-19-social-moderation-a7-execution-decisions.md`；D9 gate 不建：`2026-09-24-go-modular-monolith.md` D9 段 |
| 執行計畫 | A3 計畫與附件（已刪除，取回：`git show daf9601ae:./backend/docs/plans/2026-09-29-a3-buyer-seller.md`，附件同目錄 `2026-09-29-a3-buyer-seller/`：盤點 `buyer-inventory.md`、`seller-domain-inventory.md`、`seller-interface-inventory.md`、`seller-api-*-inventory.md`、`public-read-*-inventory.md`；設計 `buyer-api.md`、`step10e-*-design.md`、`step10f-*-design.md`、`enum-text-guard-design.md`；決策簡報 `step10*-decision-brief.md`、`gating-decision-brief.md`、`step10d-*-brief.md`、`step10e-{seo,measure,2c2,2c3,3,3cd,3d-queue,reports,labels,i18n,L}-brief.md`、`step10f-5-brief.md`；研究 `*-research*.md`） |
| related-commits | 步驟 6 buyer-service 刪除（2026-10-01）；11c seller-service 刪除 PR #445（`e8bde880`）；11e PR #449（`c2ab7336`）；11f PR #450（`6ff398ec`）；11g PR #452（`4a9e9bd1`）；11h PR #453（`4428be73`） |

## 脈絡

buyer-service（48 支 RPC、12 張表）與 seller-service（98 支 RPC、25 張表）搬進單體，gateway 約 150 個呼叫點依賴它們解析 `buyer_id`、`store_id` 與停權。各機制已有 ADR（見「相關」）；這份收其餘在執行中拍板、沒有自己 ADR 的決定。約束：

- external：product、order、cart、coupon、shipping 仍是 Java，A3 之後還會呼叫 buyer、seller（legacy gRPC server 與 RabbitMQ 事件要保留）；TGOS 只能經舊公司 GCP 的 egress proxy；App Store 5.1.1(v) 要求 App 內能刪帳號。
- inherited，仍成立：依賴表單向（buyer、seller 互不依賴）；單體規則；API 設計規範（Connect）。
- inherited，不再成立：gateway 自己以 Redis 快取解析身分與停權（單體已是入口）；`seller_subscriptions` 必須跟著店家（只有粉絲數需要它）；identity 的 `source_id` 柵欄與 `RoleState`（只為 buyer、seller 還在舊服務時存在）。
- 系統未上線：舊資料不搬，切換到 client 改完之間 gateway 路由在本機不可用可以接受，契約可直接改。

## 決定

| 決定 | 選了什麼 | 否決了什麼（理由） |
|---|---|---|
| 決定 1 切法 | 先 buyer（A3a）後 seller（A3b），共用的步驟 0、1 先做；identity 的 BUYER 部分在 A3a 拿掉，`source_id` 柵欄與 `RoleState` 在 A3b（11c）拿掉 | 一次搬兩個（約 150 支 RPC、130 條路由，review 與驗收的單位太大）；先 seller（最大的一塊先做、做法還沒驗證） |
| 決定 3 追蹤賣家的歸屬 | `seller_subscriptions` 留在 buyer（與收藏一致）；粉絲數由 `internal/httpapi` 組裝；追蹤時的店家存在與停權由 http 層問 seller | 移到 seller（「我追蹤的店」要以 `buyer_id` 查 seller，買家刪除的清理要靠事件或上層編排） |
| 決定 7、11g 賣家會員方案與買家方案模型 | 賣家會員方案刪除（價格都是 0、`monthly_order_cap` 沒人執行）；11g 再刪買家的 `membership_plans` 表、`UpdatePlan` 與 admin 方案頁，單一預設額度改成 buyer 模組的具名常數；計費真的要做時重新設計 | 照搬（沒有效果的資料模型會被當成要維護的需求） |
| 決定 9 TGOS 地址查詢 | 功能拿掉，有自己的 TGOS 帳號時再接；legacy `BuyerService.ValidateAddress` 固定回業務碼 9700，讓 Java shipping 把 Uber 報價降級成「Uber 不可用（ADDRESS_UNPARSEABLE）」；gateway 的地址建議與驗證、兩支 App 的 TGOS client 在 11b 刪除 | A3 就申請新帳號與 proxy（要 Will 申請外部帳號）；legacy 回 `UNIMPLEMENTED`（Java 不會接住，已設定 Uber 的賣家整個報價失敗） |
| 決定 10 買家的 email、phone 副本 | 刪 email 副本（登入身分有）；phone 保留為買家自己維護的聯絡電話，賣家 CRM 的手機查詢改查 buyer（A6 隨 crm 接上） | 兩者都刪、CRM 改用訂單號找顧客 |
| 決定 11 特性測試 | buyer、seller 比照 identity 退役，以 integration 與 handler 測試涵蓋，盤點的缺陷寫成回歸測試；理由寫在各模組 `AGENTS.md` | 一份情境、REST 與 Connect 兩個 driver（舊的一側啟動成本高，API 重新設計後兩個 driver 對不上） |
| W7 審查收斂 | A3b 每個子步驟的 code-review 與 design-review 依 W7 收斂（Will 2026-10-01，A3b 全程沿用） | 每輪 finding 都交 Will |
| 7a 停權的範圍 | 紀錄以 `store_id` 為鍵、效力以帳號判斷：帳號任一個 stint 有未解除的停權就不能開店，關店不解除停權；換帳號重來由 KYC 身分比對擋（之後由措施模型承接，見治理 ADR） | 以店家判斷（關店重開即可脫離處分） |
| 7c 店家未結訂單 | 本人關店與管理員刪帳號共用一個 port，fail-closed；本人關店有未結訂單時拒絕，管理員刪帳號走 `accountdeletion` 的等待；`OverrideActiveOrders` 刪除 | 管理員強制覆寫（會留下沒有店家的未結訂單） |
| 8 步驟的兩項刪除 | 賣家自助刷新 PayUni 狀態刪除（狀態由 webhook 與輪詢更新；Stripe、Shopify Payments 沒有這個入口）；代行店面的 4 條 gateway 路由從步驟 9 起回 503，到 A10 以 Connect 的代行契約恢復 | 在 legacy server 補寫入（A10 就要刪的轉接碼） |
| 8d 賣家儀表板 | 契約回本期與前期的原始值，不回百分比（ShopifyQL `COMPARE TO`、GA4 的多個 dateRanges），百分比與前期為 0 在呈現層；營收、訂單數、客戶數都由 order 依「成立訂單」口徑（已付款、未取消、未全額退款，以付款時間計）回傳，不再用 crm、不回歷來累計；期間是最近 7 個完整台北日對前 7 日；每區塊 1 秒、讀不到就不設（不是 0），方法不因下游失敗；新的 `internal/platform/twtime` 是單體唯一的台北時區 | 伺服器算好百分比（前期為 0 時無定義）；累計值（不能比較）；任一下游失敗整支回 500 |
| 8e、8f 後台店家與 KYC 審核 | 「處分生效中」只有一個定義；關店一定有紀錄（`(status = 'CLOSED') = (closed_by IS NOT NULL)`）；審核者只存 admin ID（名稱由 client 經 identity 查）；`RebindPayUni` 只靠「綁定失敗才能重綁」的狀態檢查；核准時覆寫 PayUni 網址刪除；顯示全文不加限流（觸發：A8 的稽核告警） | Go 與 SQL 各一份生效判斷；存審核者名稱的副本 |
| 10 步驟 B1–B20 | client 切換的 20 項（Will 2026-10-07）：REST 的 9240 保留到 B4、B8 由 Connect `ErrorReason` 取代；`GetMyStoreResponse` 加店家統計、與 `GetStore` 共用組裝；後台加關店、刪帳號分「已刪除」與「等待未結訂單」；店家卡片營業中可點、暫停與關閉不可點；錢包拿掉「可提領成交餘額」（數字是歷來營收）與刷新按鈕；seller-app 分「關閉商店」與「刪除帳號」；切分依被取代的 gateway 路由，每刀同一個 commit 刪路由、openapi 與 `maxRESTOperations` | 逐項取捨與附錄 A 在 `step10-decision-brief.md` |
| 10a T1 TS 共用套件與工具鏈 | `packages/hawkr-api-ts`（`@hawkr/api`）＝整份 TS 生成碼加 Connect 執行期，與 Dart 的 `packages/hawkr_api` 同形；subpath exports、不做 barrel；根目錄一個 pnpm workspace（Internal Packages 模式、不引入 turbo；觸發：CI 時間成為瓶頸），pnpm catalogs 統一共用依賴；Node 統一為 26（website 測試用 Node 25 起的 `mock.module` `exports:`） | 只抽錯誤分類器與重試（兩端各自生成碼、版本漂移）；turbo |
| 10b、10c 賣家中心與 seller-app | 優惠券與發票的 KYC 閘拿掉、只看 `capabilities`；`SubmitKYC` 直接接受草稿與 `can_resubmit` 的申請（自訂方法，AIP-136）；條款網址由伺服器回絕對網址（`PUBLIC_WEB_ORIGIN`）；seller-app 照 website 已核准的語意，版面用 App 既有元件；「聯絡電話」改「商店電話」、「聯絡地址」改「店家地址」 | client 自己推導閘；App 寫死條款網址 |
| 10c 第 4 刀新鮮度 | 畫面只在可見、回前景、聚焦時重讀（TanStack 的 focus refetch），新訂單由可見通知告知（A8），App 儀表板 30 秒內讀過就跳過；刪除 5 分鐘與 60 秒的固定輪詢；website 訂單串流由賣家中心外框掛一條、以 window 事件分派 | 固定間隔輪詢；以 silent push 為依據 |
| 10c 第 4B 刀與 11a、11f、11h 臺北時間 | Timestamp 一律以臺北時間顯示，轉換與格式化在 `packages/hawkr_api`；App 只能經 `TaipeiDisplay` 取顯示字串（牆上時間介面不公開，違規寫法編譯失敗）、CI 禁止 `toLocal`；格式收成日期、日期時間、時間 3 種，年月日與上午下午由 locale 決定；裝置時區不是台北時標「台北時間」 | 依裝置時區顯示（訂單、處分期限在台北日界定）；各 App 手拼格式 |
| 10c 第 4C 刀路徑存取表 | website 以一張表 `requiredAccessForPath` 取代前綴陣列，新增 `account`（登入即可、不分工作區）；middleware、登入後導頁、`RoleZoneGuard` 都由同一張表推導；違規頁移到 `/seller/violations`、不留轉址（店家全關的帳號沒有 `ROLE_SELLER`，進不了工作區） | 前綴陣列各處各寫一份 |
| 10d 公開讀取 | 進店入口依來源分（商品、貼文直接用 `storeCode`；聊天、訂單等每畫面一次 `BatchGetStores`）；店面 not_found 一頁不分原因；公開路由對所有呼叫者回一樣的內容、不加店主例外，賣家預覽改讀店主自己的端點；店家 sitemap 由 `SellerPublicService.ListStores`（AIP-132）產生，超過 45,000 家才分片；buyer-app 路由改 `/merchant/:storeCode` | 公開路由對店主放寬（快取與可見性規則分岔） |
| 10e 後台的小項 | 業者圖片改走通用的 `/app/media` 上傳；`IdentityAdminService.ListAccounts` 加精確 email 篩選、新增 `GetAccount`；`ProspectMatchReason` 用 enum（client 會分支的封閉集合）；地址標籤整個刪除（沒有畫面設定也沒有讀者）；買家性別改用 proto `Gender`、沒有填顯示「尚未設定」；admin 對話框全部改用共用 `components/UI/Dialog`；client 手寫 enum 文字的守門由依語法形狀改成依條件判斷（`enum-text-guard-design.md`） | 在既有守門工具上加一條三元式規則（形狀規則會一直漏） |
| 10f-5、I-legal 取消 | 權利人通報與法律文件保存期都取消、不留觸發條件：法律文件在 2026-10-25 已換成示範專案說明（2026-10-24-portfolio-public（已刪除，見 git 歷史） D10） | 照原計畫做（服務已不存在的前提） |
| 11c、11e 收尾 | identity 的 `source_id` 欄位、柵欄查詢與 `OtherRoleState` 刪除，proto 號碼與名稱 `reserved`；`buyer.proto`、`account.proto`、`seller.proto` 修剪成只留有呼叫方的 legacy RPC；舊 issue #2806 由 Stripe ADR 取代結案 | 留著過渡欄位（沒有讀者） |

### 預設（沒有真正的替代方案）

步驟 2、7 的盤點缺陷（buyer D1–D12、seller §6）各有一個會在舊行為失敗的回歸測試；store 範圍的表一律以 `store_id` 為鍵；同 transaction 事件排入 River job、經 legacy relay 送出；樂觀鎖照 etag ADR；`STORE_HAS_OPEN_ORDERS` 等到有 client 依它分支才加；App、Admin 的回應一律 `no-store`。

## 理由

- 先 buyer：buyer 小，先驗證「補資料移到 http＋legacy client 讀 Java」的做法，seller 再照著做；代價是 identity 的過渡機制分兩次拿掉。
- 追蹤留 buyer：粉絲數是唯一需要它的店家側讀取，由 http 組裝的成本小於「以 `buyer_id` 查 seller」與跨模組清理。
- 拿掉外部依賴而不接替代（TGOS、PayUni 自助刷新、會員方案）：違反 D9 或沒有效果的功能，留著要維護、接替代要外部帳號；降級路徑（9700）讓 Java 端不受影響。
- 儀表板回原始值：期間值才能比較，百分比的邊界（前期為 0）屬於呈現；讀不到不設，讓 client 能分辨「0」與「不知道」。
- 臺北時間收進套件、編譯期擋：訂單與處分期限的日界是台北日，依裝置時區會讓同一個期限在兩端顯示不同。

## 結果

- buyer-service（2026-10-01）與 seller-service（11c，PR #445）已刪；`check-migration-inventory.py --assume-gone` 兩者通過；`TestEveryMovedModuleHasACarryOverAudit` 與 arch 測試通過；identity 的 `source_id`／`RoleState` 程式零殘留（11d 核對）。
- 觀察：決定 9 的後果仍在——沒有經緯度的地址會讓 Uber 報價降級，見 Followup。

## Followup

- A3 延後項（含 W7 沿用的四項）已在主計畫 `backend/docs/plans/2026-09-24-go-modular-monolith.md`「A3 延後項」。
- 決定 9：shipping 搬進單體或接上地理編碼時，由那一步決定經緯度的來源與失敗時的降級方式。
- 10c `SHIPPING_SETUP`：取得 PayUni sandbox 帳號時實測 C2C 與宅配能否在審核中建店，結果決定是否放寬（只改伺服器）。
- website `en` 發佈前的 `LAUNCH_BLOCKERS`（語言切換器等）由 `website/lib/intl/locales.ts` 與 `website/tests/locale-launch-gate.test.ts` 守。

## 撤銷條件

- 要做計費：重新設計買家與賣家的方案模型（決定 7、11g），不恢復舊表。
- 取得 TGOS 或其他地理編碼來源：重評決定 9，`ValidateAddress` 的固定 9700 改成真的驗證。
- 上線後相容性規則生效：10d 的「不留轉址」、`reserved` 之外的契約刪改改走版本流程。
- CI 時間成為瓶頸：重評 10a T1 的「不引入 turbo」。
