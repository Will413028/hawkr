# 代行治理改走 Connect：稽核動作與能力是 delegation 擁有的 proto enum，由宣告表命名

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-11） |
| 領域 | contract |
| 日期 | 2026-12-11 |
| 影響範圍 | `backend/internal/modules/delegation`（`AuditAction`、`Capability`、CHECK）、`backend/internal/httpapi/delegation` 與各模組代行宣告表、新的 `api/hawkr/admin/delegation/v1alpha1`、gateway `/delegated-operations/**` 治理路由、`backend/api/proto/account/delegation.proto` 治理 RPC、`internal/legacy/delegationservice`、`backend/pkg/delegation`、CodeMeta `DelegationAuditAction`／能力段、Java `DelegationAuditAction.java`、admin `features/delegated-operations` 與 `lib/codemeta/generated.ts`、website `features/delegated-operations/labels.ts` |
| 相關 | 計畫 `backend/docs/plans/2026-11-24-b4-catalog.md` D78、B4-6b2a4；ADR `2026-12-10-delegated-access-same-resource-service.md`（D74、D75） |

## 脈絡

D74 讓代行走店主的資源 service，要新增稽核動作 `PRODUCT_DELETE`、`PRODUCT_STOCK_ADJUST`、`PRODUCT_STOCK_SET`、`PRODUCT_DRAFT` 與能力 `products.delete`（D75）。這兩個值域在 2026-12-11 量到散在 6 處以上：delegation 模組的 Go 型別與 CHECK、CodeMeta、gateway `internal/codemeta` 與 `internal/authz`、`backend/pkg/delegation`、Java `common-core` 與其 proto 副本、admin 生成檔與 `governance.ts`／`policy.ts`／`labels.ts`、website `labels.ts`。admin 的代行治理（稽核列表與篩選、session 摘要、授權、能力清單）經 gateway 13 條 REST → 舊 proto 21 支 RPC → 單體 `internal/legacy/delegationservice`。

約束：

- CodeMeta 凍結、不新增值域（inherited：ADR `2026-09-25-codemeta-retirement.md`；仍成立，退場方向未變）。
- 模組搬進單體後改用生成的 client、刪手寫呼叫（inherited：AGENTS.md 跨專案契約；仍成立）。delegation 模組已在單體，治理路徑仍是舊 REST，屬於未執行的搬遷。
- 系統未上線（external 事實）：稽核表與契約可直接重建，不需相容窗口。
- 主計畫 A10 寫「session 與稽核資料留在 identity」（inherited，已不成立：資料已在 delegation 模組，ADR `2026-09-27-delegation-module.md`）；不構成約束。
- 稽核動作的消費者不只 admin：B4-6b2f 的賣家活動頁與 session 結束摘要要列出「做了哪些事」，含讀取與揭露。

## 選項

- **A：CodeMeta 破例補值。** 每處清單各加新值，舊治理路徑不動。失敗條件：違反凍結規則；下一批代行方法（庫存、訂單）再改同樣多處；改動在換生成 client 時整批刪除（約 10 檔重工）。
- **B1′（業界基線）：治理搬進 Connect，動作與能力是契約擁有的 enum，由宣告表命名。** Google Cloud IAM 的 permission 由服務逐方法宣告；GitHub audit log、Shopify 的 `action`、AWS CloudTrail 的 `eventName` 都是由 API 方法衍生、由提供方擁有的動作名；client 只顯示。失敗條件：外部系統依舊的動作碼介接（目前沒有）。
- **B2：稽核只記方法全名＋資源，不要動作 enum**（Google Cloud Audit Logs `methodName`）。失敗條件已量到：讀取、揭露、`AUDIT_CORRECTION`、批次沒有一對一的方法；`SetProductStatus` 同時含上架與下架，篩選要兩個欄位。
- **C：新值只進模組。** 舊路徑顯示原始代碼、`products.delete` 無法授予。失敗條件：與 D75 實質衝突，稽核可讀性下降。

## 決策

採 B1′：

- 新增 `hawkr.admin.delegation.v1alpha1` 的治理 service：稽核列表與篩選、session 摘要、授權、能力清單。admin 改用生成 client。
- `AuditAction` 與 `Capability` 成為 proto enum，delegation 模組擁有儲存代碼（Go 型別＋CHECK）。代行宣告表裡每支方法寫出它的動作與能力；讀取、揭露、更正、批次也都是動作。啟動檢查與 CI 守住「宣告表、enum、CHECK」三者一致。
- 給使用者看的動作文字走共用文案目錄（`internal/platform/uitext`），admin、website 活動頁與摘要通知共用。
- 刪除 gateway 治理路由、舊 proto 治理 RPC 與 legacy 轉接、admin 手寫 client，以及 CodeMeta、Java、`backend/pkg/delegation`、gateway `internal/codemeta` 的值域副本。代行商品 REST 在 B4-6b2b 刪；代行訂單、店面路由留給 A10。

## 理由

- B1′ 讓每支新代行方法只改一個地方的值域（proto enum），宣告表與 CHECK 由檢查守住，根除「多處手動同步」。A 只是把問題再延後一次，而且違反凍結。
- 選 B1′ 不選 B2：B2 少了一個 enum，但代價是讀取、揭露、更正、批次與一方法多語意都要另外的表達方式，篩選與賣家活動文字更難做；B1′ 的動作名仍由方法衍生，取得 B2 的好處而沒有這些缺口。
- 代價是範圍：把 A10 的治理部分提前，B4-6b2a4 拆成數個子步驟，由主 session 實作（D73）。

## 預期結果

- 新增代行方法時，值域只改 proto enum 與宣告表，CHECK 不一致時啟動或 CI 失敗。
- admin 的代行治理不再經 gateway；CodeMeta 的代行段與 Java、`pkg/delegation` 副本刪除。
- 賣家活動頁、摘要通知與 admin 的動作文字來自同一份文案目錄。

## 後續

- 已移至計畫 `backend/docs/plans/2026-11-24-b4-catalog.md` B4-6b2a4（拆子步驟：契約與後端、admin 改接、刪舊路徑與副本）。
- 主計畫 A10 的「session 與稽核資料留在 identity」改寫、治理部分標為已由 B4-6b2a4 承接：同上計畫。

## 撤銷條件

- 出現依舊動作碼介接的外部報表或系統，且無法改讀新契約。

## 相關

- `docs/adr/2026-12-10-delegated-access-same-resource-service.md`
- `docs/adr/2026-09-25-codemeta-retirement.md`
- `docs/adr/2026-09-27-delegation-module.md`
- 決策簡報：主 session scratchpad `d78-brief.md`，未進版控；要點與獨立審查的修正已摘於本檔
- Google Cloud IAM permissions：https://cloud.google.com/iam/docs/permissions-reference
- Google Cloud Audit Logs：https://cloud.google.com/logging/docs/audit/understanding-audit-logs
- GitHub audit log events：https://docs.github.com/en/organizations/keeping-your-organization-secure/managing-security-settings-for-your-organization/audit-log-events-for-your-organization
- AWS CloudTrail record contents：https://docs.aws.amazon.com/awscloudtrail/latest/userguide/cloudtrail-event-reference-record-contents.html

## 修訂 2026-12-13（Will）

業界比較後修訂，以下取代原文對應處：

1. 交接網址：`StartDelegation` 回完整 `handoff_url`，由後端以 `PUBLIC_WEB_ORIGIN` 組成（比照 Stripe Account Links）；admin 不讀 website origin，不設 `WEB_ORIGIN`，不加讀設定的 BFF route。不選 `NEXT_PUBLIC_*`：build 時寫死，同一映像不能跨環境。
2. 能力儲存碼與 proto enum 名一致（大寫底線，例 `PRODUCTS_DELETE`），以 migration 改寫既有資料與 CHECK，刪 proto 值與儲存值的對照表。
3. 宣告表、enum、CHECK 的一致性只在 CI 測試守，不在啟動時讀 `pg_constraint`；前提是 schema 與程式同一次部署（推論，部署設定未建）。
4. 能力相依規則由 delegation 模組在開始、開通、調整三個入口強制，handler 只翻譯錯誤；不引入 policy engine（規則 6 條）。
5. 寫入冪等走 API 層 `platform/idempotency`，不寫模組 `idempotency_key`。
6. 只由單一 enum 值決定的提示與情境句進共用文案目錄，client 不以布林 helper 包 enum 比較；授權來源提示恢復（UX，Will 同意）。
