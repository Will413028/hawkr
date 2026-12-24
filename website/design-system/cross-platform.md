# Hawkr 跨平台視覺契約

這份契約把 **Web 現有的設計值**連到實際程式碼，讓日後改動能被檢查，並由同一份 JSON 生成 iOS App 的顏色、間距與圓角。品牌規則入口仍是 [`DESIGN.md`](../DESIGN.md)。[cross-platform-tokens.json](./cross-platform-tokens.json) 是供檢查器、生成器與元件庫閱讀的來源對照，**不是 Web 的另一套 runtime token，也不產生 CSS 檔案**。

## 日常檢查

在 website 目錄執行：

```sh
pnpm design:check
pnpm design:test
pnpm gen:ios-tokens
```

`design:check` 比對契約與 Web CSS，再確認 iOS 生成檔沒有過期、手改，`gen/` 沒有多餘檔案。`design:test` 驗證檢查器與生成器會擋住這些情況。改了契約後跑 `gen:ios-tokens`，生成檔一起提交。預設 Web root 依腳本位置決定，因此可從其他 cwd 呼叫。

## 現在保護什麼

- 15 個品牌色、12 個中性色，以及淺色表面、文字、主要操作、邊框與狀態角色。
- 4px 間距節奏、foundation 圓角 6／8／12／16／24／32 與 pill。
- 12／14／16／18／20／24 字級、正文與強調字重、正文行高。
- 標準／強調 easing，以及 Web UI kit 的 200ms 動效時間。

目前共 **81 個 token**，加上 App 段的 5 個顏色角色（各 4 種外觀，20 項比對）；連同 3 筆 exception，檢查器共做 121 項來源比對。每個 binding 指向來源 CSS 檔與 CSS 變數；checker 會解析 alias，避免只檢查色票卻漏掉已改色的 semantic role。

| Runtime 來源 | 責任 |
| --- | --- |
| `styles/foundation/00-color-config.css` | Web 色票與淺／深色語意 |
| `styles/foundation/01-tokens-theme.css` | Web foundation 字級、間距、圓角與動效 |
| `styles/components/ui-kit.css` | Web 共享元件的 UI token |

## iOS App

來源是 JSON 的 `app` 段與 Web 同一組語意角色（ADR `docs/adr/2026-12-24-ios-design-tokens-generated-from-web-contract.md`）。淺色取 `:root`，深色取 `:root` 疊上頂層 `[data-theme="dark"]`。

| App 角色 | 淺色／深色 | 高對比（淺色／深色） |
| --- | --- | --- |
| `brand` | `--theme-action-primary` | `--theme-action-primary-hover` |
| `onBrand` | `--color-neutral-white`／`--theme-text-inverse` | 同左 |
| `brandSubtle` | `--theme-primary-subtle` | 同左 |
| `secondaryText` | `--theme-text-muted` | `--theme-text-body` |
| `ratingStar` | `--page-rating-star` | 同左 |

間距用 `space.1`、`space.2`、`space.3`、`space.6`（4／8／12／24），圓角用 `radius.componentCard`（14）；元件需要別的值時加進 `app` 段，不在 Swift 重寫數值。

生成檔是 `ios/HawkrKit/Sources/HawkrDesign/gen/DesignTokens.gen.swift`。字級角色（系統 Dynamic Type 樣式，不綁 Web px）與共用元件在 `HawkrDesign` 手寫。`brandSubtle` 半透明，實際顏色隨底色變動，不放在商品圖等不固定的底色上。

範圍只有上表的顏色、間距與圓角：不生成字級、動效與陰影，不檢查畫面是否採用這些角色，也不量對比與實際觸控尺寸。

## Web 已確認、尚未統一的差異

以下是程式碼現況，不把相近值當成已一致。JSON 的 `exceptions` 會檢查已記錄的值；若值改了卻沒更新說明，檢查仍會失敗。

| 角色 | Web | 收斂方式 |
| --- | --- | --- |
| 收藏啟用色 | `#ff0000`，與 danger 分開 | 比較淺／深底的實心愛心，選定社群色；不以 danger 橘取代 |
| 基本卡片圓角 | 共享 `Card` 預設 14，foundation lg 是 16 | 分別比較 `Card` 與商品卡，收斂相同角色，不改既有 foundation 圓角值的名稱 |
| 對話框圓角 | `Dialog` 28，foundation xl 是 24 | 分別確認 modal 與 sheet 幾何，直接收斂既有 primitive |

卡片與 Dialog 的 runtime 使用位置分別為 `components/ui/Card.tsx`、`components/ui/Dialog.tsx`。`radius.componentCard`／`radius.componentDialog` 檢查的是這些來源使用的 token；checker 不解析元件 props 是否仍選用該 token，目前沒有其他自動檢查涵蓋這部分（`components/ui/Card.browser.test.tsx`、`Dialog.browser.test.tsx` 沒有斷言預設圓角）。

一般輸入欄位：Web `Input`、`Textarea`、`Select` 預設為 bordered，md 採 16px 文字、16px 水平內距、12px 圓角與奶油表面，單行最小高度 48px；正常邊框 1px、聚焦 1.5px、錯誤且聚焦 2px，停用時保留表面與可讀文字。`floatingLabel` 可在空白未聚焦時置於欄內，聚焦或填入後縮至 12px 並停留在上邊框。Web 明確指定的 flat／faded／underlined 保留原有外觀，sm 精簡欄位保留滑鼠 32px／觸控至少 44px。這是共用欄位的收斂，不代表全部輸入表面或全域 control token 已統一。Web 錯誤文字維持較深的 `danger-text` 可讀性角色，且沿用自己的深色 theme 與原生操作語意。

觸控尺寸：Web `Button` 目前 md 為 44、lg 為 48，但 UI kit 的 `--hkui-control-h-md` 仍是 40。新觸控主要操作使用 48。檢查 token 不等於量到實際 hit area。

陰影：Web foundation 與 UI kit 仍有兩套陰影。

目前 `DESIGN.md` 部分元件現況段落落後於程式：例如 Button 文件寫 md 40，但 `Button.tsx` 已是 44；Card 文件記錄鍵盤啟動缺口，但 `Card.tsx` 已有 Enter／Space 處理。依品牌入口所訂的 source authority，元件庫應呈現實際 production 元件，不能複製過期描述當成驗收結果。

## 購物車操作與文字層級

購物車採用既有平台控制項層級：Web 次要操作至少 44px、主要操作 48px。正文與輸入使用 16px、輔助資訊 14px；溫層標籤獨立於正文尺寸規則。文字旁圖示 20px／獨立圖示 24px。窄版與大字模式將商品資訊、配送費與付款金額換行，保留完整文字與操作空間。這是購物車使用端的尺寸收斂，沒有修改共享 Button 或全域 control token，驗證入口為 `Web/Cart/Cart`。字體層級參考 Material 3 與 Apple 的語意角色及縮放原則，使用局部22/28頁面與區塊標題、16/24正文與數量、14/20輔助、24/32總額；完整對應、字級設定與Web對齊溫層例外見 [購物車字體層級](./cart-typography.md)。

購物車選取範圍為一家店。Web頁頭只保留全車清空，保留店內全選，刪除操作只放在各商品旁，其他店可透過「改選本店商品」取代目前勾選。改選不移除購物車商品，取消勾選與刪除最後已選項後不自動改選其他店。訂單摘要／結帳入口標示店名，物流與商品更新中不使用前店驗證結果。Web不可購買項目不列入金額與結帳草稿，仍可從商品列逐項移除。

購物車店頭採「店名｜賣家商店」同列排列，地點置於次要資訊列。手機數量控制放在商品縮圖旁；縮圖依可用寬度調整，保留 Web 44px 觸控尺寸，長品名、規格及原溫層完整換行。

## 新增或調整元件時

1. 從 Web `components/ui/*`／`components/shared/*` 或 `HawkrDesign` 的既有元件開始，替真實元件補上 default、loading、disabled、error、selected 等適用狀態。
2. 先找相同的 semantic role，再選 token。不要把 primary 與 primary-strong、danger 與 favorite、foundation 與 UI component radius 當成相同意思。
3. 改共同 token 時，同步修改實際 runtime 來源與 JSON，跑 `gen:ios-tokens`、`design:check`、`design:test` 與既有元件測試，再於元件庫與 SwiftUI Preview 確認窄寬版、文字縮放與互動狀態。只更新 JSON 不會改 Web 外觀。
4. 真正的平台例外需寫明原因、來源及收斂條件；先沿用已有例外，不另造相近色或圓角。收斂完成後把 binding 移回共同 token，移除已過時的 exception。

## 檢查範圍

checker 讀取上述明列 CSS 檔的頂層 `:root`；App 顏色角色另讀頂層 `[data-theme="dark"]`，其餘 selector 與 media 一律忽略。顏色只認 `#rgb`、`#rrggbb`、`rgb(r g b / a)` 與 `color-mix(in srgb, A p%, B)`（變數先解析）。未知語法、失效 alias、缺檔，以及不透明 token 變成半透明都會失敗，避免無法解析時靜默通過。它不計算完整 CSS cascade、不掃描全部畫面的 token 採用率，也不證明視覺回歸、對比、字形 fallback 或線上部署。這些仍需對真實元件與產品畫面驗證。
