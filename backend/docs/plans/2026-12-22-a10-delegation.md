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
| 操作者就是該次請求登入的管理員 | `httpapi/delegation` 的 `Authorize`、`delegatedactor.Actor`、稽核列 |
| 目標店家只來自工作階段 | `Authorize`、`DelegatedRead`、`DelegatedWrite` |
| 工作階段 ID 不是秘密，單獨持有不能做任何事 | 網址、log、稽核頁都會出現它 |
| 有效能力＝店家目前的授權 ∩ 開始時的能力；步驟 8 起再取角色的交集 | `effectiveCapabilities`、`AuthorizeDelegated`、排程重驗 |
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
  - **專用網域實測**。觸發：取得網域、第一次部署之前。內容：後台與工作區兩個網域放進同一個 Access application，核對 AUD 相同、開啟 Access cookie 的 HttpOnly 並核對 SameSite、上傳與寫入都帶到身分、登入過期能辨識、`*.vercel.app` 直連被單體拒絕、`/.well-known/acme-challenge/*` 與 `/.well-known/vercel/*` 公開。不通過時依 ADR「撤銷條件」。
  - **代行異常通知**（D8）。觸發：第一次部署前接監控時。內容：使用他人的工作階段 ID、短時間多次被拒、退款異常，各一條通知規則；事件來源是步驟 3a 的安全 log 與稽核列。
  - **代行上傳圖片到物件儲存的實測**（步驟 6、7b 沒有實測）。觸發：第一次部署之前。
  - **開通授權的人不能用它開始代行**（D16，含 `ORDERS_REFUND` 的授權）。觸發：第二位管理員加入。
  - 設計文件裡 `social-service` 的殘留字樣（主計畫第 294 行）。觸發：下次修改該文件。

## 請求怎麼走（步驟 3 的設計）

1. 後台按「開始」，`StartDelegation` 回工作階段，瀏覽器開 `{工作區網域}/adm/{session_id}/products`。
2. website 伺服器端從 `Cf-Access-Jwt-Assertion` 取管理員身分，轉成 `Authorization: Bearer`；本機改讀 `ADMIN_DEV_TOKEN`，`NODE_ENV=production` 時不讀。沒有身分回 401，畫面提示重新登入。
3. 瀏覽器以 `X-Page-Session-Id` 帶該分頁網址裡的 session ID；轉接層核對格式後設為 `X-Delegation-Session`，並刪掉瀏覽器自帶的 `Authorization` 與 cookie。
4. 單體的 `Authorize` 要求登入者是管理員，且 `actor_admin_id` 等於登入者。不符與不存在回同一個錯誤。店主帳號帶這個標頭會被拒絕。
5. 轉接層檢查 `Origin` 等於工作區網域，沿用 `X-Requested-With` 檢查（Access 的 cookie 會自動帶出，仍要防 CSRF）。
6. 白名單：只有 `Host` 等於工作區網域才提供 `/adm`，正式環境必填該設定，只有開發環境可缺；公開網域、`*.vercel.app` 與預覽網域都回 404。middleware 不涵蓋 `api/` 與 `adm/api/`，這兩處在 route handler 檢查。
7. 工作區網域除了 `/adm`，只允許不含身分的靜態檔（`/_next`、品牌與佔位圖、`robots.txt` 等 middleware 排除的檔）、`/api/csp-report` 與 `/api/connect` 的 Public service（商品分類等公開資料）；瀏覽器在這個網域一律用相對路徑呼叫。
8. Access 會在請求到 website 之前攔下過期的登入，瀏覽器可能只看到轉址。前端把轉址與不透明回應都當成「請重新登入」。
9. CI 的 e2e 以 production 模式執行：由 Playwright 送假的 `Cf-Access-Jwt-Assertion`，並設定工作區網域，不放寬第 2 點。

## 步驟

共同驗收（每一步）：`gofmt -l`、`make lint-monolith`、`GOWORK=off go vet -tags integration ./...`、integration 編譯檢查、改動套件的單元測試、`python3 scripts/mutation/run.py --validate mutation/*.json`；改 `api/` 另跑 `buf lint`、`make connect`、`pnpm --filter @hawkr/api gen:api`、`make -C backend uitext` 且生成檔無差異；website、admin 或共用套件有改動時跑該專案 CI 的檢查。每步新增 `mutation/a10-<步驟>.json`。integration、mutation、e2e 只由 CI 跑，結果出來前標「待 CI」。搜尋驗收一律排除 `**/node_modules/**`、`**/gen/**`、`backend/pkg/proto/**`、`**/db/migrations/**`、`backend/docs/**`、`website/docs/**`、`docs/**`。

- [x] **1. 代行資格併入角色**（被擋於：無）
  - 刪除：`admin_eligibilities` 表（新 migration）與查詢、`internal/app/delegation_eligibility.go` 與子命令、`SetAdminEligibility`、`AdminEligible`、`AdminEligibilityChange`、`RevokeReasonDelegationDisabled`、`pkg/delegation/revoke_reason.go` 的對應值。
  - 修改：`internal/session/{authority,session}.go`、`internal/authorization/{authorization,service}.go`。治理方法不再查資格，由入口宣告的角色權限把關（`httpapi/adminauth`）。`DenialAdminNotAllowlisted` 保留：找不到管理員與沒有權限仍要它，語意與文字改成「沒有代行權限」。同一個 commit 更新 `monolith-development-guidelines.md`、`backend/docs/modules/delegation.md`、模組的 `AGENTS.md` 與 `CARRYOVER.md`。
  - 消費端與驗收搜尋（為 0）：`rg -n 'AdminEligib|DelegationEligib|AdminDelegation\b|admin_eligibilit|delegation-eligib|DelegationDisabled|delegation_disabled' backend admin website mutation`。
  - 不能動：撤銷角色時同一個 transaction 撤銷工作階段並取消排程；開始代行與撤銷角色以 `ListAdminRolesForShare` 的列鎖串行。
  - 驗收：共同驗收；integration：沒有角色不能開始、撤銷後工作階段與排程都失效。mutation：`StartDelegation` 拿掉權限檢查、排程重驗拿掉權限檢查，各要變紅。
- [x] **2. 刪 gateway 代行訂單、店面路由與兩段式稽核**（被擋於：步驟 1；兩步都改 delegation schema）
  - 理由：訂單頁是舊憑證鏈在 gateway 的最後一個使用者，先移走，步驟 3 才能整套刪除。
  - 範圍：附件標 2 的每一列。店面四條現在固定回 503，一起刪，`adm/api/storefront` 的寫入在步驟 6 前由 website 自己回「暫不可用」。工作階段四條路由還用到的 `delegated_capability.go`、`delegated_routes.go`、`delegation_context.go`、`delegation_client.go`、`pkg/delegation` 與 `DELEGATION_GRPC_*` 留到步驟 3。
  - 訂單頁（D7）：刪 `website/features/delegated-operations/orders/**` 與 `adm/api/orders/**`，選單的「訂單」改成既有的空狀態，步驟 8 接上店主的訂單頁。
  - 稽核：刪 `idempotency_key`、`biz_code`、前後快照、`PENDING`、`pending_audit_count` 與後台「結果未確認」的顯示；結束對話框只拿掉「未確認」那一列，其餘在步驟 3b。不加新的唯一約束：social 的列鎖與 `PENDING` 檢查已保證只發布一次。`account/delegation.proto` 的稽核 message 與 `numeric-allowlist.txt` 的對應行同步刪。`sql_exporter.yml` 的 delegation collector 整組核對，表名與狀態值已失效的改正，沒有使用者的刪除。
  - 消費端與驗收搜尋（為 0，另排除 `**/common/delegation.proto`，它在 B8 步驟 9 刪）：`rg -n 'RecordAuditIntent|ConfirmAuditResult|AUDIT_RESULT_PENDING|[pP]ending_?[aA]udit|\bAuditPending\b' backend api admin website`。
  - 不能動：單體的訂單查詢與收件資料的揭露紀錄；工作階段四條路由。
  - 驗收：共同驗收；gateway 編譯與測試；integration：排程第二次執行不回錯且只有一列稽核。mutation：一個涵蓋 `schedule.go` 上鎖前後兩道 `PENDING` 檢查的連續區塊，拿掉要變紅。
- [x] **3. 管理員身分取代代行憑證**（被擋於：步驟 2；3a–3c 同一次推送，每個 commit 各自可編譯）
  - **3a 新增**：`DelegationAdminService` 加 `GetSession`、`EndSession`，宣告 `delegation.sessions.create`。兩者只認本人的工作階段，別人的與不存在回同一個錯誤；`GetSession` 回目前有效的能力，且不延長閒置。
  - **3b 切換並刪舊的入口**：
    - 單體：查詢條件本身就是 `id` 加 `actor_admin_id`，模組不提供沒有管理員 ID 的版本；標頭改名 `X-Delegation-Session`；`httpapi/rpc/interceptor.go` 改認管理員；刪 `httpapi/session.go` 讓停權店主帶標頭時當訪客的分支。用了別人的 ID 要記安全 log（登入者、session ID、是否屬於他人）。
    - website：照「請求怎麼走」改 `_upstream.ts`、`_forward.ts`、`_csrf.ts`、`middleware.ts`、`next.config.ts`、`lib/config/env.ts`、`lib/connect/transport.ts`、`lib/api/delegated.ts`、`delegated-runtime.ts`、`server/session.ts`、`state/**`、`load-failure.ts`、`lib/analytics/page-view-privacy.ts`、`adm/unavailable`；頁面目錄由 `[storeId]` 改 `[sessionId]`，ID 當不透明字串，只限字元與長度；`OperationEndDialog.tsx` 依 D6。
    - admin：`start.ts`、`OperationPreflightDialog.tsx` 直接開工作區網址；稽核頁依 D8。
    - 稽核摘要（D8）：`SessionSummary` 刪 `fulfillment_action_count`、`finance_action_count`，新增失敗筆數與「動作、成功筆數」清單，由 SQL 依動作代碼分組，讀取類不列入；刪 `fulfillmentAreaTerms`、`financeAreaTerms`、`likePatterns`。`AuditAction` 與 `Capability` 的高風險只留動到錢或貨、查看個資、無法復原的項目（現有的是 `ORDER_PII_REVEAL`、`PRODUCT_DELETE` 與 `PRODUCTS_DELETE`），發布、下架、排程、轉草稿改中風險。`SessionAuditConsole.tsx` 刪警示區塊、「稽核狀態」與表格的「理由」欄，摘要列出各動作筆數，風險筆數保留但不用警示色；`AllAuditLogConsole.tsx` 的「理由」欄保留。後台與結束對話框讀同一份摘要。
    - 兩邊的 `lib/sentry/scrub.ts` 加 `cf-access-jwt-assertion`。
    - 刪除：`CreateDelegationHandoff`、兌換、`adm/enter`、`adm/api/session/**`、`assertDelegatedTarget`、代行 cookie、gateway 工作階段路由與留下的檔案、`internal/legacy/delegationservice`、`pkg/delegation`；代行的機敏上傳（`adm/api/media/secure_uploads/**`、`DelegatedChunkRoute`、`DelegatedPreviewRoute`、`delegatedUploader`，`BeginSecureUpload` 改列不可代行）：只有證件與申訴在用，代行畫面沒有呼叫。
    - 轉接清單：資源 service 只列 service，授權由單體宣告表判斷；`DelegationAdminService` 只轉發 `GetSession`、`EndSession`、`GetSessionSummary`。
  - **3c 刪欄位**：憑證與交接碼欄位、`reason_label`、`case_reference_required`、`OFFSET` 分頁死參數。狀態推導已看 `ended_at`（3a），所以 `finish` 結束時改寫 `expires_at` 的 `Clamp` 不再需要：確認沒有其他讀取端依賴後刪除，讓到期時間保留原值。
  - 消費端與驗收搜尋（為 0；另排除凍結的 CodeMeta 生成檔；所有排除寫在最後，否則會被前面的 `--glob` 蓋過）：`rg -n 'HandoffCode|DelegationHandoff|RedeemHandoff|handoff_code|handoff_expires|handoff/redeem|adm/enter|X-HK-Operation-Session|OperationCredential|credential_hash|assertDelegatedTarget|legacy/delegationservice|hk_delegated_operation|secure_uploads' backend/internal backend/gateway backend/cmd api admin/src website`；`secure_uploads` 的店主路徑列為允許剩餘。
  - 既有 mutation 要改寫或刪除並寫明由誰接手：`b1-3c3`、`b4-6`、`b4-6b2a4ab`、`b4-6b2a4c`、`b4-6b2b`、`b4-6b2f`。
  - 文件：`api-design-guidelines-connect.md`、`social.md`、`catalog.md`、`media.md`、`delegation.md`、模組 `AGENTS.md`、設計書 56。規格寫明代行與後台共用同一個管理員限流額度。
  - 不能動：期限常數、`finish` 的轉移規則（3c 的 `Clamp` 除外）、店主的機敏上傳、代行頁的版面。
  - 驗收：共同驗收；integration：甲的工作階段由乙讀取、使用、結束都被拒，店主帳號帶標頭被拒，沒有登入被拒，已結束的 ID 被拒，撤銷角色後立即被拒，店家收回授權後能力變少，`GetSession` 不延長閒置。website 測試：預覽與公開網域的 `/adm` 是 404、正式環境不讀 `ADMIN_DEV_TOKEN`、瀏覽器自帶的 `Authorization` 被丟掉、轉址或不透明回應顯示重新登入、工作區網域能載入商品分類、該網域的 `/api/auth` 被拒。mutation 各要變紅：拿掉查詢的 `actor_admin_id` 條件、接受店主身分、`GetSession` 會延長、轉接清單放進 `RevokeSession`、網域檢查改成未設定就放行。
  - 停止條件：含管理員身分的回應會進入共用快取。
- [x] **4. session ID 改 UUIDv7**（被擋於：步驟 3；legacy proto 以 `int64` 帶它）
  - 範圍：delegation、`platform/delegatedactor`、`httpapi/delegation`、`httpapi/social/owner.go`、notification（`internal/registry/governance.go`、`internal/intake/subscribers_governance.go`）、social 的 `scheduled_by_ref`。對外已是字串，契約不變。
  - 消費端：`rg -n 'SessionID +\*?int64|sessionID int64|scheduled_by_ref|ScheduledByRef|session_ids?\)::bigint' backend/internal --glob '*.{go,sql}'`。
  - 驗收：共同驗收；integration：已排程的代行貼文到點仍對得到工作階段。
- [x] **5. `UpdateMyStore` 接受代行，店主端同步改接**（被擋於：步驟 3；兩步都改 delegation schema 與代行測試的入口，不平行）
  - 修改：`seller.proto`（必填 `request_id`）、`delegation.proto`（D5）、`httpapi/seller/{app,declaration}.go`、`httpapi/server.go`（傳入 `Idempotency`）、`modules/seller` 的 `UpdateProfile`（代行者參數、`media.Uploader`、事件 `StoreProfileUpdated` 與 `StoreProfileUpdateRepeated`）、`internal/app/delegation.go`、`delegation_audit_wiring_test.go`、稽核動作 migration、規格；店主端 `website/lib/seller/repo.ts` 的 `buildUpdateMyStoreRequest` 同一個 commit 帶 `request_id`。
  - 行為：沒有變更也要發事件，否則代行會因缺稽核列變成內部錯誤。`GetMyStore`、`UpdateMyStore` 與重播的回應經同一個代行投影（D3），投影在讀出冪等紀錄之後做。聯絡人三欄在稽核只記欄位名。
  - 消費端：`rg -ln 'updateMyStore|UpdateMyStore|UpdateProfile\(' website backend/internal`；`rg -ln 'STOREFRONT_(LOGO|COVER)' api backend/internal admin packages website`。
  - 不能動：etag 規則、KYC 審核中不能清信箱與地址。
  - 驗收：共同驗收；integration：代行改文字、換 logo、沒有變更、重送、版本衝突、缺能力、停權，各核對稽核列；店主寫入不產生代行稽核；店主重送只寫一次。mutation 各要變紅：不帶代行者、圖片以店主身分確認、回應沒有投影、沒有變更時不發事件。
- [x] **6. 店面頁共用一套**（被擋於：步驟 5；畫面依 D9）
  - 修改：店面 repo 用 `createSellerStorefrontRepo` 加代行 transport；`SellerProfileClient.tsx`、`SellerProfileBranding.tsx` 的代行分支改成能力判斷（店家能力與 `storefront.write` 都要成立；`store.contact`、`store.close`、`account.profile` 是店主專屬）；錯誤處理、按鈕文案、預覽預設都用店主那套；`features/seller-center/profile/actions.ts` 的快取更新接受管理員身分，以 `GetSession` 核對店家後才更新。
  - 刪除：`adm/api/storefront/**`（gateway 四條店面路由與 `storefront_unavailable.go` 已在步驟 2 刪除）。
  - 消費端與驗收搜尋（為 0）：`rg -n 'STOREFRONT_ROOT|createDelegatedStorefrontRepo|DelegatedStorefrontUnavailable|adm/api/storefront' website backend`。
  - 不能動：店主頁的版面與流程。
  - 驗收：共同驗收；`KNOWN_MODE_READERS` 刪掉店面兩列；e2e：沒有店主登入的代行者存檔後顯示成功、公開頁快取有更新。
- [x] **7a. 貼文後端：建立即排程、代行取消排程與刪除**（被擋於：步驟 6；依 D10）
  - 修改：`CreatePost` 的發布方式三選一（草稿、立即、指定時間）並在同一個 transaction 排程；`CancelPostSchedule`、`DeletePost` 接受代行；能力 `POSTS_DELETE`，稽核動作 `POST_DELETE`、`POST_SCHEDULE_CANCEL`；`ListMyPosts` 依有沒有待發布的排程篩選。
  - 消費端：`rg -ln 'createPost|CreatePost|POSTS_PUBLISH|PRODUCTS_DELETE|PRODUCT_DELETE|OWNER_CANCELED' api backend/internal website admin packages ios --glob '!**/gen/**' --glob '!**/node_modules/**'`。
  - 不能動：到點重驗授權、排程的時間界限、公開要件；店主現有畫面。
  - 驗收：共同驗收；integration：排程條件不符時沒有留下貼文、同一個 `request_id` 重送只有一篇貼文與一個排程、代行取消與刪除各有一列稽核、沒有 `POSTS_DELETE` 被拒。mutation：排程移到 transaction 外、刪除改用 `POSTS_PUBLISH`、代行取消記成店主取消，各要變紅。
- [x] **7b. 貼文與媒體畫面共用一套**（被擋於：步驟 7a；`_forward.ts` 接著步驟 6 改；畫面依 D11）
  - 修改：發文頁兩邊都有立即發布、排程、存草稿與預覽；列表可依全部、已發布、已排程、草稿、已下架篩選，並能編輯、上架、下架、改期、取消排程；刪除依 `posts.delete`。
  - 刪除：`adm/api/posts/**`、`adm/api/media/upload_sessions/**`、`forwardDelegatedConnect`、`callDelegatedConnect`、`createDelegatedPostRepo`、`mapDelegatedPost`、`delegatedCommands`。
  - 不能動：分段上傳與預覽（原始位元組不經 Connect）。
  - 驗收：共同驗收；`rg -n 'forwardDelegatedConnect|callDelegatedConnect|createDelegatedPostRepo|mapDelegatedPost|delegatedCommands' website --glob '!**/shared-pages-boundary.unit.test.ts'` 為 0；`KNOWN_MODE_READERS`、`KNOWN_IMPORTERS` 清空。
- [x] **8a. 代行出貨後端**（被擋於：步驟 4）
  - 修改：能力 `ORDERS_FULFILL`（依賴 `ORDERS_READ`、高風險、不在預設）、稽核動作 `ORDER_SHIP`、CHECK migration、角色權限 `delegation.orders.fulfill`；`ShipOrder` 可代行，店主與代行都必填 `request_id`；ordering 的出貨事件帶 `delegatedactor.Actor`。
  - 角色檢查：能力到角色權限的對照表，由 `effectiveCapabilities`（每次請求）與 `checkAuthority`（開始、排程重驗）共用。目前只有全放行的 OWNER 角色，所以「角色缺一」以注入的權限來源做單元測試；工作階段開始時的角色過濾沒有專屬測試，第二個角色出現時補 integration。
  - 不能動：訂單狀態規則、出貨期限、店主畫面。
  - 驗收：共同驗收；單元測試：角色缺權限被拒；integration：店家授權缺能力被拒、成功只有一列稽核、重送不重複出貨；店主出貨不產生代行稽核。mutation：`mutation/a10-8a.json`，拿掉角色檢查、拿掉店家授權檢查，各要變紅。
- [x] **8b. 代行訂單頁**（被擋於：步驟 8a；畫面依 D12）
  - 修改：`adm/[sessionId]/orders` 與 `orders/[orderNo]` 直接用店主的訂單頁，讀寫都走 `scope.transport`；`orders.fulfill` 從 `OWNER_ONLY_CAPABILITIES` 移到可代行的能力；授權頁可授予 `ORDERS_FULFILL`。揭露的收件資料只放在畫面狀態，不進 query cache、網址與 log。
  - 不能動：店主的行為與版面。
  - 驗收：共同驗收；單元測試涵蓋 D12 每一列；e2e：代行從列表、詳情、顯示收件資料到出貨，以及沒有 `orders.fulfill` 的代行。mutation：代行看到未遮罩資料、代行呼叫 `GetMyOrderEarnings`、代行看到匯出、出貨按鈕不看能力、重送換了 `request_id`，各要變紅。
- [x] **9a. 代行取消訂單**（被擋於：B8 步驟 10）
  - 依據：D14。能力 `ORDERS_REFUND`（依賴 `ORDERS_READ`、高風險、不在預設）、角色權限 `delegation.orders.refund`、稽核動作 `ORDER_CANCEL`；`CancelSellerOrder` 可代行，店主與代行都必填 `request_id`；成功時通知店主；代行的確認視窗依 D14。
  - 不能動：取消的狀態規則與退款金額、店主的畫面、買家通知。
  - 驗收：同步驟 8a；另加 integration：重送只取消一次、只退款一次、只通知店主一次；店主自己取消時不通知店主。
- [x] **9b. 代行主動退款**（被擋於：步驟 9a、B8 步驟 11 進 dev）
  - `RefundSellerOrder` 可代行，稽核動作 `ORDER_REFUND`，其餘同 9a；售後案件的方法全部維持不可代行並有測試守門。
  - 驗收：同 9a；另加 integration：超過可退金額被拒。
- [ ] **9c. 退款授權要有賣家同意的依據**（被擋於：無；在步驟 10 其餘部分之前做）
  - 依據：D16。店家授權含 `ORDERS_REFUND` 時，來源不能是 `PLATFORM_POLICY`，建立與修改授權都要擋；後台授權視窗選平台政策時不能勾選取消與退款，並說明原因。「開通授權的人不能用它開始代行」等有第二位管理員後再加，見「延後」。
  - 不能動：其他能力的授權來源、既有工作階段的規則。
  - 驗收：單元與 integration：平台政策加退款被拒、合約或客服單可以、改來源或加能力都不能繞過；mutation 拿掉檢查時測試失敗。畫面文字先給 Will 看。
- [ ] **10. 收尾**：模組完成的定義逐項核對；design-review 看 diff；附件無空格；行為併入規格，設計書 56 仍描述舊 gateway 版的本文刪除、只留規格沒有的部分；CARRYOVER 每個「到 A10」的列改成現況；延後項搬回主清單；主計畫 A10 打勾；刪本計畫與附件。步驟 8 畫面與步驟 9 若仍等 B8，移到 B8 計畫後即可收尾。

需要人做的事：步驟 6、7、8、9 的畫面在實作前給 Will 看；部署前取得網域並做專用網域實測，並設定 website 的 `WORKSPACE_ORIGIN` 與 admin 的 `NEXT_PUBLIC_WORKSPACE_ORIGIN`（正式環境沒設就拒絕代行）。

## 決定

| 題目 | 結論 | 狀態 |
|---|---|---|
| D1 身分 | 管理員全程用自己的身分，刪憑證與交接碼 | 已決（Will 2026-12-22，ADR） |
| D2 可代行的動作 | 日常營運都可；出貨、退款各自獨立授權；收款帳戶、身分驗證、帳號安全、關店不可 | 已決（Will 2026-12-22，ADR） |
| D3 店面聯絡人三欄（姓名、手機、客服信箱） | 不回傳也不能改，畫面標示由店主維護。商店電話是店家的營業電話，可以看也可以改。重新評估：客服常需要代改 | 已決（Will 2026-12-22；商店電話 2026-12-23） |
| D4 代行資格 | 併入角色，刪資格表。目前只有 OWNER 角色，所有 OWNER 都能代行 | 已決（Will 2026-12-22），ADR D6 |
| D5 改店面的稽核 | 一次更新一筆 `STOREFRONT_UPDATE`，列出變更欄位。重新評估：要單獨篩選「換 logo」 | 已決（Will 2026-12-22） |
| D7 代行訂單頁的過渡 | 先移除，等 B8 步驟 8 的店主訂單頁完成後直接共用；期間 dev 不能代行看訂單。不現在改接：新契約沒有總筆數、依篩選的狀態筆數、物流狀態與付款方式，改完仍會被店主頁取代 | 已決（Will 2026-12-22） |
| D6 結束對話框 | 工作時長加各類成功操作的筆數，刪「稽核狀態」與「未執行任何出貨或財務操作」 | 已決（Will 2026-12-22） |
| D8 後台稽核頁 | 稽核頁只如實列出做了什麼：摘要依動作統計，不顯示違規警示與「稽核狀態」；高風險只標動到錢或貨、查看個資、無法復原的動作；單一工作階段的表格不重複理由；異常改由監控通知 | 已決（Will 2026-12-22），ADR D7 |
| D9 代行店面頁 | 版面與店主的商店設定頁相同。差異：聯絡人三欄的位置放一行「聯絡人姓名、手機與客服電子信箱由店主維護，代行時不顯示。」；不顯示登入資訊與關閉商店。儲存按鈕、版本衝突的處理、預覽預設手機版都與店主相同；店家能力與代行授權都成立才能編輯，否則整頁唯讀並說明是哪個原因；停權的店家不會走到這頁，代行工作階段在停權時就結束（ADR `docs/adr/2026-12-08-delegation-module-consolidated.md`） | 已決（Will 2026-12-23） |
| D10 貼文流程 | 店主與代行同一套：立即發布、排程、草稿、改期、取消排程；建立時可直接排程；刪除貼文另行授權、預設不給 | 已決（Will 2026-12-23），ADR `docs/adr/2026-12-23-post-composer-shared-schedule-on-create.md` |
| D11 發文頁與列表畫面 | 發文頁：「發布方式」單選（立即發布、排程發布、存成草稿），預設立即發布，只有一顆送出按鈕，文字跟著選項變；旁邊是動態預覽；發布與排程要有圖片，草稿不用；代行專用的標籤區塊移除，標籤在內文輸入 `#`。列表：上方篩選全部、已發布、已排程、草稿、已下架並顯示數量；已排程的列有改期（小視窗改時間）、取消排程（變回草稿）；沒有授權的按鈕不顯示 | 已決（Will 2026-12-23） |
| D12 代行訂單頁 | 與店主同一頁，差異：收件人姓名、電話、地址與買家備註先遮罩，按「顯示收件資料」才看得到，每次留稽核；有 `ORDERS_FULFILL` 才有出貨按鈕，表單相同、不另加確認；不顯示匯出、聯絡買家與預計撥入金額；揭露後才能撥打電話。預計撥入金額日後有需要再加唯讀能力 | 已決（Will 2026-12-23） |
| D13 代行工作區的權限標籤 | 名稱一律取共用文案目錄，刪掉工作區寫死的分組名稱；`ORDERS_READ` 的文案改為「查看訂單」；橫條改成「權限 N 項」按鈕，點開依店面、商品、貼文、訂單、檔案分組列出；店家、管理員、剩餘時間與結束按鈕維持常駐 | 已決（Will 2026-12-23） |
| D14 代行退款的範圍 | 只執行店家要求的取消與主動退款，售後案件不可代行；一個能力；必填原因，案件編號取自工作階段；成功即通知店主；確認視窗顯示退款金額並註明以店家名義執行、記錄操作者身分 | 已決（Will 2026-12-23），ADR `docs/adr/2026-12-23-delegated-refunds-execute-the-sellers-request.md` |
| D15 完成前設計審查的處置 | 17 個發現全部修正；確認視窗的代行說明由 scope 提供；稽核 730 天由每日工作清理；刪除全平台授權（`target_store_id` 改 NOT NULL），需要時連同治理畫面一起做；瀏覽器與單體共用標頭名 `X-Delegation-Session` | 已決（Will 2026-12-23），ADR `docs/adr/2026-12-23-shared-pages-acting-notice.md`、`docs/adr/2026-12-23-delegation-audit-retention-job.md` |
| D16 退款授權的依據 | 含 `ORDERS_REFUND` 的授權必須有賣家同意的依據，`PLATFORM_POLICY` 不能授予；有第二位管理員後再加「開通授權的人不能用它開始代行」（延後） | 已決（Will 2026-12-22）；步驟 9a、9b 漏做，2026-12-24 補列 |

## 進度

| 步驟 | 狀態 | 已跑的驗收 | 未跑的驗收與原因 | commit |
|---|---|---|---|---|
| 1 資格併入角色 | 完成 | 本機檢查；`/code-review` 無發現；CI（`6b93c9d8c`）16 個 workflow 有 15 個通過，3 個 mutant 都在拒絕或排程狀態的斷言上變紅；backend monolith 失敗的 13 個測試與前一個 commit `38f2d1833` 完全相同（B8 6a3 接受報價），delegation 相關套件全過 | 無 | `1ceade4d9` |
| 2 刪 gateway 代行訂單與兩段式稽核 | 完成 | 本機檢查；`/code-review` 4 個發現都已修；`atlas-diff` 重放全部 migration 無差異；CI（`341bbd096`）21 個 workflow 有 20 個通過，mutant 在第二次執行回錯的斷言上變紅；backend Java tests 失敗是既有的：integration 測試 95 個低於下限 100 | 無 | `45509013f` |
| 3 管理員身分取代代行憑證 | 完成 | 本機檢查；`/code-review`：3a 發現 2、3b 發現 5（第 2 輪再 1）、3c 發現 1，都已修；CI（`34812347e` 與修正 `eda38038c`）全部通過，mutant 在權限與轉接的斷言上變紅；migration、整合測試、website e2e 通過 | Cloudflare Access 與 Vercel 的實際登入：沒有網域，第一次部署前實測 | `f12640baf`、`6adda49ff`、`34812347e`、`eda38038c` |
| 4 session ID 改 UUIDv7 | 完成 | 本機檢查；`/code-review` 發現 1（已存的通知參數帶數字 ID），已修；CI（`4fad16efc`）12 個 workflow 全部通過，含整合測試、mutation、website e2e | 無 | `88b3127dd` |
| 5 UpdateMyStore 接受代行 | 完成 | 本機檢查；`/code-review` 發現 2（後台稽核把只記欄位名的變更顯示成空值、代行店面頁把不回傳的聯絡人欄位畫成空白），都已修；CI（`fa9f5642e`）16 個 workflow 全部通過，含整合測試、mutation、website e2e | 無 | `fa9f5642e` |
| 6 店面頁共用 | 完成 | 本機檢查；`/code-review` 發現 4（3 個測試沒跟上改動；店主更新公開頁快取時相信瀏覽器給的店家 ID，既有問題），都已修；CI（`3188693ff`）10 個 workflow 有 9 個通過，含整合測試、website e2e；mutation 只有一個舊清單的 mutant 編譯不過（步驟 5 移動了它比對的位置），其餘都變紅，清單已修 | 代行上傳圖片到物件儲存：沒有實測 | `3188693ff` |
| 7a 貼文後端 | 完成 | 本機檢查；`/code-review` 發現 1（測試用了過期的貼文版本），已修；CI：`3a56a31a5` 的 mutation、website e2e 等通過，整合測試一個失敗（測試環境漏接排程的稽核訂閱），`ca44fc60a` 修正後 backend monolith 通過 | iOS 的 build 與測試：該次 CI 被後續 commit 取消 | `3a56a31a5`、`ca44fc60a` |
| 7b 貼文與媒體畫面共用 | 完成 | `/code-review` 發現 2（代行刪除沒帶版本；過期的上傳一直重送），另自查 1（列表只載入前 50 篇），都已修；CI：`8e9778fe1` 的整合測試與 iOS 通過，website e2e 2 個與 mutation 1 個失敗都在測試，`8ea9e780e` 修正後通過 | 代行上傳圖片到物件儲存：沒有實測 | `5bd3d0143`、`8ea9e780e` |
| 8a 代行出貨後端 | 完成 | 本機檢查；`/code-review` 沒有重要發現；CI（`8e9778fe1`）：整合測試、`a10-8a` 的 mutation、iOS 通過 | 工作階段開始時的角色過濾沒有專屬測試 | `8e9778fe1` |
| 8b 代行訂單頁 | 完成 | 本機檢查；`/code-review` 發現 2（e2e 的按鈕名稱比對太寬；代行的搜尋提示寫了查不到的收件人），都已修；CI（`215ab27a2`）9 個 workflow 全部通過，含 website e2e 與 mutation | | `215ab27a2` |
| 9a 代行取消訂單 | 完成 | 本機檢查全過；審查 3 個發現都已修；`01fc24cfd` 的 CI 16 個 workflow 全過（含 integration、mutation、e2e、iOS） | | |
| 9b 代行主動退款 | 完成 | 後端 `c2de84baf`、畫面 `249e57262` 的 CI 除 iOS 外全過（含 integration、mutation、e2e）；審查 1 個發現已修 | iOS 因沒有 macOS 機器未執行，看之後版本的結果 | |
| 9c 退款授權的依據 | 程式完成待驗收 | 本機檢查；`/code-review`：後端 0 個發現，畫面 1 個（已存的平台政策授權無法取消退款），已修；畫面文字與「改選平台政策時自動取消退款」Will 2026-12-24 確認 | integration、mutation 待 CI | |
| 10 收尾 | 進行中 | design-review 17 個發現已處理（D15），主要修正 `d03b5fc1c` 已推 dev、待 CI；審查 7 個小問題已修 6 個、1 個只影響顯示不改 | 規格併入、設計書 56 舊本文、CARRYOVER、延後項搬回、主計畫打勾、刪計畫與附件、清 worktree 尚未做 | |
