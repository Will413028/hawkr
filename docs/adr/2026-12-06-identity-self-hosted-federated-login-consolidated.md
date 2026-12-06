# 身分驗證自建：Google、LINE 聯合登入、opaque session 與後端 OAuth（整合版）

| 項目 | 值 |
|---|---|
| 狀態 | accepted（整合並取代 `2026-10-30-identity-self-hosted-federated-login.md` 的原決策與 4 則修訂；原檔保留歷史） |
| 領域 | identity |
| 日期 | 2026-12-06 |
| 決定者 | Will（A7-D19；D1–D7 及後續修訂） |
| 影響範圍 | `backend/internal/modules/identity`、`backend/internal/httpapi`（認證與 CSRF）、`website/` 的登入與 transport、行動端認證（Swift 重寫規劃；原 Flutter 實作封存於 tag `flutter-freeze-2026-12-06`）、`admin/`（Cloudflare Access 與 BFF） |
| 取代 | `2026-10-30-identity-self-hosted-federated-login.md`（原檔亦取代 `2026-09-27-identity-clerk.md` 並恢復 `2026-09-27-identity-opaque-sessions.md` D1–D3） |
| 上層決策 | `docs/adr/2026-12-06-go-modular-monolith-consolidated.md` D1、D5；`docs/adr/2026-09-26-external-contract-protobuf-connect.md` D6 |

> 本檔整合 `2026-10-30-identity-self-hosted-federated-login.md` 至今有效的所有決定（含 Google 原生 nonce 實測、Vercel 伺服器端登入狀態 DAL、賣家聯絡信箱與計畫刪除交接）；歷史脈絡與原文見舊檔。

## 脈絡

- 捨棄 Clerk 的原因：session 期限須付費方案、社群 Flutter SDK 品質不足、停權／刪帳須靠非同步 job 同步到第三方、且 web 短效 token 暴露於 JS 可讀環境。
- 前提與外部約束：
  - 系統未上線，不受相容性約束；後台維持 Cloudflare Access，不在顧客登入方案範圍內。
  - 只提供 Google 與 LINE 聯合登入；因無付費 Apple Developer 帳號，不提供 Sign in with Apple。
  - LINE web channel ID token 為 HS256（channel secret）、原生 SDK 為 ES256（JWKS），同一個 LINE provider 底下以 channel `sub` 對齊，且使用者可拒給 email；三家中僅 Google 在授權回應帶 `iss`（RFC 9207），且 Google 在嵌入式 WebView 擋 OAuth。
  - 其他模組僅以 account ID 參照帳號；停權、角色與刪帳必須下一個請求立即生效。
  - website 部署於 Vercel（`docs/adr/2026-11-01-website-hosting-vercel.md`）並使用 Cache Components；行動端現已凍結 Flutter 並改以單一 iOS Swift App 重寫（`docs/adr/2026-12-06-ios-only-swift-single-app.md`）。

## 考慮過的方案

| 題目 | 採用方案 | 否決方案 |
|---|---|---|
| 身分提供者 | 自建聯合登入＋Postgres opaque session | 續用 Clerk（受限期與第三方同步） |
| App 取得身分 | 原生 SDK 拿 ID token 換取單體 session（配合單次 nonce） | 系統瀏覽器＋PKCE＋Universal Link（體驗較差且需額外關聯檔） |
| web OAuth 落點 | 單體提供 `start`／`callback`（同源反代）＋單次 `state` 表 | website route handler 持 secret 換 session（跨層持有秘密與 cookie 邊界）；無狀態簽章 cookie（無法單次作廢） |
| LINE 未提供 email | 照常建帳、只收站內通知；賣家送 KYC 前再要求自填聯絡信箱 | 登入當下強制補填並驗證 email |
| Next.js 伺服器端狀態 | `verifySession()` DAL 讀取 cookie 問單體，client 不直接決定登入態；Next.js 伺服器端不寫入單體 | client 自行推論或 Workers／Next.js 簽發轉送 Origin |

## 決策

- **D1 憑證（Opaque Session）**：延續 `docs/adr/2026-09-27-identity-opaque-sessions.md` D1–D3：32 bytes CSPRNG 亂數、資料庫僅存 SHA-256 雜湊；web 使用 `__Host-hk_session`（`httpOnly`、`SameSite=Lax`），App 使用 `Authorization: Bearer`；閒置期 web 7 天、App 14 天，絕對期限 90 天；撤銷即刪除資料庫列；登入後一律換發新 session，provider token 驗畢即丟。
- **D2 行動端交換 RPC 與 Nonce**：App 以原生 SDK 取得 ID token 並向單體交換 session。每次登入先向後端取得單次 nonce（Google 原生 SDK 已實測支援每次登入重設 `nonce`；LINE 驗 `aud = channel ID` 與 ES256 JWKS；Google 驗 `iss`、`aud = web client ID`、`azp` 允許清單與 `nonce`）。未來 iOS Swift 重寫沿用此後端交換契約。
- **D3 web OAuth 與 Vercel 伺服器端登入狀態**：
  - 單體提供 `GET /api/auth/{provider}/start` 與 `callback`，暫存列保存 `state`、PKCE verifier、`nonce`、預期 provider 與相對路徑返回網址（10 分鐘、單次使用、失敗作廢），並以 `__Host-` 短效登入前 cookie 防 login CSRF。
  - website 伺服器端唯一真實來源為 `verifySession()` DAL（`website/lib/auth/dal.ts`），轉送 `__Host-hk_session` 呼叫單體唯讀 `GetSession`（回傳含來自 buyer 的 `display_name` 與 `avatar`），狀態為 `signedIn | guest | unavailable`（僅缺 cookie 或 401 為 `guest`，403／網路錯誤／5xx 為 `unavailable` 且不登出）。
  - client 端由 `AuthProvider`（`website/lib/auth/context.tsx`）管理（回答前為 `unknown` 不 suspend），受保護路由由 server layout `ZoneGate`＋`ZoneIdentityProvider` 導向並注入身分（`website/middleware.ts` 只做樂觀檢查）；跨分頁經 `BroadcastChannel hk-auth-session` 同步。同源反代必須原樣傳遞 3xx 與多個 `Set-Cookie`。
- **D4 email 與賣家聯絡信箱**：
  - LINE 未給 email 照常建帳，僅收站內通知；`accounts.email` 保留給每次登入取得的 provider 已驗證 email（作通知寄件地址）；僅 Google 在 `email_verified = true` 且為 `gmail.com` 或帶 `hd` 時可自動連結既有帳號，LINE 僅能登入後手動連結。
  - 因 Stripe 收款帳戶必填聯絡信箱，無已驗證 email 的帳號在 `SubmitKYC` 前須經 `IdentityAppService.SetContactEmail` 寫入 `accounts.self_entered_email`（否則回 `failed_precondition` ＋ `CONTACT_EMAIL_REQUIRED`）；已有已驗證 email 的帳號不能設定自填信箱。`self_entered_email` 未經驗證，不寫入 `account_identities`、不參與自動連結、也不供 A8 寄通知（`payment` 建立外部帳戶時以已驗證 email 優先讀取，不另存快照）。
- **D5 不提供 Apple 登入**：不提供 Sign in with Apple，`apple_tokens` 與 `LinkAppleCredential` 維持刪除。
- **D6 CSRF 防護**：cookie 認證的非 GET／HEAD 請求必須帶 `Sec-Fetch-Site: same-origin`（缺漏時檢查 `Origin` 為 website origin，皆無則拒絕）；cookie 請求只有宣告 `NO_SIDE_EFFECTS` 的 procedure 可走 GET；Bearer 不受此限；Next.js 伺服器端對單體維持只讀。
- **D7 登出與 Session 管理**：提供伺服器端 `SignOut`、`ListSessions`、`RevokeSession`（終止前須 15 分鐘內重新驗證）；帳號停權或刪帳於同一 transaction 內刪除該帳號全部 session。
- **後台與沿用規則（承自 `2026-09-27-identity-clerk.md`）**：後台以 Cloudflare Access 守門，單體 BFF／驗證採 jwx verifier、`iss` 精確比對與未知 `kid` 限頻刷新，帳號／角色／受限登入授權由單體依動作性質判定；`email` 僅供顯示、搜尋與寄信，不作識別或授權主鍵。

## 後果、已知限制與重新評估

- **已知限制（Workspace `hd`）**：Google Workspace 管理員刪除帳號後若以同地址重建新帳號，新 `sub` 會因自動連結規則連到舊帳號。系統未上線前接受此限制；開放 Workspace 使用者或出現重發地址通報時，改為不自動連結或要求在舊有效 session 內確認。
- **實作細節與延後項落點**：行為細節在 `backend/docs/modules/identity.md` 與 `backend/internal/modules/identity/CARRYOVER.md`（含解除連結、passkey、自填信箱驗證碼驗證、部署環境反代 3xx／多 `Set-Cookie` 驗證與原 Google SDK 實測說明）。
- **重新評估條件**：要上架 App Store（須補 Sign in with Apple 符合 4.8 條款）、web 與 API 不再同源、需支援無原生 ID token 的 provider、要讓只用 LINE 且未給 email 的帳號收交易 email（補填與驗證流程）、實測 session 讀取成熱路徑瓶頸（加快取）、或有 Next.js 伺服器端寫入需求。
