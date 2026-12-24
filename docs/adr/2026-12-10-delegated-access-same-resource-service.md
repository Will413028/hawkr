# 代行與店主共用同一支資源 service：代行是另一種身分，不是另一套 API

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-10）；取代 `2026-12-08-delegation-module-consolidated.md`「代行 Connect」段「資源模組擁有 `<模組>DelegatedService`」一項，該段其餘（interceptor、`DelegatedWrite`、稽核、冪等、鎖順序）仍有效 |
| 領域 | contract |
| 日期 | 2026-12-10 |
| 影響範圍 | `api/hawkr/catalog/v1alpha1/catalog.proto`（`SellerCatalogAppService`、`CatalogDelegatedService`）、`backend/internal/httpapi/catalog`、`backend/internal/httpapi/delegation`、`backend/internal/modules/delegation`（能力）、`docs/conventions/api-design-guidelines-connect.md` §二、website 的代行商品頁與 `/adm/api/products/**` |
| 相關 | 原 B4 計畫（已刪除，歷史見 `git show 73f1ed967:./backend/docs/plans/2026-11-24-b4-catalog.md`） D74、D75（推翻 D9 的服務形狀、API 規範的依角色分 service） |

## 脈絡

代行是平台管理員以代行 session（標頭 `X-HK-Operation-Session`）代表店家操作。原規則為每個資源模組另開 `<模組>DelegatedService`；catalog、social、media、seller 都照做。B4-6b2 換 website 生成 client 時量到：代行 service 是店主 service 的不完整鏡像（catalog 沒有 Delete、Count、AdjustStock、SetStock；social 沒有 DeletePost、CancelPostSchedule），兩邊的更新語意不同（店主整份取代、代行 `update_mask` 必填），website 因此要兩套 repo、每個方法一支 BFF route。後端寫入方法已經以 `delegatedactor.Actor` 參數區分店主與代行，差異只在 API 入口。

約束：
- 代行者是平台管理員、憑證不同（external：身分來源不同）——只決定認證方式。
- 代行寫入要稽核與防重送（external：OWASP Logging、NIST SP 800-53 AU-2、AIP-155）——interceptor 已提供。
- 目標店家只能來自代行 session（external：越權防護）。
- 依角色分 service 的規範、與 social 一致（inherited：A7-D25、B4-5d 自訂，未上線，不再成立）。

## 選項

- **A：維持分拆，把代行補到對等。** 每支店主方法都要一份代行鏡像（proto、handler、宣告表、BFF route）；失敗條件就是現況：漏補一支就出現落差。
- **B（業界基線）：同一支 service，代行是另一種主體，權限逐方法控管。** Stripe Connect 以 `Stripe-Account` 標頭在同一套 API 代操作；Shopify 員工與 collaborator 帳號共用 Admin API、以權限限制；Google Workspace domain-wide delegation、AWS AssumeRole 都是同一 API 換主體。失敗條件：代行者必須看到與店主不同形狀的資料，且只能在 proto 表達。
- **C：保留兩支 service，代行重用店主的訊息型別。** 訊息不重複，但方法仍要逐支鏡像，落差問題留著。

## 決策

B。先做 catalog（B4-6b2 之前插入的契約步驟）：
- `SellerCatalogAppService` 同時接受店主 session 與代行 session；interceptor 解析出同一種呼叫者（店家、代行者、能力），沿用 `ResolveDelegation`、`AuthorizeDelegated`、`DelegatedWrite`；`CatalogDelegatedService` 刪除。
- 所有寫入帶 `request_id`（AIP-155）；代行的 `audit_log_id` 不進回應訊息。
- 更新只留一支 `UpdateProduct`：整份取代、etag 必填（AIP-154）；之後要局部更新再加選填 `update_mask`（AIP-134），不破壞既有呼叫。
- 代行權限逐方法宣告：Count 歸 `ProductsRead`、庫存調整歸 `ProductsWrite`；刪除新增 `CapabilityProductsDelete`，預設不授予（D75，刪除不可逆）。宣告表仍須涵蓋所有方法，缺漏不能啟動。
- social、media、seller 的 `<模組>DelegatedService` 在下次改到該模組的代行時照同形收斂。

## 理由

取捨：B 要改 API 規範與一份已接受 ADR 的一項，並重做 catalog 的代行 handler（`delegated.go` 約 490 行大多刪除）；換來的是代行能力不再靠逐支鏡像，落差從結構上消失，website 只剩一個 repo 與一個編輯器。現在改沒有重工：`CatalogDelegatedService` 尚未掛載，website 代行商品頁本來就在 B4-6b2 取代。A、C 的成本隨每個新方法累積。

## 預期結果

- catalog 對外只剩店主與代行共用的一支 service，代行能力由宣告表決定。
- website 代行商品頁與賣家頁用同一個 repo 與編輯器，`/adm/api/products/**` 的逐方法 route 刪除。

## 後續

- 已完成於 B4-6b2：契約、interceptor、能力與 API 規範 §二的改寫。
- social、media、seller 的收斂：觸發條件為下次改到該模組的代行功能。

## 撤銷條件

- 代行者必須看到與店主不同的資料形狀，且無法以權限或欄位遮蔽表達。
- 合規要求代行請求走獨立端點（例如獨立的網路邊界或稽核閘道）。

## 相關

- `docs/adr/2026-12-08-delegation-module-consolidated.md`（代行 Connect 段）
- 決策簡報：主 session scratchpad `b4-6b2-brief.md`，未進版控；要點已摘於本檔
- Stripe Connect：https://docs.stripe.com/connect/authentication
- Shopify collaborator accounts：https://help.shopify.com/en/manual/your-account/users/roles/collaborator-accounts
- Google AIP-134、154、155：https://google.aip.dev/134 、https://google.aip.dev/154 、https://google.aip.dev/155

## 修訂：seller 收斂的觸發（2026-12-17）

B8 步驟 2b5a1 讓代行商品編輯器讀店家幣別，觸發 seller 的收斂：`SellerAppService` 接受代行 session，`GetMyStore` 歸 `CapabilityStorefrontRead`，其餘方法宣告為代行不可用（Will 2026-12-17，簡報 `git show 92354b7f5:./backend/docs/plans/2026-12-16-b8-ordering/delegated-store-currency-brief.md`）。店主能力表與代行宣告表是否合併另議。
