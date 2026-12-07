# 賣家能力權限層：粗粒度能力、前置條件與伺服器回報（整合版）

| 項目 | 值 |
|---|---|
| 狀態 | accepted（整合並取代 `2026-09-18-seller-capability-authorization.md` 的原決策與 4 則修訂；原檔保留歷史） |
| 領域 | seller |
| 日期 | 2026-12-08 |
| 決定者 | Will（D1–D9 2026-07-11 ~ 2026-08-02；修訂 2026-10-08、2026-10-28、2026-11-13、2026-12-07） |
| 影響範圍 | `backend/internal/modules/seller/internal/model`（`Capability`、`CapabilitiesOf`、`Authorize`）、`backend/gateway/internal/authz`、`backend/gateway/internal/router`、`api/hawkr/seller/v1alpha1/seller.proto`（`SellerCapability`、`SellerRequirement`） |
| 取代 | `2026-09-18-seller-capability-authorization.md` |
| 相關 | 停權傳播與 Redis fail-open（原 D3、D4、D7）由 `docs/adr/2026-12-06-seller-suspension-and-business-identity-consolidated.md` 決定；收款開通由 `docs/adr/2026-11-13-payment-onboarding-provider-port-stripe.md` 決定 |

> 本檔整合舊檔至今有效的決定；各段的原始方案比較與歷史脈絡見舊檔。

## 脈絡

賣家停權要落地時，沒有任何「這個賣家能不能做這件事」的單一問答點：賣家 gating 散在各路由群組與 handler 內的分流，逐路由補 `if suspended` 會產生上百個散點，而且沒有 SSOT 可以驗證有沒有漏掛。之後又出現第二個維度：能力要不要授予，除了生命週期與停權，還看開通狀態；client 拿到「沒有這個能力」時也需要知道缺什麼。

## 決定

### D1：宣告＝掛載合一

能力是掛載賣家路由或宣告 Connect 方法時的必填參數（gateway `requireSeller(cap)`；單體每個方法宣告需要的能力），編譯期強制，「guard 不在鏈上」與「宣告表漏條目」兩類風險在型別層消除。未採：逐路由散點檢查、獨立中央表加群組 guard、handler 內各自判斷。

### D2：語意分組的粗粒度能力

一個能力涵蓋「一類事」，不是每路由一個 token，也不是只看賣家狀態的布林值。能力是授權概念，不進 CodeMeta；對外契約是 proto `SellerCapability`，gateway 的 token 與單體的 `model.Capability` 由 `TestCapabilityTokensMatchGateway` 對齊。

### D3：前置條件維度，狀態與缺的條件由伺服器回報

- 業界基準（Stripe Connect 的 capability 加 requirements、Adyen 的 capability 加 problems）：伺服器一個推導點 `model.CapabilitiesOf(store)` 產出每個能力的 `{active, missing}`，`missing` 是 `SellerRequirement`，依列舉的數字順序；client 只照著畫，伺服器逐方法再擋。停權、等待刪除與開通狀態都是「缺的條件」，不是另一套機制。
- 條件互不重疊：`STORE_ACTIVE` 是店家沒有關閉，`NOT_PENDING_DELETION` 是沒有進入刪除，`NOT_SUSPENDED` 是沒有停權。
- `ONBOARDING_COMPLETE`（proto 值 3）是「平台審核核准，而且收款帳戶的轉帳能力 active」，由 view `seller.store_requirement_flags` 的 `kyc_approved` 與 `transfers_active` 決定；Go 只做能力對條件的對應（`needs`），不重算條件。開通任務清單（`GetMyOnboarding`）讀同一組來源欄位，一致由 integration 測試鎖住。
- 需要 `ONBOARDING_COMPLETE` 的只有狀態 `CAP_PUBLIC_LISTING`；沒有任何動作類能力取決於它。
- `CAP_PUBLIC_LISTING` 是狀態不是動作：缺的條件就是 `MissingExposure`，只出現在 `GetMyStore.capabilities`，方法不能宣告它，也不進 gateway 的能力 header。`MissingExposure` 仍是探索、目錄、結帳與可曝光公告共用的內部規則。
- `Authorize` 的拒絕：已關閉 `not_found`；停權 `permission_denied`＋`SELLER_SUSPENDED`；其他前置條件沒有滿足 `failed_precondition`＋`SELLER_REQUIREMENT_MISSING`，ErrorInfo.metadata 的 `missingRequirements` 是缺的條件（值名不加前綴，依列舉數字由小到大以逗號連接）。條件沒有推導過的店家一律拒絕。
- 新的前置條件（例如優惠券、金流）同樣加進能力，不另建機制。
- 未採：閘門只看平台審核（店家可能曝光卻收不了款）；看 Stripe `charges_enabled`（v2 recipient 帳戶沒有這個欄位）；Go 算完寫回欄位（寫入時機要與來源同步，機制較重）。

### D4：wildcard 死代理刪除

沒有 wildcard 路由，`engine.Routes()` 的枚舉才等於完整攻擊面，deny-by-default 才能由機器驗證。

### D5：seller `Capability` 與 admin `AdminCapability` 分成兩型兩 registry

合併後，一條賣家路由誤宣告 admin token 不會在啟動時失敗，deny-by-default 的保證被靜默削弱。

## 已作廢

- 原 D3、D4、D7（停權經 Redis 傳到 gateway、非對稱 fail-open、tier 維度）：由 `2026-12-06-seller-suspension-and-business-identity-consolidated.md` 取代。
- 原 D6（ai-service 孤兒 HTTP 端點）：死碼清除已執行。
- 原 D8（pricebook 市場行情歸 `CAP_MARKETING`）：pricebook 已依 `2026-10-27-general-ecommerce-scope-cut` D1 刪除。
- `CAP_SHIPPING_SETUP`（2026-10-08 新增，2026-12-07 刪除）：它對 `ONBOARDING_COMPLETE` 的要求來自 PayUni 物流子商店建置，PayUni 物流已依 `docs/adr/2026-11-15-fulfillment-seller-managed-shipping.md` 的 2026-11-24 修訂與 B3 計畫 R6 退場。賣家運費設定寫入用 `CAP_STOREFRONT_WRITE`。proto 值 14 與名稱保留（`reserved`），不重用。

## 後果

- 新增賣家路由或方法不給能力就編譯不過。
- client 不自行推導能力或條件，只讀伺服器回報的 `{active, missing}`。
- 刪除能力時保留 proto 編號與名稱，並同步 gateway token、單體常數與 `needs` 表。
