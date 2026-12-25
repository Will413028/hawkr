# 共用文案目錄的格式與生成器

決策：ADR `docs/adr/2026-12-06-multi-locale-architecture-consolidated.md` D2（含「目錄分界」）。本檔是目錄來源檔、key、ICU 子集與生成器驗證的現行規則，抽自 A3 步驟 10e 刀 L′ 的實作設計（原文：`git show daf9601ae:./backend/docs/plans/2026-09-29-a3-buyer-seller/step10e-Lprime-design.md`，含當時的現況查證、文案核可與 commit 計畫）。文中「審查 Dn」「L-brief」「labels-brief」指該設計的審查與簡報。

## 不在目錄裡的長篇內容

website 的常見問題、賣家指南與聯絡主旨等說明內容，單一來源是 `website/lib/content/help/zh-TW.json` 與 `website/lib/content/help/en.json`，結構在 `website/lib/content/help/structure.ts`；型別要求兩個語系的鍵一致，缺翻譯時型別檢查失敗。法律與政策頁文字在 `website/lib/content/legal/`，目前只有 `zh-TW`。

## 目錄的來源、結構與擁有者

### 1.1 位置與擁有者

| 路徑 | 內容 | 擁有者 |
|---|---|---|
| `backend/internal/platform/uitext/catalog/zh-TW.json` | 來源語系（`message`、`description`、`descriptionOverride`、`note`、`params`、`staff` 段、`variants` 段） | 目錄（跨端） |
| `backend/internal/platform/uitext/catalog/en.json` | 英文；只放有 `message` 的 key，L′ 是 `{}`（ADR：英文內容之後補） | 同上 |
| `backend/internal/platform/uitext/catalog/config.json` | `{"sourceLocale":"zh-TW","locales":["zh-TW","en"],"required":["zh-TW"]}` | 同上 |
| `backend/internal/platform/uitext/`（package `uitext`） | Go 執行期：`Locale`、`Text`、context 縫、複數規則、生成的 `catalog_gen.go`、共用 golden `testdata/golden.gen.json` | platform（不得依賴模組；`internal/arch` 已管） |
| `backend/internal/platform/uitext/icu/` | ICU MF1 受限子集的 parser、AST 與參考格式器（golden 的期望值由它算） | platform |
| `backend/cmd/uitext-gen/` | 生成器（`package main`，開發工具，不部署） | backend |
| `packages/hawkr-ui-text-ts/`（`@hawkr/ui-text`） | TS 生成物＋少量手寫；website、admin 共用 | 共用套件 |
| `backend/internal/modules/seller/internal/text/{zh-TW.json,en.json,text_gen.go}` | seller 模組自己的伺服器句子（ADR D3、I3）；L′ 只有 D-L2 的原因句 | 模組 |

Go 的 package 叫 `uitext`，不叫 `copy`（L-brief Q6）。

### 1.2 key

照 ADR D2：不帶版本的 descriptor 路徑，`hawkr.` 前綴與版本段都去掉。

| 種類 | 文法 | 例 |
|---|---|---|
| enum 值的名詞 | `<pkg>.<型別路徑>.<VALUE>` | `seller.MeasureKind.MEASURE_KIND_WARNING`；巢狀：`identity.<Message>.DeletionState.<VALUE>` |
| 依值的句子（變體） | `<pkg>.<Enum 型別路徑>.<variant>.<VALUE>`，`variant` 是 lower_snake | `seller.KYCFlowStatus.gate_message.KYC_FLOW_STATUS_SUBMITTED` |
| 訊息句（不屬於單一 enum 值、只由契約欄位決定的句子） | `<pkg>.<Message 型別路徑>.<name>`，`name` 是 lower_snake | `seller.Measure.termination_notice` |
| 通用 | `common.unknown`、`common.error.<CODE>`（Connect code 的 proto 名） | `common.error.RESOURCE_EXHAUSTED` |

解析規則（生成器實作，不靠大小寫切段）：
1. 從 image 建出「去掉 `hawkr.` 與版本段的 package 名」→ package 的表；key 的開頭取**最長相符**的 package（`admin.seller` 優先於 `admin`）。
2. 其後的段逐一在該 package 的 descriptor 裡往下找巢狀型別，直到不再是型別名；最後找到的型別決定種類：enum → 剩下的是 `<VALUE>` 或 `<variant>.<VALUE>`；message → 剩下的是一段 `<name>`。
3. 剩下的段數或型別不合就失敗。

next-intl 的 key 不能含 `.`（是巢狀分隔），生成的 messages 是巢狀物件；同一個節點下值名（UPPER_SNAKE，buf lint 保證）、變體與訊息句（lower_snake）、巢狀型別（UpperCamel）不會撞名，生成器仍檢查同一節點沒有重複名稱。
生成器擋：兩個 package 去掉版本後同名（`v1alpha1` 與 `v1` 並存）、變體名或訊息句名不是 lower_snake、key 指向不存在的型別或值、key 指向值號 0。

### 1.3 來源檔格式

```json
{
  "default": {
    "seller.MeasureKind.MEASURE_KIND_WARNING": {
      "message": "警告",
      "description": "（-write 由 proto 註解產生）"
    },
    "seller.MeasureState.MEASURE_STATE_ACTIVE": {
      "message": "{kind, select, MEASURE_KIND_TERMINATION {合作已終止} other {停權中}}",
      "params": { "kind": { "enum": "seller.MeasureKind" } },
      "note": "kind 是同一筆措施的 MeasureKind。"
    },
    "seller.Measure.title_risk": {
      "message": "風險：{ground}",
      "params": { "ground": { "noun": "seller.RiskGround" } },
      "description": "依據是風險類型的措施的標題。ground 是風險類型的名詞（同語系、同受眾）。"
    },
    "seller.Measure.rejection_cooldown_warning": {
      "message": "{days, plural, other {若本次經駁回，將於 {days} 日內不得再提出解除請求}}",
      "params": { "days": { "type": "integer" } },
      "description": "…"
    },
    "common.unknown": { "message": "未知", "description": "不認得的值與 UNSPECIFIED 一律顯示這個字。" }
  },
  "staff": {
    "seller.KYCFlowStatus.KYC_FLOW_STATUS_SUBMITTED": { "message": "待審核" }
  },
  "variants": {
    "seller.KYCFlowStatus.action": {
      "omit": { "default": ["KYC_FLOW_STATUS_APPROVED"] },
      "description": "開店進度卡與認證入口引導賣家做哪一步。"
    },
    "seller.MeasureRequestState.with_kind": {
      "omit": { "default": ["MEASURE_REQUEST_STATE_CLOSED"], "staff": [] },
      "description": "請求的種類與狀態合成的狀態標籤。"
    }
  }
}
```

規則：

- `message`：ICU MF1 受限子集（§1.4）。
- `params`：只在來源語系宣告；其他語系的參數集合必須相同。型別：
  - `{"enum": "<型別路徑>"}`：只能用在 `select`，分支是該 enum 的值名＋`other`。
  - `{"noun": "<enum 型別路徑>"}`：**名詞參數**，訊息裡寫 `{ground}`；各端生成碼以**同一語系、同一受眾**的目錄名詞填入。參數值是 UNSPECIFIED 或不認得時，整個建構函式回「沒有文字」（TS `undefined`、Go `("", false)`），由呼叫端用自己的後備 key。這不是拼接：整句的模式是一則訊息，譯者可以調整語序；名詞是完整的名詞片語，用在標籤位置（「風險：{ground}」「措施：{kind}」）。句中需要依值改寫法的，用 `select`，不用名詞參數（審查 D4）。
  - `{"type": "string"}`：已格式化的字串（日期、時間、使用者或管理員輸入的文字、client 的動作名稱）。
  - `{"type": "integer"}`：整數。plural 依它選分支；顯示一律寫 `{days}`，兩端都輸出十進位 ASCII 數字、不分組（TS 的 `use-intl` 對簡單參數用 `String(value)`，由 golden 測試鎖住）。
- `description`：proto 有註解的 key（enum 值的名詞、變體、staff），`-write` 寫成 `descriptionOverride ?? proto 註解`，再接 `note`；`staff` 段附「受眾：後台員工」。沒有 proto 來源的 key（訊息句、`common.*`），`description` 手寫，`-write` 不動。`descriptionOverride` 與 `note` 都是手寫、不會被覆寫（ADR D2「說明從 proto 帶入，來源檔可覆寫」）。
- `staff`：只在 zh-TW（ADR：staff 只有 zh-TW）；`en.json` 出現 `staff` 段是錯誤。一個 enum 或變體只要有一個 `staff` key，該受眾的每個值都要有（L-brief Q1：以 enum 為單位）。沒有 `staff` 的 enum，admin 用預設受眾；這是生成器在編譯期決定的分支，不是執行期覆寫。
- `variants`：每個變體必須宣告；`omit` **依受眾**宣告（審查 D3）。完整性是「該受眾下，enum 所有非零值，扣掉該受眾的 `omit`」。`omit` 的值在生成的 API 回「沒有文字」。staff 沒有宣告 `omit` 時等於空集合。
- 不做依 client 覆寫、不做「不顯示」清單（labels-brief D-L1）。`omit` 只用在 L0 已核可「沒有文字」的位置（KycFlowCopy 的 APPROVED 沒有 action）與賣家端從不顯示的狀態（with_kind 的 CLOSED）。
- `en.json`：結構相同、只有 `message`；`-write` **不幫 en 補 key**（審查 D5）。給譯者的說明在 zh-TW 來源檔裡（TMS 以來源語系的 `description` 為準）。

### 1.4 ICU 受限子集

只允許：純文字、`{arg}`、`{arg, select, … other {…}}`、`{arg, plural, [one] {…} other {…}}`。巢狀最多兩層。
禁止：`selectordinal`、`{arg, number}`、`{arg, date}`、`=N` 精確分支、`#`（任何位置；數字一律寫 `{arg}`）、`<` 與 `>`（`use-intl` 會把 `<tag>` 當 rich text，Go 不會）（審查 D10）、拼接。
撇號：單獨的 `'` 是字面值；`'` 緊接 `{`、`}` 時報錯（ICU 的 apostrophe 規則在這種位置會改變語意，直接禁止就不會兩邊解讀不同）。
plural 分支依語系檢查：zh 只有 `other`；en 是 `one`、`other`（CLDR）。帶數量一律寫 `plural`，中文也是（ADR D2）。L′ 的目錄有一句帶數量（`seller.Measure.rejection_cooldown_warning`），三個 emitter 都要實作並由 golden 測試覆蓋。

## 生成器

### 2.1 語言、輸入、指令

- Go，讀 `buf build` 的 image（L-brief Q6 a；不 import Go 生成碼）。image 預設帶 imports 與 SourceCodeInfo，說明從這裡取。
- buf 版本檢查抽成 `api/check-buf-version.sh`（`api/generate.sh` 改成呼叫它，行為不變），Makefile 的 `uitext` 也呼叫它（審查 D13）：

  ```make
  uitext: ## 共用文案目錄與模組句子：重新生成 Go、TS、Swift，並把來源檔寫成正規形式
	../api/check-buf-version.sh
	buf build ../api -o - | GOWORK=off go run ./cmd/uitext-gen -image - -root .. -write
  ```

  `-write` 把兩份來源檔寫成正規形式（key 排序、`description` 依 §1.3 同步）；CI 跑同一條，再 `git diff --exit-code`。
- 輸入：image、`catalog/{config,zh-TW,en}.json`、每個 `internal/modules/*/internal/text/*.json` 與共用 HTTP 層的 `internal/httpapi/internal/text/*.json`（目錄存在才讀）。

### 2.2 驗證（任一條失敗就不輸出、非零結束，訊息點名 key）

1. key 文法與解析（§1.2）；指向的型別、值存在；不是值號 0；同一節點沒有重複名稱。
2. enum 不是伺服器擁有的（§2.3）。
3. 完整性，以（受眾、語系）為單位：`required` 的每個語系，目錄裡每個 enum 的每個非零值都有名詞；每個變體扣掉該受眾的 `omit` 都有；有 `staff` 的 enum／變體每個值都有 staff。非 required 的語系只回報覆蓋率，不失敗（I4 第 4 點）。
4. 沒有多餘的 key：值或 enum 被刪掉、`omit` 列的值仍有文字、`en` 有 zh-TW 沒有的 key、`en` 出現 `staff` 段，都失敗。
5. ICU：可以解析、只用子集（§1.4）、select 分支是宣告的 enum 值名且有 `other`、plural 分支合乎該語系、每個語系的參數集合與來源相同、noun 參數指向目錄裡有的 enum。
6. 說明：每個 key 有 `description`（proto 帶入、`descriptionOverride` 或手寫）。
7. `common.error.*` 剛好是 Connect 的 15 個 code（16 個減去 CANCELED）；每個 required 語系都有 `common.unknown`。
8. D-L2 形狀守門（L′-2 起開啟）：名字以 `UnavailableReason` 結尾的 enum，只能出現在名為 `*Unavailability` 的 message 的 `reason` 欄位；出現在別處（例如 `repeated XxxUnavailableReason`）就失敗。
9. 模組句子與 `httpapi/rpc` 的句子（`text/`）：key 是 lower_snake 的點分路徑，其餘同 3–6。

### 2.3 伺服器擁有文字的 enum（結構規則，不是清單）

- `hawkr.common.v1alpha1.ErrorReason`（`ErrorInfo.reason` 的值域；唯一的具名規則）。
- 出現在任何 `*Unavailability` message 的 `reason` 欄位的 enum。L′-2 之後涵蓋 `MeasureActionUnavailableReason`、`AppealUnavailableReason`、`RemediationUnavailableReason`、`StoreOpeningUnavailableReason`。

生成器把這份集合寫進 manifest（§2.4），給 client 守門用（§5.2）。

### 2.4 輸出

| 輸出 | 路徑 |
|---|---|
| Go 目錄函式 | `backend/internal/platform/uitext/catalog_gen.go` |
| Go 模組句子 | `backend/internal/modules/seller/internal/text/text_gen.go`；共用 HTTP 層同格式：`backend/internal/httpapi/internal/text/text_gen.go` |
| 共用 golden | `backend/internal/platform/uitext/testdata/golden.gen.json`，同一份複製到 `packages/hawkr-ui-text-ts/tests/golden.gen.json` |
| next-intl messages（預設受眾，巢狀） | `packages/hawkr-ui-text-ts/src/messages/zh-TW.gen.json`、`en.gen.json`（**已與 zh-TW 合併**：en 缺的 key 填 zh-TW 文字） |
| TS key 與 message 建構函式 | `packages/hawkr-ui-text-ts/src/keys.gen.ts` |
| TS 的 zh-TW 編譯版（admin 用，含 staff） | `packages/hawkr-ui-text-ts/src/zh-tw.gen.ts` |
| Swift 目錄函式與語系型別 `UiLocale` | `ios/HawkrKit/Sources/HawkrUIText/gen/UiText.gen.swift` |
| Swift 欄位可收值、請求上限、政策適用範圍 | `ios/HawkrKit/Sources/HawkrUIText/gen/{Accepted,Limits,PolicyApplicability}.gen.swift` |
| Swift golden（共用 golden 的子集）與呼叫表 | `ios/HawkrKit/Tests/HawkrUITextTests/gen/golden.gen.json`、`GoldenCalls.gen.swift` |
| 守門用 manifest | `packages/hawkr-ui-text-ts/src/enum-manifest.gen.json`（每個 proto enum 的全名、TS 成員名、是否在目錄、是否伺服器擁有） |

檔頭一律寫「由 backend/cmd/uitext-gen 生成，不得手改」與重新生成的指令。

**Swift 輸出的範圍**：只有預設受眾；不含 `hawkr.admin.*`（函式、其 enum 或參數屬於 admin 的函式、欄位可收值、請求上限，依 proto package 判斷，不列名單），App 生成碼本來就排除 `hawkr/admin`。enum 以 `rawValue` 比對；名詞與變體是生成 enum 型別的 extension 方法，句子、`commonUnknown`、`commonError(code, locale)` 是自由函式；沒有文字的值回 `nil`。兩個語系都輸出，由呼叫端傳 `UiLocale`。plural 只支援 `other` 與 en 的 `one`（`n == 1`），其他分支生成器直接失敗。

**缺字的行為（各端一致，審查 D5）**：非 required 語系缺 key 時，一律輸出 zh-TW 的文字——Go 在生成時把 zh-TW 文字寫進該語系的分支；TS 的 `en.gen.json` 已合併 zh-TW。協商只會選到已發佈的語系（ADR D1），所以這條只在開發與 pseudo-locale 用得到；golden 含一筆「en 缺字 → zh-TW 文字」，各端各自斷言。

**golden（審查 D8）**：生成器用 `icu` 參考格式器，對每個 key 產生代表性參數的組合（每個 select 分支各一筆含 `other`、每個 plural 分支、noun 參數的每個值與不認得的值、受眾 default／staff、語系 zh-TW／en），寫成 `[{key, audience, locale, params, want}]`。四邊斷言同一份（Swift 是去掉 staff 與 admin 的子集，每一筆都跑）：Go 的 `catalog_gen.go`；TS 的 `use-intl` `createTranslator`（next-intl 用的同一個實作）與 `zh-tw.gen.ts` 的 `formatStaff`／預設受眾版。

### 2.6 模組句子（`text/`）的 Go 輸出

```go
// backend/internal/modules/seller/internal/text/text_gen.go（生成）
package text
func AppealUnavailableRevoked(l uitext.Locale) uitext.Message
func RemediationUnavailableCooldown(l uitext.Locale, a RemediationUnavailableCooldownArgs) uitext.Message
type RemediationUnavailableCooldownArgs struct{ Time string } // 已格式化的台北時間
```

---

## 錯誤句

規則與理由在 ADR `docs/adr/2026-12-24-user-errors-from-text-catalogs.md`。

- **放哪裡**：使用者碰得到的錯誤句放在發出錯誤的模組的 `internal/text/{zh-TW.json,en.json}`；`internal/httpapi` 自己的句子與每個 `ErrorReason` 的句子放在 `backend/internal/httpapi/internal/text`；跨端通用句放在共用目錄。只有後台看得到的放 `staff` 段（只有 `zh-TW`）。只有程式寫錯才會出現的錯誤不進目錄，用英文開發者訊息。
- **怎麼用**：改 JSON 後在 `backend/` 跑 `make uitext`，以生成的函式取得 `uitext.Message`，傳給 `apperr.ForUser`、`apperr.UserViolation`、`rpc.UserError`、`rpc.UserFieldError`。轉送別的錯誤用 `ForwardAsInvalidInput`、`ViolationFor`，不讀出字串再包一次。
- **誰能建立 `uitext.Message`**：

  | 函式 | 呼叫者 |
  |---|---|
  | `uitext.CatalogMessage` | 只有生成檔 |
  | `uitext.StoredContent` | 只有公告 registry（內容取自資料庫） |
  | `uitext.TestMessage` | 只有測試 |

  欄位是私有的，以 `String()`、`Lang()`、`Key()` 讀取；空值 `uitext.Message{}` 表示沒有句子。`internal/arch` 守住呼叫者限制，以及開發者入口不收使用者句與漢字。
- **代號**：`message` 是代號，不是句子。`Key()` 由生成碼填入，同一句在各語系相同：模組句子是 `<模組>.<key>`、`internal/httpapi/internal/text` 是 `httpapi.<key>`、共用目錄是 key 本身；`StoredContent` 固定是 `stored_content`，`TestMessage` 固定是 `test_message`。以使用者句建立的錯誤用代號當開發者訊息（`Status.message`、`description`、log）；讀句子用 `UserSentence()`、`Sentence()`，讀開發者訊息用 `DeveloperMessage()`。改 key 會改變 log 的代號。
