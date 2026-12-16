# API 設計規範（Connect）— 單體轉發標頭與 Vendor Portal Session

本文件由 [api-design-guidelines-connect.md](./api-design-guidelines-connect.md) 拆出，收錄過渡期單體轉發舊 gateway 的身分標頭，以及 `VendorPortalInviteeService` 的 session 契約。

## 單體→gateway 的身分

過渡期；還沒搬的 REST、SSE 與 WebSocket 由 `backend/internal/legacy/gatewayproxy` 轉給 gateway。入口先刪掉 client 帶來的 `X-Account-Id`、`X-Account-Type`、`X-Login-Role`、`X-Active-Role`、`X-Buyer-Id`、`X-Store-Id`、`X-Seller-Suspended`、`X-Seller-Capabilities`，登入時再設上：

| header | 值 |
|---|---|
| `X-Account-Id` | 帳號或管理員的 ID |
| `X-Account-Type` | 舊契約的角色 bitmask：帳號一定有買家 1，是賣家時再加 2（兩者 3）；管理員 4。買家位元由 `backend/internal/legacy/accounttype` 合成，identity 不存 |
| `X-Login-Role` | 這個請求的視角：買家 1、賣家 2、管理員 4 |
| `X-Buyer-Id` | 帳號（非管理員）現任買家的正整數 ID |
| `X-Store-Id` | 非管理員且具有 SELLER 角色的帳號，其現任店家的正整數 ID；沒有角色時不設（有 SELLER 卻沒有現任店家是不變量被破壞，入口回 500、不轉發） |
| `X-Seller-Suspended` | 現任店家停權時的原因：管理員停權是 `9601`、`9602`、`9603`，治理停權是 `SUSPENDED_GOVERNANCE`；沒有此 header 表示未停權 |
| `X-Seller-Capabilities` | 現任店家目前的能力，逗號分隔的能力 token（`CAP_PRODUCT_MANAGE`、`CAP_ORDER_FULFILL` 等，與 gateway 的 `authz` 能力 token 同一組字串），由 seller 模組推導（生命週期、停權與前置條件，例如物流建店要 KYC 流程核准；等待刪除沒有經營類能力），只放啟用的動作類能力（不含店家狀態 `PUBLIC_LISTING`），是推導的唯一一處。與 `X-Store-Id` 同時出現：有 `X-Store-Id` 卻沒有此 header、此 header 空值、帶不認得的 token、沒有 `X-Store-Id` 卻有此 header，都是契約錯誤，gateway 當成沒有身分（fail-closed）。gateway 只檢查要求的能力是否在集合內，不自己從停權或生命週期推導；被拒絕時店家停權（有 `X-Seller-Suspended`）回業務碼 9240，其餘（例如等待刪除、前置條件沒有滿足）回 403。header 不往下游服務傳 |

業務身分只在轉發路徑解析，不影響 Connect handler；每個帳號都查 buyer_id，有賣家角色才查店家，管理員與訪客不查也不帶上述的店家與買家 header。帳號活著 ⇔ 買家活著（ADR `docs/adr/2026-09-30-account-created-provisions-buyer.md`）：存活的帳號查不到現任買家是不變量被破壞，入口記 error log 並回 HTTP 500，JSON 為 `{"code":500,"message":"系統錯誤，請稍後再試"}`，不轉發。有 SELLER 角色的帳號查不到現任店家（沒有或已關閉）同樣是不變量被破壞（關店與移除 SELLER 在同一個 transaction），回 HTTP 500、不轉發；其他錯誤（含停權原因缺失或不合法、店家沒有任何能力）由入口記 log 並回 HTTP 503，JSON 為 `{"code":503,"message":"服務暫時無法使用，請稍後再試"}`，不轉發。gateway 驗證 ID 為正 int64、停權原因符合值域、能力集合的每個 token 都認得，並記錄身分來自單體；解析呼叫者自己的業務 ID 時使用此快照，header 缺省即不存在，不再查 RPC。其他帳號或非單體身分來源（例如 ws-ticket）直接查 RPC，不使用 Redis 快取。ws-ticket 沒有店家與能力集合，要求能力的賣家路由一律拒絕（聊天的 WebSocket 升級本來就不要求能力）。

gateway 信任它們的前提是只有單體連得到 gateway。gateway 與舊服務不會部署（後端 CD 以遷移完成後的單一 image 為對象），這個前提只在本機與 CI 成立；「只有入口連得到 gateway、入口刪掉 client 帶的身分 header」仍列在 CD 的待辦，以防順序改變。

## vendor portal 的 session

（ADR `2026-10-03-vendor-portal-invite-scoped-access.md` 2026-10-04 兩次修訂）：供應商沒有帳號，憑 `VendorPortalPublicService.ExchangeInvite` 設定的 cookie 進入，不經顧客登入，也不是 ctx 裡的呼叫者（`rpc.PrincipalFrom`）（`rpc.Credential` 不變）。瀏覽器可以同時持有多張邀請的 cookie，每個以 cookie 認證的請求都指名要用哪一張。

| 項目 | 值 |
|---|---|
| cookie | 每張邀請一個：`__Host-hk_vp_<rfq_recipient_id>`（十進位，名稱與屬性只在 `rpc.VendorPortalCookieName`、`rpc.NewVendorPortalCookie` 建構）。`Path=/`、`Secure`、`HttpOnly`、`SameSite=Lax`，不帶 `Domain`；`Max-Age` 是 session 到絕對期限（已被邀請的到期時間截斷）剩餘的秒數，至少 1。`__Host-` 讓兄弟子網域塞不進同名的 cookie；`Path=/` 是為了同時送到 Connect 與 gateway 的 RFQ 路由（Path 不能用來區分邀請）。同名的 cookie 出現不只一個視同沒有 |
| 怎麼選 | Connect：請求訊息的 `rfq_recipient_id`（`VendorPortalInviteeService` 每個方法的請求都有，必填、十進位字串）；gateway 的 RFQ 路由：路徑 `/api/v1/public/vendor_portal/rfqs/{rfq_recipient_id}/…` 的 `{rfq_recipient_id}`。只讀名稱含那個 ID 的 cookie，其他邀請的 cookie 不讀 |
| 誰讀 | `VendorPortalInviteeService` 的 interceptor（`backend/internal/httpapi/agent`）：授權跟著 service 的邊界，這個 service 的每個方法都需要 session，沒有逐方法的宣告；沒有指名的 cookie、session 無效或 session 的收件人不是指名的那個，一律回同一個 `unauthenticated`；請求沒有 `rfq_recipient_id` 欄位（新增了不帶它的方法）回 `internal`，不放行。轉給 gateway 的 RFQ 路由由 `gatewayproxy` 以路徑的 ID 驗證（見下） |
| 兌換 | `ExchangeInvite` 先解出 secret 對應的邀請；請求帶這張邀請的 cookie 而且它是這張邀請的有效 session 就沿用：不發新的 session、不重設 cookie（它的 `Max-Age` 已是同一個絕對期限），回應是那個 session 的驗證狀態與 `google_nonce`；沒有、無效或不是這張邀請的就發新的 session（新的 `Set-Cookie` 蓋掉舊的）。別張邀請的 cookie 不動 |
| 上限 | 請求帶的 `__Host-hk_vp_*` cookie 超過 20 個時，`ExchangeInvite` 的回應以 `Max-Age=0` 清掉多出的，不含這次發出或沿用的那個。看不到 cookie 的年齡，所以清收件人 ID 最小的（ID 依序發號，小的是較舊的邀請），格式不對的名稱最先清；結果只取決於請求帶的名稱（`rpc.ExcessVendorPortalCookies`） |
| Google 驗證的 nonce | `google_nonce` = base64url（無 padding）的 SHA-256（用途前綴 `"hawkr vendor-portal google nonce\x00"` 加 session token），每次由 token 算、不儲存，與資料庫存的 token 雜湊是不同的輸入。`ExchangeInvite` 與 `GetSession` 回給 client，client 傳給 Google Identity Services 的 `initialize({nonce})`；`VerifySession` 驗 ID token 時要求 `nonce` claim 相等、`iat` 不早於 10 分鐘前（OIDC Core §3.2.2.1、§15.5.2），不符與其他無效 token 同樣回 `permission_denied`（同一段訊息） |
| 快取 | `PublicService` 的兩個方法是 POST、回應 `private, no-store`；`InviteeService` 的回應一律 `private, no-store`，包括可用 GET 的 `GetSession`（[api-design-guidelines-connect.md](./api-design-guidelines-connect.md) 第九節） |
| 額度 | `PreviewInvite` 與 `ExchangeInvite` 共用每個來源 5 分鐘 20 次；`VerifySession` 每個來源 10 分鐘 10 次；`GetSession` 與 `InviteeService` 的其他方法用該類別的一般額度，每個來源每分鐘 300 次（與 App、Admin 相同，單獨計數） |

### 單體→gateway 的 vendor portal 身分

過渡期，到 A9 把 RFQ 路由改成 Connect 為止：入口對每個轉給 gateway 的請求先刪掉所有以 `X-Vendor-Portal-` 開頭的 header（不分大小寫）；只有路徑在 `/api/v1/public/vendor_portal/rfqs/{rfq_recipient_id}/` 底下、`{rfq_recipient_id}` 是正整數的十進位寫法、那張邀請的 cookie 是有效 session 而且 session 的收件人就是 `{rfq_recipient_id}` 時才設上（只讀 `__Host-hk_vp_<{rfq_recipient_id}>`，別張邀請的 cookie 不能為這個路徑帶身分）：

| header | 值 |
|---|---|
| `X-Vendor-Portal-Rfq-Recipient-Id` | 邀請對應的 RFQ 收件人 ID（十進位 int64） |
| `X-Vendor-Portal-Session-Id` | session 的 UUID |
| `X-Vendor-Portal-Verification-Method` | session 已驗證時：`GOOGLE`；未驗證時沒有 |
| `X-Vendor-Portal-Verified-Email` | session 已驗證時：Google 驗證過的 email；未驗證時沒有 |
| `X-Vendor-Portal-Verified-At` | session 已驗證時：驗證時間（RFC 3339，UTC，保留奈秒：與 agent 記錄的時刻相同）；未驗證時沒有 |

沒有 cookie、session 無效、路徑的 ID 格式不對或 session 屬於別的收件人時不設任何 `X-Vendor-Portal-*`（gateway 回 401）；驗證 session 時資料庫等出錯，入口記 log 並回 HTTP 503，JSON 為 `{"code":503,"message":"服務暫時無法使用，請稍後再試"}`，不轉發。信任的前提與上面的身分 header 相同。
