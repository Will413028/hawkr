# 本階段用到的外部介面

快照：repo commit `1fc666c01`；第三方版本以 GitHub releases 與該 tag 的原始碼查得，2026-12-22。重查：`gh api repos/<owner>/<repo>/releases`。

## 後端 RPC

| 畫面 | RPC | 登入 |
|---|---|---|
| 首頁 | `DiscoveryPublicService.ListHomeBlocks`、`SuggestRecommendedSellers`、`ContentPublicService.ListLiveBanners` | 否 |
| 分類與列表 | `CatalogPublicService.ListCategories`、`SearchProducts`（不帶關鍵字）、`GetProductFilterOptions`、`ListCollectionProducts` | 否 |
| 搜尋 | `CatalogPublicService.SuggestProductNames`、`SuggestTrendingHashtags`、`SearchProducts` | 否 |
| 店家頁 | `SellerPublicService.GetStore`、`CatalogPublicService.SearchProducts`（`store_ids`） | 否 |
| 評價列表 | `ReviewPublicService.ListProductReviews`、`GetProductReviewStats` | 否 |
| 檢舉評價 | `SubmitReport`（`api/hawkr/moderation/v1alpha1/`） | Bearer |
| 商品頁 | `CatalogPublicService.GetProduct`、`ReviewPublicService.GetProductReviewStats`、`ListProductReviews`、`SellerPublicService.RecordProductView`（已登入時帶 Bearer） | 否 |
| 商品頁（已登入） | `BuyerAppService.RecordVisit` | Bearer |
| 登入 | `IdentityPublicService.IssueAppLoginNonce`、`ExchangeIdToken` | 否 |
| 我的 | `IdentityAppService.GetSession`、`SignOut`、`BuyerAppService.GetProfile` | Bearer |
| 只供步驟 6 驗收 | `IdentityAppService.ListSessions` | Bearer |

`ListHomeBlocks` 只有商品合輯區塊帶資料；推薦店家與貼文只回種類、標題與介紹（`backend/docs/modules/discovery.md`）。推薦店家的內容另以 `SuggestRecommendedSellers` 取得（D11）；貼文略過（D7）。

## 登入設定

值不進版控，放 `ios/Config/Local.xcconfig`（git 忽略），範本 `ios/Config/Local.example.xcconfig` 進版控。client secret 不進 App。

| 設定 | 用途 | 要對齊的後端設定 |
|---|---|---|
| Google iOS client ID | SDK 的 client ID；ID token 的 `azp` | `GOOGLE_APP_CLIENT_IDS` 要加入它 |
| Google web client ID | SDK 的 server client ID；ID token 的 `aud` | 等於 `GOOGLE_WEB_CLIENT_ID` |
| 反寫的 Google iOS client ID | Info.plist 的登入回呼 URL scheme | 無 |
| LINE Channel ID | SDK 設定；ID token 的 `aud` | 等於 `LINE_CHANNEL_ID` |
| `line3rdp.<bundle ID>`、`lineauth2` | Info.plist 的 URL scheme 與可查詢的 scheme | 無 |

來源：`git show flutter-freeze-2026-12-06:buyer-app/README.md`「登入設定」、`backend/docs/modules/identity.md` §7。

## 第三方套件（直接依賴；傳遞依賴的版本清單由步驟 1 產出）

| 套件 | 建議版本 | 發佈日 | 依據 |
|---|---|---|---|
| `connectrpc/connect-swift` | 1.2.3 | 2026-05-21 | `Package.swift`：iOS 12、macOS 10.15 以上；`ProtocolClientConfig` 有 `unaryGET`、`timeout`、`interceptors`，預設接受 gzip；interceptor 不能重送；傳遞依賴有 swift-nio、swift-nio-http2、swift-nio-ssl；`ConnectError.unpackedDetails()` 解錯誤細節 |
| `apple/swift-protobuf` | 1.42.1 | 2026-12-02 | connect-swift 要求 1.31.0 以上；1.43.0 之後的版本到 2026-12-22 才滿或未滿兩週 |
| `google/GoogleSignIn-iOS` | 10.1.0 | 2026-10-23 | iOS 15 以上；`GIDSignIn.h` 的登入方法直接收 `nonce`；傳遞依賴有 AppAuth-iOS、app-check、GTMAppAuth、gtm-session-fetcher、GoogleUtilities |
| `line/line-sdk-ios-swift` | 5.18.0 | 2026-12-01 | iOS 15 以上；`LoginManager.Parameters.IDTokenNonce` |
| `kean/Nuke` | 13.2.3 | 2026-11-08 | iOS 15 以上、沒有傳遞依賴；只用 `Nuke`、`NukeUI`；14 要求 Xcode 27（ADR `docs/adr/2026-12-23-ios-image-loading-with-nuke.md`） |

## 建置環境

| 項目 | 事實 |
|---|---|
| 本機 | Xcode 27.2（27B52）、Swift 6.4.2、iOS 27.2 SDK；`xcrun simctl list runtimes` 是空的，要先下載模擬器 runtime；系統磁碟剩 21 GiB |
| CI | GitHub 標準 runner `macos-26`（arm64），Xcode 26.6 與 iOS 26.5 模擬器；`xcode-27` 等不到機器（`spikes.md` e） |
