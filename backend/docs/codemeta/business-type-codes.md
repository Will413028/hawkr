# 業務類型碼

相對固定的分類/類型值。新增或修改需通知前後端同步。

---

## AccountType

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: gateway 與還沒搬進單體的舊服務（單體的入口以 `X-Account-Type` 帶給 gateway，legacy 的 AccountService 回傳）
- **DB 儲存欄位**: 無（帳號的角色存在 identity 的 `account_roles`）
- **說明**: 舊契約的帳號類型：角色的 bitmask，管理員是 4。擁有者是 identity（遷移計畫 A2；ADR `2026-09-25-codemeta-retirement.md` 過渡第 1 步），值由 `internal/legacy` 從角色換算，本表只是投影，不得單獨修改（`TestLegacyAccountTypeMatchesCodeMeta`）
- **特殊方法**: 無（business helper 見 common-core `helper/AccountTypeRules`，依[踩坑與變遷紀錄.md](./pitfalls-and-change-history.md) 教訓 2）

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| BUYER | BUYER | 1 | 買家 | 一般消費者 |
| SELLER | SELLER | 2 | 賣家 | 商家 |
| SELLER_AND_BUYER | SELLER_AND_BUYER | 3 | 買賣雙重身份 | 同時擁有買家與賣家權限 |
| ADMIN | ADMIN | 4 | 管理員 | 系統管理員 |

---

## AppType

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: gateway, payment, aftersales
- **DB 儲存欄位**: payment_transactions.app_type、refund_tasks.app_type（存 Value）
- **說明**: 請求所屬的 App 身份，決定 PayUni 回調完成後 deep link / web URL 該指向買家版或賣家版。與 `AccountType` 為不同維度：`AccountType` 是 JWT 帳號權限類別（含 `SELLER_AND_BUYER`、`ADMIN`），`AppType` 是運行時這個請求是從哪個 App / 網頁發起的二元選擇。
- **特殊方法**: 無（fallback 規則：proto 欄位為空字串時，service 端視為 `BUYER` 以維持向下相容）
- **編碼選擇**: Value 採字串（同 OrderCancelByRole 慣例）。

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| BUYER | BUYER | BUYER | 買家 | 買家版 App / 買家版網頁 |
| SELLER | SELLER | SELLER | 賣家 | 賣家版 App / 賣家版網頁 |

---

## PaymentMethod

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: payment, order
- **DB 儲存欄位**: payment_transactions.payment_type（VARCHAR(4)，存 Value）、orders.payment_method（存 Value）
- **說明**: 支付方式
- **編碼區段**:
  - `2001~2099`：PayUni 對應方式（與 PayUni `PaymentType` 參數對齊）
  - `2900+`：內部方式（不呼叫 PayUni，例：零元訂單全額折抵）

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| CREDIT_CARD | CREDIT_CARD | 2001 | 信用卡 | 信用卡一次付清 |
| APPLE_PAY | APPLE_PAY | 2002 | Apple Pay | Apple 行動支付 |
| GOOGLE_PAY | GOOGLE_PAY | 2003 | Google Pay | Google 行動支付 |
| ZERO_AMOUNT | ZERO_AMOUNT | 2900 | 零元訂單 | 全額折抵後無需付款，不呼叫 PayUni 直接標 PAID（見 05-支付服務設計書 §2A.1（已刪除）） |

---

## ShippingMethod

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: product, order, cart, shipping
- **DB 儲存欄位**: orders.shipping_method（存 Value）、product_sku.shipping_method JSONB .type（存 Value）
- **說明**: 運送方式

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| TAQBIN | TAQBIN | 3001 | 黑貓宅急便 | 宅配到府 |
| SEVEN_ELEVEN_STORE_PICKUP | SEVEN_ELEVEN_STORE_PICKUP | 3002 | 7-11店到店 | 超商門市取貨 |
| MERCHANT_DELIVERY | MERCHANT_DELIVERY | 3005 | 商家自行配送 | RFQ 訂單的站外業者自行出貨，平台不安排物流，無外部 provider API |

---

## ShippingType

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: shipping, order
- **DB 儲存欄位**: seller_shipment_settings.shipping_type（存 Value）
- **說明**: 物流大類分類。獨立於 ShippingMethod（後者為具體物流商）：本枚舉表達「超商 C2C / 宅配到府」這個上層分類，供 onboarding 設定與 PayUni 對接時的分流判斷使用。
- **歷史背景**: 2026-04-08 從 `services/java/shipping-service/.../ShippingTypeCode.java` plain Java constant class 升級為 CodeMeta。原值（CVS_C2C / HOME_DELIVERY）為內部分類常數，雖字面與 PayUni 部分 API 一致，但屬於本系統內部分類，故統一數字化。號段 3651-3654（避開 OnboardingStatus 已佔的 3601-3605），其中 3653 空缺。
- **特殊方法**: 無

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| HOME_DELIVERY | HOME_DELIVERY | 3652 | 宅配到府 | 宅配 / 黑貓等到府配送 |
| MERCHANT_DELIVERY | MERCHANT_DELIVERY | 3654 | 商家自送 | 商家自有配送流程，對應運送方式 3005（RFQ 訂單的站外業者自行出貨） |

---

## ShippingTemperature

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: product, order, cart, shipping
- **DB 儲存欄位**: orders.delivery_temp（存 Value）、product_sku.shipping_method JSONB .temperature（存 Value）
- **說明**: 運送溫層
- **特殊方法**: 無（原 compatibleShippingTemps 為 0 caller 死碼，依[踩坑與變遷紀錄.md](./pitfalls-and-change-history.md) 教訓 2 已刪除）

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| AMBIENT | AMBIENT | 3201 | 常溫 | 常溫運送 |
| CHILLED | CHILLED | 3202 | 冷藏 | 冷藏運送 |
| FROZEN | FROZEN | 3203 | 冷凍 | 冷凍運送 |

---

## ShippingFeePayer

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: product, order, shipping
- **DB 儲存欄位**: orders.shipping_fee_payer（存 Value）、product_sku.shipping_method JSONB .feePayer（存 Value）
- **說明**: 運費負擔方

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| BUYER | BUYER | 3101 | 買方 | 由消費者支付 |
| SELLER | SELLER | 3102 | 賣方 | 商家吸收運費 |

---

## ShippingArea

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: order, shipping
- **DB 儲存欄位**: orders.shipping_area（存 Value）
- **說明**: 配送區域

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| MAIN_ISLAND | MAIN_ISLAND | 3401 | 本島 | 台灣本島 |
| OFFSHORE_ISLAND | OFFSHORE_ISLAND | 3402 | 離島 | 離島地區 |

---

## WeightUnit

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: product, order, shipping
- **DB 儲存欄位**: product_sku.unit（存 Value）
- **說明**: 商品重量單位

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| KG | KG | 3301 | 公斤 | 千克 |
| CATTY | CATTY | 3302 | 台斤 | 台斤=600公克 |
| GRAM | GRAM | 3303 | 公克 | 公克 |

---

---

## IssuerType

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: coupon
- **DB 儲存欄位**: coupon_templates.issuer_type（存 Value）
- **說明**: 優惠券發行者類型

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| ADMIN | ADMIN | 1 | 平台管理員 | 平台 Admin 發行 |
| SELLER | SELLER | 2 | 賣家 | 賣家發行 |

---

---

## RefundReason

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: order
- **DB 儲存欄位**: refund_requests.reason（存 Value）
- **說明**: 退款/退貨原因

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| DEFECTIVE | DEFECTIVE | 5001 | 商品瑕疵 | 商品本身問題 |
| WRONG_ITEM | WRONG_ITEM | 5002 | 寄錯商品 | 出貨錯誤 |
| NOT_AS_DESCRIBED | NOT_AS_DESCRIBED | 5003 | 與描述不符 | 與商品頁描述不同 |
| CHANGE_OF_MIND | CHANGE_OF_MIND | 5004 | 改變心意 | 個人因素 |
| OTHER | OTHER | 5005 | 其他原因 | 其他退款原因 |

---

## FinancialLogType

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: order
- **DB 儲存欄位**: financial_logs.type（存 Value）
- **說明**: 財務流水紀錄類型

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| RECEIPT | RECEIPT | 1 | 收款 | 訂單付款收入 |
| REFUND_ORIGINAL | REFUND_ORIGINAL | 2 | 退款（原路） | 退款至原支付管道 |
| REFUND_COUPON | REFUND_COUPON | 3 | 退款（優惠券） | 退款為優惠券 |

---

## AssetReferenceType

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: No
- **使用服務**: media
- **DB 儲存欄位**: media_asset.ref_type / asset_reference.ref_type（存 Value）
- **說明**: 多媒體資產引用來源類型

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| PRODUCT | PRODUCT | 7101 | PRODUCT | 商品展示圖片引用 |
| PRODUCT_DESC | PRODUCT_DESC | 7102 | PRODUCT_DESC | 商品描述圖片引用 |
| SELLER_LOGO | SELLER_LOGO | 7103 | SELLER_LOGO | 賣家 logo 引用 |
| SELLER_COVER | SELLER_COVER | 7105 | SELLER_COVER | 賣家封面圖片引用 |
| IDENTITY_VERIFICATION | IDENTITY_VERIFICATION | 7106 | IDENTITY_VERIFICATION | 使用者實名驗證圖片引用 |
| CHAT_MESSAGE | CHAT_MESSAGE | 7107 | CHAT_MESSAGE | 聊天訊息圖片引用 |
| POST | POST | 7108 | POST | 貼文圖片引用 |
| BANNER | BANNER | 7109 | BANNER | Banner 圖片引用 |
| AFTERSALE | AFTERSALE | 7110 | AFTERSALE | 售後證據照片引用 |
| CERTIFICATION | CERTIFICATION | 7111 | CERTIFICATION | 商家認證文件引用 |
| BUYER_AVATAR | BUYER_AVATAR | 7112 | BUYER_AVATAR | 買家頭像引用 |
| ORDER_RECEIPT | ORDER_RECEIPT | 7113 | ORDER_RECEIPT | 買家確認收貨上傳照片引用 |
| AI_STYLE | AI_STYLE | 7114 | AI_STYLE | AI 修圖風格縮圖引用 |
| ORDER_REVIEW | ORDER_REVIEW | 7115 | ORDER_REVIEW | 訂單評論圖片引用 |
| GOVERNANCE_EVIDENCE | GOVERNANCE_EVIDENCE | 7118 | GOVERNANCE_EVIDENCE | 商家治理檢舉/申訴佐證圖片引用（seller_violation_reports.evidence_asset_ids / seller_violations.appeal_evidence_asset_ids） |
| RECIPE | RECIPE | 7119 | RECIPE | 食譜主圖引用 |
| INVOICE_DOCUMENT | INVOICE_DOCUMENT | 7120 | INVOICE_DOCUMENT | 電子發票／折讓單 PDF 引用（invoice-service 經 media-service `ServerUploadSecureAndFinalize` 寫入 `secure/invoice_document/` 前綴，僅供三條 PDF 下載端點以 `GetSecureAssetInternal` 取用；58 §8.1） |
| SELLER_PROSPECT_LOGO | SELLER_PROSPECT_LOGO | 7122 | SELLER_PROSPECT_LOGO | 站外業者 logo 引用（seller_prospects.logo_key；與正式賣家的 SELLER_LOGO 分開，兩者的 owner 表與生命週期不同） |
| SELLER_PROSPECT_COVER | SELLER_PROSPECT_COVER | 7123 | SELLER_PROSPECT_COVER | 站外業者封面圖片引用（seller_prospects.cover_key；同上，不與 SELLER_COVER 共用前綴） |
| OTHER | OTHER | 7199 | OTHER | 未分類圖片引用 |

> Media Service 的 `ref_type` 對外契約只允許傳 `Value`，例如 `7101`、`7103`、`7111`。
>
> ⚠️ **但本 enum 的 `Code` 不是純命名——它決定 R2 上的實體儲存路徑**，改 `Code` 等同於改儲存位置：
>
> ```
> {public|secure}/{Code.toLowerCase()}/{accountId}/{yyyyMMdd}/{filename}
> ```
>
> 產生點唯二：`AbstractStorageService.generateFinalObjectKey`（`AssetReferenceType.fromValue(refType).code().toLowerCase()`）與 `MediaAssetService`（同一行形狀）；08 號設計書 §4.1 的 `{category}` 段即指此。
>
> 因此改動任一列的 `Code` 前必須先確認：**新舊前綴會分岔**（舊物件留在舊前綴下、新物件寫到新前綴），DB 既有的 `objectKey` 值不會跟著變，且舊前綴下沒有 `asset_reference` 的物件是 media GC 的刪除目標。
>
> 這正是 #2199 的成因：`SELLER_LOGO`（7103）原先 `Code` 寫成 `USER_AVATAR`，賣家 logo 因而長期存進 `public/user_avatar/`。修正 `Code` 已止血（`4210d2c1f`），存量處置見該票。
>
> **擁有者（B1-5 之後）**：單體的 Go media（`internal/modules/media`）不使用 `ref_type`——擁有者模組以資產 ID 直接擁有資產，Go 的 `ref_type.go` 已隨 B1-5 刪除。這組值只剩舊契約（`pkg/media`、Java media-service）使用，凍結到對應呼叫端搬遷、Java media 退場時刪除：
>
> - 擁有者是 Java media（只有 Java 服務呼叫，沒有任何 Go 呼叫端）：`PRODUCT`（7101）、`PRODUCT_DESC`（7102）、`AFTERSALE`（7110）、`BUYER_AVATAR`（7112）、`ORDER_RECEIPT`（7113）、`OTHER`（7199）。
> - 舊 Go 服務仍帶它呼叫 Java media：`SELLER_LOGO`、`SELLER_COVER`、`IDENTITY_VERIFICATION`、`CERTIFICATION`、`GOVERNANCE_EVIDENCE`、`SELLER_PROSPECT_LOGO`、`SELLER_PROSPECT_COVER`（seller-service）、`CHAT_MESSAGE`（im-service）、`AI_STYLE`（ai-service）、`ORDER_REVIEW`（review-service）、`INVOICE_DOCUMENT`（invoice-service）；各服務搬進單體或改寫時退場。
> - 沒有任何呼叫端：`POST`（7108）、`BANNER`（7109）、`RECIPE`（7119），隨 Java media 退場時刪。

---

## CertificationType

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: product, gateway
- **DB 儲存欄位**: `product_certification_application.certification_type`（INTEGER，存 Value；值域由 `ck_pca_cert_type` 約束為 `BETWEEN 3701 AND 3706`）；`product_certification_review_event.certification_type`（INTEGER，存 Value 快照）。⚠️ 2026-08 之前本欄為「無」——當時本值域只出現在查驗端點的請求參數與 `product.certifications` JSONB 的 `name` 欄，#2755 起才落成獨立欄位
- **說明**: 農產品認證類型
- **🔴 值域改動的連帶義務**: `ck_pca_cert_type` 是本值域**刻意的第二份拷貝**（範圍式 CHECK），而 `generate.sh` **不會碰 SQL**、也沒有任何 gate 守著它。新增認證類型時**必須在同一個 PR 內補一支 `V{N+1}__*.sql` 放寬該 CHECK 的上界**，否則新代碼寫入時 DB 直接以 `23514` 拒絕，而錯誤訊息不會告訴你是 CodeMeta 漂移。
- **相關設計書**: [19 農業認證申請與審核](../detailed-design/19-certification-verification-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| ORGANIC | ORGANIC | 3701 | 有機農產品 | 有機農業認證 |
| TAP | TAP | 3702 | 產銷履歷 | 產銷履歷追溯 |
| CAS | CAS | 3703 | CAS 優良農產品 | CAS 認證 |
| HACCP | HACCP | 3704 | HACCP 認證 | HACCP 食品安全認證 |
| ISO | ISO | 3705 | ISO 認證 | ISO 國際認證 |
| GMP | GMP | 3706 | GMP 認證 | GMP 良好製造規範 |

> Product Service 的 `VerifyCertificationRequest.type` 對外契約只允許傳 `Value`，例如 `3701`、`3702`、`3703`。`Code` 僅供 enum 常數命名與文件閱讀。
> 目前只有 `ORGANIC`、`TAP`、`CAS` 支援線上驗證；`HACCP`、`ISO`、`GMP` 會回傳「此認證類型暫不支援線上驗證」。

---

## StagedTokenScope

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: media
- **DB 儲存欄位**: 無（JWT claim）
- **說明**: 多媒體上傳 Staged Token 用途範圍

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| MEDIA_UPLOAD_SESSION | MEDIA_UPLOAD_SESSION | 7201 | MEDIA_UPLOAD_SESSION | 公開上傳會話 Token |
| MEDIA_SECURE_UPLOAD | MEDIA_SECURE_UPLOAD | 7202 | MEDIA_SECURE_UPLOAD | 機敏上傳會話 Token |

> **擁有者（B1-7）：已退場**。Go media 的 staged token 是不透明隨機字串，只存 SHA-256（`media.staged_uploads`），沒有 JWT scope；公開與機敏由資產的 visibility 區分，不需要 7201、7202。這組值只剩 Java media-service 使用，隨它退場時刪除。

---

## AfterSaleResolutionType

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: aftersales
- **DB 儲存欄位**: aftersale_resolutions.resolution_type（存 Value）
- **說明**: 售後賣家決策處理方式

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| RETURN_REFUND | RETURN_REFUND | 1 | 同意退貨退款 | 買家退貨後退全額 |
| PARTIAL_REFUND | PARTIAL_REFUND | 2 | 部分退款 | 賣家自訂退款金額 |
| FULL_REFUND_NO_RETURN | FULL_REFUND_NO_RETURN | 3 | 全額退款（免退貨） | 免退貨直接全額退款 |
| COUPON_COMPENSATION | COUPON_COMPENSATION | 4 | 發放補償優惠券 | 發放賣家補償優惠券 |
| REJECT | REJECT | 5 | 拒絕售後 | 賣家拒絕售後申請 |
| INSPECTION_DEDUCTION | INSPECTION_DEDUCTION | 6 | 驗貨扣款 | 賣家確認收貨時依驗貨結果調整退款金額（僅接續 RETURN_REFUND 使用） |

---

## AfterSaleRejectReason

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: aftersales
- **DB 儲存欄位**: aftersale_resolutions.reject_reason（存 Value）
- **說明**: 售後拒絕原因

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| IMPROPER_STORAGE | IMPROPER_STORAGE | 9101 | 買家保存不當 | 商品因買家保存不當導致問題 |
| EXPIRED_CLAIM | EXPIRED_CLAIM | 9102 | 超過申訴時效 | 超過可申訴的時間限制 |
| INSUFFICIENT_EVIDENCE | INSUFFICIENT_EVIDENCE | 9103 | 證據不足 | 提供的證據不足以證明問題 |
| NORMAL_CONDITION | NORMAL_CONDITION | 9104 | 商品狀態正常 | 商品經確認狀態正常 |
| SELLER_NO_RESPONSE | SELLER_NO_RESPONSE | 9105 | 賣家逾時未回應 | 賣家未在處理期限內回應，由 `CaseProcessTimeoutWorker` 在 `timeout-policy=AUTO_REJECT` 下系統代為拒絕（§5.10） |
| OTHER | OTHER | 9199 | 其他原因 | 其他拒絕原因 |

---

## AfterSalePlatformDecisionOutcome

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: aftersales
- **DB 儲存欄位**: aftersale_platform_decisions.outcome（存 Value）
- **說明**: 平台申訴裁決結果（Phase 1 三種）；詳見設計書 §10.4.3

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| FULL_REFUND | FULL_REFUND | FULL_REFUND | 全額退款 | 平台裁定全額退款，不需退貨 |
| PARTIAL_REFUND | PARTIAL_REFUND | PARTIAL_REFUND | 部分退款 | 平台裁定部分退款，金額由 Admin 指定 |
| REJECT_APPEAL | REJECT_APPEAL | REJECT_APPEAL | 駁回申訴 | 平台駁回買家申訴，維持賣家原決策 |

---

## AfterSaleAppealEventType

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: aftersales
- **DB 儲存欄位**: aftersale_appeal_events.event_type（存 Value）
- **說明**: 售後申訴事件類型（供 timeline 展示）；詳見設計書 §10.4.4

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| APPEAL_SUBMITTED | APPEAL_SUBMITTED | APPEAL_SUBMITTED | 申訴提交 | 買家提交申訴 |
| DECISION_MADE | DECISION_MADE | DECISION_MADE | 平台裁決 | Admin 做出裁決 |
| AUTO_ESCALATED | AUTO_ESCALATED | AUTO_ESCALATED | 系統自動升級 | 賣家處理逾時，系統自動升級至 admin 仲裁（CaseProcessTimeoutWorker，§5.10） |

---

## AfterSaleResolutionSource

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: No
- **使用服務**: aftersales
- **DB 儲存欄位**: aftersale_resolutions.resolution_source（存 Value）
- **說明**: 售後處置決策來源（區分賣家自行處置 vs 平台裁決）；詳見設計書 §10.4.2

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| SELLER | SELLER | SELLER | 賣家決策 | 賣家自行處置（既有路徑，預設值） |
| PLATFORM | PLATFORM | PLATFORM | 平台裁決 | Admin 平台裁決產生的處置 |

---

## OrderCancelReason

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: order, aftersales
- **DB 儲存欄位**: orders.cancel_reason（存 Value）、seller_cancel_requests.reason（存 Value）
- **說明**: 訂單取消原因。涵蓋系統 / 賣家 / 買家三種觸發來源，編碼前綴區分：91xx 系統觸發、92xx 賣家觸發、93xx 預留買家觸發。買家自願取消未付款訂單時不寫此欄位（NULL），僅以 OrderCancelByRole=BUYER 區分。

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| PAYMENT_TIMEOUT | PAYMENT_TIMEOUT | 9101 | 付款逾時自動取消 | 系統排程：訂單超過付款期限未付款 |
| SHIPMENT_TIMEOUT | SHIPMENT_TIMEOUT | 9102 | 出貨逾時自動取消 | 系統排程：賣家未在 §5.9 處理期限內安排出貨 |
| SHIPMENT_CREATE_TIMEOUT | SHIPMENT_CREATE_TIMEOUT | 9103 | 建單逾時自動取消 | 系統排程：付款後超過寬限期仍無法建立物流單，重試上限後自動取消並退款（見 03 §8.11） |
| SELLER_SUSPENDED | SELLER_SUSPENDED | 9104 | 賣家停權 | 賣家被停權時系統批次取消其未付款訂單（連動 saga，見 46 §5） |
| FORCE_MAJEURE | FORCE_MAJEURE | 9201 | 天災因素無法配送 | 天災或不可抗力因素 |
| OUT_OF_STOCK | OUT_OF_STOCK | 9202 | 商品缺貨 | 庫存不足無法出貨 |
| QUALITY_ISSUE | QUALITY_ISSUE | 9203 | 商品品質問題 | 商品有品質問題不宜出貨 |
| SUGGEST_SPLIT | SUGGEST_SPLIT | 9204 | 建議買家拆單重下 | 建議買家拆成多張較小訂單重新下單（生鮮跨區常見場景）|
| OTHER | OTHER | 9299 | 其他原因 | 賣家自填原因，搭配 cancel_remark 顯示 |

---

## OrderCancelByRole

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: order
- **DB 儲存欄位**: orders.cancel_by_role（存 Value）
- **說明**: 訂單取消者角色。前端依此 role + cancel_reason 渲染差異化文案（見 [03 §5.3.3](../detailed-design/03-order-service-detailed-design.md#533-前端文案對照buyer-視角)）。Value 直接使用字串便於前端 switch case，與 AfterSaleAuditActor 的 numeric value 慣例不同（後者前端不可見）。

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| SYSTEM | SYSTEM | SYSTEM | 系統 | 系統排程自動取消（payment timeout / shipment timeout）|
| SELLER | SELLER | SELLER | 賣家 | 賣家透過售後申請取消（aftersales SellerCancel） |
| BUYER | BUYER | BUYER | 買家 | 買家自願取消未付款訂單 |

---

## ProductSort

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: gateway, product
- **DB 儲存欄位**: 無（query string 參數）
- **說明**: 商品列表排序方式。對應 `/api/v1/public/products` 的 `sort` 參數。Value 採字串（同 AppType / OrderCancelByRole 慣例），便於前端 `switch` 與 URL round-trip。空字串視為 LATEST。詳見 [35 商品列表排序與銷量反正規化設計書](../detailed-design/35-product-sort-and-sales-count-detailed-design.md)。
- **特殊方法**: 無（SQL ORDER BY 對應放在 `ProductRepository` MyBatis `<choose>` 區塊，不放 enum 內）

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| LATEST | LATEST | LATEST | 最新上架 | 依 `created_at DESC`（不送 sort 也視為此值） |
| PRICE_ASC | PRICE_ASC | PRICE_ASC | 價格低到高 | 依 `price_min ASC` |
| PRICE_DESC | PRICE_DESC | PRICE_DESC | 價格高到低 | 依 `price_max DESC` |
| RATING | RATING | RATING | 評分最高 | 依 `rating DESC NULLS LAST`，無評分商品排後 |
| SALES | SALES | SALES | 銷量最高 | 依 `sales_count DESC`，付款成功時累計 |

---

## ProviderSource

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: order, aftersales, gateway
- **DB 儲存欄位**: 無（推導值，不落地；由 order-service `OrderGrpcService.resolveProviderSource(status)` 依訂單狀態推導，aftersales-service 依售後單所處階段直接指定）
- **說明**: 訂單／售後單在「與第三方對帳」時，`providerStatus` / `providerMessage` 這組欄位究竟來自哪一個第三方環節（[09 §29 異常訂單](../detailed-design/09-aftersales-service-detailed-design.md)）。決定 ADM 異常訂單頁要把 provider 回應歸類到金流還是物流，以及要補哪些對帳細節欄位（`providerTradeNo` / `providerRefundNo` / `shipTradeNo`）。**空字串代表「該訂單目前沒有第三方環節可對帳」，不是本 enum 的成員**，前端不得為空字串準備標籤。
- **特殊方法**: 無
- **編碼選擇**: Value 採 UPPER_SNAKE 字串（同 `AppType` 慣例），不佔數字值段。
- **為什麼是 `前端可見: Yes`**（會被拿來跟 `DelegationAuditAction` 比，所以寫清楚）：本值**真的會送到買賣家 App**——`gateway/internal/handler/order.go` 的訂單詳情與 `aftersales.go` 的售後詳情都在 `/app/*` 路徑下回傳 `providerContext.providerSource`。目前兩支 App 都還沒有消費點，但它已經在對外 wire 上，值域就該對前端公開。這與 `DelegationAuditAction`（標 `No`，只走 `--admin` allowlist）的差別是：後者**只存在於 ADM 治理路徑，從不出現在買賣家的任何回應裡**，把它翻成 `Yes` 等於平白外洩內部治理值域。判準是「這個值會不會出現在買賣家前端拿得到的回應中」，不是「哪個前端目前有在用」。

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| PAYMENT | PAYMENT | PAYMENT | 付款 | 付款收單環節（PayUni 交易建立 / 授權 / 入帳）。同時帶出 `providerTradeNo` |
| PAYMENT_REFUND | PAYMENT_REFUND | PAYMENT_REFUND | 付款退款 | 金流退款環節（PayUni 退款請求與結果）。同時帶出 `providerRefundNo` |
| SHIPPING | SHIPPING | SHIPPING | 物流 | 物流環節（建單 / 叫件 / 配送狀態回拋）。同時帶出 `shipTradeNo` |

---

## CartItemUnavailableReason

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: cart, order, gateway
- **DB 儲存欄位**: 無（推導值，不落地；purchasability 由 product.status + sku.stock_qty + requested_qty 即時推導）
- **說明**: 購物車內單筆 SKU 「不可購買」的原因。由 `common-core/utils/code/helper/ProductPurchasabilityRules.evaluate(...)` 從 `is_active` / `stock_qty` / `requested_qty` 推導，供 cart-service `GetCart`、order-service `CheckoutValidate` / `CheckoutPreview` / `CheckoutConfirm` 統一回傳。詳見 [04 §5.2](../detailed-design/04-cart-service-detailed-design.md#52-查詢購物車-getcart---lazy-loading--grouping) 與 [20 §4.14](../detailed-design/20-checkout-module-detailed-design.md)。
- **特殊方法**: 無（推導規則放 `ProductPurchasabilityRules`，跨服務共用，依[踩坑與變遷紀錄.md](./pitfalls-and-change-history.md) 教訓 2）
- **編碼選擇**: Value 採字串（同 `AppType` / `AfterSalePlatformDecisionOutcome` 慣例），避免與 `GrpcResponseCode` 數字號段衝突，便於前端 `switch` 判斷與 query string round-trip。
- **優先序兩義**（避免混淆）：
  - **判定鏈執行順序**（程式碼層面，由 `ProductPurchasabilityRules.evaluate` 強制）：`LOOKUP_FAILED` → `DELISTED` → `OUT_OF_STOCK` → `INSUFFICIENT_STOCK`。`LOOKUP_FAILED` 必須第一個 check（lookup 失敗時其餘欄位無從判斷，避免 NPE）
  - **業務嚴重度**（給 UX / 文案使用，「商品最終會不會回來」維度）：`DELISTED` > `OUT_OF_STOCK` > `INSUFFICIENT_STOCK` > `LOOKUP_FAILED`。`DELISTED` 最不可逆、`LOOKUP_FAILED` 通常重試即可恢復
  - 同時成立時取「判定鏈先命中者」（即 LOOKUP_FAILED 失敗就先回，後續不檢查）

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| DELISTED | DELISTED | DELISTED | 已下架 | 商品已被賣家下架或軟刪除（`product.status != ACTIVE` 或 `deleted_at IS NOT NULL`），不會自動恢復 |
| OUT_OF_STOCK | OUT_OF_STOCK | OUT_OF_STOCK | 已售完 | SKU 即時 `stock_qty <= 0`，賣家補貨後下次查詢自動恢復 |
| INSUFFICIENT_STOCK | INSUFFICIENT_STOCK | INSUFFICIENT_STOCK | 庫存不足 | `0 < stock_qty < requested_qty`（庫存有但不夠勾選量）；買家可手動調降數量重試 |
| LOOKUP_FAILED | LOOKUP_FAILED | LOOKUP_FAILED | 暫時無法確認 | product-service 查詢失敗（cache miss + RPC timeout / SkuCartInfo 為 null）；前端文案應引導買家稍後再試而非「下架」 |

---

## ProcurementArtifactType

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: ai-service, gateway
- **DB 儲存欄位**: `procurement_agent_run_artifacts.artifact_type`（存 Value；表尚未建立，doc 57 §6.2 Slice F）
- **說明**: Hawkr Agent typed artifact 的種類（doc 57 §4.5）。每個值對應一份獨立、versioned 的 `data` payload 形狀；Track A／Track B **不得共用一個 generic schema**（例如 `RFQ_PUBLICATION_APPROVAL` 與 `CART_APPROVAL` 概念上都是「核准」，但欄位形狀必須各自獨立定義，不得抽出共用 `ApprovalData`）。對應的 Go 型別定義見 `services/ai-service/internal/procurement/domain/artifact.go`。
- **傳輸值形態**: Value 即 UPPER_SNAKE 字串本身（與 Code 相同），同 `ProcurementRunStatus`／`AppType` 慣例，非數字碼；不佔用 README「Value 分配建議」的號段。
- **值域為 open（可加值，不可刪值、不可改字面值）**: 同 `ProcurementRunStatus`，理由同（AIP-216）。
- **note**: 以 2026-08-20 「V6 artifact/event registry delta」留言為工作版本凍結（doc 57 §14 D3），**未經二次確認**；之後若有更新版本，以 additive 方式處理。Track B（`PURCHASE_PLAN`／`CART_APPROVAL`／`CART_RESULT`）與 Track A 的 `PRICING_PREVIEW`／`DEAL_TEMPERATURE`／`CONFIRMED_RFQ`／`RFQ_PUBLICATION_APPROVAL`／`RFQ_PUBLICATION_RESULT`／`SELLER_QUOTE_RESULT` 六型的 `data` payload 形狀尚未展開（doc 57 §5.7 明文「尚未展開細節」，其上游商務流程未設計），本次只凍結**型別名稱與共同 envelope**（`artifactId`／`type`／`version`／`checksum`／`status`／`freshness`／`ownerRef`），不預先發明未經業務設計驗證的欄位——同 `error-codes.md`「尚未登記的碼（刻意）」一節的理由：預先凍結沒有實作驗證過的形狀，只會產生永遠回不出來的死值。
- **特殊方法**: 無

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| REQUEST_SNAPSHOT | REQUEST_SNAPSHOT | REQUEST_SNAPSHOT | 需求快照 | Track A。某一版 `procurement_request_revisions` 的公開投影（`slots`／`slotsHash`／`revisionNo`），`data` 形狀已可從既有 `domain.Slots` 推導 |
| CLARIFICATION | CLARIFICATION | CLARIFICATION | 澄清問題 | Track A。承載 `domain.ClarifyQuestion` 的公開投影 |
| CANDIDATE_RESULTS | CANDIDATE_RESULTS | CANDIDATE_RESULTS | 候選結果 | Track A。PLATFORM／EXTERNAL 兩條 lane 的候選清單，`data` 形狀已可從既有 `domain.CandidateLead` 欄位挑選層推導（不得含 email／phone／social／聯絡人，見 doc 57 §1.3） |
| PRICING_PREVIEW | PRICING_PREVIEW | PRICING_PREVIEW | 定價預覽 | Track A。上游流程屬 #2403（doc 57 §5.7），`data` 形狀**尚未展開**——本次只凍結型別名稱與共同 envelope |
| CONFIRMED_RFQ | CONFIRMED_RFQ | CONFIRMED_RFQ | 已確認詢價單 | Track A。#2403（doc 57 §5.7）的「不可變需求確認＝詢價單本體」，凍結 `snapshot`／`hash`／版本形狀時須讓商務線 CAS（`expectedRfqSnapshotHash`）用得上；`data` 形狀**尚未展開** |
| RFQ_PUBLICATION_APPROVAL | RFQ_PUBLICATION_APPROVAL | RFQ_PUBLICATION_APPROVAL | 發布核准 | Track A。屬商務線 #2450，`data` 形狀**尚未展開**；核准不得走 generic resume（doc 57 §4.6） |
| RFQ_PUBLICATION_RESULT | RFQ_PUBLICATION_RESULT | RFQ_PUBLICATION_RESULT | 發布結果 | Track A。屬商務線 #2450，`data` 形狀**尚未展開**；`PUBLISHED` 只表示 transaction 完成，Wish Pool indexed／Direct delivered／Seller viewed-quoted 需由 #2539 的 typed evidence 更新 |
| SELLER_QUOTE_RESULT | SELLER_QUOTE_RESULT | SELLER_QUOTE_RESULT | 賣家報價結果 | Track A。屬商務線 #2538，`data` 形狀**尚未展開** |
| ERROR_RECOVERY | ERROR_RECOVERY | ERROR_RECOVERY | 錯誤復原引導 | Track A。承載 `ProcurementErrorReason`／`ProcurementRunFailureReason` 的公開復原建議，`data` 形狀已可從既有錯誤碼登記推導 |
| PURCHASE_PLAN | PURCHASE_PLAN | PURCHASE_PLAN | 採買計畫 | Track B。上游 Cart 流程未在 doc 57 展開，`data` 形狀**尚未展開** |
| CART_APPROVAL | CART_APPROVAL | CART_APPROVAL | 購物車核准 | Track B。`data` 形狀**尚未展開**；不得與 `RFQ_PUBLICATION_APPROVAL` 共用 schema |
| CART_RESULT | CART_RESULT | CART_RESULT | 購物車結果 | Track B。`data` 形狀**尚未展開** |

---

## ProcurementPublicationAudienceMode

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: ai-service, gateway
- **DB 儲存欄位**: `procurement_rfq_publication_approvals.audience_mode`（存 Value；形狀矛盾由 `chk_prpa_direct_requires_candidate_set`／`chk_prpa_wish_pool_has_no_candidate_set` 兩條 CHECK 擋下）
- **說明**: publication 的受眾種類（issue #2450 Scope 2）。兩支 pipeline **不共用完成定義**（doc 64 §4.2）：Wish Pool 的完成是「已建索引」，Direct 的完成是「已投遞給指定對象」。
- **傳輸值形態**: Value 即 UPPER_SNAKE 字串本身（與 Code 相同），同 `ProcurementArtifactType` 慣例。
- **值域為 open（可加值，不可刪值、不可改字面值）**: 形式上 open，但**新增第三種必須先改 doc 64 §4.2 補上它的完成定義**——沒有完成定義的受眾種類等於一條永遠無法判斷是否送達的路徑。
- **note**: `WISH_POOL` 不需要 `candidateSet`，**空 recipient list 不得冒充本模式**：DB 用 `candidate_set_id IS NULL` 而不是 0 或空陣列來表達「本模式沒有這個概念」。
- **特殊方法**: 無

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| WISH_POOL | WISH_POOL | WISH_POOL | 許願池 | 公開池，不指定對象；不需要 `candidateSet`，空 recipient list 不得冒充本模式 |
| DIRECT_RECIPIENTS | DIRECT_RECIPIENTS | DIRECT_RECIPIENTS | 指定對象 | 引用 `candidateSet` 與 ordered recipient 身分快照 |

---

## ProcurementPublicationState

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: ai-service, gateway
- **DB 儲存欄位**: `procurement_rfq_publications.state`（存 Value）
- **說明**: 一次 RFQ 發布的狀態。⛔ `PUBLISHED` **只代表 server transaction 完成**，不代表 Wish Pool 已建索引、也不代表賣家已收到或已看到（issue #2450 Scope 9、doc 64 §4.2）；投遞與索引的真相由 #2539 的 typed evidence 更新。
- **傳輸值形態**: Value 即 UPPER_SNAKE 字串本身（與 Code 相同），同 `ProcurementArtifactType` 慣例。
- **值域為 open（可加值，不可刪值、不可改字面值）**: 同 `ProcurementRunStatus`。
- **特殊方法**: 無

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| PUBLISHED | PUBLISHED | PUBLISHED | 已建立發布 | server transaction 完成；**不代表已投遞或已被看到** |
| SUPERSEDED | SUPERSEDED | SUPERSEDED | 已被後續發布取代 | 同一 request 的新一次發布取代本次 |
| CANCELLED | CANCELLED | CANCELLED | 已取消 | 買家撤回本次發布 |

---

## ProcurementWishPoolPolicy

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: ai-service, gateway
- **DB 儲存欄位**: `procurement_rfq_publication_approvals.audience_policy_id`（存 Value）
- **說明**: Wish Pool 的受眾政策身分。**v1 是常數不是資料表**：範圍就是「全站所有未停權的賣家」，沒有 category／region／tier 維度。刻意不預留 scope 欄位——防止 `audienceHash` preimage 破壞性變更的機制是 policy 版本本身：v2 引入篩選維度時 preimage 定義隨版本走，舊 publication 依它自己的版本解讀。預先放空欄位等於預先發明未經業務設計驗證的欄位（doc 57 §4.5 禁止）。
- **傳輸值形態**: Value 即 UPPER_SNAKE 字串本身（與 Code 相同），同 `ProcurementArtifactType` 慣例。
- **值域為 open（可加值，不可刪值、不可改字面值）**: 政策演進一律是**新增值**（`..._V2`），不得改 v1 的字面值或語意——已核准的 publication 依它自己記下的 policy 值解讀受眾。
- **note**: 對應的 policy 版號**不在本 enum**：generator 產出的 CodeMeta struct 只有 `Code`／`Value`／`Label`／`Description` 四欄，放不下數字版號。版號釘在消費端 `services/ai-service/internal/procurement/domain/publication_audience.go` 的 `WishPoolPolicyVersionV1`，並寫入 `audience_policy_version` 欄。
- **note**: ⛔ 賣家的**停權狀態不屬於**這個 policy，也不進 `audienceHash`：那是會隨外部事件變動的狀態，凍進 hash 會讓任一賣家被停權就作廢所有 pending approval。停權在讀取端與回應端 recheck（#2539）。同理不複用 doc 46 的賣家能力權限層——doc 46 §1.3 的 Non-Goal 明文寫它「不跨服務、不對前端暴露、不進 CodeMeta」。
- **特殊方法**: 無

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| ALL_ACTIVE_SELLERS_V1 | WISH_POOL_ALL_ACTIVE_SELLERS_V1 | WISH_POOL_ALL_ACTIVE_SELLERS_V1 | 全站未停權賣家 v1 | Wish Pool 受眾政策 v1：全站所有未停權的賣家，無分類、地區或分級限制 |

---

## ProcurementSellerResponseType

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: ai-service, gateway
- **DB 儲存欄位**: `procurement_seller_response_versions.response_type`（存 Value；`chk_prsrv_response_type` 擋值域）
- **說明**: 賣家這一版回價的種類（issue #2538）。⛔ **兩個值的必填欄位完全相同**——「接受非價格條款」不是少填金額的捷徑，v6.0 逐字要求不論哪一種都必須建立含實際品相、unit basis、goods／shipping／tax／total 與 validUntil 的 immutable 版本。
- **傳輸值形態**: Value 即 UPPER_SNAKE 字串本身（與 Code 相同），同 `ProcurementArtifactType` 慣例。
- **值域為 open（可加值，不可刪值、不可改字面值）**: 形式上 open，但新增第三種前要先回答「它的必填欄位跟這兩個有什麼不同」——若答案是「比較少」，那它就不該存在。
- **note**: v6.0 Part III §4.2 的 JSON 範例寫 `SELLER_QUOTE`，**不採用**：同一節的表格才是值域定義，範例與表格自相矛盾。
- **特殊方法**: 無

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| MANUAL_QUOTE | MANUAL_QUOTE | MANUAL_QUOTE | 自行報價 | 賣家提出自己的商務條件 |
| ACCEPT_NON_PRICE_TERMS_WITH_QUOTE | ACCEPT_NON_PRICE_TERMS_WITH_QUOTE | ACCEPT_NON_PRICE_TERMS_WITH_QUOTE | 接受非價格條款並報價 | 接受買家的非價格條款，但仍須自行填齊品相與全部金額 |

---

## ProcurementTaxInclusionBasis

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: ai-service, gateway
- **DB 儲存欄位**: `procurement_seller_response_versions.tax_inclusion_basis`（存 Value；`chk_prsrv_tax_inclusion_basis` 擋值域）
- **說明**: 賣家報的 `totalAmount` 是否已含稅（#2538）。⛔ 這是**申報**不是計算依據：server 只驗 `total = goods + shipping + tax`，不依本欄反推或改寫任何金額。
- **傳輸值形態**: Value 即 UPPER_SNAKE 字串本身（與 Code 相同），同 `ProcurementArtifactType` 慣例。
- **值域為 open（可加值，不可刪值、不可改字面值）**: 二值即窮盡，沒有第三種狀態可加。
- **特殊方法**: 無

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| TAX_INCLUDED | TAX_INCLUDED | TAX_INCLUDED | 含稅 | `totalAmount` 已含 `taxAmount` |
| TAX_EXCLUDED | TAX_EXCLUDED | TAX_EXCLUDED | 未稅 | `taxAmount` 另計，仍計入 `totalAmount` 的恆等式 |

---

## ProcurementSellerPartyType

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: ai-service, gateway
- **DB 儲存欄位**: 無（由 `procurement_seller_responses.lane` 推導；lane 值域是 `PLATFORM`／`EXTERNAL`，本 enum 是它的對外投影名）
- **說明**: 買家比較清單上那一列回價來自哪一種賣家身分（#2538 wire 契約 §6.3）。
- **傳輸值形態**: Value 即 UPPER_SNAKE 字串本身（與 Code 相同），同 `ProcurementArtifactType` 慣例。
- **值域為 open（可加值，不可刪值、不可改字面值）**: 新增第三種身分等於新增一條 lane，屬受眾 pipeline 的設計變更。
- **note**: ⛔ `EXTERNAL_VENDOR` 的 `displayName` **恆為空字串**——站外業者的名稱住 seller 模組的 `seller.prospects`，ai-service 沒有安全可用的快照。看到空名稱不是缺漏，是「這裡沒有可公開的名字」；⛔ 不得改用 email 或聯絡方式頂替。
- **特殊方法**: 無

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| PLATFORM_STORE | PLATFORM_STORE | PLATFORM_STORE | 平台賣家 | 有平台 store 身分，`storeCode` 可用於賣家頁連結 |
| EXTERNAL_VENDOR | EXTERNAL_VENDOR | EXTERNAL_VENDOR | 站外業者 | 來自站外名單，無平台 store；`displayName`／`storeCode` 皆為空字串 |

---

## ReportTargetType

> 擁有者：moderation（A6）；單體與新契約用 proto `ReportTargetKind`（`api/hawkr/moderation/v1alpha1/moderation.proto`；`REVIEW` → `REPORT_TARGET_KIND_REVIEW`、`CHAT_MESSAGE` → `REPORT_TARGET_KIND_CHAT_MESSAGE`，舊 `USER` 在新契約是 `REPORT_TARGET_KIND_BUYER`），本段只服務還沒搬進單體的舊契約，不得單獨修改。

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: social, gateway
- **DB 儲存欄位**: `reports.target_type`（VARCHAR(30)，存 Value；值域由 `chk_reports_target_type` 約束）
- **說明**: 被檢舉對象的類型，決定 social-service 要去哪張表取快照、處置時要下架哪一種內容（`internal/usecase/dispatcher.go` 依本值分派）。權威值域是 DB CHECK 而非 `api/proto/social/social.proto` 的註解。
- **歷史背景**: 2026-08 隨 #2551 收斂；原本 ADM、買家 App 各持一份手抄表。
- **特殊方法**: 無
- **編碼選擇**: Value 採 UPPER_SNAKE 字串（同 `ProviderSource` 慣例），不佔數字值段——直接寫進 VARCHAR 欄位並由 DB CHECK 逐字比對。
- **為什麼是 `前端可見: Yes`**: 判準是「這個值會不會出現在買賣家前端拿得到的回應／請求中」。本值由買家 App 在 `POST /app/reports` 的 request body **主動送出**（送錯值會被 DB CHECK 擋掉），值域必須對前端公開。檢舉這一組四個 enum（本 enum ／ `ReportReasonCode` ／ `ReportStatus` ／ `ReportResolveAction`）**全部**是 `Yes`：前兩者由前端送出，後兩者由 `/app/reports` 與 `/app/reports/me` 的回應帶回。只有 `ModerationActionType`（內部技術碼）是 `No`——它只寫進後端 append-only 的稽核表，從不出現在任何對外回應裡。
- **相關設計書**: [31 內容檢舉與封鎖](../detailed-design/31-content-reporting-and-block-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| REVIEW | REVIEW | REVIEW | 商品評論 | 商品評論（內容由 review 模組擁有，檢舉案件只持 target_id） |
| POST | POST | POST | 貼文 | 賣家貼文 `cms_post` |
| POST_COMMENT | POST_COMMENT | POST_COMMENT | 貼文留言 | 貼文底下的留言 `cms_comment` |
| SELLER_FORUM | SELLER_FORUM | SELLER_FORUM | 討論區 | 賣家討論區內容 |
| CHAT_MESSAGE | CHAT_MESSAGE | CHAT_MESSAGE | 聊天訊息 | IM 訊息（內容由 im 模組擁有，檢舉案件只持 target_id） |
| USER | USER | USER | 使用者 | 檢舉對象是人而非單一則內容；此類不下架內容，只走警告／停權 |

---

## ReportReasonCode

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: social, gateway
- **DB 儲存欄位**: `reports.reason_code`（VARCHAR(30)，存 Value；值域由 `chk_reports_reason_code` 約束）
- **說明**: 檢舉原因。權威值域是 DB CHECK `chk_reports_reason_code`；`social.proto` 的註解曾列出 `HATE`／`ADULT` 兩個從未存在於 CHECK 的值，是「照抄 proto 註解就會抄到死值」的現成案例。哪些原因適用於哪種 `ReportTargetType` 是**業務規則不是碼表**（例如檢舉「使用者」時不提供食安疑慮），依 §8 放在呼叫端的 helper，不得寫進本 enum。
- **歷史背景**: 2026-08 隨 #2551 收斂；原本 ADM（`src/lib/reportReasons.ts`）與買家 App 各持一份手抄表，且中文用字互不相同。Label 採買家 App 的用字為 canonical——那是消費者實際讀到的字，改動它的代價（App 送審）遠高於讓 ADM 表格跟著變長。
- **特殊方法**: 無
- **編碼選擇**: Value 採 UPPER_SNAKE 字串，同 `ReportTargetType`。
- **為什麼是 `前端可見: Yes`**: 買家 App 的檢舉表單直接渲染本值域供使用者挑選，並在 `POST /app/reports` 送回。
- **相關設計書**: [31 內容檢舉與封鎖](../detailed-design/31-content-reporting-and-block-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| SPAM | SPAM | SPAM | 垃圾訊息 / 廣告 | 重複張貼、與內容無關的推銷 |
| SEXUAL | SEXUAL | SEXUAL | 色情 / 不當內容 | 情色露骨或不適合公開展示的內容 |
| FRAUD | FRAUD | FRAUD | 詐騙 | 假交易、假優惠、導向站外付款 |
| HARASSMENT | HARASSMENT | HARASSMENT | 騷擾 / 仇恨言論 | 針對特定個人或群體的攻擊 |
| FOOD_SAFETY | FOOD_SAFETY | FOOD_SAFETY | 食品安全疑慮 | 與食品衛生、標示、保存有關的疑慮；不適用於 `USER` 類檢舉 |
| POLITICAL | POLITICAL | POLITICAL | 政治敏感 | 政治宣傳或爭議性動員 |
| FAKE_NEWS | FAKE_NEWS | FAKE_NEWS | 不實資訊 | 可查證為假的內容 |
| OTHER | OTHER | OTHER | 其他 | 不屬於上列任一類；前端可自行在標籤後附加「（請說明）」之類的表單提示，該提示是呈現層文案不是碼表的一部分 |

---

## ReportResolveAction

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: social, gateway
- **DB 儲存欄位**: `reports.resolved_action`（VARCHAR(20)，存 Value；值域由 `chk_reports_resolved_action` 約束）
- **說明**: 管理員對一張檢舉單的**裁決**動作，寫進 `reports.resolved_action` 並由 `internal/usecase/report.go` 的 `actionToStatus` 一對一映射到 `ReportStatus` 的四個終態。**與 `ModerationActionType`（內部技術碼）是兩件事**：本 enum 是「這張單怎麼判」、後者是「稽核 log 上發生過什麼」，後者多出 `AUTO_REJECT`（系統自動處置，沒有檢舉單）與 `REOPEN`（把單子打回申訴，不是終態裁決）。兩張表兩個值域，合成一個會讓 `resolved_action` 有機會寫進不是終態的值。
- **歷史背景**: 2026-08 隨 #2551 收斂自 ADM 手抄的 `ACTION_LABELS`。
- **特殊方法**: 無（`action → status` 的映射是業務規則，依 §8 留在 `report.go` 的 helper，不放進 enum）
- **編碼選擇**: Value 採 UPPER_SNAKE 字串，同 `ReportTargetType`。
- **為什麼是 `前端可見: Yes`**: `GET /app/reports/me` 的每一列都帶 `resolvedAction`（`gateway/internal/handler/moderation.go` 的 `reportData`）⇒ 檢舉人看得到自己的案子被怎麼判。
- **相關設計書**: [31 內容檢舉與封鎖](../detailed-design/31-content-reporting-and-block-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------------|-------------|
| HIDE_TARGET | HIDE_TARGET | HIDE_TARGET | 隱藏內容 | 被檢舉內容下架（寫入 `hidden_at`），單子轉 `RESOLVED_HIDDEN` |
| WARN_USER | WARN_USER | WARN_USER | 警告使用者 | 記錄警告、內容保留，單子轉 `RESOLVED_WARNED` |
| BAN_USER | BAN_USER | BAN_USER | 停權使用者 | 停權被檢舉人帳號，單子轉 `RESOLVED_BANNED` |
| DISMISS | DISMISS | DISMISS | 駁回檢舉 | 檢舉不成立、內容保留，單子轉 `DISMISSED` |

---

## InvoiceIssuerType

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes —— ADM 手動開票（A11）以 radio 選 issuer 類型；買賣家端看到的是開票人名稱而不是類型
- **使用服務**: invoice
- **DB 儲存欄位**: `invoice_issuers.issuer_type`（存 Value；值域由 `chk_invoice_issuers_type` 約束）
- **說明**: 開票主體的類型。通用 issuer→recipient 模型的一半。**兩個值 Phase 1 都可用**：SELLER 走自動線（訂單付款成功）與 ADM 手動；PLATFORM 走 ADM 手動開票（端點 57／畫面 A11），涵蓋平台代製收據、平台對賣家的服務費、平台對買家的訂閱費、平台對非會員的對外收費。PLATFORM 的自動線（週期結算／訂閱週期）為 Phase 2。
- **相關設計書**: [58 §5.1.1](../detailed-design/58-invoice-service-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| SELLER | SELLER | SELLER | 賣家 | issuer_ref_id = sellers.store_id（store surrogate，非 account_id） |
| PLATFORM | PLATFORM | PLATFORM | 平台 | issuer_ref_id 恆為 0。用於平台代製收據（PLATFORM_RECEIPT）**以及平台以自己名義開立的發票**（對賣家的服務費／對買家的訂閱費／對非會員的對外收費）；Phase 1 由 ADM 手動觸發 |

## InvoiceRecipientType

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes —— ADM 手動開票（A11）以 radio 三選一；買賣家發票中心用它區分「我開的」與「我收的」
- **使用服務**: invoice
- **DB 儲存欄位**: `invoice_documents.recipient_type`（存 Value；值域由 `chk_invdoc_recipient` 約束）
- **說明**: 受票主體（買受人）的類型。通用 issuer→recipient 模型的另一半。`recipient_ref_id` 的語意隨本值改變，三者必須成對解讀。
- **相關設計書**: [58 §5.1.5](../detailed-design/58-invoice-service-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| BUYER | BUYER | BUYER | 買家 | recipient_ref_id = buyers.buyer_id（buyer surrogate，非 account_id） |
| SELLER | SELLER | SELLER | 賣家 | recipient_ref_id = sellers.store_id。此時賣家是進項憑證持有人，不是開票人 |
| EXTERNAL | EXTERNAL | EXTERNAL | 非平台會員 | recipient_ref_id 恆為 NULL；抬頭／統編／email 只存在於本文件的快照欄位 |

---

## InvoiceDocumentKind

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes —— 買家 B04/B05 文件列表與詳情、賣家 S06、ADM A05 都以本值域標示文件種類
- **使用服務**: invoice, order, gateway
- **DB 儲存欄位**: `invoice_documents.document_kind`（存 Value）；`order_invoice_snapshots.invoice_kind`（order-service，**只用 B2C／B2B 兩值**，由 `chk_ois_kind` 約束）
- **說明**: 稅務文件的種類。**三值，不多不少**（58 §5 `chk_invdoc_kind`）。
- **相關設計書**: [58 §5.1.5](../detailed-design/58-invoice-service-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| B2C | B2C | B2C | 二聯式（買受人為個人） | BuyerIdentifier 固定 10 個 0；TaxAmount 一律 0；DetailVat=1（含稅） |
| B2B | B2B | B2B | 三聯式（買受人為營業人） | 買受人統編為 8 碼；DetailVat=1（含稅、明細與 B2C 同形），僅表頭拆稅——58 §5A.6.2 定版本設計永不送 DetailVat=0（未稅明細會讓 UnitPrice 變小數，與「金額一律整數元」正面衝突，且踩到一個官方未說明的捨入模式） |
| RECEIPT | RECEIPT | RECEIPT | 收據 | 免用統一發票賣家的平台代製收據；不經 provider，無法定上傳期限 |

---

## InvoiceFulfillmentMode

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes —— 買家訂單詳情、賣家 S06 發票紀錄、ADM A05 都用它回答「這張票由誰開」
- **使用服務**: invoice, gateway
- **DB 儲存欄位**: `invoice_documents.fulfillment_mode`（存 Value；值域由 `chk_invdoc_mode` 約束）
- **說明**: 這張文件由誰、以什麼方式履行開立義務。在 order.paid 消費當下由決策樹判定一次並寫死，**不隨賣家後續狀態變動回溯改寫**。
- **相關設計書**: [58 §7.1.3](../detailed-design/58-invoice-service-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| AMEGO_AUTO | AMEGO_AUTO | AMEGO_AUTO | 平台自動開立 | 賣家已核定應開統一發票、provider 連線可用、且已過自動化切點 |
| SELLER_SELF_ISSUE | SELLER_SELF_ISSUE | SELLER_SELF_ISSUE | 賣家自行開立 | 賣家已具結待審；document 恆為 NOT_APPLICABLE，回報號碼後轉 RESOLVED_EXTERNALLY |
| PLATFORM_RECEIPT | PLATFORM_RECEIPT | PLATFORM_RECEIPT | 平台代製收據 | 免用統一發票賣家；本地產生 PDF，不打 AMEGO |
| LEGACY_MANUAL | LEGACY_MANUAL | LEGACY_MANUAL | 切點前／未串接（人工） | 自動化切點前的訂單、或賣家資格未核准／連線不可用 |

---

## InvoiceLineType

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes —— 買家 B05 文件詳情逐行顯示；ADM 手動開票的品項輸入也用它
- **使用服務**: invoice, gateway
- **DB 儲存欄位**: `invoice_document_lines.line_type`（存 Value；值域由 `chk_invline_type` 約束）
- **說明**: 發票品項行的種類。折扣以**負數品項行**表達而非調整單價（AMEGO 官方範例即以負數明細表示折抵），因此對每一行都成立同一條算式 net_amount = unit_price × quantity。
- **相關設計書**: [58 §5.1.6](../detailed-design/58-invoice-service-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| PRODUCT | PRODUCT | PRODUCT | 商品 | 對應 order_items 一列；net_amount >= 0 |
| SHIPPING | SHIPPING | SHIPPING | 運費 | 併入同一張發票的銷售額；net_amount >= 0 |
| DISCOUNT | DISCOUNT | DISCOUNT | 折抵 | 優惠券等折抵；net_amount < 0（由 chk_invline_sign 強制） |

---

## InvoiceTaxCategory

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes —— 買家 B05 稅額拆解、ADM 手動開票的逐行稅別輸入
- **使用服務**: invoice, gateway
- **DB 儲存欄位**: `invoice_document_lines.tax_category`（smallint，**存 Value**）；`seller_tax_profiles.default_tax_category`（同上）
- **說明**: 品項行的課稅別。Phase 1 每一行都複製賣家的 default_tax_category（唯一合法來源是 ADM 依核定函所填的單一稅別），因此一張文件內必然同值。
- **編碼選擇**: **Code 與 Value 刻意不同**。Code 是對外契約值（HTTP／gRPC 傳 TAXABLE 等 UPPER_SNAKE），Value 是 AMEGO `ProductItem.TaxType` 的線上數字，同時也是 DB 存值。⇒ `InvoiceTaxCategoryFromCode("TAXABLE").Value` 直接就是要送給 AMEGO 的字元，不需要第二支對映表（enum 禁止承載業務輔助邏輯，見「踩坑與變遷紀錄.md」）。Value 落在既有 0~99 段內，不需新增號段。
- **相關設計書**: [58 §5.1.6](../detailed-design/58-invoice-service-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| TAXABLE | TAXABLE | 1 | 應稅 | 稅率 5%；Phase 1 的預設值 |
| ZERO_RATED | ZERO_RATED | 2 | 零稅率 | ⚠️ AMEGO 另需 CustomsClearanceMark／ZeroTaxRateReason，Phase 1 送出前一律斷言擋下（理由碼 ZERO_RATE_NOT_SUPPORTED） |
| TAX_EXEMPT | TAX_EXEMPT | 3 | 免稅 | 需以主管稽徵機關核定為準，不得由系統依商品名稱自動判定 |

---

## InvoiceCarrierType

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes —— 買家 B02 發票方式選擇、B08 常用發票資料；ADM 手動開票的受票人輸入
- **使用服務**: invoice, gateway
- **DB 儲存欄位**: `buyer_invoice_preferences.preference_kind`（存 Value；值域由 `chk_bip_kind` 約束）
- **說明**: 買家指定的發票歸戶方式。⚠️ **本值域不是 AMEGO 的 CarrierType**：AMEGO 的線上值（3J0002／CQ0001／amego）存在 `invoice_documents.carrier_type` 與 `buyer_invoice_preferences.carrier_type`，兩者的對映是純函式（invoice-service internal/domain/carrier.go），不放進本 enum。
- **編碼選擇**: Value 採 UPPER_SNAKE 而非 AMEGO 字面值。理由：TAX_ID 與 DONATION 在 AMEGO 端**沒有對應的 CarrierType 字面值**（該欄為 NULL），而 Value 是必填欄，兩個空值寫不進去。
- **相關設計書**: [58 §5.1.4](../detailed-design/58-invoice-service-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| MOBILE_BARCODE | MOBILE_BARCODE | MOBILE_BARCODE | 手機條碼 | AMEGO CarrierType = 3J0002；載具值為憑證等級，密文儲存且不得落 log |
| CITIZEN_CERT | CITIZEN_CERT | CITIZEN_CERT | 自然人憑證條碼 | AMEGO CarrierType = CQ0001；同上 |
| TAX_ID | TAX_ID | TAX_ID | 打統編（三聯式） | AMEGO CarrierType 為空；需同時帶買方抬頭 |
| DONATION | DONATION | DONATION | 捐贈 | AMEGO CarrierType 為空；捐贈碼 3~7 碼純數字 |

---

## InvoiceOperationType

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes —— 賣家 S08 與 ADM A05 的作業列表逐列顯示
- **使用服務**: invoice, gateway
- **DB 儲存欄位**: `invoice_operations.operation_type`（存 Value；值域由 `chk_invop_type` 約束）
- **說明**: 對 provider 的一次操作的種類。六種共用同一套 InvoiceOperationStatus 值域。
- **相關設計書**: [58 §7.3.0 規則 1](../detailed-design/58-invoice-service-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| ISSUE | ISSUE | ISSUE | 開立 | AMEGO f0401；PLATFORM_RECEIPT 也走本類型（本地產生 PDF，不打 AMEGO） |
| QUERY | QUERY | QUERY | 查詢對帳 | AMEGO invoice_query；只有兩個建立者：上傳狀態輪詢拿到 -1、以及收到 3040171 |
| VOID | VOID | VOID | 作廢發票 | AMEGO f0501 |
| ALLOWANCE | ALLOWANCE | ALLOWANCE | 開立折讓單 | AMEGO g0401 |
| REISSUE | REISSUE | REISSUE | 作廢後重開 | 作廢成功後開立新發票 |
| VOID_ALLOWANCE | VOID_ALLOWANCE | VOID_ALLOWANCE | 作廢折讓單 | AMEGO g0501 |

---

## InvoiceAdjustmentType

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: No —— 買家看到的是折讓單本身（`invoice_adjustments` 的單號、日期與 PDF）與原發票的作廢狀態，不看本欄
- **使用服務**: invoice
- **DB 儲存欄位**: `invoice_adjustments.adjustment_type`（存 Value；值域由 `chk_invadj_type` 約束）
- **說明**: 一次稅務調整事件的種類。VOID 不產生新文件（把原文件打成 VOIDED）；ALLOWANCE 產生一張獨立的法定憑證，**但那張憑證落在 `invoice_adjustments` 不是 `invoice_documents`**（58 §5 T-B04③；`chk_invdoc_kind` 沒有 `ALLOWANCE`）。
- **相關設計書**: [58 §5.1.7](../detailed-design/58-invoice-service-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| VOID | VOID | VOID | 作廢 | 不產生新文件；AMEGO f0501，非同步 |
| ALLOWANCE | ALLOWANCE | ALLOWANCE | 折讓 | 產生一張獨立憑證（`invoice_adjustments` ＋ `invoice_adjustment_lines`）；AMEGO g0401。金額全部**未稅**，與開立端含稅語意相反——這正是它不併進 `invoice_documents` 的機械理由 |

---

## InvoiceCarrierSelectionMode

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: No —— 前端送的是發票資料本身，模式由 order-service 依輸入推導後寫入快照
- **使用服務**: order, invoice
- **DB 儲存欄位**: `order_invoice_snapshots.carrier_selection_mode`（order-service，存 Value；值域由 `chk_ois_mode` 約束）
- **說明**: 結帳當下決定「這張訂單的發票歸戶方式從哪裡來」。**跨語言值域**：order-service（Java）寫入、invoice-service（Go）讀取並據以分支，兩端都必須用生成的常數而非字串字面值。USE_BUYER_DEFAULT 刻意不在結帳當下解析（那會在 hot path 多打一次 gRPC），由 invoice-service 在建立文件時解析，**只有兩步**：買家指定的預設（`isDefault=true`）→ 無載具發票。中間的 amego 載具兩步已於 D6／D7 移除（58 §6.1.2(b)）。
- **相關設計書**: [58 §5.4.3](../detailed-design/58-invoice-service-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| USE_BUYER_DEFAULT | USE_BUYER_DEFAULT | USE_BUYER_DEFAULT | 使用買家預設 | 由 invoice-service 於開票時解析，**只有兩步**：買家指定的預設（isDefault=true）→ 無載具發票。amego 載具兩步已於 D6／D7 移除（58 §6.1.2(b)），InvoiceCarrierType 也沒有能承載它的值 |
| EXPLICIT_PREFERENCE | EXPLICIT_PREFERENCE | EXPLICIT_PREFERENCE | 指定常用資料 | 帶 buyer_invoice_preference_id；invoice-service 解析時**必驗歸屬**（IDOR） |
| NONE | NONE | NONE | 無載具／打統編 | B2B 一律為此值 |
| DONATION | DONATION | DONATION | 捐贈 | 帶 donation_code |

---

## InvoiceCorrectionRejectReason

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes —— 買家在 B06 會看到被拒的具體理由（端點 12 回應的 `rejectReasonCode`）
- **使用服務**: invoice
- **DB 儲存欄位**: `invoice_correction_requests.reject_reason_code`（值域由 `chk_invcorr_reject_reason_code` 約束；`chk_invcorr_reject_reason` 另要求 `status=REJECTED` 時非空）
- **說明**: 買家申請修改發票資料被婉拒的理由（58 §7.3.5 的 **R02** 與 **R05**）。兩條邊共用同一組值域，差別只在**發現的時點**——R02 是送出當下的預檢就擋掉，R05 是送出後 AMEGO 才回報。⚠️ **前三個值同時是 AMEGO `f0501` 三個回應碼的一一對映**：`3050123`→ALREADY_REPORTED、`3050126`→PAST_VOID_DEADLINE、`3050141`→ALLOWANCE_EXISTS，改動值域前先確認那個對映還成立。B06 顯示的是**後端給的具體理由**，不由前端拼字串。
- **相關設計書**: [58 §7.3.5](../detailed-design/58-invoice-service-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| ALREADY_REPORTED | ALREADY_REPORTED | ALREADY_REPORTED | 發票已申報 | 已隨期別申報，依規定不得作廢。🔴 **由 R02 的預檢寫入**（`ReportedStatus` 是純函式，我方自己算得出期別）——它**沒有**對應的 AMEGO 錯誤碼。2026-09-01（DEC-20260831-234750）前本欄誤記為對應 `3050123`，而該碼的官方語意是「已存在註銷」，已改對應 `PROVIDER_STATE_CONFLICT` |
| PAST_VOID_DEADLINE | PAST_VOID_DEADLINE | PAST_VOID_DEADLINE | 已逾可作廢期限 | 超過法定可作廢期間；對應 AMEGO f0501 的 3050126 |
| ALLOWANCE_EXISTS | ALLOWANCE_EXISTS | ALLOWANCE_EXISTS | 已存在折讓 | 該張發票已有折讓單，作廢會使折讓失去依據；對應 AMEGO f0501 的 3050141 |
| TRACK_INSUFFICIENT | TRACK_INSUFFICIENT | TRACK_INSUFFICIENT | 字軌餘量不足 | 重開需要一個新號碼而目前配號不足；先確保可開再作廢，故在作廢前就擋下 |
| CARRIER_INVALID | CARRIER_INVALID | CARRIER_INVALID | 載具無效 | 更正後的載具驗證不通過，重開會失敗 |
| PROVIDER_UNAVAILABLE | PROVIDER_UNAVAILABLE | PROVIDER_UNAVAILABLE | 服務商暫時無法連線 | 電子發票服務商當下不可用；買家稍後可再申請一次（REJECTED 是終態且不佔 uq_invcorr_open_per_document 的名額） |
| PROVIDER_STATE_CONFLICT | PROVIDER_STATE_CONFLICT | PROVIDER_STATE_CONFLICT | 發票狀態衝突，請聯繫客服 | AMEGO f0501 回 `3050123`「指定發票號碼**已存在註銷**」——那張發票在服務商端已有一筆註銷紀錄，我方的作廢因此走不下去。⚠️ 這**不是**「已申報」：註銷與作廢是兩種不同動作（AMEGO 另有 `3050122`「已存在開立作廢」，我方視為成功等價）。**買家手上的原發票不受影響**，只是內容改不了 |

---

## RefundSource

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: No —— 只在 MQ payload 與 invoice-service 的判定裡出現
- **使用服務**: order, invoice
- **DB 儲存欄位**: 無（`order.refund.finalized` 的 payload 欄）
- **說明**: 訂單層權威退款事件的來源分類，供 invoice-service 判定應走作廢還是折讓。三個值對應 order-service 的三個發布點，全部在既有交易內落 order_outbox。
- **相關設計書**: [58 §6.3.2.3](../detailed-design/58-invoice-service-detailed-design.md)／[36 §3.1](../detailed-design/36-mq-and-event-catalog.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| AFTERSALE_CASE | AFTERSALE_CASE | AFTERSALE_CASE | 售後案件退款 | AfterSalesRefundEventHandler.handleRefundCompleted（僅 duplicate == false 分支） |
| SELLER_CANCEL | SELLER_CANCEL | SELLER_CANCEL | 賣家取消訂單 | AfterSalesEventConsumer.onCancelCompleted 新抽的 tx handler |
| AUTO_REFUND | AUTO_REFUND | AUTO_REFUND | 系統自動退款 | AutoRefundTxHandler.completeAutoRefund |

---

## SellerTaxObligation

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes —— 賣家 S02 申請表單的單選項；ADM A03 審核卡片顯示賣家的自述
- **使用服務**: invoice, gateway
- **DB 儲存欄位**: `seller_tax_profiles.claimed_obligation`（存 Value；值域由 `chk_stp_obligation` 約束）
- **說明**: 賣家**自述**的開票義務。⚠️ 這是自述不是判定依據——判定結果在 review_status（APPROVED_INVOICE_REQUIRED／APPROVED_INVOICE_EXEMPT）。兩者不一致是正常的，ADM 審核時要看得到差異。
- **相關設計書**: [58 §5.1.2](../detailed-design/58-invoice-service-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| REQUIRED | REQUIRED | REQUIRED | 應開統一發票 | 賣家自述已辦稅籍登記且應開立統一發票 |
| EXEMPT | EXEMPT | EXEMPT | 免用統一發票 | 賣家自述屬免用統一發票範圍 |
| UNKNOWN | UNKNOWN | UNKNOWN | 尚未填答 | 預設值；DRAFT 階段尚未選擇 |

---

## SellerTaxEntityType

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes —— 賣家 S02 申請表單的單選項；ADM A02 佇列可依此篩選
- **使用服務**: invoice, gateway
- **DB 儲存欄位**: `seller_tax_profiles.entity_tax_type`（存 Value）
- **說明**: 賣家的營業主體類型。⚠️ **正式值域待會計師／法務覆核**（需求書明標）；本表為 Phase 1 的最小可用集合，補值時只改本檔再 generate.sh，不動 schema（欄位為 varchar(32)，無 CHECK）。
- **相關設計書**: [58 §5.1.2](../detailed-design/58-invoice-service-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| FARMER | FARMER | FARMER | 農漁民／農戶 | 個人從事農林漁牧生產 |
| SOLE_PROPRIETOR | SOLE_PROPRIETOR | SOLE_PROPRIETOR | 獨資商號 | 已辦商業登記的獨資事業 |
| PARTNERSHIP | PARTNERSHIP | PARTNERSHIP | 合夥事業 | 已辦商業登記的合夥事業 |
| COMPANY | COMPANY | COMPANY | 公司 | 依公司法設立 |
| OTHER | OTHER | OTHER | 其他 | 上述以外；ADM 審核時必須在 review_note 註明實際型態 |

---

## SellerTaxReviewDecision

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: No —— ADM A03 審核面板專用的命令值域（走 ADMIN_ENUMS 供應）
- **使用服務**: invoice
- **DB 儲存欄位**: `invoice_admin_audit_logs.action` 的一部分（ADM 請求 body 欄位 ＋ `decisionHistory[]` 逐筆落庫）。⚠️ **它確實會寫進 DB** ⇒ 必須進 `GO_REGISTRY_ENUMS`，否則 Go 側只能寫 `case "APPROVE_INVOICE_REQUIRED":` 這種字串字面值（紅線 6）。
- **說明**: ADM 對賣家稅務資格的**決定（動詞）**。⚠️ 與 SellerTaxReviewStatus（狀態，名詞）刻意分開命名，兩者不收斂成同一個字（58 §7.3.3 末段）。**8 值定版**＝58 §7.3.3 的七值 ＋ 58 §6 原有的 `KEEP_UNDER_REVIEW`（58 §7.3.3 本輪已補 T16 承載它）。
- **相關設計書**: [58 §7.3.3](../detailed-design/58-invoice-service-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| APPROVE_INVOICE_REQUIRED | APPROVE_INVOICE_REQUIRED | APPROVE_INVOICE_REQUIRED | 核定應開統一發票 | 端點 40／58 §7 T07；來源狀態 UNDER_REVIEW／SELF_ISSUE_PENDING；需 expectedVersion CAS |
| APPROVE_INVOICE_EXEMPT | APPROVE_INVOICE_EXEMPT | APPROVE_INVOICE_EXEMPT | 核定免用統一發票 | 端點 40／T08；另需已取得收據代製授權（S05），且 `confirmed=true` 二次確認 |
| REQUEST_SUPPLEMENT | REQUEST_SUPPLEMENT | REQUEST_SUPPLEMENT | 要求補件 | 端點 40／T05；轉 SUPPLEMENT_REQUIRED；**不重置 60 天期限** |
| KEEP_UNDER_REVIEW | KEEP_UNDER_REVIEW | KEEP_UNDER_REVIEW | 暫不裁決（留在佇列） | 端點 40／**T16**；狀態自轉移 UNDER_REVIEW → UNDER_REVIEW，**只寫稽核**，不動 `pending_valid_until` 與 `extension_count` |
| REJECT | REJECT | REJECT | 駁回 | 端點 40／T09；必填理由；cooldown_until = now + 7 天 |
| REVOKE | REVOKE | REVOKE | 撤銷已核定資格 | 端點 40／T14；雙人確認；來源狀態必為 APPROVED_* |
| REOPEN_REVIEW | REOPEN_REVIEW | REOPEN_REVIEW | 發起複審／受理逾期補件 | 端點 40／T13／T15／T12；回到 UNDER_REVIEW；必填 recheck_reason；自 EXPIRED 進來免冷卻 |
| EXTEND | EXTEND | EXTEND | 延長審核期限 | 🔴 **落點是端點 41 不是 40**（它需要 `extendDays`，守衛 `extension_count = 0`，失敗碼 9323）；58 §7 T11；狀態不變，就地改寫 pending_valid_until。**仍屬同一個 enum**——端點 41 成功時要往 `decisionHistory` 寫一筆 `decision = "EXTEND"` |

---

## InvoiceAdjustmentTrigger

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: No —— 只有 ADM **A13**（發票文件詳情）的折讓／作廢歷程用它篩選與顯示（走 ADMIN_ENUMS 供應，不受可見性過濾）。⚠️ **不是 A06**：`58A` 的畫面對照把 `InvoiceAdjustmentStatus`／`InvoiceAdjustmentType`／本 enum 三者一起掛在 **A13**，A06 是 job 詳情（端點 51）
- **使用服務**: invoice
- **DB 儲存欄位**: `invoice_adjustments.trigger_kind`（`varchar(24)`，存 Value；值域由 `chk_invadj_trigger` 約束）
- **說明**: 一次稅務調整事件的**觸發來源**。它同時是冪等鍵的一段（58 §5.3.2），且與兩個配對 CHECK 綁死：`chk_invadj_refund_pair`（`ORDER_REFUND` ⇔ `refund_no` 非空）與 `chk_invadj_correction_pair`（`BUYER_CORRECTION` ⇔ `correction_request_id` 非空）。⇒ **加值必須同批改那兩條 CHECK**，否則新來源的配對欄位無人守。
- **相關設計書**: [58 §5.1.7](../detailed-design/58-invoice-service-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| ORDER_REFUND | ORDER_REFUND | ORDER_REFUND | 訂單退款 | 由 `order.refund.finalized` 觸發；`refund_no` 必填（＝權威退款單號） |
| BUYER_CORRECTION | BUYER_CORRECTION | BUYER_CORRECTION | 買家更正發票資料 | 作廢重開鏈的作廢段，emitter ＝ 58 §7.3.6 **R04**（預檢通過且 document 已 `ISSUED` ⇒ 建 VOID operation，`adjustment_type=VOID`）；`correction_request_id` 必填 |
| ADM_MANUAL | ADM_MANUAL | ADM_MANUAL | 管理員手動發起 | ADM 在異常工作台直接建立調整；兩個配對欄位皆為空 |

---

## InvoiceTaxRiskFlag

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: No —— 只有 ADM A02 佇列與 A03 審核卡片顯示（走 ADMIN_ENUMS 供應，不受可見性過濾）
- **使用服務**: invoice
- **DB 儲存欄位**: 無 —— **推導值**，由 invoice-service 在查詢時即時計算，不落庫（落庫會需要一支重算任務，而那是《後端服務責任邊界規範》禁止的漂移偵測基礎設施）
- **說明**: ADM 審核賣家稅務資格時的風險提示。**封閉三值，沒有「其他」**——沒有定義的風險標記等於沒有標記（58 §6.1.12 逐字）。⚠️ 這些是**提示不是駁回理由**（`58A` §B-3.5 逐字：`TAX_ID_MISMATCH_KYC` 只是「提醒有差異」）。
- **相關設計書**: [58 §6.1.12](../detailed-design/58-invoice-service-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| TAX_ID_MISMATCH_KYC | TAX_ID_MISMATCH_KYC | TAX_ID_MISMATCH_KYC | 統編與實名資料不符 | 申請填寫的統編與賣家 KYC 認證單上的統編不同；提示 ADM 追問，不是駁回理由 |
| REPEAT_APPLICATION | REPEAT_APPLICATION | REPEAT_APPLICATION | 90 天內重複送審 | 90 天內第 3 次以上送審（與決策 C3 的 7 天冷卻是兩件事：冷卻擋的是頻率，本旗標提示的是模式） |
| OPEN_COMPLAINTS | OPEN_COMPLAINTS | OPEN_COMPLAINTS | 有未結案發票申訴 | 該賣家有 `invoice_complaints.status ∈ {OPEN, OVERDUE, SELLER_RESPONDED, ESCALATED_TO_ADM}` 的案件 |

---

## CommerceModel

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: order, payment, shipping, settlement, invoice
- **DB 儲存欄位**: `orders.commerce_model`（存 Value；值域由 `chk_orders_commerce_model` 約束）
- **說明**: 商流模式——**這筆錢誰收、誰開票**，決定整條帳務軸。訂單快照六欄之一：付款後鎖定，改政策不得回溯既有訂單。取**短名**（不把 provider 綁進商流維度），與 `provider` 維度正交。🔴 **本值域是三條商流帳務軸互斥的分界線**，65 定版、66 只引用。
- **特殊方法**: 無
- **相關設計書**: [65 §5.1／§0.6](../detailed-design/65-fulfillment-platform-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| SELLER_DIRECT | SELLER_DIRECT | SELLER_DIRECT | 賣家直營 | 賣家為收款主體與開票人。**既有全部訂單皆為本值**，收款走 payment 模組（賣家的收款帳戶）。撥款資格述詞對本值回 NOT_APPLICABLE——不是「不合格」，是不在撥款軸上 |
| PLATFORM_CONSIGNMENT | PLATFORM_CONSIGNMENT | PLATFORM_CONSIGNMENT | 平台受託代銷 | 平台以代理商戶收款、對買家開票，再結算撥付賣家。**必須帶 `consignment_agreement_version`**（`chk_orders_consignment_agreement`），且 `collection_model` 必須是 PLATFORM_AGENT_MERCHANT |

---

## CollectionModel

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: order, payment, settlement
- **DB 儲存欄位**: `orders.collection_model`（存 Value；值域由 `chk_orders_collection_model` 約束）
- **說明**: 收款模式——**款項實際經過誰的手**。訂單快照六欄之一。🔴 與 `commerce_model` 由 `chk_orders_policy_matrix` 綁成雙條件式（兩者必須同時是平台側或同時是賣家側），與 `invoice_model` 由 `chk_orders_invoice_collection` 綁死（收款主體與開票 issuer 必須一致）。**這是通用維度，不得把 provider 名稱寫進值域**——下一個 provider 代收會需要第四個值，而 provider 已由 `ShippingMethod` 承載。
- **特殊方法**: 無
- **相關設計書**: [65 §5.1.2／§5.1.3a](../detailed-design/65-fulfillment-platform-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| SELLER_MERCHANT | SELLER_MERCHANT | SELLER_MERCHANT | 賣家子商店收款 | 款項直接進賣家的收款帳戶，收款走 payment 模組。**現況全部訂單皆為本值** |
| PLATFORM_AGENT_MERCHANT | PLATFORM_AGENT_MERCHANT | PLATFORM_AGENT_MERCHANT | 平台代理商戶收款 | 平台代收目前沒有收款路徑。🔴 結帳由 `requireSupportedCollectionModel` 在**結帳當下 fail-closed**（PLATFORM_COLLECTION_NOT_CONFIGURED，9503 群），不得建單後才發現 |
| PROVIDER_COLLECTED | PROVIDER_COLLECTED | PROVIDER_COLLECTED | 物流商代收 | 由物流商在交付時代收貨款（如超商取貨付款）。⚠️ 值域內但**尚無寫入路徑**——書面契約到位前由 flag 擋住，這是刻意的 |
| EXTERNAL_PREPAID | EXTERNAL_PREPAID | EXTERNAL_PREPAID | 外部預付 | 款項在平台之外已完成收取。⚠️ 同上，值域內但尚無寫入路徑 |

---

## FulfillmentMode

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: order, shipping
- **DB 儲存欄位**: `orders.fulfillment_mode`（存 Value；值域由 `chk_orders_fulfillment_mode` 約束）
- **說明**: 履約模式——**誰負責把貨送到**。訂單快照六欄之一。⚠️ 與 `ShippingMethod` **不完全正交**：`MERCHANT_DELIVERY`(3005) 必然是 `SELLER_MANAGED`，由 `chk_orders_fulfillment_mode_consistent` 保證兩欄一致，否則兩份真相必然漂移。
- **特殊方法**: 無
- **相關設計書**: [65 §5.1／§7.1.1.5](../detailed-design/65-fulfillment-platform-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| SELLER_MANAGED | SELLER_MANAGED | SELLER_MANAGED | 賣家自行履約 | 賣家自己出貨或自行配送。3005 必然落在本值 |

---

## InvoiceModel

- **類別**: 業務類型碼
- **介面**: CodeMeta
- **前端可見**: Yes
- **使用服務**: order, invoice, settlement
- **DB 儲存欄位**: `orders.invoice_model`（存 Value；值域由 `chk_orders_invoice_model` 約束）
- **說明**: 買家發票開立模式——**誰對買家開票**。訂單快照六欄之一。**擴充 58 號既有 issuer→recipient 模型，不另立一套**。🔴 與 `collection_model` 由 `chk_orders_invoice_collection` 綁死：開票 issuer 必須與收款主體一致，否則收款證據與開票證據對不起來。
- **特殊方法**: 無
- **相關設計書**: [65 §5.1.2](../detailed-design/65-fulfillment-platform-detailed-design.md)

| Name | Code | Value | Label | Description |
|------|------|-------|-------|-------------|
| SELLER_TO_BUYER | SELLER_TO_BUYER | SELLER_TO_BUYER | 賣家對買家開立 | 賣家為開票人。**現況全部訂單皆為本值** |
| PLATFORM_TO_BUYER | PLATFORM_TO_BUYER | PLATFORM_TO_BUYER | 平台對買家開立 | 平台為開票人（受託代銷）。必須搭配 `collection_model = PLATFORM_AGENT_MERCHANT` |

---

