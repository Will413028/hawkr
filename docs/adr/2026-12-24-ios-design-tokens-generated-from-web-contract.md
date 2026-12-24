# iOS 的顏色跟 Web 的語意角色，由跨平台契約生成 Swift，並提供高對比版本

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-24） |
| 領域 | frontend |
| 日期 | 2026-12-24 |
| 影響範圍 | `ios/HawkrKit/Sources/HawkrDesign`、`website/design-system/cross-platform-tokens.json`、`website/scripts/check-cross-platform-tokens.mjs`、計畫 `docs/plans/2026-12-22-ios-app.md` 步驟 5 |
| 相關 | 補充 `docs/adr/2026-12-22-ios-phase-one-foundations.md` 的 D4（系統元件加品牌色）；畫面稿見計畫附件 `screens-brief.md` |

## 脈絡

畫面稿有兩個深色值是稿子自訂的：品牌淡底色 `#3a3226` 與次要文字 `#b4b9be`，Web 沒有相同的值。原計畫是在 Swift 手寫色值，再讓檢查器解析 Swift 與 Web 比對。

約束：

- 外部：Apple 要求自訂色提供淺色、深色與各自的高對比版本，對比至少 4.5:1（[Color](https://developer.apple.com/design/human-interface-guidelines/color)、[Dark Mode](https://developer.apple.com/design/human-interface-guidelines/dark-mode)）。
- 沿用：不改 Web 的 token 值。仍成立：Web 的值已有對比檢查守著，缺口在 App。
- 不再成立而拿掉：「外觀必須等於畫面稿的色值」。那兩個值沒有設計依據，Will 同意改掉。

## 考慮過的方案

顏色的來源：

| 方案 | 取捨 |
|---|---|
| A. 淺深都用 Web 的同一個語意角色（採用，業界基準） | 一個角色同時定義淺深兩值。[Primer](https://github.com/primer/primitives/blob/main/src/tokens/functional/color/bgColor.json5) 的 `bgColor.accent.muted` 淺色不透明、深色是主色加 10% 透明度；代價是黑底上的淡底色比畫面稿暗，與背景的對比由 1.66 降到 1.19（淺色為 1.15） |
| B. 保留畫面稿的值，登記為 App 專用例外 | 外觀不變；但 Web 改品牌色時 App 不會跟上 |
| C. 次要文字用系統的 `secondaryLabel` | 最貼近系統；但白底上的對比約 3.4:1（依已知色值計算），低於 4.5:1 |

值怎麼到 Swift：

| 方案 | 取捨 |
|---|---|
| D. 由契約生成 Swift（採用，業界基準） | 值只有一份，和共用文案、圖片 preset 的做法相同；代價是多一支生成器。做法同 [Style Dictionary](https://styledictionary.com/info/architecture/)，不引入它：內建的 Swift 格式沒有說明如何支援淺深色，自己仍要寫 |
| E. 手寫 Swift，檢查器解析後比對 | 不用生成器；但值有兩份，還要維護 Swift 解析器 |

## 決策

- **D1**：採 A。品牌淡底色對應 `--theme-primary-subtle`，次要文字對應 `--theme-text-muted`。
- **D2**：採 D。`cross-platform-tokens.json` 記錄 App 角色的淺深值，檢查器比對它與 Web CSS 的兩個主題，生成器輸出 `HawkrDesign/gen/`，CI 擋下過期或手改的生成檔。
- **D3**：高對比模式下，次要文字改用 `--theme-text-body`，品牌色改用 `--theme-action-primary-hover`，一併生成。

## 理由與代價

- 自訂例外省下一次外觀改動，換來兩端各自漂移；提示框都有圖示或文字，不靠底色傳達意思，所以接受較低的底色對比。
- 半透明色的實際顏色隨底色變動，放在商品圖等不固定的底色上時不適用。

## 後果

重新評估的條件：

- App 不再與 Web 共用品牌色。
- Web 的 token 改由設計工具或單一來源生成：App 改接同一個來源。
- 無障礙稽核在這些角色上回報對比不足。
