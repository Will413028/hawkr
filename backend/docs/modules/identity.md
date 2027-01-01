# identity 模組行為規格

本文是單體 `identity` 模組行為的唯一來源。誰在使用系統：登入的帳號（每個帳號都是買家，賣家是另外申請的角色）與管理員、帳號的角色與狀態。顧客以 Google、LINE 聯合登入，OAuth 與 session 由本模組自己做，後台由 Cloudflare Access 保護；決策見 ADR `docs/adr/2026-12-06-identity-self-hosted-federated-login-consolidated.md` 與 `docs/adr/2026-09-27-identity-opaque-sessions.md`。代行的授權、工作階段、稽核與編排由 delegation 擁有。

## 1. 認證

- 顧客的登入、session 與帳號連結由本模組處理（登入方式見 §7）；後台的登入與白名單由 Cloudflare Access 處理。憑證是 opaque session token：web 是 httpOnly 的 `__Host-hk_session` cookie，App 是 `Authorization: Bearer`，其他位置不收，兩者都有時以 Bearer 為準。
- 模組依 token 的 issuer 選 verifier：後台 Access JWT（或本機 dev admin token，以 `iss` 精確比對）只會認證成管理員；其餘 token 一律當顧客的 opaque session，只認證成帳號。Access 驗 team domain 的 JWKS、application AUD tag、`iss`、`exp`、`nbf`。
- 管理員在首次認證時建立；顧客的帳號在第一次登入時建立（§2）。cookie、`Authorization` header 與 CSRF 在 `internal/httpapi`，不在本模組。
- 停權、刪除與角色以本模組的資料為準，每個請求都讀（session 列被刪除，下一個請求就失效）。停權的帳號照樣認證成功，結果帶停權時間（`Authenticated.SuspendedAt`），能做什麼由入口依動作的性質決定（`internal/httpapi` 的 `customerProcedures`，A7-D18）；已刪除的帳號回 Unauthenticated。

### App 原生登入與 session 管理

- App 以原生 SDK 取得 ID token：`IssueAppLoginNonce` 發單次、5 分鐘的 nonce，`ExchangeIdToken` 驗 ID token 後登入並發 App 種類的 session（閒置 14 天、絕對 90 天）。ID token 的 `nonce` 必須等於請求的 nonce，驗證通過才消耗它（無效的 token 不作廢別人的 nonce）；Google：`iss` 為 `https://accounts.google.com` 或 `accounts.google.com`、`aud` 為 web client ID（`GOOGLE_WEB_CLIENT_ID`）、`azp` 在 `GOOGLE_APP_CLIENT_IDS`；LINE：ES256、以 `https://api.line.me/oauth2/v2.1/certs` 驗、`aud` 為 channel ID。ADR D2 的「SDK 帶不了 nonce 時改短效 token 加單次使用紀錄」尚未採用（步驟 6 實測後定）。
- `SignOut` 刪目前的 session（web 另清 cookie）；`LinkIdentity`（App 帶 ID token 與 nonce，web 走 `GET /api/auth/{provider}/start?link=1`）連結 provider 身分，身分已屬於別的帳號（含墓碑）回 `ALREADY_EXISTS` 與 `IDENTITY_ALREADY_LINKED`；`ListSessions` 列有效的 session 並標出目前這個；`ListLinkedIdentities` 列呼叫者帳號已連結的登入身分（只有 provider 與連結時間，不回 subject 與 email；同一 provider 可能有多筆，不分頁）；`RevokeSession` 要求目前的 session 在 `ReauthWindow`（15 分鐘）內以 provider 驗證過，否則回 `FAILED_PRECONDITION` 與 `REAUTHENTICATION_REQUIRED`，重新驗證就是再走一次登入（登入換發新 session，`auth_time` 是登入時間）。五者停權的帳號都能呼叫（自助／讀取，A7-D18）。
- web 的連結：start 把已登入的帳號寫進暫存列，callback 要通過登入前 cookie、`state`，而且現在登入的帳號等於發起的帳號才連結，不換發 session；失敗回返回網址並附 `link_error`。

## 2. 帳號建立

- 同一個 (provider, subject) 並發的第一次登入只建一個帳號：`account_identities` 的主鍵 `(provider, subject)` 加同一個 transaction。沒有 email（LINE 使用者可以拒給）也照樣建帳。登入遇到已刪除帳號留下的墓碑身分時被拒絕，不再建帳號。
- 建帳不授予任何業務角色。建帳的 transaction 內發布 `AccountCreated`，buyer 模組訂閱並在同一個 transaction 內建立買家（ADR `docs/adr/2026-09-30-account-created-provisions-buyer.md`）。
- `accounts.email` 是 provider 回報的已驗證 email，每次登入更新，作通知的寄件地址，也給後台顯示（遮罩）與以完整 email 搜尋；不是識別、不唯一，沒有已驗證 email 時保持原值。
- `accounts.preferred_locale`（`TEXT NOT NULL DEFAULT 'zh-TW'`，CHECK 在支援清單 zh-TW、en 內；多語系 ADR D1）是帳號最後一次生效的 UI 語系，伺服器非同步產生的文字（推播、email）依它組字。模組 `PreferredLocale` 讀；`SetPreferredLocale` 只在與目前的值不同時寫（已刪除或不存在的帳號不動），由 notification 的 `RegisterDeviceToken` 在同一個 transaction 呼叫；App 登入（`LoginInput.Locale`，空字串不動）也更新。守門：`TestPreferredLocaleDefaultsAndUpdatesOnlyWhenItDiffers`、`TestPreferredLocaleRejectsUnsupportedAndMissingAccounts`、`TestPreferredLocaleIsNotUpdatedOnATombstone`、`TestLoginRecordsTheRequestLocale`、`TestCodeValueChecksMatchTheGoTypes`。
- `accounts.self_entered_email` 是帳號自己填的聯絡信箱（D23 2026-11-03 修訂；賣家送審要有聯絡信箱）：未驗證，不是寄件地址（通知只寄已驗證的 `email`，通知 ADR 決策 8），不寫進 `account_identities`，不是自動連結的依據。`SetContactEmail`（模組 `SetSelfEnteredEmail`）只在帳號沒有可用的已驗證 email 時可設，有的話 `FAILED_PRECONDITION`；已驗證的 `email` 沒有格式 CHECK，不通過 `emailaddr.Normalize` 的視為沒有（讀取、設定、送審、核准都是這一條規則，回正規化後的值）；格式同 `emailaddr.Normalize`（去空白、小寫、至多 254 字）。`GetContactEmail`（模組 `ContactEmail`）回聯絡信箱與來源：可用的已驗證 `email` 優先，沒有才用自填的，都沒有時不帶；兩者停權的帳號都能讀，設定是寫入（停權時 `ACCOUNT_SUSPENDED`）。刪帳清為 NULL（`accounts_deleted_check`）。守門：`TestContactEmailPrefersTheVerifiedEmail`、`TestSetSelfEnteredEmail`、`TestDeletionClearsTheSelfEnteredEmail`、`TestSelfEnteredEmailIsNotAnAutoLinkAnchor`、`TestInvalidVerifiedEmailIsTreatedAsAbsent`、單元 `TestContactEmailRule`。

## 3. 帳號角色

- 角色只有 `SELLER`，帳號另外申請，由 seller 授予與移除；移除角色不刪帳號。買家不是角色：帳號活著就是買家。
- 不是角色的值（例如 `BUYER`）授予或移除都回 InvalidInput；DB CHECK `account_roles_role_check` 只允許 `SELLER`。
- `account_roles` 只記 `(account_id, role, granted_at)`，沒有來源欄位：授予與移除都由 seller 在開店與關店的同一個 transaction 內呼叫，不會亂序。授予已有的角色不變；移除沒有的角色成功、不做任何事。
- 授予、移除角色與刪帳號都先鎖住帳號列。

## 4. 停權、刪除與生命週期

- 停權以措施為單位：`identity.account_suspensions` 每筆措施一列（主鍵是措施 ID），不另存彙總欄。是否停權一律是「未解除且 `ends_at` 晚於呼叫方給的時間（或沒有 `ends_at`）」，不比資料庫的 `now()`，到期不靠任何工作。session 只在原本沒有生效中停權的帳號被停權時刪除（刪帳也刪）。
- 停權列只有措施 ID、帳號、停權時間、`ends_at`、`released_at`，不存理由與類別（在 moderation 的措施與認定）。同一措施重送不寫第二列、不發事件（`TestSuspendingTheSameMeasureAgainKeepsOneRecord`）；寫入失敗整筆回滾（`TestFailedRecordWriteLeavesTheAccountNotSuspended`）。
- `RescheduleSuspension` 改同一列的 `ends_at`；`UnsuspendAccount(accountID, measureID, at)` 只解除那一筆，已解除時無事發生。其他仍生效的停權照常。`CurrentSuspension(accountID)` 回傳最早仍生效的一筆。守門：`TestEverySuspensionHoldsUntilItIsLiftedOrExpires`、`TestSuspensionEndsByItselfOnTheNextRequestWithoutAnyJob`、`TestReschedulingMovesTheEndOfTheSameSuspension`。
- 事件只剩 `AccountSuspended{AccountID, SuspensionID, SuspendedAt}`，原本沒停權的帳號被停權時在同一個 transaction 發出，只給推播 token 清除；通知由 moderation 的買家措施事件負責。守門：`TestSuspendAndUnsuspendRunInTheCallersTransaction`。
- 停權、解除入口只允許 `moderation` 呼叫（`internal/arch` 的 `TestSuspensionEntriesAreOnlyCalledByModeration` 掃非測試程式）：「擁有商店的帳號不能停權」在那裡檢查，identity 是葉節點、不查店家。刪帳號時全部未解除的紀錄一併解除。
- 受限登入（ADR `2026-10-29-account-suspension-and-moderation.md`）：認證不因停權回錯誤。入口 `withSession` 依 `customerProcedures` 的動作性質（讀取、寫入、自助）處理：公開與受邀供應商的 service 以訪客執行，讀取與自助放行，寫入回 `PermissionDenied` 與 `ACCOUNT_SUSPENDED`，檔案路由等非 RPC 路徑依 HTTP method；`GetSession` 回 `suspension.suspended_at`，加上 moderation 該措施的理由類別與處分理由（讀不到時只回時間並記錯誤）。買家受限時另回 `restriction`（`restricted_at`、類別、理由；多筆取最早的一筆），措施讀不到時只回時間，限制紀錄讀不到時不帶並記錯誤（`TestGetSessionCarriesTheRestrictionCategoryAndReason`、`TestGetSessionOmitsTheRestrictionWhenThereIsNoneOrItCannotBeRead`、`TestCurrentRestrictionNamesTheOldestOneInForceForTheAccount`）。守門：`TestSuspendedAccountIsAuthorizedByTheNatureOfTheAction`、`TestSuspendedAccountStillAuthenticatesAndCarriesTheSuspensionTime`、`TestSuspendedAccountHasRestrictedAccess`。
- 刪帳號只做停用：同一個 transaction 解除停權紀錄、刪角色與 session、設 `deleted_at`、排 `identity.release_erasure` job、發 `AccountDeleted`。`email`、`self_entered_email` 與登入身分的 email 留著；已刪除的帳號對外不回 email、不參與自動連結與後台搜尋，以同一個登入身分登入回 `Unauthenticated`、不會再建帳號。
- 放行清除（`ReleaseErasure`，job 與定期 `identity.release_erasure_sweep` 共用）：自己的 transaction 鎖帳號列，再讀該帳號的保留（`preservation` 模組，`ACCOUNT`）。有任一有效保留就不動；沒有才寫 `erasable_at`、清 `email`、`self_entered_email` 與登入身分的 email、發 `AccountErasable`（帳號 ID、時間）。`account_identities` 的列留作墓碑（保留 provider 與 subject）；`accounts_erasable_check` 保證放行後帳號列沒有 email。登記保留的一方持有同一把帳號列鎖，兩者不會同時成立。重跑不重複發事件。定期 job 以帳號 ID 游標掃已刪除且 `erasable_at` 為空的帳號，一個失敗不擋其他。守門：`TestReleaseClearsIdentityDataAndPublishesOnce`、`TestHeldAccountIsReleasedOnlyAfterEveryHoldEnds`、`TestReleaseAndHoldRegistrationSerializeOnTheAccountRow`、`TestSweepContinuesPastAFailingAccount`、`TestDeletedAccountWithHoldDoesNotBlockNewRegistration`。
- 帳號的生命週期是 ACTIVE → PENDING_DELETION → DELETED（`Account.Lifecycle`；欄位 `deletion_pending_at`、`deleted_at`）。
  - `BeginDeletion` 只由 offboarding 在受理會等待未結訂單的申請時呼叫。
  - 等待刪除時仍可登入，但 `GrantRole` 回 FailedPrecondition。
  - `DeleteAccount` 清掉等待的狀態；`accounts_deletion_pending_check` 保證已刪除的帳號沒有等待狀態。
  - 狀態在 identity，流程在 offboarding（ADR `docs/adr/2026-12-24-offboarding-process-manager-consolidated.md` 的修訂）。
- 跨模組的刪帳流程（offboarding 刪帳並關閉買家）在自己的 transaction 內以 `LockAccount` 取同一把帳號列鎖，再讀角色或呼叫參與者。`LockAccount`／`ShareLockAccount` 對已刪除的帳號也鎖到列，是否已刪除由回傳值表示。`DeleteAccount` 只由 offboarding 呼叫，其他入口不得直接刪帳號。
- Google 或 LINE 停擺時新登入失敗；已登入的使用者不受影響，session 只靠我方資料庫。

## 5. 管理員與管理員角色

- 後台只根據驗證通過的 Access JWT（或本機 dev admin token）建立管理員，以 `sub` 對應（`admins.access_subject` UNIQUE）；Access 的 email 白名單是開通的唯一來源，`email` 只供顯示。
- 誰是管理員由 Access 決定，角色由 `admin_roles` 決定。角色目前只有 OWNER，擁有 `platform/adminperm` 目錄裡的全部權限（由程式計算，不逐條列）；零角色等於沒有任何權限。
- 每個請求認證管理員時一併讀角色（`Principal.AdminRoles`，與帳號的 `Roles` 分開），不快取。
- 授予與撤銷只有 CLI `hawkr admin-role grant|revoke`（`GrantAdminRole`、`RevokeAdminRole`）。`-admin` 收管理員 ID（36 字元、非零值的 UUID）或 email；`admin-audit -admin` 只收同一種 ID。方法與 `/api/files/admin/…` 路由的權限檢查在 `internal/httpapi/adminauth`，本模組只提供角色。
- 授予、撤銷角色與寫入 `admin_role_events` 在同一個 transaction。授予的對象必須是已存在的管理員（Access 白名單的人登入一次之後），不預建。重複授予或撤銷沒有的角色回錯誤、不寫事件。
- 事件只追加（queries 只有 INSERT 與 SELECT）：記 action（GRANT、REVOKE）、必填理由（規則同 `platform/auditreason`）、source（目前只有 `CLI`）、`db_user`（`session_user`）與 `os_user`（取不到時 NULL）；後兩者未經驗證、只供參考，沒有自填操作者的參數。
- 撤銷在同一個 transaction 內發出 `AdminRoleRevoked`；delegation 訂閱，剩下的角色不再允許開始代行時撤銷該管理員進行中的代行，訂閱者失敗時撤銷回滾。授予不發此事件。
- 撤掉最後一個 OWNER 是允許的；`AdminRoleChange.HolderRemains` 讓 CLI 警告。
- `AdminAllows` 給 delegation 在自己的 transaction 內檢查權限：以 `FOR SHARE` 讀角色列，與撤銷的 DELETE 互相等待；不在 transaction 內呼叫回錯誤。
- 後台按鈕登出的 Connect handler 直接呼叫 delegation 撤銷進行中的代行；Access 在其他地方登出或 session 到期不會觸發這個呼叫。
- 後台 `GetSession` 另回 `available_currency_codes`：平台幣別表的收件幣別（`internal/platform/money` 的 accepted 表，不含只供記帳的幣別）。它是平台參考資料，任何已登入的管理員都讀得到，不綁任何權限；後台建立平台券與合輯的表單用它決定幣別，只有一個時顯示唯讀標籤，多於一個時改成下拉選單，送出的金額帶所選（或既有合輯已存）的幣別，不使用 client 端預設值。
- 管理員沒有停用的功能（後台沒有管理員管理的畫面）。停用單體內的權限是撤銷他的角色（`admin-role revoke`，同時撤銷進行中的代行）；離職處置另須從 Access 白名單移除、在 Zero Trust 撤銷該使用者的 Access sessions。`admins` 的列保留，供代行的歷史 ID 與角色事件參照。
- 角色只有 OWNER，授予只有 CLI、沒有經過驗證的操作者。

## 6. 視角

- Connect 沒有視角（ADR `docs/adr/2026-10-07-connect-without-perspective.md`）；「正在看哪個工作區」是 client 的 UI 狀態，本模組不認識視角。
- 帳號只有角色：存活的帳號一定有買家身分，`SELLER` 角色由 seller 模組隨店家開關授予與移除。

### 6.1 後台的帳號讀取、搜尋與揭露

- `IdentityAdminService.ListAdmins` 列出全部管理員（含沒有角色的，歷史紀錄的操作者要選得到），依建立時間新到舊、同時間依 ID；每筆只有 ID 與 email（不遮罩）。`page_size` 0 用預設值 20，上限 100，負數回 `invalid_argument`。權限與代行稽核紀錄的讀取相同（`delegation.audit_logs.list`，兩支共用同一個權限），只讀、不寫後台紀錄（`TestListAdminsRequiresTheAuditLogReadPermission`、`TestListAdminsPagesWithAnOpaqueToken`、`TestListAdminsPagesNewestFirst`）。
- `IdentityAdminService.BatchGetAdmins(ids)`（AIP-231）：後台以管理員 ID 顯示 email（ADR `docs/adr/2027-01-02-references-shown-by-name.md`）。`ids` 1 到 100 個、每個是非零的 UUID；依請求順序、重複的 id 只回一次、查不到的略過；email 不遮罩。權限 `identity.admins.batch_get`，所有管理員角色都有，與代行稽核紀錄的讀取分開；只讀、不寫後台紀錄（`TestBatchGetAdminsRejectsBadIDLists`、`TestBatchGetAdminsKeepsRequestOrderOnceAndSkipsUnknown`、`TestReferenceLookupsRequireTheirOwnPermission`）。
- `IdentityAdminService.BatchGetAccountReferences(account_ids, buyer_ids)`：後台顯示帳號與買家。兩個清單合計 1 到 100 個、每個是非零的 UUID。每個帳號只回一筆，順序是先 `account_ids` 再 `buyer_ids` 各自的請求順序；查不到的略過。`buyer_id` 是帳號的買家（含已關閉，client 用它對回請求；沒有買家身分是空字串），`display_name` 是買家顯示名稱（個資已清除是空字串），`masked_email` 依下一條的遮罩規則；帳號已刪除時 `deleted` 為 true，`display_name` 與 `masked_email` 都是空字串。查詢次數固定，不逐筆查。權限 `identity.account_references.batch_get`，所有管理員角色都有；只讀、不寫後台紀錄（`TestBatchGetAccountReferencesRejectsBadIDLists`、`TestBatchGetAccountReferencesOrdersDeduplicatesAndMasks`、`TestBatchGetAccountReferencesHidesADeletedAccount`、`TestBatchReferencesReadLiveAndDeletedAccounts`）。
- `IdentityAdminService.ListAccounts` 與 `GetAccount` 的 `email` 在伺服器遮罩（`platform/redact.Email`）：保留本地端第一個字元與完整網域，其餘固定三個星號（`w***@example.com`）；本地端只有一個字元時全遮；沒有 email 是空字串。管理員自己的 email（`GetSession`）不遮。
- `ListAccounts` 與 `GetAccount` 回的 `Account.buyer_id` 是帳號目前的買家（狀態不是 CLOSED；刪除中仍算）；沒有建立買家身分或買家已關閉是空字串。清單對整頁一次查詢（`TestListAccountsFillsTheCurrentBuyerAndFiltersByBuyerID`、`TestAccountCreatedCreatesTheOnlyBuyer`）。
- `GetAccount` 另回 `buyer_restricted`（此刻是否受限）、`creatable_measure_kinds`（現在可對這位買家建立的處分種類，httpapi 向 moderation 問，規則見 `moderation.md` §10.1；`buyer_id` 空時是空清單）（`TestGetAccountReportsTheBuyerTheRestrictionAndTheCreatableKinds`、`TestGetAccountOffersTheMeasureKindsThatCreateMeasureAccepts`）。
- `ListAccounts.query` 只比對帳號 ID（去掉前後空白後的 36 字元 UUID，完全相符）；其他文字回空清單。`email` 欄位是完整 email 相符（不分大小寫，比對前去掉前後空白），不做部分比對；email 不唯一，可能符合多個帳號。兩者空字串都不篩選。
- `ListAccounts.buyer_id` 只列出擁有這個買家 ID 的帳號，已關閉的買家也查得到。買家只在刪除帳號時關閉，所以帶這個欄位時包含已刪除的帳號（其他查法一律不列）；該帳號的 `Account.buyer_id` 依上面的規則是空字串。查不到回空清單；格式不是 ID、或與 `email` 同時帶回 `invalid_argument`；與 `role`、`query` 同時帶要全部符合。權限與 `ListAccounts` 相同（`TestListAccountsOfABuyerOwnerIncludesADeletedAccount`）。
- `RevealAccountEmail(account_id, reason, case_reference)` 回原值（沒有 email 是空字串），權限 `identity.account_emails.reveal`。不存在與已刪除的帳號回 `not_found`。後台的買家列表（逐列）與商家詳情頁都可以揭露；只有買家身分的帳號沒有詳情頁。讀取與後台紀錄在同一個 transaction（對象 `account`、帳號 ID；`detail` 只有理由代碼與案件編號），寫不進紀錄就不回原值。
- 理由（`ContactRevealReason`，與店家聯絡資料共用；`UNSPECIFIED` 與不認得的值回 `invalid_argument`）：
  - `USER_SUPPORT`（客服聯繫）：使用者來詢問或回報問題，要聯絡他或確認是不是本人。
  - `REVIEW_FOLLOW_UP`（審核與治理聯繫）：商家認證審核、檢舉處理、措施與申覆需要聯絡對方。
  - `BUYER_COMPLAINT`（買家客訴）：處理買家對店家的客訴。
  - `LEGAL_REQUEST`（法律要求）：主管機關、法院或其他依法的要求。
  - `RISK_INVESTIGATION`（風險調查）：調查詐欺、濫用或安全事件。
- 案件編號選填，規則與訂單收件資料的揭露相同（4 到 200 字、至少一個數字、沒有首尾空白與控制字元）。

## 7. 登入方式與 provider 設定

- 只提供 Google 與 LINE；不提供 Sign in with Apple（Will 2026-10-30，ADR 自建登入）。Apple Pay 是付款，與登入無關。
- web：單體提供 `GET /api/auth/{google,line}/start` 與 `/api/auth/{google,line}/callback`（純 HTTP，每家獨立路徑防 mix-up，經 website 的同源反代到達）。start 寫一列暫存的登入流程（`state`、PKCE verifier、`nonce`、預期 provider、返回網址，10 分鐘、單次使用）並設短效的 `__Host-hk_login` cookie；callback 比對該 cookie、暫存列與 `state`，Google 的授權回應缺 `iss` 一律拒絕，換 code 後驗 ID token（Google 以 JWKS；LINE 的 web ID token 以 channel secret 驗 HS256），成功時換發新 session 並設 `__Host-hk_session`（httpOnly、Secure、`SameSite=Lax`，Max-Age 等於絕對逾時 90 天），失敗回登入頁並附固定的錯誤代碼。返回網址只收 `/` 開頭且不是 `//` 的站內路徑。
- App：原生 SDK 取得 ID token 後走 §1 的 `IssueAppLoginNonce`／`ExchangeIdToken`。
- 設定（環境變數名稱；值不進版控）：`GOOGLE_WEB_CLIENT_ID` 與 `GOOGLE_WEB_CLIENT_SECRET`（Google 的 web OAuth client）、`LINE_CHANNEL_ID` 與 `LINE_CHANNEL_SECRET`（LINE Login channel）各自整組選填，只設一個是設定錯誤，沒設定的 provider 其 start 回 404；redirect URI 是 `PUBLIC_WEB_ORIGIN` 加 `/api/auth/{google,line}/callback`，要登記在各家的 console。`GOOGLE_APP_CLIENT_IDS` 是 App 原生登入的 Google ID token 的 `azp` 允許清單，空的時候 Google 的 App 登入不啟用。後台：`CF_ACCESS_TEAM_DOMAIN`、`CF_ACCESS_ADMIN_AUD`。
- 本機可以不設這些：顧客用 §8 的 dev session，後台用 dev admin token。要用真的 Google／LINE 登入驗收時，在啟動 `make serve` 的 shell 匯出上面的變數（Makefile 不讀檔），並在各家 console 登記 `http://localhost:3000/api/auth/{google,line}/callback`（`PUBLIC_WEB_ORIGIN` 的本機預設是 `http://localhost:3000`）。

## 8. 本機開發與測試登入（DevAuth）

- 顧客：dev 使用者以帳號 ID 識別，不建假的登入身分。`make dev-token args='-account <帳號 ID>'` 為既有的帳號在資料庫建一個 App 種類的 session 並印出 token（以 `Authorization: Bearer` 帶；帳號不存在是錯誤，不會默默建立）；不帶 `-account` 時建立一個沒有登入身分的新帳號（ID 印到 stderr）。
- 後台：`make dev-token args='-admin -user dev_ops'` 以本機的 RSA 金鑰簽 24 小時的 Access 形狀 JWT（使用者是 `dev_` 開頭的 ID），第一個請求時建立管理員。`-account` 與 `-admin` 不能並用。
- dev 環境只由 `HAWKR_DEV=1` 決定；不設定是關閉，其他值啟動失敗。`make` 的本機目標預設帶 `HAWKR_DEV=1`。
- 開 dev：可執行 `dev-token`、`dev-seed`，可選 fake 金流與通知替身；設了 `DEV_AUTH_KEY_FILE`（`make dev-key` 產生）才接受後台的 dev token 與簽發 `dev-token -admin`。不能與 Cloudflare Access 設定同時使用，同時設定時啟動失敗。
- 沒開 dev：設了 `DEV_AUTH_KEY_FILE` 啟動失敗；`serve` 必填 `CF_ACCESS_TEAM_DOMAIN`、`CF_ACCESS_ADMIN_AUD`、`ORIGIN_AUTH_SECRET`。`worker`、`migrate` 與營運子命令不要求這三項。

## 9. 資料

schema `identity`（`db/schema.sql`）：

- `accounts`：登入的 principal。主鍵目前是 IDENTITY（過渡期，對外可列舉）；`email` 是寄件地址，不是識別；`self_entered_email` 是自填、未驗證的聯絡信箱。
- `account_roles`：`(account_id, role)`，role 只允許 `SELLER`。
- `admins`：管理員，與帳號是不同的 principal，主鍵是應用端產生的 UUIDv7；`access_subject` 是 Access JWT 的 `sub`（UNIQUE），`email` 是首次登入時的顯示快照。
- `admin_roles`：`(admin_id, role)`，role 的 CHECK 只允許 `OWNER`。
- `admin_role_events`：角色授予與撤銷的歷史，只追加；`admin_role_events_*_check` 限定 role、action、reason（1 到 1000 字且不能全是空白）與 source。
- `account_suspensions`：停權措施的生效列。
- `account_identities`：provider 身分，`(provider, subject)` 為主鍵；帳號刪除時留作墓碑，放行清除時清掉 email。
- `sessions`：opaque session，只存 token 的 SHA-256。
- `login_flows`：web 登入流程的單次暫存。
- `app_login_nonces`：App 登入的單次 nonce。
- 代行行為參數由 delegation 擁有。

外部 provider 的 client 在 `internal/`：`oidc`（JWT 簽章與 claims 的驗證，Access 與 Google、LINE 的 ID token 共用）。web 登入的 OAuth client（authorization code ＋ PKCE）在 `internal/provider`。

## 10. 已知限制

- 帳號的主鍵是 IDENTITY，對外可列舉。代行 session 的過渡 ID 記在 delegation。
- 帳號的 email 只在登入時以 provider 回報的已驗證 email 更新（LINE 使用者可以拒給）；後台的清單與詳情以它的遮罩值顯示，只能以完整 email 搜尋（§6.1）。
- Google 自動連結信任 `hd`：Workspace 管理員刪除使用者後，同一個地址的新 `sub` 會自動連到舊帳號（ADR 自建登入「已知限制」）。
- 賣家 CRM 以手機找顧客一律回「找不到」：帳號沒有手機。
- 外部 Access 登出不會自動撤銷代行。
- 能否代行看角色權限；撤銷角色時的工作階段撤銷由 delegation 處理（`backend/docs/modules/delegation.md` §3）。

## 11. 模組內部結構

- `internal/account`：帳號、角色、清單、登入時建帳。`internal/admin`：管理員查詢。`internal/auth`：Authenticate 的路由（後台 JWT 以 iss 辨認，其餘當 session）、認證時建管理員、舊 Google step-up。`internal/session`：session 的建立、解析（逾時、續期、帳號狀態與角色）、撤銷，以及 web 登入流程與 App nonce 的單次使用。`internal/login`：以 provider 身分登入、建帳、Google 自動連結、手動連結。
- `internal/provider` 把 `oidc` 與 web 登入的 OAuth client 接成模組公開介面，並提供後台的 dev token；`internal/store` 是 sqlc 查詢套件。

## 12. 不變量的守門

`internal/modules/identity/internal/<子領域>/AGENTS.md` 的不變量與守門測試或約束的對照（開頭為該不變量的第一句）；子領域檔是各條守門的現行來源，本節是跨子領域的總表。

- 後台 Access/dev admin token（JWT，以 `iss` 精確比對）只認證成管理員；其餘 token 一律當顧客的 opaque session，只認證成帳號：`TestAuthenticationErrors`、`TestServicesAreSeparatedByAudience`（httpapi/identity）
- session 只存 token 的 SHA-256；閒置逾時 web 7 天、App 14 天，絕對逾時 90 天，`last_used_at` 一天最多寫一次；登入一律換發新 token：`TestSessionIdleAndAbsoluteExpiry`、`TestSessionRenewalWritesAtMostOncePerDay`、`TestSuspensionAndSessionDeletionAreAtomic`、`TestDeletionIsAtomicAcrossSessionsAndIdentities`、`TestLoginIssuesAFreshSessionAndRevokesThePreviousOne`
- App 原生登入的 ID token：Google 驗 `iss`（兩種寫法）、`aud` 為 web client ID、`azp` 在允許清單、`nonce`；LINE 以 ES256 與 JWKS 驗；nonce 先比對 ID token、通過才單次消耗：`TestGoogleAppLoginVerifiesTheIDToken`、`TestLineAppLoginVerifiesTheES256IDTokenWithTheJWKS`（provider）、`TestRevokeSessionNeedsRecentAuthentication`（httpapi/identity）
- Google 自動連結只在 `email_verified` 為真、email 網域是 `gmail.com` 或帶 `hd`、而且恰好一個存活帳號上有「符合自動連結資格的 Google 身分」（`auto_link_eligible`：Google、已驗證、gmail.com 或帶 `hd`）的 email 相符時發生；比對的是身分的 email，不是 `accounts.email`；LINE 從不自動連結，LINE 的已驗證 email 也不是目標：`TestAutoLinking`、`TestLineVerifiedEmailIsNotAnAutoLinkAnchor`、`TestAutoLinkIgnoresTombstones`、`TestConcurrentFirstLoginsShareOneAccount`、`TestLoginIsAtomic`
- 登入流程的 `state` 與 App 的 nonce 單次使用，驗證失敗也已作廢，10 分鐘與 5 分鐘逾時；返回網址只收站內相對路徑：`TestLoginFlowIsSingleUse`、`TestLoginFlowRefusesUnsafeReturnPathsAndUnknownProviders`、`TestAppNonceIsSingleUseAndShortLived`
- 新帳號不授予角色（買家由 buyer 訂閱 `AccountCreated` 建立）：`TestLoginCreatesAnAccountForEachProvider`
- 刪帳留下墓碑（登入身分的列保留，同一個身分不會再建帳號）並發出 `AccountDeleted`，只排放行清除的 job；停權不排 job，認證結果帶 `SuspendedAt`、不回錯誤：`TestSuspendedAccountStillAuthenticatesAndCarriesTheSuspensionTime`、`TestDeletionLeavesATombstoneAndKeepsTheLoginIdentity`；`accounts_deleted_check`、`accounts_erasable_check`
- 停權是否生效只由停權列與呼叫方時間推導；停權、解除入口只由 `moderation` 呼叫：`TestSuspensionEndsByItselfOnTheNextRequestWithoutAnyJob`、arch 的 `TestSuspensionEntriesAreOnlyCalledByModeration`
- 帳號生命週期 ACTIVE → PENDING_DELETION → DELETED；等待刪除時 `GrantRole` 回 FailedPrecondition：`TestDeletionPendingRefusesGrantRole`；`accounts_deletion_pending_check`
- 不是角色的值（例如 `BUYER`）授予或移除回 InvalidInput：`TestRemoveRole`；`account_roles_role_check`
- 授予、撤銷管理員角色與寫 `admin_role_events` 在同一個 transaction；事件只追加；撤銷在同一個 transaction 內發出 `AdminRoleRevoked`，授予不發：`TestAdminRoleEventsAreAppendOnly`、`TestRevokePublishesAdminRoleRevokedInTheSameTransaction`
- `AdminAllows` 在呼叫方的 transaction 內以 `FOR SHARE` 讀角色列，與撤銷互相等待：`TestAdminAllowsReadsRolesInsideTheCallersTransaction`
- 每個請求都讀角色、不快取；零角色沒有任何權限：`TestOwnerPassesEveryCheckAndRevocationTakesEffectOnTheNextRequest`（httpapi/identity）

