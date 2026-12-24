# 代行全程用管理員自己的身分，並開放出貨與退款

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-22）；取代 `2026-12-08-delegation-module-consolidated.md` 中代行憑證、交接碼兌換、代行資格表與「不可代出貨、退款」的部分，以及 `2026-09-18-adm-delegation-workspace-host.md` §3，其餘仍有效 |
| 領域 | identity |
| 日期 | 2026-12-22 |
| 影響範圍 | `backend/internal/modules/delegation`、`backend/internal/httpapi/delegation`、`api/hawkr/admin/delegation`、website 的 `/adm`、admin 的「開始代行」、部署網域 |
| 相關 | `2026-12-10-delegated-access-same-resource-service.md`（店主與代行同一支方法，仍有效）、`2026-12-11-delegated-workspace-same-pages-no-per-write-confirm.md`（仍有效）、`2026-12-06-identity-self-hosted-federated-login-consolidated.md`（後台身分） |

## 脈絡

管理員已用 Cloudflare Access 登入後台，開始代行時系統另外簽發一套代行憑證：後台產生 60 秒交接碼，website 兌換成 cookie，之後的請求只認 cookie。兩輪計畫審查找到的問題多半出在這套憑證：連結可以交給另一位管理員兌換，之後的操作記在發起者名下；舊分頁會用新憑證操作另一家店；憑證可能經通用轉接外洩。

約束：
- 稽核要記到真人（external：NIST SP 800-53 AU-3）。
- website 在 Vercel，後台身分由 Cloudflare Access 簽發（external：現行供應商）。Access 只保護在 Cloudflare 上的網域。
- 代行與店主用同一支方法（inherited：2026-12-10；理由是避免兩套 API 落差，仍成立）。
- 不可代出貨、退款（inherited：舊設計書 56；沒有外部來源，不再成立）。

## 選項

- **A：保留代行憑證，補上瀏覽器綁定與店家比對。** 近似 Clerk actor token、WorkOS impersonation 的一次性登入。不需要專用網域；代價是兌換、cookie、綁定、店家比對、憑證雜湊都要長期維護。
- **B（業界基線）：操作者用自己的身分，請求只指明操作對象。** Stripe Connect 用平台自己的金鑰加 `Stripe-Account`；Shopify collaborator 用自己的帳號進商家後台；微軟 GDAP 給限時、最小的權限。代價是工作區要有受 Access 保護的網域。
- **C：換成店主的 session（GitHub Enterprise impersonation）。** 最省程式；權限與店主相同，無法排除收款帳戶等動作，下游也分不出是誰做的。

## 決策

- **D1 身分**：選 B。每個代行請求帶管理員的 Access 身分，另以標頭 `X-Delegation-Session` 指明工作階段。工作階段 ID 不是秘密；單體每次核對工作階段的管理員就是目前登入的管理員、仍在進行中、店家可代行。刪除代行憑證、交接碼與它們的 cookie、欄位、RPC。
- **D2 分頁**：網址以工作階段 ID 為根（`/adm/{session_id}/…`），請求帶的是該分頁網址裡的 ID。舊分頁的工作階段已結束，所以會被拒絕，不需要另外比對店家。
- **D3 網域**：工作區是同一份 website 程式、另一個網域，與後台放在同一個 Access application，AUD 相同。工作區網域只提供 `/adm`，公開網域不提供 `/adm`。安全不靠網域隔離，而靠單體驗證簽章。
- **D4 出貨與退款**：開放，各為獨立能力 `ORDERS_FULFILL`、`ORDERS_REFUND`（取消訂單與退款）。管理員角色與店家授權都要包含才可用，不在預設能力內。可退金額、狀態與防重送沿用店主的方法。
- **D5 仍不可代行**：收款帳戶、身分驗證、帳號安全、關店。這些動作決定錢進誰的帳戶、店家歸誰控制。
- **D6 資格**：併入後台角色，刪除 `delegation.admin_eligibilities`；有 `delegation.sessions.create` 權限就能開始代行。這是 `2026-10-04-admin-roles.md` 原定的 A10 收尾，取代整合版 ADR 仍列為現行的資格表。需要「是 OWNER 但不能代行」時，用另一個角色表達。
- **D7 稽核頁**（Will，2026-12-22）：權限負責擋，稽核頁只如實列出做了什麼，異常由監控通知。摘要依動作代碼統計；高風險只標動到錢或貨、查看個資、無法復原的動作，是標記而不是違規。不保留頁面上的違規警示：要有人打開才看得到，而且未授權的操作已被權限擋下。代價是發布與下架不再有高風險標記，異常通知要等第一次部署前接監控才有。

## 理由

A 的每個補丁都在讓第二套身分追上第一套；拿掉第二套，連結冒用與憑證外洩就沒有對象。交換條件是多一個網域與一層代理。C 省下的程式抵不過失去真人稽核與逐項權限。

## 預期結果

- 代行請求沒有管理員登入就無法通過，拿到工作階段 ID 也沒有用。
- 稽核的操作者一律來自該次請求驗證過的身分。
- 上線後新增可代行的動作，只需宣告能力與稽核動作。

## 後續

- 專用網域的實測列在 `backend/docs/plans/2026-09-24-go-modular-monolith.md` 的「A10 延後項」：目前沒有網域，部署前做。依據是文件，還沒有實測：Vercel 把 Cloudflare 列為支援的代理；Access 一個 application 可含多個網域。

## 撤銷條件

- 實測發現 Access 身分無法穩定送到 Vercel 上的 website：先改由後台的 Worker 代理工作區，仍不行才回到 A。
- 法規或合約要求發布類操作逐筆覆核：重訂 D7 的高風險範圍。
- 代行者不再是平台管理員（例如開放外部服務商）：重新評估身分來源。

## 相關

- Stripe Connect：https://docs.stripe.com/connect/authentication
- 微軟 GDAP：https://learn.microsoft.com/en-us/partner-center/customers/gdap-introduction
- Clerk：https://clerk.com/docs/guides/users/impersonation 、WorkOS：https://workos.com/docs/authkit/impersonation
- Cloudflare Access 多網域：https://developers.cloudflare.com/cloudflare-one/access-controls/applications/http-apps/authorization-cookie/
- Shopify 活動紀錄：https://help.shopify.com/en/manual/shopify-admin/activity-logs 、Google Access Transparency：https://docs.cloud.google.com/assured-workloads/access-transparency/docs/reading-logs
- Vercel 反向代理：https://vercel.com/docs/security/reverse-proxy
