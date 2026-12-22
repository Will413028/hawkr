# A10：代行工作區離開 gateway，改用管理員自己的身分

**Goal：** 代行由單體的 Connect 提供，管理員全程用自己的 Access 身分；代行憑證、交接碼、資格表、兩段式稽核（先記意圖、寫入後再確認）與 gateway 的代行路由全部刪除；店面、貼文與店主共用同一套；出貨、取消與退款可代行。驗收見步驟 10。

**上層：** `backend/docs/plans/2026-09-24-go-modular-monolith.md`（全域約束、模組完成的定義、A10 段）。

**決策：** `docs/adr/2026-12-22-delegation-own-admin-identity-and-order-actions.md`；店主與代行同一支方法依 `docs/adr/2026-12-10-delegated-access-same-resource-service.md`，它與 `2026-12-08-delegation-module-consolidated.md` 不同時以 2026-12-10 為準（後者提到的 `OrderingDelegatedService` 不存在）。

**附件：** `backend/docs/plans/2026-12-22-a10-delegation/inventory.csv`：路由、legacy RPC、BFF（website 伺服器端的轉接路由）與 schema 的去向，快照 dev `30fdf8c4e`。步驟 10 前「去向」欄不得有空格。

## 前提（2026-12-22 對照程式核對）

- 會改到或取代的既有部署是否在線：不在線，從未上線。不留相容窗口、不搬資料。已確認。
- 單體的 `OrderingAppService` 已提供代行讀取（`httpapi/ordering/declaration.go`），`ShipOrder` 存在但宣告為不可代行。已確認。賣家取消與退款還沒有方法，在 B8 步驟 10、11。已確認。
- `DelegationAdminService` 已有 `StartDelegation`、`RevokeSession`、`GetSessionSummary`；缺「讀一個工作階段」與「結束自己的工作階段」。已確認。
- `SellerAppService` 只有 `GetMyStore` 可代行，且回傳未遮罩的聯絡人姓名、手機與客服信箱。已確認，處置見 D3。
- seller 的 `UpdateProfile` 沒有代行者參數、不發事件，圖片以店主身分確認。已確認。
- Access 身分能經 Cloudflare 送到 Vercel 上的 website。**未確認**（只有文件依據），見「延後」。它不擋程式：本機與 CI 用測試管理員 token。

**驗收基線：** dev `30fdf8c4e` 觸發的 11 個 workflow 全部 success。backend 的 workflow 因 `paths` 沒有在這個 commit 觸發，步驟 1 開工時先查 dev 上最近一次 backend run 的結論並記在進度表。

## 本階段依賴的不變量

| 不變量 | 依賴它的機制 |
|---|---|
| 操作者就是該次請求登入的管理員 | `httpapi/delegation` 的 `Authorize`、`delegatedUploader`、`delegatedactor.Actor`、稽核列 |
| 目標店家只來自工作階段 | `Authorize`、`DelegatedRead`、`DelegatedWrite` |
| 工作階段 ID 不是秘密，單獨持有不能做任何事 | 網址、log、稽核頁都會出現它 |
| 有效能力＝角色 ∩ 店家目前的授權 ∩ 開始時的能力 | `effectiveCapabilities`、`AuthorizeDelegated`、排程重驗 |
| 輪詢不延長閒置期限 | `GetSession`、`TouchDelegation` |
| 結束只有一個轉移點 | `internal/session` 的 `finish` |
| 有 `SUCCEEDED` 稽核等於寫入成功 | `delegatedactor.Publish`、`DelegatedWrite` |
| 同一排程只發布並稽核一次 | `social/internal/post/schedule.go` 的列鎖與 `PENDING` 檢查 |
| seller、ordering 不 import delegation | `internal/arch/modules.go` |
| 共用頁不讀代行模式 | `shared-pages-boundary.unit.test.ts` 的例外清單，只減不增 |

## 範圍

- 做：附件每一列；規格 `backend/docs/modules/delegation.md`、seller 與 ordering 規格、設計書 56（刪憑證、交接碼與不可代出貨的段落）、CARRYOVER、`openapi.yaml`。
- 不做：收款帳戶、身分驗證、帳號安全、關店的代行（ADR D5）；退款金額上限與雙人覆核（沒有需求）；`DelegationContext` proto（B8 步驟 9 隨 Java 刪）。
- 延後（收尾時搬回主清單）：
  - **專用網域實測**。觸發：取得網域、第一次部署之前。內容：後台與工作區兩個網域放進同一個 Access application，核對 AUD 相同、上傳與寫入都帶到身分、登入過期能辨識、`*.vercel.app` 直連被單體拒絕、`/.well-known/acme-challenge/*` 與 `/.well-known/vercel/*` 公開。不通過時依 ADR「撤銷條件」。
  - 設計文件裡 `social-service` 的殘留字樣（主計畫第 294 行）。觸發：下次修改該文件。

## 請求怎麼走（步驟 2 的設計）

1. 後台按「開始」，`StartDelegation` 回工作階段，瀏覽器開 `{工作區網域}/adm/{session_id}/products`。
2. website 伺服器端從 `Cf-Access-Jwt-Assertion` 取管理員身分，轉成 `Authorization: Bearer`；本機改讀 `ADMIN_DEV_TOKEN`，`NODE_ENV=production` 時不讀。沒有身分回 401，畫面提示重新登入。
3. 瀏覽器的請求帶該分頁網址裡的 session ID；轉接層設為 `X-Delegation-Session`，並刪掉瀏覽器自帶的 `Authorization` 與 cookie。
4. 單體的 `Authorize` 要求登入者是管理員，且 `actor_admin_id` 等於登入者。不符與不存在回同一個錯誤。店主帳號帶這個標頭會被拒絕。
5. 轉接層檢查 `Origin` 等於工作區網域，沿用 `X-Requested-With` 檢查（Access 的 cookie 會自動帶出，仍要防 CSRF）。
6. middleware 與每個 `/adm` 轉接路由都檢查網域：設了工作區網域時，公開網域的 `/adm` 回 404，工作區網域的其他頁面也回 404。

## 步驟

共同驗收（每一步）：`gofmt -l`、`make lint-monolith`、`GOWORK=off go vet -tags integration ./...`、integration 編譯檢查、改動套件的單元測試、`python3 scripts/mutation/run.py --validate mutation/*.json`；改 `api/` 另跑 `buf lint`、`make connect`、`pnpm --filter @hawkr/api gen:api`、`make -C backend uitext` 且生成檔無差異；website、admin 或共用套件有改動時跑該專案 CI 的檢查。每步新增 `mutation/a10-<步驟>.json`。integration、mutation、e2e 只由 CI 跑，結果出來前標「待 CI」。搜尋驗收一律排除 `**/node_modules/**`、`**/gen/**`、`backend/pkg/proto/**`、`**/db/migrations/**`、`backend/docs/**`、`website/docs/**`、`docs/**`。

- [ ] **1. 代行訂單頁改走 `OrderingAppService`，刪 gateway 代行訂單與兩段式稽核**（被擋於：無）
  - 理由：訂單頁是舊憑證鏈在 gateway 的最後一個使用者，先移走，步驟 2 才能整套刪除。後端方法已在 B8 6c 完成。
  - 修改：`website/features/delegated-operations/orders/repo.ts` 改用生成 client、`_forward.ts` 加 `OrderingAppService`；後台「結果未確認」的顯示與 `AUDIT_RESULT_PENDING` 刪除；`sql_exporter.yml` 的 `PENDING` 指標；`docker-compose-local.yml` 的 `DELEGATION_*`。
  - 刪除：`adm/api/orders/**`；附件標 1 的每一列，含 `idempotency_key`、`biz_code`、前後快照欄位。不加新的唯一約束：social 的列鎖與 `PENDING` 檢查已保證只發布一次。
  - 消費端與驗收搜尋（為 0）：`rg -n 'RecordAuditIntent|ConfirmAuditResult|AUDIT_RESULT_PENDING|pendingAudit' backend api admin website`；`test ! -e 'website/app/(delegated)/adm/api/orders'`。
  - 不能動：訂單頁的版面與欄位；收件人預設遮罩、按「顯示」才看全文並留紀錄。
  - 驗收：共同驗收；integration：排程第二次執行不回錯且只有一列稽核。mutation：social 上鎖前後兩道 `PENDING` 檢查一起拿掉要變紅。
  - 完成後的狀態：Java 建立的訂單在代行頁看不到；系統未上線，可接受。
- [ ] **2. 管理員身分取代代行憑證**（被擋於：步驟 1；2a–2c 必須連著做，同一次推送）
  - **2a 單體**：`DelegationAdminService` 加 `GetSession`、`EndSession`（只能結束自己的；結束別人的用 `RevokeSession`）；`ResolveDelegation` 改以 session ID 加管理員 ID 查；標頭改名 `X-Delegation-Session`；`httpapi/rpc/interceptor.go`、`session.go`（`Delegable`）、`httpapi/media/secure_files.go` 的 `delegatedUploader` 都改認管理員；對外拒絕理由帶 `ErrorReason`。
  - **2b website 與 admin**：照「請求怎麼走」改 `_upstream.ts`、`_forward.ts`、`_csrf.ts`、`middleware.ts`、`next.config.ts`、`lib/config/env.ts`、`lib/connect/transport.ts`、`server/session.ts`、`state/**`、`load-failure.ts`；頁面目錄由 `[storeId]` 改 `[sessionId]`，`lib/navigation/delegated-workspace.ts` 與 `productRoutes.ts` 跟著改；`OperationEndDialog.tsx` 依 D6；admin `start.ts`、`OperationPreflightDialog.tsx` 直接開工作區網址。
  - **2c 刪除**：`CreateDelegationHandoff`、`RedeemDelegationHandoff`、憑證與交接碼欄位（含 migration）、`adm/enter`、`adm/api/session/**`、`assertDelegatedTarget`、`X-Page-Store-Id` 在代行路徑的使用、代行 cookie、`DELEGATED_RPC_METHOD_ALLOWLIST`（授權由單體宣告表判斷；只留 service 清單，且不含 `DelegationAdminService` 的治理方法，`GetSession`、`EndSession`、`GetSessionSummary` 逐一列出）、gateway 四條工作階段路由、`internal/legacy/delegationservice`、`pkg/delegation`、`reason_label`、`case_reference_required`、`OFFSET` 分頁死參數。
  - 消費端與驗收搜尋（為 0）：`rg -n -i 'handoff|operation-session|OperationCredential|credential_hash|delegated-operations/current|assertDelegatedTarget|legacy/delegationservice|hk_delegated_operation' backend/internal backend/gateway backend/cmd api admin/src website --glob '*.{go,ts,tsx,proto,sql,yaml}'`；命中與代行無關者在開工時逐一列進派工。
  - 不能動：期限常數、`finish`、分段上傳的分段語意、代行頁的版面。
  - 驗收：共同驗收；integration：甲的工作階段由乙使用被拒、店主帳號帶標頭被拒、沒有登入被拒、已結束的 ID 被拒、撤銷角色後立即被拒、`GetSession` 不延長閒置。website 測試：公開網域 `/adm` 是 404、正式環境不讀 `ADMIN_DEV_TOKEN`、瀏覽器自帶的 `Authorization` 被丟掉。mutation 各要變紅：拿掉「登入者等於工作階段管理員」、接受店主身分、`GetSession` 改成會延長、轉接清單放進 `RevokeSession`。
  - 停止條件：Next.js 的快取設定讓含管理員身分的回應進入共用快取。
- [ ] **3. session ID 改 UUIDv7**（被擋於：步驟 2；legacy proto 以 `int64` 帶它，刪掉後才能改）
  - 範圍：delegation、`platform/delegatedactor`、`httpapi/delegation`、`httpapi/social/owner.go`、notification（`internal/registry/governance.go`、`internal/intake/subscribers_governance.go`）、social 的 `scheduled_by_ref`。對外已是字串，契約不變。
  - 消費端：`rg -n 'SessionID +\*?int64|scheduled_by_ref|ScheduledByRef' backend/internal --type go`。
  - 驗收：共同驗收；integration：已排程的代行貼文到點仍對得到工作階段。
- [ ] **4. 代行資格併入角色**（被擋於：步驟 3；兩步都改 delegation schema，不平行）
  - 刪除：`admin_eligibilities` 表與查詢、`internal/app/delegation_eligibility.go`、`SetAdminEligibility`、`AdminEligible`、`delegation_disabled`。
  - 修改：`internal/session/{authority,session}.go`、`internal/authorization/{authorization,service}.go`（治理方法改由入口的角色權限把關）、`monolith-development-guidelines.md`、admin 商家頁；`DenialAdminNotAllowlisted` 保留，語意改成「沒有代行權限」，文字同步改。
  - 消費端與驗收搜尋（為 0）：`rg -n 'AdminEligib|DelegationEligib|AdminDelegation\b|admin_eligibilit|delegation-eligib|DelegationDisabled|delegation_disabled' backend admin website mutation`。
  - 不能動：撤銷角色時同一個 transaction 撤銷工作階段並取消排程。
  - 驗收：共同驗收；integration：沒有角色不能開始、撤銷後工作階段與排程都失效；mutation：`StartDelegation` 拿掉權限檢查要變紅。
- [ ] **5. `UpdateMyStore` 接受代行，店主端同步改接**（被擋於：無；可與步驟 2 平行）
  - 修改：`seller.proto`（必填 `request_id`）、`delegation.proto`（D5）、`httpapi/seller/{app,declaration}.go`、`httpapi/server.go`（傳入 `Idempotency`）、`modules/seller` 的 `UpdateProfile`（代行者參數、`media.Uploader`、事件 `StoreProfileUpdated` 與 `StoreProfileUpdateRepeated`）、`internal/app/delegation.go`、`delegation_audit_wiring_test.go`、稽核動作 migration、規格；店主端 `website/lib/seller/repo.ts` 的 `buildUpdateMyStoreRequest` 同一個 commit 帶 `request_id`。
  - 行為：沒有變更也要發事件，否則代行會因缺稽核列變成內部錯誤。`GetMyStore`、`UpdateMyStore` 與重播的回應經同一個代行投影（D3），投影在讀出冪等紀錄之後做。聯絡人三欄在稽核只記欄位名。
  - 消費端：`rg -ln 'updateMyStore|UpdateMyStore|UpdateProfile\(' website backend/internal`；`rg -ln 'STOREFRONT_(LOGO|COVER)' api backend/internal admin packages website`。
  - 不能動：etag 規則、KYC 審核中不能清信箱與地址。
  - 驗收：共同驗收；integration：代行改文字、換 logo、沒有變更、重送、版本衝突、缺能力、停權，各核對稽核列；店主寫入不產生代行稽核；店主重送只寫一次。mutation 各要變紅：不帶代行者、圖片以店主身分確認、回應沒有投影、沒有變更時不發事件。
- [ ] **6. 店面頁共用一套**（被擋於：步驟 2、5；畫面先給 Will 看）
  - 修改：店面 repo 用 `createSellerStorefrontRepo` 加代行 transport；`SellerProfileClient.tsx`、`SellerProfileBranding.tsx` 的代行分支改成能力判斷（店家能力與 `storefront.write` 都要成立；`store.contact`、`store.close`、`account.profile` 是店主專屬）；錯誤處理、按鈕文案、預覽預設都用店主那套；`features/seller-center/profile/actions.ts` 的快取更新接受管理員身分，以 `GetSession` 核對店家後才更新。
  - 刪除：`adm/api/storefront/**`、gateway 四條店面路由、`storefront_unavailable.go`。
  - 消費端與驗收搜尋（為 0）：`rg -n 'STOREFRONT_ROOT|createDelegatedStorefrontRepo|DelegatedStorefrontUnavailable|adm/api/storefront' website backend`。
  - 不能動：店主頁的版面與流程。
  - 驗收：共同驗收；`KNOWN_MODE_READERS` 刪掉店面兩列；e2e：沒有店主登入的代行者存檔後顯示成功、公開頁快取有更新。
- [ ] **7. 貼文與媒體共用一套**（被擋於：步驟 2；與步驟 6 都改 `_forward.ts`，依序做；畫面與流程先給 Will 看）
  - 差異要先定案：店主建立貼文是立刻發布；代行有草稿、排程與不同的圖片規則。開工時先交一張流程對照與畫面，依 ADR 2026-12-11 以店主流程為準；草稿與排程要留就兩邊都有。
  - 刪除：`adm/api/posts/**`、`adm/api/media/upload_sessions/**`、`forwardDelegatedConnect`、`callDelegatedConnect`、`createDelegatedPostRepo`、`mapDelegatedPost`、`delegatedCommands`。
  - 不能動：分段上傳與預覽（原始位元組不經 Connect）。
  - 驗收：共同驗收；`rg -n 'forwardDelegatedConnect|callDelegatedConnect|createDelegatedPostRepo|mapDelegatedPost|delegatedCommands' website --glob '!**/shared-pages-boundary.unit.test.ts'` 為 0；`KNOWN_MODE_READERS`、`KNOWN_IMPORTERS` 清空。
- [ ] **8. 代行出貨**（後端被擋於步驟 2；畫面被擋於 B8 步驟 8 的店主出貨畫面）
  - 後端：能力 `ORDERS_FULFILL`（依賴 `ORDERS_READ`、高風險、不在預設）、稽核動作、CHECK migration、角色權限 `delegation.orders.fulfill`；`ShipOrder` 移到可代行，ordering 的出貨事件帶 `delegatedactor.Actor`。
  - 畫面：沿用店主的出貨畫面，只以能力控制；刪 `fulfilment-exclusion.unit.test.ts`；授權頁可授予新能力。
  - 不能動：訂單狀態規則、出貨期限。
  - 驗收：共同驗收；integration：角色或店家授權缺一都被拒、成功只有一列稽核、重送不重複出貨；店主出貨不產生代行稽核。mutation：拿掉角色檢查、拿掉店家授權檢查，各要變紅。
- [ ] **9. 代行取消與退款**（被擋於：B8 步驟 10、11）
  - 範圍：能力 `ORDERS_REFUND` 同步驟 8 的做法；對象是 B8 新增的賣家取消、同意退貨與退款方法；必填原因；送出前的確認顯示金額。
  - 驗收：同步驟 8；另加 integration：重送不重複退款、超過可退金額被拒（店主方法的規則）。
- [ ] **10. 收尾**：模組完成的定義逐項核對；design-review 看 diff；附件無空格；行為併入規格；CARRYOVER 每個「到 A10」的列改成現況；延後項搬回主清單；主計畫 A10 打勾；刪本計畫與附件。步驟 8 畫面與步驟 9 若仍等 B8，移到 B8 計畫後即可收尾。

需要人做的事：步驟 6、7、8、9 的畫面在實作前給 Will 看；部署前取得網域並做專用網域實測。

## 決定

| 題目 | 結論 | 狀態 |
|---|---|---|
| D1 身分 | 管理員全程用自己的身分，刪憑證與交接碼 | 已決（Will 2026-12-22，ADR） |
| D2 可代行的動作 | 日常營運都可；出貨、退款各自獨立授權；收款帳戶、身分驗證、帳號安全、關店不可 | 已決（Will 2026-12-22，ADR） |
| D3 店面聯絡人三欄（姓名、手機、客服信箱） | 不回傳也不能改，畫面標示由店主維護。重新評估：客服常需要代改 | 已決（Will 2026-12-22） |
| D4 代行資格 | 併入角色，刪資格表。目前只有 OWNER 角色，所有 OWNER 都能代行 | 已決（Will 2026-12-22），ADR D6 |
| D5 改店面的稽核 | 一次更新一筆 `STOREFRONT_UPDATE`，列出變更欄位。重新評估：要單獨篩選「換 logo」 | 已決（Will 2026-12-22） |
| D6 結束對話框 | 工作時長加各類成功操作的筆數，刪「稽核狀態」與「未執行任何出貨或財務操作」 | 已決（Will 2026-12-22） |

## 進度

| 步驟 | 狀態 | 已跑的驗收 | 未跑的驗收與原因 | commit |
|---|---|---|---|---|
| 1 代行訂單改接、刪兩段式稽核 | 未開始 | | | |
| 2 管理員身分取代代行憑證 | 未開始 | | | |
| 3 session ID 改 UUIDv7 | 未開始 | | | |
| 4 資格併入角色 | 未開始 | | | |
| 5 UpdateMyStore 接受代行 | 未開始 | | | |
| 6 店面頁共用 | 未開始 | | | |
| 7 貼文與媒體共用 | 未開始 | | | |
| 8 代行出貨 | 未開始 | | | |
| 9 代行取消與退款 | 未開始 | | | |
| 10 收尾 | 未開始 | | | |
