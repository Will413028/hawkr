# iOS App 第一階段的基礎決定：最低版本、生成碼、識別碼、視覺方向與範圍

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-22） |
| 領域 | frontend |
| 日期 | 2026-12-22 |
| 影響範圍 | `ios/`（新增）、`api/` 的生成端、`.github/workflows/`、`website/public/apple-app-site-association` |
| 相關 | `docs/adr/2026-12-06-ios-only-swift-single-app.md`（D1–D5 不變，本檔補上它沒決定的部分）；`docs/adr/2026-12-06-identity-self-hosted-federated-login-consolidated.md`；`docs/adr/2026-12-06-multi-locale-architecture-consolidated.md`；計畫 `docs/plans/2026-12-22-ios-app.md`（同編號的決定） |

## 脈絡

行動端 ADR 決定了平台、語言與單一 App，沒有決定最低 iOS 版本、契約變動時 App 怎麼跟、App 識別碼、視覺方向與第一階段的範圍。後端 B8（訂單與售後）同時進行，契約還會變。

約束：

- external：只有一位開發者；系統從未上線，沒有既有裝置或使用者要照顧。
- external：Bundle ID 上架後不能改，Google 的 iOS 登入設定綁定 Bundle ID。
- inherited，仍成立：改契約時同一次變更更新所有消費端（根目錄 `AGENTS.md`）；它避免的是 client 與契約脫節，現在同樣適用。
- inherited，仍成立：App 登入用原生 SDK 取 ID token（登入 ADR D2）；後端的換 session 契約已依此完成。

## 考慮過的方案

| 題目 | 決策 | 沒選的方案與理由 |
|---|---|---|
| D1 最低版本 | iOS 26，即現行版 27 的前一版。支援最近兩個主版本是常見基準，Apple 公布各版本占比供判斷（[App Store 支援頁](https://developer.apple.com/support/app-store/)） | iOS 18：同一頁 2026-12-22 顯示全部裝置中 iOS 26 占 79%、iOS 18 占 14%、更早 7%（未列 iOS 27），多涵蓋約一成四裝置，但新舊系統外觀兩套都要設計與測試 |
| D2 生成碼 | 進版控，排除 `hawkr/admin`；改 `api/` 的人同一次變更重新生成並修好 App | 釘契約快照、定期同步：不拖慢 B8，但違反同次更新規則，差異累積後一次面對。基準做法之一是由 registry 發佈生成好的 SDK（[Buf generated SDKs](https://buf.build/docs/bsr/generated-sdks/overview/)）：適合契約與 client 分屬不同 repo；這裡同一個 repo，多一道發佈反而讓契約變更無法在同一個 commit 驗證 |
| D3 Bundle ID | `io.github.will413028.hawkr.app`，與 `apple-app-site-association` 已寫的值一致 | 沿用 `…hawkr.buyer.dev`：現有 Google 設定可直接用，但買賣合一的 App 會永久掛著買家名稱 |
| D4 視覺方向 | 系統元件與導覽慣例，加品牌色、圖示與商品卡（基準：[Apple HIG](https://developer.apple.com/design/human-interface-guidelines/)） | 照網頁版面重做：各端一致，但自製元件多，系統改版時要自己跟 |
| D6 直接依賴 | connect-swift、swift-protobuf、GoogleSignIn-iOS、line-sdk-ios-swift | 登入走系統瀏覽器、不加兩個登入 SDK：依賴較少，但推翻登入 ADR D2，後端也要改 |
| D7 首頁區塊 | 第一階段只顯示商品合輯，略過推薦店家與貼文 | 三種都顯示：首頁完整，但店家頁與貼文頁還沒做，卡片點不進去 |
| D8 介面語言 | 只發佈 zh-TW，介面文字從第一天進資源檔 | zh-TW 與 en 同時做：不留翻譯缺口，但共用文案目錄的英文還沒補齊，每個畫面要多審一份 |

## 理由與代價

共同取捨是用上線前沒有使用者的條件換取較少的維護面：一套系統外觀、一種發佈語言、一份跟著契約走的生成碼。

- 代價：iOS 18 以下的裝置裝不了；App 與網頁外觀不完全一致；開英文前要補一輪翻譯；首頁暫時比網頁少兩段。
- 代價：B8 每次改契約都多一個消費端要編譯與修正，diff 變大。
- 代價：Google 與 LINE SDK 帶進傳遞依賴，弱點與更新都要納入供應鏈檢查。

## 撤銷條件

- D1：出現必須支援舊裝置的使用者或合作對象。
- D2：Swift 生成或 App 修正反覆擋住後端變更，或 `ios` workflow 成為合併的主要等待時間。
- D7：店家頁與貼文頁完成時補上兩種區塊。
- D8：網頁發佈英文，或共用文案目錄的英文補齊。

## 後續

- 執行步驟、驗收與版本清單在 `docs/plans/2026-12-22-ios-app.md`；D5（各畫面的版面與流程）等該計畫步驟 4 的提案。

## 修訂：首頁補推薦店家（2026-12-23，Will）

原決策段保留歷史。D7 略過推薦店家的部分，由 `docs/adr/2026-12-23-ios-phase-one-screens-against-industry-baseline.md` 的 P3 取代；貼文仍略過。
