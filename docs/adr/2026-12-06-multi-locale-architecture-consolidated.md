# 多語系架構：買家與賣家介面 zh-TW／en、語系路由與共用文案目錄（整合版）

| 項目 | 值 |
|---|---|
| 狀態 | accepted（整合並取代 `2026-10-17-multi-locale-architecture.md` 的原決策與 5 則修訂；原檔保留歷史） |
| 領域 | contract |
| 日期 | 2026-12-06 |
| 影響範圍 | `website/`、`admin/`、`packages/hawkr-api-ts`、`packages/hawkr-ui-text-ts`、行動端（iOS Swift 重寫規劃）、`backend/internal/httpapi/rpc`、各模組 `internal/text`、`backend/internal/modules/{identity,notification}`、`website/docs/legal` |
| 取代 | `2026-10-17-multi-locale-architecture.md` |
| 相關 | `docs/conventions/user-facing-terminology-glossary.md`、`docs/conventions/ui-text-catalog.md`、`website/docs/i18n-routing.md` |

> 本檔整合 `2026-10-17-multi-locale-architecture.md` 的原決策與 5 則修訂；歷史脈絡、已退場的 Clerk 細節與原始簡報論證見原檔（原簡報位於 `git show daf9601ae:./backend/docs/plans/2026-09-29-a3-buyer-seller/step10e-i18n-brief.md`）。

## 脈絡

- 需求：買家面與賣家面支援 `zh-TW` 與 `en`（預設 `zh-TW`，主市場為台灣）；`admin/` 僅 `zh-TW`（除了後台系統公告，見 D3）。英文翻譯與法律參考譯本於發佈門檻達成後開放，不採「缺翻譯就中英混雜退回中文」。
- 約束：
  - 系統未上線，不受相容性約束；沒有專職外部譯者，英文由 LLM 依術語表起草並由維護者審閱。
  - Google 多語系指引（每個語言一個 URL、不依瀏覽器語言自動導向、買家公開頁需可索引）；Google／LINE 外部授權頁與 AMEGO／物流單據維持第三方或中文格式。
  - website 部署於 Vercel（`docs/adr/2026-11-01-website-hosting-vercel.md`），且伺服器端不可透過 BFF 覆寫多語系 header。

## 決策

### D1 語系路由、Header、SEO 與帳號偏好

- **website 路由（`next-intl` `as-needed`）**：`zh-TW` 在 `/`、`en` 在 `/en`，關閉 `localeDetection`，站內導覽經 `website/lib/intl/navigation.ts`（與 `lib/intl/native-link`）自動帶入語系前綴並以 `next-intl` `usePathname()` 保持 SSR／hydration 一致，測試 `tests/navigation-layer.test.ts` 守住出口。
- **已發佈（`published locales`）vs 會路由（`routed locales`）**：兩份獨立清單（website 依買家頁與賣家中心拆分，目前皆為 `["zh-TW"]`）。prod 只路由已發佈語系（未發佈語系 `/en` 回 404、`LAUNCH_BLOCKERS` 非空時測試擋下切換）；dev flavor 路由所有支援語系供開發預覽。介面達 0 未翻譯文字後方可開啟 `en`。
- **HTML 與 SEO**：`<html lang>` 直接寫語系標籤（`zh-TW`、`en`；`/adm` 與 `global-not-found` 固定 `zh-TW`）；`hreflang` 僅列已發佈語系，`x-default` 指向**同一頁的預設語系網址**（如 `/faq` 的 `x-default` 為 `/faq`，僅首頁為 `/`）；`/en` 的 UGC 頁（`/products`、`/sellers`、`/feed`）由 middleware 回 `X-Robots-Tag: noindex` 並排除在 sitemap 外（`/market/products` 屬分類頁可索引）；`buildRootMetadata` 明確指定根 `openGraph.images`（不設根 `twitter.images` 免覆蓋商品圖）；賣家 JSON-LD（`ProfilePage`）不帶 `inLanguage`。
- **API 傳輸與帳號偏好**：client transport 送單一 `Accept-Language`（由路由語系決定，不讀可能被瀏覽器翻譯修改的 DOM `<html lang>`）；後端以 `language.Matcher` 協商（信心值不足退回 `zh-TW`），回應帶 `Vary: Accept-Language`；`identity.accounts.preferred_locale` 記最後一次有效的 UI 語系供非同步通知與伺服器連結加前綴；`admin` 固定 `zh-TW`（`staff` 受眾）。

### D2 共用文案目錄與窮舉保證

- **目錄分界（2026-10-22 修訂）**：只由契約值決定、且（兩個以上 client 用到，**或**只在某個目錄 enum 成員確定成立的分支／資料裡才出現）的文字進共用文案目錄（`backend/internal/platform/uitext/catalog/`），加上 Connect 錯誤碼預設文字（`common.error.<CODE>`）；其餘文字放各端自己的資源。
- **格式與生成**：key 採不帶版本的 descriptor 路徑，來源為帶說明的結構化 JSON，以 ICU MF1 受限子集（`{arg}`、`select`、`plural`）由 `backend/cmd/uitext-gen` 直接生成 Go 函式與 TS next-intl namespace（原 Dart 生成輸出已隨 `docs/adr/2026-12-06-ios-only-swift-single-app.md` 移除，未來 iOS Swift 重寫時由 `uitext-gen` 加 Swift 輸出並延伸 drift 檢查）。
- **窮舉保證（2026-10-17 修訂）**：TS 生成物鍵型別為 `Readonly<Partial<Record<number, …>>>`（`keys.gen.ts`、`zh-tw.gen.ts` 以值號為 key），型別系統不檢查窮舉，因此**完整性與窮舉一律由生成器的驗證保證**（預設語系完整且各有通用的「未知」），不依賴語言型別系統檢查。

### D3 伺服器產生文字與後台公告例外

- **模組句子**：每個模組的句子放自己的 `text/zh-TW.json`、`text/en.json` 生成 `text_gen.go`；共用 HTTP 層 `httpapi/rpc` 也擁有一組同格式的伺服器句子（`backend/internal/httpapi/rpc/internal/text`，例如冪等請求處理中、同鍵不同內容）；`apperr` 收依 tag 延後組字的文字值；`Status.message` 與 `FieldViolation.description` 給開發者除錯（不隨語系變），給使用者看一律附 `LocalizedMessage`（已拿掉 client 在 `description` 的退路）。
- **後台系統公告例外（2026-11-24 修訂）**：`notification` 的後台系統公告（`docs/adr/2026-11-23-notification-a8-execution-decisions.md` D17）固定只寫單一英文 `title`／`body`，不分語系、不依請求語系選擇，作為 `zh-TW／en` 與 `admin 固定 zh-TW` 的唯一明文例外。

### D4 CI 守門與 TMS 流程

- 現階段不自架或購買 TMS，以 repo 檔＋PR 審查推進；CI 擋 ICU 語法、語系 key／參數一致、說明必填、已發佈語系 100% 覆蓋、未使用 key 與生成 drift，並於開發與 preview 環境提供 pseudo-locale 檢查未抽出字串與截斷。
- **硬寫中文 ratchet（2026-10-22 修訂）**：改為**逐筆 baseline**（「檔案＋字面值內容」AST 記錄，支援複數同句、不受換行影響，新檔必須 0 命中，只減不增）；另配合依條件判斷的 enum 文字守門（`check-enum-text`）擋住 client 自行替目錄 enum 成員寫文字。

### D5–D6 業務格式、內容資料與法律文件

- **格式與 UGC**：業務時間一律台北時間（不依裝置時區改動，非台北時標註「台北時間／Taipei time」）；金額一律 `NT$` 0 位小數；UGC 不翻譯並標 `lang="zh-TW"`；平台結構化多語內容採 `LocalizedText` JSONB（CHECK 必有 `zh-TW`）；中文 `pg_trgm` 檢索暫不涵蓋英文關鍵字；台灣地址存代碼依語系查名稱（物流單據維持中文）。
- **法律文件**：以中文正本（`website/docs/legal/<doc>.md`）為準，英文版（`<doc>.en.md`）加 `translationOf` 對齊正本版本（`en` 已發佈時，若 `translationOf` 不等於正本現行版本則生成器失敗）並於頁首標註「參考譯本、以繁體中文版為準」；同意紀錄除保留 `kind` 與中文正本 `version` 外，另記 `displayed_locale` 與 `displayed_translation_version`。

## 後果與重新評估

- **接受的代價**：`/en` 開啟前須完成英文翻譯、語言切換器、server-side locale 快取隔離與 `/en` 404 頁（`LAUNCH_BLOCKERS`）；原兩支 Flutter App 已從 `dev` 刪除（保存於 tag `flutter-freeze-2026-12-06`）並改以單一 iOS Swift App 重寫（`docs/adr/2026-12-06-ios-only-swift-single-app.md`），未來 Swift 端承接同一套 `Accept-Language`、`zh-TW`/`en` 與共用目錄契約。
- **重新評估條件**：出現第三語系或第一位非工程譯者時引入自架 Tolgee／Weblate；RPC 需與 UI 語系獨立切換語言時加 `language_code`；英文買家比例或回饋顯示需要時評估 UGC 機器翻譯加「顯示原文」並解除 `/en` UGC 頁的 `noindex`；ECMA-402 與 Swift 有穩定 MF2 支援時評估升級；律師審閱法律文件條款後調整語言條款。

## 修訂：`apperr` 的使用者句只收目錄句（2026-12-24，Will 決定）

原決策段保留歷史。D3「`apperr` 收依 tag 延後組字的文字值……給使用者看一律附 `LocalizedMessage`」改依 `2026-12-24-user-errors-from-text-catalogs.md`：使用者入口只收 `uitext.Message`，開發者入口的錯誤不附頂層 `LocalizedMessage`。
