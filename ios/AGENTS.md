# hawkr iOS App

SwiftUI App，最低 iOS 26、只支援 iPhone（ADR `docs/adr/2026-12-22-ios-phase-one-foundations.md`）。進行中的工作見 `docs/plans/2026-12-22-ios-app.md`。

## 指令

在 repo 根目錄執行。CI 與本機都用 Xcode 27.2，CI 在 `xcode-27` 跑 iOS 27.2 模擬器。最低版本仍是 iOS 26，iOS 27 才有的 API 要用 `#available` 包住。`make generate` 另需 `api/.buf-version` 的 buf。

| 指令 | 內容 |
|---|---|
| `make -C ios check` | 驗收入口：兩份 `Package.resolved` 在版控內且一致、`swift format lint --strict`、介面文字檢查（字串不寫死中日韓文字、`xcstrings` 每個 key 有 zh-Hant 譯文）、`swift test`、App 編譯 |
| `make -C ios generate` | 由 `api/` 重新生成 Swift |
| `make -C ios ui-test` | XCUITest；只在 CI 跑 |

## 目錄

- `ios/Hawkr/`：App target。畫面在 `ios/Hawkr/Features/`，介面文字在 `ios/Hawkr/Localizable.xcstrings`。
- `ios/HawkrKit/Sources/HawkrKit/`：邏輯與 App 自己的型別，可在 macOS 上 `swift test`。
- `ios/HawkrKit/Sources/HawkrKit/gen/`：幣別小數位與圖片 preset 的生成碼，由 `make -C backend money` 與 `backend/workers/image-gateway/scripts/gen-client-presets.mjs` 產生，不得手改。
- `ios/HawkrKit/Sources/HawkrAPI/gen/`：生成碼，不得手改。
- `ios/HawkrKit/Sources/HawkrDesign/`：設計基礎（顏色、字級角色、主要按鈕、狀態畫面、載入佔位、商品卡與格線）。
- `ios/HawkrKit/Sources/HawkrDesign/gen/`：顏色、間距與圓角的生成碼，由 `website` 的 `pnpm gen:ios-tokens` 從 `website/design-system/cross-platform-tokens.json` 產生，不得手改。
- `ios/HawkrKit/Sources/HawkrUIText/gen/`：共用文案目錄、請求上限與政策適用範圍的 Swift 版，由 `make -C backend uitext` 生成，不得手改；測試的 golden 與呼叫表在 `ios/HawkrKit/Tests/HawkrUITextTests/gen/`。
- `ios/HawkrUITests/`：XCUITest，以固定回應執行、不連網。
- `ios/HawkrMockups/`：畫面稿，獨立的 App target，只用假資料；計畫收尾時刪除，正式畫面不得引用。
- `ios/Config/Info.plist`：App 的 Info.plist；其餘鍵由 build setting 生成。
- `ios/Config/App.xcconfig`：App target 的 build setting 基底，選擇性引入不進版控的 `Local.xcconfig`（範本 `Local.example.xcconfig`）。

## 規則

- 生成的 Protobuf 型別不出 `HawkrKit` 的資料層，畫面只用 App 自己的型別。
- 錯誤碼只讀 `response.error.code`，不讀由 HTTP 狀態推出的 `response.code`。
- 只由契約值決定的文字與錯誤後備句用 `HawkrUIText`（`docs/conventions/ui-text-catalog.md`），不在 `xcstrings` 或程式裡另寫。
- 介面文字放資源檔，程式裡不寫中文字串；只有繁中。key 用 Xcode 產生的符號（`home.title` 寫成 `.homeTitle`），不寫成字串，這樣用到不存在的 key 會編譯失敗。
- 圖片只用 `RemoteImage`：`docs/adr/2026-12-23-ios-image-loading-with-nuke.md`
- 依賴用 exact 版本；兩份 `Package.resolved` 都進版控，不得自動更新。
- API 位址來自 build setting `HAWKR_BASE_URL`；Debug 預設本機單體，Release 沒有預設值。
- 登入設定放 `Local.xcconfig`（與範本 `ios/Config/Local.example.xcconfig` 同目錄）（欄位見範本；網址的 `//` 寫成 `/$()/`）；缺值或 Google 的 URL scheme 不是 client ID 反寫時，該登入方式視為未設定。Google、LINE SDK 只在 `ios/Hawkr/Login/`，登入後不保留 SDK 的登入狀態。
