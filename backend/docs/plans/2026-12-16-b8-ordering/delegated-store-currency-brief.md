# 決策簡報：代行後台怎麼取得店家幣別（B8 2b5a1）

## 前提題
- 問題：商品編輯器在新增商品時需要店家幣別（D17：價格的幣別必須等於店家幣別；編輯器也需要它決定顯示與輸入精度）。店主經 `SellerAppService.GetMyStore` 讀到 `Store.currency_code`；代行後台（`/adm/[storeId]/products/new`）的 `fetchMyStore` 在 `website/lib/seller-data/delegated-repos.ts:91` 寫死成拋錯，代行 Connect 只接受 `SellerCatalogAppService`。
- 被改的程式沒有排定重寫或刪除。
- 約束：代行與店主共用同一支資源 service、逐方法宣告能力，缺漏不能啟動（REAL：ADR `docs/adr/2026-12-10-delegated-access-same-resource-service.md`）；成功的讀取不稽核、被拒的讀取寫 FAILED（REAL：ADR `docs/adr/2026-12-08-delegation-module-consolidated.md`）；`Target` 是 session 與稽核列的凍結快照（REAL：`delegation/db/schema.sql` 的 `target_store_name`）；seller 在「下次改到代行功能」時要收斂成共用 service 的形狀（REAL：ADR 2026-12-10 第 34、48 行）；`SellerAppService` 已有店主能力的逐方法宣告表（`httpapi/seller/declaration.go`）；能力 `CAPABILITY_STOREFRONT_READ`／`AUDIT_ACTION_STOREFRONT_READ` 已存在但沒有方法使用（`delegation.proto:25`、`:35`）。
- 下一步 2b5b 讓商品編輯器選運送設定檔：代行編輯器屆時要讀店家的設定檔清單，那是只有店家看得到的資料。
- 先前的推論被推翻：實作者提的「Target 加即時欄位」會在快照訊息裡混進即時資料；「Target 加快照欄位」把店家設定複製進稽核表。兩者都是繞開「代行讀不到店家」這個真正的缺口。

## 業界基準
- Shopify collaborator 帳號（代行的對應物）用同一個後台，依店家授予的權限逐區塊開放；例如要管運送設定檔需要「View products」與「Manage settings」（[Collaborator accounts](https://help.shopify.com/en/manual/your-account/users/security/collaborator-accounts)）。也就是代行者讀店家設定走的是同一套 API，只是受權限控管，沒有另一條旁路。
- Shopify 商品變體輸入的 `price`／`compareAtPrice` 不帶幣別，以店家幣別計（[ProductVariantsBulkInput](https://shopify.dev/docs/api/admin-graphql/latest/input-objects/ProductVariantsBulkInput)）；Etsy 新 listing 以店家幣別計價（[List items in your preferred currency](https://help.etsy.com/hc/articles/360000336747)）。兩家的編輯器都要先知道店家幣別，跟本 repo 一樣。
- repo 內：代行共用同一支 service、逐方法宣告（ADR 2026-12-10），本身就是這個模式。

## 選項
| 選項 | 做法 | 取捨 | 何時是錯的 |
|---|---|---|---|
| A（建議） | `SellerAppService` 比照 `SellerCatalogAppService` 接受代行 session：每個方法都在宣告表上，`GetMyStore` 歸既有的 `CapabilityStorefrontRead`（照店家的代行授權；沒授予時編輯器顯示既有的載入失敗畫面），其餘方法（開通、KYC、收款等）宣告為代行不可用；website 代行 repo 的 `fetchMyStore` 改走同一支 client | 與 ADR 2026-12-10 和 Shopify collaborator 同構；不加 RPC、不加表；之後代行要看店家其他設定只需改宣告。代價：`SellerAppService` 約 33 個方法都要進代行宣告表，大多標為代行不可用，且與店主能力表並存兩張逐方法表（新增方法時兩張都要改；合併兩表另議） | 若代行原則上就不該看到店家資料（例如隱私規定只讓代行碰商品） |
| B | 在 `Target` 加即時查詢的 `currency_code` | 改動小；但把即時資料混進凍結快照，列表 API 要批次查 | 只要代行還會需要第二項店家設定就是錯的（2b5b 就需要設定檔清單） |
| C | `Target` 加快照欄位 `target_currency`（sessions、audit_logs 各加一欄） | 與店名快照一致；但店家設定被複製進稽核表 | 店家換幣別（整店換算）後，進行中的 session 會拿舊值 |
| D | catalog 回應帶店家幣別（例如新增一支 catalog RPC） | 不碰 seller；但新增 RPC | 幣別屬於店家而不是商品目錄時就是錯的（D17 已定在店家層） |
| E | `PublicStore` 加 `currency_code`，代行經 `SellerPublicService.GetStore` 讀（買家看到的價格本來就是這個幣別） | 不改代行、不加 RPC | 編輯器需要只有店家看得到的設定時就不夠（2b5b 的設定檔清單），屆時仍要做 A |

## 建議
A。依據：ADR 2026-12-10 已決定 seller 在下次改到代行時收斂成共用 service，本次就是那個觸發點；Shopify collaborator 也是同一套 API 加權限。E 是正確但只解決幣別，2b5b 立刻需要 A；B、C、D 與 ADR 牴觸。

審查：一輪獨立審查，findings 6（blocking 0），修 6。
