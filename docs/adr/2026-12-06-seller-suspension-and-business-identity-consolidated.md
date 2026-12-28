# 單體裡的賣家停權檢查、能力授權與業務身分傳遞（整合版）

| 項目 | 值 |
|---|---|
| 狀態 | accepted（整合並取代 `2026-09-29-seller-suspension-and-business-identity-in-monolith.md` 的原決策與 6 則修訂；原檔保留歷史）；§3 的帳號停權歸屬由 `2026-12-28-moderation-owns-review-and-enforcement-consolidated.md` 取代 |
| 領域 | seller |
| 日期 | 2026-12-06 |
| 影響範圍 | `backend/internal/httpapi`、`backend/internal/modules/{seller,buyer,social,crm,accountsuspension}`、`backend/internal/legacy/gatewayproxy`、gateway 的 `authz`／`storeid`／`buyerid` |
| 取代 | `2026-09-29-seller-suspension-and-business-identity-in-monolith.md`（原檔亦取代 `2026-09-18-seller-capability-authorization.md` 之 D3、D4 與 2026-08-19-identity-current-store-id-rpc（已刪除，見 git 歷史）） |
| 計畫 | `git show daf9601ae:./backend/docs/plans/2026-09-29-a3-buyer-seller.md`（決定第 2 項，步驟 1、7） |

> 本檔整合 `2026-09-29-seller-suspension-and-business-identity-in-monolith.md` 的原決策與其 6 則修訂；已隨時間刪除的過渡細節（例如已刪除的 pricebook gateway 路由、已刪除的 `legacy/accountservice` `SuspendAccount`）不保留，歷史見原檔。

## 脈絡

- 公司時期，賣家停權與 `store_id`／`buyer_id` 解析放在 gateway 並依賴 Redis 快取與 fail-open 預設；將 `buyer`、`seller` 搬進單體並將對外入口移至 `backend/internal/httpapi` 後，單體處理請求時與 Postgres 在同一程序內，不再需要為了省跨服務 RPC 而依賴 Redis 旗標與寬鬆放行。
- 過渡期間，尚未改寫成 Go 的模組（Java 剩餘服務）仍透過 `backend/gateway/` 的 REST 路由提供服務，這些 handler 仍需要單體傳遞呼叫者已解析好的業務身分與賣家能力集合。

## 考慮過的方案

| 題目 | 基準（採用） | 被否決方案與原因 |
|---|---|---|
| 停權檢查 | 授權在處理請求的程序內以權威 DB 判斷，錯誤時 fail-closed（OWASP ASVS V4、Google `PERMISSION_DENIED`） | 沿用 Redis 標記＋fail-open（故障窗口內停權賣家恢復能力）；放進 token（停權無法即時生效） |
| 尚未搬遷模組的業務身分傳遞 | 單體入口查詢一次，透過受信任內部 header 傳給 gateway（`identity propagation`），缺漏或違法值 fail-closed | gateway 經 legacy gRPC 回呼＋60 秒 Redis 快取（stint 換新後有 60 秒過期窗口） |
| 能力推導單一來源 | 擁有規則的 `seller` 模組計算可用能力集合後放入 header，gateway 僅檢查成員資格 | gateway 依 `X-Seller-Suspended` 自推白名單（等待刪帳等狀態會被誤放行營業類能力） |

## 決策

### 1. 單體的「宣告＝掛載」與賣家能力授權

- **專屬賣家服務（`SellerAppService`）**：每個方法在 `backend/internal/httpapi/seller` 宣告表（key 為生成的 procedure 常數）宣告所需能力（粗粒度能力 `seller.Cap*`、保留「宣告＝掛載」與賣家／管理員能力分離），並於 `NewHandler` 啟動時雙向核對 service descriptor（缺宣告或指向無效方法即啟動失敗）。interceptor 呼叫 `seller.ActingStore` 將店家放進 `ctx`，錯誤時 fail-closed。
- **跨身分共用服務（`SocialAppService`、`CrmAppService` 等）**：
  - 宣告表放於 `backend/internal/httpapi/<模組>/declaration.go` 並在啟動時雙向核對 descriptor，逐方法列明所需 `seller.Cap*` 或明確的豁免理由（如「依資源歸屬推導」或「僅買家身分」）；不掛 interceptor，改由模組在每個店家身分寫入／專屬讀取入口（包含帳號路徑與管理員代行路徑）以 `seller.Authorize` 執行檢查，並由測試（如 `TestOwnerDeclarationsMatchTheModuleChecks`）保證宣告與模組實際反應一致。
  - 停權時能力分類：新增／營業類能力（`CapMarketing`）被停權擋下；收縮類能力（`CapContentContract`，含店主讀自己的內容以便下架刪除）放行；`CrmAppService` 全部方法屬 `CapMarketing`，停權時整體被擋。
- **能力探索與錯誤回應**：
  - `GetMyStore` 回傳 `repeated CapabilityStatus { capability, active, missing }`，讓 client 事前得知各能力狀態；伺服器仍逐方法強制驗證。
  - 賣家停權拒絕回 `permission_denied` ＋ `ErrorInfo.reason = SELLER_SUSPENDED`（見 `docs/adr/2026-09-25-api-error-model.md` D10）；非停權的前置條件缺漏（如等待刪帳、KYC 未核准）回 `failed_precondition` ＋ `SELLER_REQUIREMENT_MISSING`（metadata 帶 `missingRequirements`）。

### 2. 過渡期轉發 gateway 的身分與能力 header

- 單體轉發已登入請求給 gateway（`backend/internal/legacy/gatewayproxy`）時，入口查詢並帶上 `X-Buyer-Id`、`X-Store-Id`、`X-Seller-Suspended` 與 `X-Seller-Capabilities`（啟用的動作類能力集合，不含 `PUBLIC_LISTING`）；查詢失敗時不轉發（fail-closed）。
- gateway 的 `buyerid`／`storeid` resolver 回答呼叫者自己時讀 header（查他人的帳號才走 RPC），`requireSeller` 只檢查所需能力是否在 `X-Seller-Capabilities` 集合內（缺少、空值或未知能力直接拒絕）；gateway 自有的 Redis 快取與 `authz/policy.go` 能力推導已刪除。
- 這組 header 只存在於單體 → gateway，隨階段 C 刪除 gateway 與 `internal/legacy/gatewayproxy` 時一併刪除。

### 3. 帳號停權與賣家停權的分界

- `seller` 模組只管理店家層的措施與停權推導；帳號層的停權由獨立模組 `accountsuspension` 擁有（`docs/adr/2026-10-29-account-suspension-and-moderation.md`），「擁有商店的帳號不得被帳號停權（`ACCOUNT_HAS_STORE`）」於該處執行，帳號停權不會對店家建立措施。
- `social` 的店家身分入口改向 `seller` 查能力，店家停權與關店並為代行排程取消的觸發點。
- 舊賣家會員分級維度不保留，已隨範圍裁切刪除。

## 後果與重新評估

- 單體每個賣家請求與每個轉發至 gateway 的登入請求多一到兩次同 DB 索引讀取。
- B 階段改寫 Java 服務時，原 Java 側的結帳／上架 fail-closed 保底改為直接呼叫 `seller` 模組的公開 API。
- **重新評估**：未來若開放多店或店員模型（推翻 `docs/adr/2026-06-29-identity-defer-store-entity.md` 一人一店前提），`store_id` 須改由 client 指定並於伺服器驗證授權；賣家條款若定出帳號停權對店家的連動效果，屆時另行接線。
