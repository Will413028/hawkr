# 業務錯誤的使用者句子屬於 ErrorReason，回應時依請求語系組字；冪等重播也依當次語系重組

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-12） |
| 領域 | contract |
| 日期 | 2026-12-12 |
| 影響範圍 | `backend/internal/platform/apperr`、`backend/internal/httpapi/rpc`（`errors.go`、`idempotent.go`、`internal/text`）、`backend/cmd/uitext-gen`、帶 reason 的呼叫點（2026-12-12 約 40 處）、website 採購助理的錯誤對照 |
| 相關 | 原 B4 計畫（已刪除，歷史見 `git show 73f1ed967:./backend/docs/plans/2026-11-24-b4-catalog.md`） D82（本 ADR 修訂）、D83、B4-6b2a3c；ADR `2026-12-06-multi-locale-architecture-consolidated.md`、`2026-12-11-single-store-scoped-idempotency-layer.md` |

## 脈絡

現況（讀程式碼得到）：

- `apperr.Error` 只有一個 `Message` 字串，建立錯誤時就組好；`Reason` 與文字各自獨立，沒有機制把 reason 綁到一句話。約 40 個呼叫點寫死 zh-TW 字串（`rg -n 'WithReason\(' backend/internal --glob '!*_test.go' | rg -v 'text\.|uitext'`，2026-12-12 共 48 行，扣掉定義）。
- `rpc/errors.go` 把同一個在地化字串同時放進 `Status.message` 與 `LocalizedMessage`，違反多語系 ADR（`Status.message` 給開發者、不隨語系變）。
- 冪等層存整個 status，重播回第一次請求語系的文字。
- website 採購助理把 reason 對到凍結的 CodeMeta 文字，等於 client 替伺服器擁有的 enum 寫文字（多語系 ADR D2 禁止）。

約束：

- 系統未上線（external 事實）：`apperr` 介面、儲存格式可直接改。
- 多個 client（website、admin、未來 App）共用伺服器句子（inherited：多語系 ADR D2／D3，仍成立，client 數沒變少）。
- `apperr` 只有一個字串是 zh-TW 單語時期的設計（inherited，已不成立，捨棄）。
- 前提題：這些程式沒有排定刪除或重寫（B4-6c 只刪 Java、gateway、OpenAPI、CodeMeta），返工 0。

草稿簡報（含業界對照）在本機 scratchpad，未進版控；業界做法憑記憶整理，未上網核對。

## 選項

句子從哪來：

- **A：每個呼叫點傳生成的文字函式＋arch 守門**（原 D82 寫法）。失敗條件：同一個 reason 在不同呼叫點配不同句子沒人擋；建立時組字，重播換不了語系。
- **B（業界基線）：句子是 reason 的屬性。** Google AIP-193：`ErrorInfo.reason` 給機器、`LocalizedMessage` 依請求語系給使用者、`Status.message` 給開發者；Stripe 每個 `code` 有固定訊息。失敗條件：同一個 reason 在同一組 metadata 下需要本質不同的句子。
- **C：伺服器只回 reason，client 各自翻**（Firebase Auth、AWS SDK）。失敗條件：多個 client 各寫一份會漂移，違反 D2。

重播語系：

- **原樣重播**（Stripe、AIP-155、IETF idempotency-key draft 回第一次的回應）。這些服務的錯誤文字不分語系，所以原樣與重組沒有差別。
- **存語意、依當次語系重組。** 冪等要保證的是結果相同（kind、reason、metadata），不是 bytes 相同。

## 決策

選 B，重播依當次語系重組：

- `ErrorReason` 每個非零成員在 `httpapi/rpc/internal/text` 有恰好一句 zh-TW／en（key 是 reason 名，ICU 參數取自 `metadata`）；`uitext-gen` 檢查這組句子的 reason key 恰好等於 proto 的非零成員，並生成 reason→句子的查表。`apperr` 的 reason 常數由 `uitext-gen` 從 descriptor 生成（2026-12-12 修訂，見「修訂」）。
- 帶 reason 的 `apperr` 只收 reason、metadata 與英文開發者訊息，呼叫點不能傳使用者文字。
- `rpc` 轉換點依（reason, metadata, 請求語系）組 `LocalizedMessage`；`Status.message` 只放英文開發者訊息。沒有 reason 的錯誤維持現行文字值做法。
- 冪等紀錄的業務錯誤存 kind、reason、metadata，重播時依當次請求語系重組。
- website 採購助理改讀 `LocalizedMessage`，刪掉 reason→CodeMeta 文字的對照。
- 新句子依模組分批，由生成的審稿表（reason、模組、畫面、client 動作、zh-TW、en）交 Will 確認。

## 理由

- 一個 reason 一句話是結構保證，不需要靠守門比對每個呼叫點；呼叫點沒有地方寫中文。
- 文字延到回應時才組，重播換語系就沒有額外成本，不需要跨模組的 key 登錄表。
- 代價：`apperr` 介面改變、約 40 處要改、約 60 句要補與審；同一個 reason 想要情境化的句子時，只能用 metadata `select` 或拆成新的 reason。

## 預期結果

- 每個 reason 都有 zh-TW／en 句子，缺句子時生成器會失敗。
- `Status.message` 不隨語系變；同一個 request_id 換語系重送，拿到同 reason、該語系的句子。

## 後續

- 計畫 B4-6b2a3c 拆成 c1–c3 實作。

## 撤銷條件

- 盤點發現多個 reason 在同一組 metadata 下需要兩種以上句子，metadata `select` 或拆 reason 都不合理。
- 成功回應也帶在地化的伺服器文字，重播需要原樣保存。

## 修訂（2026-12-12，Will）

原寫法把只由一個模組丟出的 reason 句子放該模組 `internal/text`。開工前讀碼發現 Go `internal/` 可見性讓 `rpc` 讀不到模組的文字集，模組也不能 import `rpc`（`backend/internal/arch`），這個位置只能靠執行期登錄綁句子。改為全部放 `rpc` 的伺服器句子集（業界基線：Spring `MessageSource`、go-i18n、AIP-193 都在邊界查伺服器端單一訊息目錄）。不選：共用文案目錄（生成器一律出 TS，且 platform 不能依賴 proto 生成碼，要修訂多語系 ADR D2／D3）、reason 宣告搬到擁有模組（名字與 proto 兩份來源）、模組 init 時登錄（漏綁到執行期才抓）。代價：模組的錯誤句子不在模組目錄。撤銷條件另加：某 reason 需要依模組情境寫本質不同的句子，metadata `select` 表達不了。簡報隨 B4 計畫刪除，歷史見 `git show 73f1ed967:./backend/docs/plans/2026-11-24-b4-catalog.md` 同一 commit 的同名附件目錄。

## 相關

- 原 B4 計畫 D82、D83、B4-6b2a3c（已刪除，歷史見 `git show 73f1ed967:./backend/docs/plans/2026-11-24-b4-catalog.md`）
- ADR：`2026-12-06-multi-locale-architecture-consolidated.md`（D2、D3）、`2026-12-11-single-store-scoped-idempotency-layer.md`（重播語系由本 ADR 補充）
