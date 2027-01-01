# API 設計規範（Connect）— Vendor Portal Session

本文件由 [api-design-guidelines-connect.md](./api-design-guidelines-connect.md) 拆出，收錄 `VendorPortalInviteeService` 的 session 契約。

## vendor portal 的 session

（ADR `2026-10-03-vendor-portal-invite-scoped-access.md` 2026-10-04 兩次修訂）：供應商沒有帳號，憑 `VendorPortalPublicService.ExchangeInvite` 設定的 cookie 進入，不經顧客登入，也不是 ctx 裡的呼叫者（`rpc.PrincipalFrom`）（`rpc.Credential` 不變）。瀏覽器可以同時持有多張邀請的 cookie，每個以 cookie 認證的請求都指名要用哪一張。

| 項目 | 值 |
|---|---|
| cookie | 每張邀請一個：`__Host-hk_vp_<rfq_recipient_id>`（十進位，名稱與屬性只在 `rpc.VendorPortalCookieName`、`rpc.NewVendorPortalCookie` 建構）。`Path=/`、`Secure`、`HttpOnly`、`SameSite=Lax`，不帶 `Domain`；`Max-Age` 是 session 到絕對期限（已被邀請的到期時間截斷）剩餘的秒數，至少 1。`__Host-` 讓兄弟子網域塞不進同名的 cookie；`__Host-` 也要求 `Path=/`，Path 不能用來區分邀請。同名的 cookie 出現不只一個視同沒有 |
| 怎麼選 | Connect：請求訊息的 `rfq_recipient_id`（`VendorPortalInviteeService` 每個方法的請求都有，必填、十進位字串）。只讀名稱含那個 ID 的 cookie，其他邀請的 cookie 不讀 |
| 誰讀 | `VendorPortalInviteeService` 的 interceptor（`backend/internal/httpapi/agent`）：授權跟著 service 的邊界，這個 service 的每個方法都需要 session，沒有逐方法的宣告；沒有指名的 cookie、session 無效或 session 的收件人不是指名的那個，一律回同一個 `unauthenticated`；請求沒有 `rfq_recipient_id` 欄位（新增了不帶它的方法）回 `internal`，不放行。 |
| 兌換 | `ExchangeInvite` 先解出 secret 對應的邀請；請求帶這張邀請的 cookie 而且它是這張邀請的有效 session 就沿用：不發新的 session、不重設 cookie（它的 `Max-Age` 已是同一個絕對期限），回應是那個 session 的驗證狀態與 `google_nonce`；沒有、無效或不是這張邀請的就發新的 session（新的 `Set-Cookie` 蓋掉舊的）。別張邀請的 cookie 不動 |
| 上限 | 請求帶的 `__Host-hk_vp_*` cookie 超過 20 個時，`ExchangeInvite` 的回應以 `Max-Age=0` 清掉多出的，不含這次發出或沿用的那個。看不到 cookie 的年齡，所以清收件人 ID 最小的（ID 依序發號，小的是較舊的邀請），格式不對的名稱最先清；結果只取決於請求帶的名稱（`rpc.ExcessVendorPortalCookies`） |
| Google 驗證的 nonce | `google_nonce` = base64url（無 padding）的 SHA-256（用途前綴 `"hawkr vendor-portal google nonce\x00"` 加 session token），每次由 token 算、不儲存，與資料庫存的 token 雜湊是不同的輸入。`ExchangeInvite` 與 `GetSession` 回給 client，client 傳給 Google Identity Services 的 `initialize({nonce})`；`VerifySession` 驗 ID token 時要求 `nonce` claim 相等、`iat` 不早於 10 分鐘前（OIDC Core §3.2.2.1、§15.5.2），不符與其他無效 token 同樣回 `permission_denied`（同一段訊息） |
| 快取 | `PublicService` 的兩個方法是 POST、回應 `private, no-store`；`InviteeService` 的回應一律 `private, no-store`，包括可用 GET 的 `GetSession`（[api-design-guidelines-connect.md](./api-design-guidelines-connect.md) 第九節） |
| 額度 | `PreviewInvite` 與 `ExchangeInvite` 共用每個來源 5 分鐘 20 次；`VerifySession` 每個來源 10 分鐘 10 次；`GetSession` 與 `InviteeService` 的其他方法用該類別的一般額度，每個來源每分鐘 300 次（與 App、Admin 相同，單獨計數） |
