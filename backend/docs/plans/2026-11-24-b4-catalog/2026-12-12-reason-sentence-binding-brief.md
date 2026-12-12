# 簡報：ErrorReason 的使用者句子綁在哪裡（B4-6b2a3c1 開工前）

## 前提題

被改的程式（`backend/internal/platform/apperr`、`backend/internal/httpapi/rpc/errors.go`、`idempotent.go`、`backend/internal/httpapi/rpc/internal/text`、`backend/cmd/uitext-gen`）沒有排定重寫、搬移或刪除（B4-6c 只刪 Java、gateway、OpenAPI、CodeMeta），返工 0。工作量：c1 本來就要改 apperr、rpc、冪等與 uitext-gen；本簡報的建議另加兩件生成器工作（reason 句子的查表與窮舉檢查、apperr reason 常數生成），把原排在 c3 的完整性守門提前；約 40 個呼叫點與約 60 句仍在 c2。

## 現況與既有機制的由來

- `api/hawkr/common/v1alpha1/error_reason.proto` 的 `ErrorReason` 有 60 個非零成員；`apperr.go` 以 `newReason` 手寫同一組 60 個名字（`rg -c 'newReason\("' backend/internal/platform/apperr/apperr.go`）。
- `apperr.Error.Message` 在建立時組好字，`Locale()` 記住組字的語系（多語系 ADR D3 的「延後組字的文字值」是 zh-TW 單語時期延伸出來的做法）；`rpc/errors.go` `fromAppErr` 把同一字同時放 `Status.message` 與 `LocalizedMessage`。冪等層存整個 status，重播原樣回。
- ADR `docs/adr/2026-12-12-error-sentence-belongs-to-reason.md` 寫「只由一個模組丟出的放該模組 `internal/text`」。Go `internal/` 可見性讓 `rpc` 讀不到 `modules/x/internal/text`，模組也不能 import `rpc`（`backend/internal/arch`），所以這個位置下 `rpc` 回應時找不到句子，只能靠執行期登錄。

## 業界基準

- Google AIP-193：`ErrorInfo{reason, domain, metadata}` 給機器、`LocalizedMessage` 依請求語系給人、`Status.message` 給開發者。
- Spring `MessageSource.getMessage(code, args, locale)`、Rails i18n、go-i18n `Localizer`：錯誤只帶 code＋參數，在邊界（exception handler、interceptor）從**伺服器端單一訊息目錄**依語系組字；缺 key 在建置或測試時抓。
- 共同點：key 集合一個來源，句子在邊界查得到的一處，完整性在建置期檢查。

## 選項

| | 做法 | 失敗條件 | 可逆性 |
|---|---|---|---|
| **E（建議）** | 全部 reason 句子放 `httpapi/rpc/internal/text`（rpc 已擁有的伺服器句子集），key 是 reason 名，ICU 參數取 metadata；`uitext-gen` 檢查 key 集合恰好等於 proto 非零成員並生成 reason→句子查表；apperr 的 reason 常數由 `uitext-gen` 從 descriptor 生成到 platform（不 import proto Go 碼，守住 platform 只依賴 platform） | 同一 reason 需依模組情境寫本質不同的句子，metadata `select` 表達不了 | 高：句子日後要分散只是搬 JSON |
| A | 放共用文案目錄 `platform/uitext/catalog` | 生成器一律出 TS，要加跳過機制並修訂 D2／D3；platform 不能 import proto 型別 | 中 |
| B | reason 宣告搬到擁有模組，`apperr.NewReason("X", text.X)` 編譯期綁定 | 名字與 proto 兩份來源；完整性要掃所有模組；跨模組丟的 reason 擁有者不明 | 中 |
| C | 宣告留 apperr，模組 init 時 Bind | 漏綁只在執行期或組裝全部模組的測試才抓得到 | 中 |

## 限制清單

| 限制 | 來源 | 分類 |
|---|---|---|
| Go `internal/` 可見性 | 語言規則 | REAL |
| platform 只依賴 platform；模組不 import rpc | `backend/internal/arch` | SELF-IMPOSED（保留，E 不需破例） |
| ADR 12-12 的「放模組 `internal/text`」 | 自己同日寫的 ADR，未實作 | SELF-IMPOSED（E 修訂這一句） |
| 多語系 ADR D2／D3 | accepted ADR | E 符合 D3（rpc 擁有一組伺服器句子），不動 D2 |
| 系統未上線 | AGENTS.md | 允許直接改 apperr 介面與冪等儲存格式 |

## 建議

E。終態：reason 名只在 proto；句子只在 rpc 的伺服器句子集；apperr 只帶 reason、metadata、英文開發者訊息；rpc 依請求語系組 `LocalizedMessage`；冪等存 kind、reason、metadata，重播依當次語系重組（D83）。推翻條件：盤點出某 reason 需要依模組情境不同的句子；或生成器無法從 metadata 生成型別安全的參數。

審查：獨立 subagent 一輪（findings 14，blocking 4：A 撞 platform 層次規則、A 與 D2／D3 不相容、漏列層次規則、漏評 E），全部已反映在本版。
