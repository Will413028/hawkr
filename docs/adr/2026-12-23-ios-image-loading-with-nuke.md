# iOS 圖片載入用 Nuke 並包在 RemoteImage 內；image gateway 的轉檔失敗回應只短暫快取

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-23） |
| 領域 | frontend |
| 日期 | 2026-12-23 |
| 影響範圍 | `ios/HawkrKit`、`backend/workers/image-gateway`、計畫 `docs/plans/2026-12-22-ios-app.md` 步驟 3b |
| 相關 | 補充 `docs/adr/2026-12-22-ios-phase-one-foundations.md` 的 D6（依賴清單）；圖片網址的契約見 `docs/adr/2026-09-25-api-image-uri-template.md` |

## 脈絡

商品列表要在快速捲動時顯示大量圖片，需要磁碟與記憶體快取、相同請求合併、離開畫面時取消、背景解碼與預先載入。image gateway 已提供固定尺寸的 preset，網址內容不變，成功回應快取一年。

約束：

- 外部：最低 iOS 26（基礎決定 D1），CI 是 Xcode 26.6（Swift 6.3），不能用 iOS 27 的 API，也不能用要求 Swift 6.4 的套件。
- 外部：新依賴要發佈滿兩週並經同意（根目錄 `AGENTS.md`）。
- 不再成立而拿掉：「依賴只有 D6 的四個」。那是計畫當時的清單，沒有評估過圖片載入。

## 考慮過的方案

| 方案 | 取捨 |
|---|---|
| A. Nuke 13.2.3（採用，業界基準） | 上述能力都內建，沒有傳遞依賴，支援 iOS 15 以上；代價是多一個第三方依賴。[快取分層](https://github.com/kean/Nuke/blob/main/Documentation/Nuke.docc/Performance/Caching/cache-layers.md)；[Ice Cubes](https://github.com/Dimillian/IceCubesApp) 使用 Nuke |
| B. Kingfisher | 能力相近、使用者更多（Firefox、DuckDuckGo、WooCommerce 的 iOS App）；對本案沒有勝過 A 的地方 |
| C. 系統的 `AsyncImage` | 零依賴；但自訂 `URLSession` 與 `URLRequest` 的 API 標為 iOS 27 以上，最低版本用不到，也沒有預先載入的 API |
| D. 用 `URLSession`、`URLCache`、`NSCache`、ImageIO 自己寫 | 零依賴；但取消、合併、優先順序與預先載入的並行細節要自己長期維護 |

Nuke 14 要求 Xcode 27 與 Swift 6.4，目前不能用。

## 決策

- **D1**：採 A，exact 版本 13.2.3，只用 `Nuke` 與 `NukeUI`。型別不出 `HawkrKit`；畫面只用 `RemoteImage`。
- **D2**：App 的圖片請求明確送 `Accept`，包含 `image/avif` 與 `image/webp`。gateway 依它選格式，沒有列出時回 JPEG。
- **D3**：gateway 轉檔失敗而改回原圖時，只快取 60 秒；成功的轉檔與 `original` 維持一年。

## 理由與代價

- 自己寫省下一個依賴，換來一段要長期維護的並行程式，不划算；包一層讓之後更換只改 `RemoteImage`。
- D3：原本失敗回應也標一年不變，一次暫時故障會讓瀏覽器、CDN 與 App 長期留著未縮的原圖。在 App 端補救只修到一個消費端。代價是永遠無法解碼的圖每 60 秒會重試一次轉檔。

## 後果

重新評估的條件：

- CI 升到 Xcode 27：升 Nuke 14。
- 第一次送審前仍是 13.x：13.2.3 讀檔案存取時間，但套件沒有附隱私權清單（Nuke 14 有），要先升級或由 App 補上宣告。
- 最低版本升到 iOS 27：重新評估 `AsyncImage`。
- 13.x 停止修補，而仍不能升 14。

## 修訂

### 2026-12-31：CI 升到 Xcode 27，Nuke 升到 14.0.0（Will）

- 「重新評估的條件」第一條成立：CI 改用 `xcode-27` runner 的 Xcode 27.2，D1 的版本由 13.2.3 改成 14.0.0。脈絡裡「CI 是 Xcode 26.6」與「Nuke 14 目前不能用」不再成立。
- 其餘不變：只用 `Nuke` 與 `NukeUI`，型別不出 `HawkrKit`，畫面只用 `RemoteImage`。最低版本仍是 iOS 26。
- 動圖仍只顯示第一格：`RemoteImage` 用自訂內容顯示 `state.image`，請求帶 `thumbnail`，Nuke 14 不會替這種請求附上動畫。
- 代價：`xcode-27` 映像沒有 iOS 26 模擬器，CI 不再在最低版本上跑 UI 測試；這個 runner 也曾等不到機器。
