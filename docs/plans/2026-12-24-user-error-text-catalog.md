# 使用者錯誤句一律出自文字目錄

**Goal：** 伺服器給使用者看的錯誤句只能來自文字目錄；在 Go 程式裡把寫死的字串當使用者錯誤句，編譯不過。英文介面不再出現中文錯誤。終態的驗收在步驟 9。

**上層：** `backend/docs/plans/2026-09-24-go-modular-monolith.md`「使用者錯誤句一律出自文字目錄」

**附件：** `docs/plans/2026-12-24-user-error-text-catalog/inventory.csv`（步驟 1 產出：每句一列；快照 976b8e6a4）與同目錄 `not-errors.csv`（前端讀過、判定不是錯誤句的字面值）。重跑：`backend/` 下 `ERRTEXT_INVENTORY=$PWD/../docs/plans/2026-12-24-user-error-text-catalog/inventory.csv GOWORK=off go test ./internal/arch -run ErrTextInventory -count=1`，`website/` 下 `pnpm exec tsx scripts/check-hardcoded-han.ts --errors ../docs/plans/2026-12-24-user-error-text-catalog/inventory.csv`；「判斷理由」非空的列是讀過的判斷，重跑時沿用。

## 前提（2026-12-24 核對）

- 會改到的既有部署是否在線：不在線（系統從未上線），不受相容性窗口約束。
- 介面語系：買家與賣家 zh-TW／en，後台只有 zh-TW（ADR `docs/adr/2026-12-06-multi-locale-architecture-consolidated.md`；已確認）。
- 三端已只顯示 `LocalizedMessage`，沒有時用錯誤碼的通用句（`packages/hawkr-api-ts/src/connect/errors.ts`、`admin/src/lib/error-text.ts`、`ios/HawkrKit/Sources/HawkrKit/HawkrError.swift`；讀程式確認）。
- 沒有 client 靠伺服器中文句做分支（片段比對，未逐檔讀；步驟 1 再確認）。

**驗收基線：** `dev` 92354b7f5 除 iOS 外的 CI 全綠。

## 本階段依賴的不變量

| 不變量 | 依賴它的機制 |
|---|---|
| 沒有 `Reason` 的錯誤，`Message` 就是使用者句 | `backend/internal/httpapi/rpc/errors.go` 的 `fromAppErr`；步驟 9 拿掉這條 |
| 句子的語系由傳入的 `uitext.Message` 決定 | `backend/internal/platform/apperr/apperr.go` 的 `newError` |
| 別的程式會讀出錯誤的 `Message` 再當使用者句轉送 | `modules/media/confirm_fields.go`、`modules/crm/internal/write/write.go`、`modules/ordering/internal/aftersales/seller.go`；`httpapi/session.go` 以 `Message != ""` 判斷有沒有使用者句 |
| 每個欄位違規都帶 `localized_message` | ADR `docs/adr/2026-09-25-api-error-model.md` D4；`website/lib/orders/after-sale-error.ts`（缺文字時填空字串） |
| `uitext.Message` 可以手寫 | `modules/notification/internal/registry`（公告標題與內文取自資料庫）；15 個測試檔 |
| 文字生成器只認 `modules/*/internal/text` 與 `httpapi/internal/text` | `backend/cmd/uitext-gen/main.go` 的 `textDirs` |

## 規模（快照 976b8e6a4；`go/types` 盤點，數字出自 `inventory.csv`）

| | 原詞法估計（92354b7f5） | 盤點 | 差異原因 |
|---|---|---|---|
| 帶中文字面值的錯誤列：直接呼叫 `apperr`（含 `connect.NewError`）／經包裝函式與其他入口 | 674／約 338 | 681／314 | 以句計，一個呼叫可有多句；包裝函式由型別資訊追參數，不含不帶句子的呼叫 |
| 上列的受眾：買賣家看得到（含共用）／只有後台／client 寫錯與內部 | 約 317／294／401 | 306／268／421（client 寫錯 327、內部 94） | 逐句讀過；背景工作與模組間的不變量改列內部 |
| `apperr` 建構呼叫總數（非測試） | 1314 | 1314 | 無 |
| 沒有 Reason 而英文開發者訊息直接給使用者 | 17 | 17 | 無（不含 `rpc.Error` 的英文訊息，它本來就不帶 `LocalizedMessage`） |
| 傳 `.Text` 而遺失語系 | 約 48 | 58（seller 43、`httpapi` 7、media 6、content 1、procurement 1） | 原估漏掉 seller governance 與 measure 的部分呼叫點；不含只讀取 `.Text` 的 9 列 |
| 沒有 `internal/text` 的模組 | 9 | 9 | 無 |
| 前端寫死的錯誤句：website／admin／`packages` | 未估 | 349／322／11 | |

全部列數：後端 1727（使用者句 687、staff 句 398、開發者訊息 630、刪除 12），前端 682。受眾由 handler 的呼叫圖推得（介面方法以名稱加簽章比對，可能多連），推不出與讀過改判的列在「判斷理由」。

## 範圍

- 做：後端所有 `apperr` 與 `rpc` 錯誤的呼叫點（含已用目錄句或 `Reason` 的模組，因為舊入口要刪）；website、admin 與 `packages/hawkr-api-ts` 寫死的錯誤句；型別與守門；相關 ADR 與規範。
- 不做：website 的一般介面文案（不是錯誤句，已有只減不增的守門）；只進 log 的 `fmt.Errorf`／`errors.New`（使用者看不到）；iOS（只有 mock 出現中文句）。
- 延後：無。

## 目標設計

依既有 ADR `docs/adr/2026-09-25-api-error-model.md`（D3、D4 與 2026-10-17 修訂）與 Google AIP-193（<https://google.aip.dev/193>），把兩種讀者分開：

- **使用者句**：使用者入口只收 `uitext.Message`。使用者做得到、能據以修正的錯誤都走這裡。
- **開發者訊息**：另一個入口，收英文字串，進 `Status.message` 與 log。client 寫錯才會發生的錯誤（ID、page token、版本、列舉值、畫面一定會送的必填欄）走這裡；依 ADR D3，頂層不帶 `LocalizedMessage`，client 顯示錯誤碼的通用句；依 D4，每個欄位違規由伺服器填通用句，所以畫面照樣標出欄位，也不會出現空白。守門：這個入口的字面值不得含漢字。
- **`FieldViolation`** 改成帶型別的使用者句，或帶開發者訊息，兩者分開；`InvalidInputFields` 跟著改。需要轉送別的錯誤時，轉送整個錯誤或 `uitext.Message`，不得讀出字串再包一次。
- 帶 `Reason` 的錯誤：建構時只給英文開發者訊息與 reason，句子仍由 `httpapi/internal/text` 產生。
- `uitext.Message` 的欄位私有。能做出它的有三處：生成碼、`uitext` 給「內容本來就來自資料庫」的公告用的具名建構函式、測試套件用的建構函式；arch 測試列出允許的呼叫套件。生成碼直接回傳 `Message`，手寫程式不再自己包（`modules/notification/internal/registry` 的 `labels.go`、`orders.go`）。回傳 `string` 的句子函式（`media.ImageRequiredMessage`、各模組 `EvidenceImageUnavailableText`）在步驟 2 連同呼叫端一起改成回傳 `uitext.Message`。
- 句子歸屬：模組規則的句子在模組 `internal/text`；handler 與 `platform` 共用的句子在 `httpapi/internal/text`（放在 `httpapi` 底下，每個 handler 套件都讀得到；原在 `httpapi/rpc` 底下，其他 handler 套件無法 import），`platform` 只回傳 reason 或型別化的錯誤，由上層給句子；後台專用句標 `staff`，只有 zh-TW。

## 步驟

- [x] **1. 盤點腳本與去向**（被擋於：無）
  - 新增：`backend/internal/arch/errtext_test.go`（盤點模式與守門共用一套分析，用標準庫 `go/types` 加 `go list`，做法同 `txclosures_test.go`，不加依賴）、附件 `inventory.csv`。
  - 範圍：列出每個 `apperr`／`rpc` 錯誤呼叫（含包裝函式、變數、`Message{Text:}`、`.Text`、讀出 `Message` 再轉送），標受眾（由可達的 handler 推得，推不出的逐筆讀）與去向（使用者句／開發者訊息／刪除）；TS 端由 `website/scripts/check-hardcoded-han.ts` 加一個「錯誤句」模式列出，掃描範圍加上 `admin/src` 與 `packages/*/src`，步驟 8 的守門用同一支。
  - 驗收：可重跑；去向欄無空格；和規模表的數字逐類對帳。
  - 停止條件：發現有 client 依伺服器中文句做分支。
- [x] **2. 新入口與一個小模組跑通**（被擋於：1、D1）
  - 開工第一件事：寫新 ADR，記錄兩個入口、欄位違規的規則與 D1 的結論，取代 `2026-09-25-api-error-model.md` 與多語系 ADR 中對應的段落。
  - website 所有顯示 Connect 錯誤的地方改走 `userMessage` 並加守門（與本步驟一起併入）。
  - 修改：`platform/apperr`、`platform/uitext`、`cmd/uitext-gen`、`httpapi/rpc`（`RequiredField`、`UserError`、`Error`、`fromAppErr`）、`httpapi/session.go`；新增：`content` 的 `internal/text`；取代並刪除 `internal/arch/apperr_literals.go`；`media`、im、social、catalog 回傳 `string` 的句子函式與其呼叫端；`uitext.Message` 加語系讀取方法（文字用既有的 `String()`），守門擋新的 `.Text`／`.Locale` 直接讀取，步驟 3–7 順手換掉舊的。
  - 舊入口暫留，守門的允許清單逐套件列出還在用的，只能變短。
  - 消費端：`rg -n 'apperr\.|rpc\.(RequiredField|UserError|Error)\(' backend --type go`
  - 驗收：`content` 不在允許清單；守門對「變數先組字」「包裝函式」「`Message{Text:}`」「開發者訊息含漢字」四種寫法都變紅；欄位違規沒有使用者句時帶通用句；mutation：拿掉通用句、把語系固定成 zh-TW，都要失敗。
- [x] **3. 沒有寫死中文、但還用舊入口的模組**（被擋於：2）：social、moderation、im、review、crm、cart、catalog、coupon、accountsuspension、assistant，約 300 個呼叫；大多是機械改寫。
- [x] **4. seller、identity、offboarding**（被擋於：2 與 `backend/docs/plans/2026-12-23-architecture-review-fixes.md` 步驟 6c 全部併入 `dev`）：seller 324 個呼叫，含約 38 處遺失語系的；identity 與 offboarding 原屬步驟 5、6，因 6c 正在改同一批檔案移到這一步。
- [x] **5. payment、buyer、ordering**（被擋於：2；payment 與 ordering 另等同上的 6a）
- [x] **6. procurement、notification、delegation、discovery、media、reviewqueue、imageai**（被擋於：2 與同上的 6a）
- [ ] **7. 各 `httpapi` handler、`platform`、`app`、`legacy`**（被擋於：3–6；`internal/httpapi/seller` 的收款帳戶、店家收入、已關閉店家款項，以及 `internal/app` 的 `payment.go`、`seller.go` 另等 `backend/docs/plans/2026-12-23-architecture-review-fixes.md` 步驟 6e 併入 `dev`）
  - 3–7 共同驗收：該套件從允許清單移除；使用者句 zh-TW 與 en 都有（`staff` 除外）；斷言比對目錄函式而不是中文字面值；每個模組選一支買家或賣家的方法，以 `Accept-Language: en` 驗證回英文、不含漢字，只有後台句的模組驗證 zh-TW 且句子來自目錄；每個模組一條「使用者句換成固定 zh-TW」的 mutant 變紅。目錄不重疊的步驟可以平行。
  - 新增的英文句子每步列成一份清單附在該步 commit，由 Will 抽看，不擋下一步。
- [x] **8. website、admin、`packages/hawkr-api-ts` 的錯誤句**（被擋於：1）
  - 範圍：`website/lib/media/*`、`website/lib/seller/*`、`CertificationsClient.tsx` 等步驟 1 列出的檔；`packages/hawkr-api-ts/src/connect/upload.ts`；`admin/src/services/api.ts`。
  - 做法：共用套件與 `lib` 只丟型別化的錯誤（代碼），句子在呈現層由 `messages/{zh-TW,en}.json` 或 `@hawkr/ui-text` 給；`website/lib/connect/error-text.ts` 不再顯示未知錯誤的 `message`，改顯示通用句。
  - 驗收：`website/scripts/hardcoded-han-baseline.json` 裡步驟 1 列為錯誤句的項目歸零；檢查腳本擋下 `new Error("中文")`；英文語系的上傳失敗 e2e 顯示英文。
- [ ] **9. 收尾**（被擋於：3–8）
  - 刪除：收裸字串的舊入口、允許清單、`fromAppErr` 原樣顯示的退路；`uitext.Message` 欄位改私有。
  - 文件：更新 `docs/conventions/api-design-guidelines-connect.md` 的錯誤對照表與 `ui-text-catalog.md`。design-review；計畫刪除，主計畫勾選。
  - 驗收：編譯案例證明把字串傳給使用者入口會編譯失敗；`backend/` 沒有漢字字面值流進錯誤；整套 CI 與完整 mutation 清單通過。

## 決定

- **D1 client 寫錯才會發生的錯誤，使用者看到什麼**（狀態：已決 2026-12-24，Will；擋住步驟 2）。ID 格式與 page token 已由 ADR `docs/adr/2026-09-25-api-error-model.md` D3 決定不寫使用者句；其餘同類（畫面一定會送的必填欄、列舉值、版本，盤點約 400 句）還沒有決定。
  - A：同一條規則適用到全部同類，使用者看到通用句，欄位仍會標出（建議）。失效條件：某句其實使用者做得到；步驟 1 逐句判斷，這種歸使用者句。
  - B：全部寫成中英文使用者句。多約 400 句幾乎沒人看得到的翻譯要維護。
  - 結論：A，顯示通用句。ADR 在步驟 2 開工時寫。

## 進度

| 步驟 | 狀態 | 已跑的驗收 | 未跑的驗收與原因 | commit |
|---|---|---|---|---|
| 1 盤點 | 完成 | 盤點可重跑且輸出不變；CI（`err-text-1`）backend monolith 51598667386、website CI 51598672386、repo hygiene 51598677433 | 「client 寫錯」類讀過最可疑的 262 句並改判 16 句，其餘未逐一對照表單，各步搬遷時再確認 | 42d1b8386 |
| 2 新入口與 content | 完成 | CI：backend monolith 51618371075、website e2e 51620217559、website CI 51620646357、mutation 51613013858 與 51620641559；`/code-review` 1 項已修 | iOS 生成檔有更新，iOS CI 未等 | `2286ab19a`–`179db6639` |
| 3 已有目錄的模組 | 完成 | CI：backend monolith 51625649630、mutation 51625645017；`/code-review`（與步驟 5 合審）無發現 | accountsuspension 沒有自己的使用者句，沒有測試與 mutant | `9581e31f4` |
| 4 seller、identity、offboarding | 完成 | CI（`err-text-4-r4`）：backend monolith 51743422121、mutation 51743422066；`/code-review` 1 項已修（欄位名誤改，已補測試） | | `bb39f5164`–`80dddd9c3` |
| 5 payment、buyer、ordering | 完成 | CI：backend monolith 51629055029、mutation 51629050177（go 全過） | | `854339580`、`d6d4feafb` |
| 6 其他模組 | 完成 | CI：backend monolith 51639044394、mutation 51639040048；`/code-review` 1 項已修 | reviewqueue、discovery 沒有使用者句，沒有測試與 mutant | `86c68131f`–`f09cd051b` |
| 7 handler 與 platform | 進行中：剩 `httpapi/seller` 的 `payment.go`、`closed_payouts.go` 各一處，改完刪 `rpc.RequiredField` 與允許清單最後兩列 | CI：backend monolith 51756876426、mutation 51749649383、backend characterization 51749649305；`/code-review` 1 項已修（CI 的生成檔檢查路徑） | 剩下兩處等步驟 6e | `307e29f79`–`325e09dee` |
| 8 website、admin、共用套件 | 完成 | CI：website CI 51636903759、website e2e 51629065551、admin CI 51629070274、API contract 51629074975、mutation 51629050177（兩條存活已補測試，51635922106 通過）；`/code-review` 無發現 | 後台代行工作區的句子留在呈現層，只有中文 | `4bf17bb71`–`28397b040` |
| 9 收尾 | 未開始 | | | |
