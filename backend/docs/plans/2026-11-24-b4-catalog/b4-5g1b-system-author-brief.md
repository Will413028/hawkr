# B4-5g1b 措施家族的作者模型（人或系統）

要決定的事：措施改成可由系統建立（`CONTENT_MATCH`，Q4b 選 A1＋B3，Will 2026-12-04）之後，措施家族（措施、版本、賣家請求的裁定）的「作者」在資料模型與 admin 讀取契約怎麼表達，以及放在哪一步。`automated` 的對外呈現 Q4b 已定隨 D35 觸發，不在本題。admin 文案「系統（內容比對）」「內容比對命中，自動下架」Will 2026-12-06 已同意。

## 前提題

- 要改的程式碼是否排定重寫、搬移或刪除？否。B4-6 只刪手寫 REST 呼叫，admin 措施頁已用生成 client（`MeasureSections.tsx:6`）；B4-5g2（計畫第 179 行）只含待審頁與新 `ErrorReason`。沒有會被丟棄的重工。
- 現有需求與設計本身有沒有問題？有，見下一節：「系統」目前在三個地方各自用「管理員 ID 是空字串」暗示，沒有一個型別表達。

## 既有機制為什麼存在、問題在哪

到現在每個措施都由管理員建立（`CreateMeasureInput` 要求正數 `AdminID`，`seller/internal/measure/create.go:92`；DB `measures_admin_check CHECK (created_by_admin_id > 0 …)`，`seller/db/schema.sql:537`），所以 `Measure` 只有 `created_by_admin_id`。之後系統開始在個別地方代為動作，每次各補一套：

| 位置 | 系統動作 | 現在的表達 |
|---|---|---|
| `MeasureRevision.created_by_admin_id`（`measure.proto:52-71`；DB 欄位名是 `measure_revisions.admin_id`） | 店家關閉時結束預告終止 | 空字串＋`MeasureRevisionSystemCause`（只有 `STORE_CLOSED`）；DB `system_cause`＋`measure_revisions_author_check`（`schema.sql:590-597`） |
| `MeasureRequest.decided_by_admin_id`（`measure.proto:73-82`） | 措施已結束時系統結案請求 | 空字串，原因只能從 `close_cause` 推 |
| `Measure.created_by_admin_id`（`measure.proto:124`） | g1b 起：內容比對自動下架 | 沒有表達；admin 4 處顯示「-」（`MeasureSections.tsx:162`、`ActiveMeasuresCard.tsx:61`、`EndMeasureDialog.tsx:74`、`MeasureHistoryCard.tsx:109`） |

問題：「空字串＝系統」是隱含約定，每個 client 都要知道哪個欄位空字串代表什麼；漏判就顯示「-」（現有 4 處就是如此）。這是 g1b 再補一個平行欄位會延續的技術債。

## 業界基準

- AWS CloudTrail：每筆事件的作者是 `userIdentity`，以 `type` 區分 `IAMUser`、`AssumedRole`、`AWSService` 等，服務代為動作時 `type = AWSService` 並帶 `invokedBy`（服務名）。作者是一個型別化的 principal，不是「人員 ID 可能為空」。
- Google Cloud Audit Logs：`authenticationInfo.principalEmail` 對服務帳號與 Google 內部服務代為動作時寫服務身分，讀取端不必從空值推斷。
- DSA Art.17(3)(c)：處分理由要載明是否使用自動化手段，讀取端要能直接分辨人或系統。
- 共通做法：作者是一個「人或系統，二選一」的型別，系統那一支帶原因（哪個自動化程序）；DB 用「人員 ID 與系統原因恰好一個有值」的 CHECK。

## 選項

| 選項 | 內容 | 失敗條件 | 可逆性 |
|---|---|---|---|
| A 型別化作者（建議） | **契約**：`api/hawkr/admin/seller/v1alpha1` 新增 `message MeasureActor { oneof actor { string admin_id = 1; MeasureSystemCause system_cause = 2; } }` 與 `enum MeasureSystemCause { MEASURE_SYSTEM_CAUSE_UNSPECIFIED = 0; MEASURE_SYSTEM_CAUSE_STORE_CLOSED = 1; MEASURE_SYSTEM_CAUSE_CONTENT_MATCH = 2; MEASURE_SYSTEM_CAUSE_MEASURE_ENDED = 3; }`（取代 `MeasureRevisionSystemCause`；oneof 內 `UNSPECIFIED` 是無效狀態，伺服器不輸出）。`Measure.creator`、`MeasureRevision.author`、`MeasureRequest.decider` 改用它，三者都標 `OUTPUT_ONLY`（這是只輸出的 oneof，不是 API 設計規範第 139、144 行談的可設定變體），刪掉三個 `*_by_admin_id` 與舊 enum。**DB**：`measures` 加 `system_cause`、`created_by_admin_id` 可為 NULL、`measures_admin_check` 改為「二者恰好一個，且 `revoked_by_admin_id` 仍 > 0」；冪等唯一索引 `measures_request (created_by_admin_id, request_id)`（`schema.sql:539`）在 NULL 下失效，改為兩個 partial unique：管理員 `(created_by_admin_id, request_id) WHERE system_cause IS NULL`、系統 `(system_cause, request_id) WHERE system_cause IS NOT NULL`（系統的 `request_id` 是比對事件 ID，D51）；`measure_revisions` 的 CHECK 加 `CONTENT_MATCH`。請求的系統結案不加欄位：`decider` 的系統分支由既有 `close_cause = 'ENDED'`（`schema.sql` 約 659 行已允許此時 `decided_by_admin_id` 為 NULL）推導，唯一來源是 `close_cause`。DB 欄位名不統一改名（只改契約）。**admin**：5 處（第 18 行 4 處＋版本表 `MeasureSections.tsx:284-289`）改讀 `MeasureActor`，共用一個顯示函式；`MeasureRequest.decidedByAdminId` 目前 admin 沒有讀，不需改畫面 | 範圍大於只補一欄：seller 兩張表的 schema 與冪等索引、三張表的讀取映射、proto 三個 message、admin 5 處；只有措施家族改，其他 `*_by_admin_id` 仍是純人員欄位 | 上線前改契約無相容性約束，可逆 |
| B 平行欄位 | `Measure` 加 `system_cause`，`MeasureRevision` 沿用；請求不動 | 延續「空字串＝系統」；請求的系統結案仍無表達；每個新的系統動作都要再補 | 可逆，但債留著 |
| C 延到 g2 | g1b 只做後端，proto 與 admin 放 g2 | g1b 到 g2 之間 admin 對系統措施顯示「-」 | 可逆 |

只改措施家族、不改其他 `*_by_admin_id` 的必要條件：型別化作者只在「系統會動作」的紀錄才有意義。其他治理紀錄（來函、案件、代行等）目前只有管理員會寫，`rg -n "system_cause" backend/internal/modules/seller/db/schema.sql` 只命中措施版本；之後哪一種紀錄出現系統作者，就改用同一個型別。

## 限制帳（推離基線的限制）

| 限制 | 推離方向 | 分類 | 來源 |
|---|---|---|---|
| 計畫把 admin 呈現排在 g2 | 延後（C） | SELF-IMPOSED | 計畫 B4-5g2 段 |
| 與現有 `MeasureRevision` 形狀一致 | 平行欄位（B） | SELF-IMPOSED | 現有程式 |
| 一步超過 3–4 模組就拆 | 拆步驟 | 不適用：A 動 seller、`api`、admin 三處（`@hawkr/api` 生成物不算獨立模組） | `CLAUDE.local.md`「派工」 |

沒有 REAL 限制推離基線。

## 建議

A，在 g1b 一步完成：措施家族的作者改成型別化的 `MeasureActor`，一次消掉三處「空字串＝系統」，g1b 的 `CONTENT_MATCH` 直接用它。終局：其他治理紀錄出現系統作者時沿用同一型別（觸發：該紀錄的 schema 需要 `system_cause`）。

推翻條件：若要把型別化作者推到所有 admin 治理紀錄（不只措施家族）→ 那是更大的跨模組步驟，另排；若你只想解決 g1b 眼前的顯示 → B。
