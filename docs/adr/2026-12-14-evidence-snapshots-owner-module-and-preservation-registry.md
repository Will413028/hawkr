# 證據快照由擁有內容的模組凍結，保全集中在 `platform/preservation`，保存期限依理由查表

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-11-28 至 2026-12-14；整合 D33、D34、D36、D37、D39–D46、D99、D100） |
| 領域 | architecture |
| 日期 | 2026-12-14 |
| 影響範圍 | `backend/internal/platform/preservation`、`backend/internal/platform/evidence`、`backend/internal/platform/retention`、各擁有內容的模組的 `evidence_snapshots`（catalog、social、im、review、buyer）、`backend/internal/modules/seller`（措施、來函）、`backend/internal/modules/moderation`、`backend/internal/modules/media`（`CopyToSecure`）、`backend/docs/modules/catalog.md` §10、`backend/docs/modules/moderation.md`、`backend/docs/modules/media.md` |
| 相關 | ADR `2026-12-06-seller-governance-consolidated.md`、`2026-11-21-media-b1-execution-decisions.md`、`2026-12-14-content-match-repost-detection.md`、`2026-12-14-product-restriction-measures-visibility-and-categories.md`；原 B4 計畫 D33–D46、D99、D100（計畫已刪除，經 `git show 73f1ed967:./backend/docs/plans/2026-11-24-b4-catalog.md` 查歷史） |

## 脈絡

措施（下架、停權、終止）與檢舉案件需要保存「當時看到的內容」當證據。商品措施進來時，同一件事在 seller、moderation、social、catalog 各有一套：快照由呼叫方拼好交給 seller、三處各寫一個 184 天常數、圖片的法律保全放在 media。

- 外部：EU TERREG 2021/784 第 6 條（下架後保存六個月，主管機關可延長）、18 U.S.C. §2258A(h)（通報後保存一年）、DSA 第 20(1) 條（內部申訴機制在決定通知後至少六個月）、詐欺犯罪危害防制條例第 37 條第 1 項（關店後六個月才可清註冊、身分與連線資料）。法源經 2026-11-30 審查核對原文；§2258A、TERREG 的條文在調查時未讀原文。
- 繼承：依賴規則 catalog→seller（`internal/arch/modules.go`），seller 拿不到 catalog 產生的 ID；仍成立。
- 繼承：模組只擁有自己的資料與 SQL；仍成立。
- 不再成立：呼叫方交快照給 seller；三處各自的 184 天常數（同一數字混了申覆期、證據保全與來函保存）。

## 考慮過的方案

| 方案 | 代價 | 判定 |
|---|---|---|
| 基準：保全登記獨立於內容與保存期限（Google Vault、Microsoft Purview 的 hold 與保留政策分開；S3 Object Lock 只鎖物件）；刪除由持有者引用決定（Kubernetes ownerReferences、Git GC：沒有持有者才回收） | 要新增一個依賴最底層的平台套件（推論） | 採用 |
| 措施列存快照 ID（Will 的原話） | seller 拿不到擁有模組產生的 ID，依賴方向相反 | 否決（D33，由依賴規則決定，不是取捨題）：措施以 `(source, source_id, product_id)` 引用，快照放擁有模組 |
| 呼叫方拼快照交給 seller | 快照內容靠呼叫方正確（推論：不同路徑各拼一份） | 否決（D37） |
| 擁有模組快照與案件快照並存 | 並存只是因為擁有模組沒有保全機制 | 否決（D39） |
| 每個模組各有保全生命週期（B4-5f1 初版）、全域去重（B4-5f2 初版） | 每模組一份 hold 表與清除邏輯；去重範圍錯（計畫 D45 的取代說明） | 取代（D45） |
| media 擁有證據副本的保全（`asset_holds`、閘門表、到期 job，D34 原決定） | D45 之後 media 的保全只剩重複判斷，正式程式沒有帶期限的呼叫 | 取代（D46） |
| 保存期限用一個 184 天常數 | 三種理由（申覆、證據保全、來函保存）共用一個數字 | 否決（D36） |
| D99 A：平台函式庫承載三個相同機制（hold 包裝、保存期清掃、River 週期 job），快照表、SQL 與內容型別留在各模組 | 五個模組各接一層共用型別 | 採用（Will 2026-12-14，三選一） |
| D99 B：一個 evidence 模組擁有單一表，其他模組把內容交給它 | 推翻 D37、D39、D43；五個 schema 都要 migration；各模組的內容型別與讀取者仍要留著 | 否決 |
| D99 C：五份各自維護，在 CARRYOVER 說明 | 規則已漂移：`UnheldGrace` 只存在於 social 與 catalog | 否決 |
| 重刊篩選凍結後給 `UnheldGrace` 寬限 | 凍結與開待審分屬兩個交易，grace 只是掩蓋 | 不可行（D100） |

## 決策

**快照由擁有內容的模組凍結（D33、D37、D39、D40、D43）。**
- 每種內容只在擁有它的模組存一份不可變快照：catalog（PRODUCT）、social（POST、COMMENT、FORUM_ENTRY）、im（CHAT_MESSAGE）、review（REVIEW、REVIEW_REPLY）、buyer（BUYER：顯示名稱與頭像）。擁有模組訂閱措施事件，在 seller 的 transaction 內凍結；檢舉當下（moderation 路徑）或措施當下（後台直接下架）凍結並保全，案件與措施只存參照；`measure_contents` 只留對象，不留快照欄位。
- 措施以 `(source, source_id, product_id)` 引用，不存快照 ID。

**保全集中在 `platform/preservation`（D45、D46）。**
- 單一登記 `preservation.holds(owner_module, snapshot_id, holder_kind, holder_id, until)`，位於依賴最底層；擁有模組只留 `evidence_snapshots`，不再有 `source`、`source_id`、`retain_until` 與各自的 `evidence_holds`。holder 是檢舉案件、措施、比對待審或來函；案件轉成措施時在案件快照上加保全，不複製。
- 去重範圍是一次擷取（案件或直接措施）內，鍵 `(capture_id, content_sha256)`；保存期在清除當下由保全算出，清除只刪沒有生效保全的快照，並在同一 transaction 對其 SECURE 圖片副本呼叫 `MarkDeleted`。`Place` 驗證快照存在。店家退場只由 seller 改自己措施的保全，證據快照擁有模組不訂閱 `StoreRetired`；catalog 清理退場商品與 live 圖片時不改 evidence snapshots 或 SECURE 副本的 holder。送出檢舉的順序：不鎖列檢查額度、擁有模組凍結、鎖案件列並重檢額度。
- media 沒有自己的保全：SECURE 證據副本只由擁有它的快照決定生死，刪除 `asset_holds`、`asset_hold_releases`、閘門表與 `hold` 套件，保留 `CopyToSecure`。被下架商品的公開原圖照一般刪除流程處理（公開網址失效即停止公開存取），法律保全只作用在 SECURE 副本。
- 清理政策（認領、刪列、釋放副本）放 `internal/platform/evidence`，五個擁有快照的模組共用；各模組仍擁有自己的快照表與 SQL（D99）。

**保存期限依理由查表（D36、D41、D42、D44）。**
- 期限表以理由、期限、起算點為列，`retain_until` 取各適用理由最晚的日期（`retention.Until`）；固定用時數，184 天（4416 小時）是任何連續六個曆月的最大長度。現有的列：申覆（決定日起）、主管機關來函（收文日起，預設值取詐欺犯罪危害防制條例六個月與草案 180 日較長者，來函可指定更長）、關店（關店日起）、身分雜湊（關店日起 5 年；法源未確認，上線前與條款一起核對）。`AppealWindow` 是申覆期限，seller 引用同一個值（平台套件不能 import seller）。
- 沒有觸發流程的理由不放表：不建 `CHILD_SAFETY_REPORT`、`TERROR_CONTENT_REMOVAL` 兩列，保存期依附實際事件（NCMEC 通報、主管機關下架令）；支援 TERREG 下架令或新增 NCMEC 通報步驟時才加回。兩者的觸發條件相同：服務歐盟用戶。

**重刊篩選的凍結與開待審同一交易（D100）。** 凍結與 `AssessRepostInTx` 同一 transaction，`AssessActionNone` 整筆回滾，刪除 `UnheldGrace`；凍結只做不鎖列的 INSERT。

## 後果

- 接受：新增一個依賴最底層的平台套件，每個擁有內容的模組多一張 `evidence_snapshots`；social、im、review 的快照仍沿用各自的欄位形狀，改成共用形狀延後到下一個新內容種類加入措施時。
- 接受：catalog 重刊測試用 `media.Fake`（非交易式），「沒有 SECURE 複本」的斷言只在 social 的真 media 測試。
- 重新評估：服務歐盟用戶、要支援 TERREG 下架令或 NCMEC 通報時加回兩個保存理由；要出 DSA 透明度報告時另做 statement of reasons 大類對應。
