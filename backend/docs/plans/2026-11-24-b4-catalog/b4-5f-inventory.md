# B4-5f 開工盤點

快照 commit：`79bf81cf1`。各列附產生它的指令；指令在 `backend/` 執行。

## 0. 保存期限常數（D36 取代對象）

`rg -n "184" internal --type go -g '!*_test.go' -g '!**/gen/**'`

| 常數 | 位置 | 現在的意義 | 是否屬保存期限 | 去向 |
|---|---|---|---|---|
| `ContentSnapshotRetention` | `modules/seller/internal/model/measure.go:344` | 措施內容快照撤銷後 184 天清空 | 是 | 隨 `snapshot_*` 欄位退場（D37）；擁有模組的快照改由理由表算 |
| `SnapshotRetention` | `modules/moderation/internal/model/model.go:18` | 案件結案後 184 天刪案件快照 | 是 | 改由理由表算（見 §1 結論：moderation 快照保留） |
| catalog 引用 `seller.ContentSnapshotRetention` | `modules/catalog/internal/evidence/evidence.go:213` | 證據快照 `retain_until` | 是 | 改由理由表算 |
| `StoreRetention` | `modules/seller/internal/model/measure.go:341` | 關店後 184 天清個資（詐欺犯罪危害防制條例 §37 I 的六個月） | 是（法定最短保存） | 待 D41 |
| `AuthorityHold` | `modules/seller/internal/model/authority_order.go:49` | 來函保存預設收文後 184 天 | 是（來函理由的預設值） | 待 D41 |
| `AppealWindow` | `modules/seller/internal/model/measure.go:332` | 終止合作的申覆期限 | 否（是期限，不是保存）；但它是「申覆期」理由的起算輸入 | 保留為期限；理由表的申覆列引用它 |

計畫的 arch 驗收「除理由表外沒有其他保存期限常數」若照字面，`StoreRetention`、`AuthorityHold` 也會被抓到，所以範圍要先定（D41）。

## ① 當初讓呼叫方交快照的理由，統一後如何保住同一版本

事實：

- 兩個入口交快照給 seller：
  - 後台直接建立：`httpapi/seller/governance_measures.go:372` `takedownContents` 讀 social **當下**的 `ContentSnapshot` 組快照。這條與「擁有模組在措施 transaction 內凍結」語意相同，只是寫入者不同。
  - moderation 決定下架：`modules/moderation/internal/handle/handle.go:374-387` 交的是**檢舉送出時凍結**的案件快照（`moderation.case_snapshots`，以 `content_sha256` 去重），不是下架當下的內容。
- 理由（`modules/social/internal/stats/takedown.go:58-60` 的註解寫明）：內容在檢舉後可能被作者編輯（`social.posts/comments/forum_entries.version` 每次修改加一）、軟刪或清除；**已清除的內容在擁有模組已無內容可凍結，歸屬與內容只剩 moderation 案件快照可核對**。CHAT_MESSAGE（im）與 REVIEW_REPLY（review）同樣只經 moderation 案件快照進來（`handle.go:404-407`）。
- 擁有模組本來就訂閱 `MeasureCreated`，在 seller transaction 內做歸屬核對與隱藏：social `stats.ApplyTakedowns`、im `internal/write/takedown.go`、review `internal/write/takedown.go`、catalog `internal/evidence/evidence.go`。加寫快照不需要新的依賴方向（停止條件「seller 讀 social」不成立）。

結論（建議，待 D39）：兩份快照是兩種證據，不是同一份的重複：

- **擁有模組快照＝實際被下架的版本**：擁有模組的 `MeasureCreated` 訂閱者在 seller transaction 內凍結當下內容（比照 catalog evidence）。這是 DSA 17(3)(b) 的「事實依據」與申覆要看的版本。
- **moderation 案件快照＝被檢舉的版本**：保留，不併入；它是唯一能涵蓋「檢舉後內容被刪或清除」的證據。措施已有 `source_case_id` 以外的 moderation 連結（`SourceModerationReportIDs`），admin 措施詳情由此連到案件快照。
- 編輯競態：檢舉後作者改了內容、管理員依舊版本決定下架時，擁有模組快照會是新版本。業界做法是決定時顯示「被檢舉版本 vs 現在版本」的差異；本步驟只保證兩份都留著並可對照，決定介面的差異提示列延後（觸發：admin 措施對話框，B4-5e）。內容已刪或清除時擁有模組快照為空，證據只有案件快照，這是現行行為不變。

## ② 三套快照的讀取端

指令：`rg -n "ContentSnapshotRetention|SnapshotRetention|PurgeContentSnapshots|snapshot_state|SnapshotState" internal cmd -g '!**/gen/**' -l`；`rg -n "MeasureContent|ContentSnapshot|snapshot" ../api -l`；`rg -il snapshot ../admin/src`

| 快照 | 寫入 | 讀取端 | 去向 |
|---|---|---|---|
| seller `measure_contents.snapshot_*`／`link_*` | `modules/seller/internal/measure/measure.go`、`create.go`；清理 `internal/measure/jobs.go`（`PurgeContentSnapshots`） | `httpapi/seller/measures.go:198-200`（admin 措施詳情與賣家 `GetMyMeasure` 的 `ContentSnapshot`）、`api/hawkr/admin/seller/v1alpha1/measure.proto`、`api/hawkr/seller/v1alpha1/seller.proto`；admin 前端目前沒有讀它（`rg -il snapshot ../admin/src` 只有 moderation 與不相關的 invoice、delegated-operations） | 退場；兩個 RPC 改由擁有模組的快照讀取組裝（D37）。賣家端申覆看到的內容同改 |
| moderation `case_snapshots` | `modules/moderation/internal/report/report.go:518` | `httpapi/moderation/admin.go:78` `GetCase`；`admin/src/app/admin/moderation/case-snapshot.ts`、`cases/[id]/page.tsx`；`handle.go` 下架時轉交 seller | 保留；不再轉交 seller（`measureSnapshot` 刪除）；保存期限改走理由表 |
| catalog `evidence_snapshots` | `modules/catalog/internal/evidence/evidence.go` | `httpapi/catalog/admin.go:187` `GetEvidenceSnapshot` | 已是目標形狀；只改保存期限來源 |

停止條件「moderation 快照的讀取端無法改指擁有模組」：不觸發，因為結論是 moderation 快照保留原讀取端。

## ③ DSA 法遵現況

| 項目 | 現況與出處 | 缺口 | 處置 |
|---|---|---|---|
| 17(3)(a) 處分種類與範圍 | `seller.measures.kind`、`measure_contents` 對象、`starts_at`／`ends_at` | 無 | — |
| 17(3)(b) 事實依據 | `statement_to_seller`（`measure_revisions` 留各版） | 無 | — |
| 17(3)(c) 是否使用自動化 | 沒有自動決定（moderation `CARRYOVER.md:16`：不沿用 `AUTO_REJECT`） | 告知裡沒有明說「非自動」 | 延後；觸發：引入任何自動偵測或自動下架（含 B4-5g 重新上架偵測若自動處分） |
| 17(3)(d)(e) 法律或條款依據 | 條款依據：violations 的 policy category；risk_ground、termination_ground | 違法內容的「法律依據」欄位不存在 | 延後到 B4-5e（D35 商品政策類別對齊 SoR 分類時一併定） |
| 17(3)(f) 救濟管道 | 申覆：`SellerAppService.SubmitAppeal` | 庭外爭議解決與司法救濟未在告知中列出 | 延後；觸發：服務歐盟使用者前 |
| 通知賣家 | notification `internal/intake/governance_intents.go`、`subscribers_governance.go` 訂閱措施事件 | 無 | — |
| 決策稽核紀錄 | `seller.measure_revisions`、`created_by_admin_id`、`revoked_by_admin_id`、moderation 案件決定欄位 | 無 | — |
| Art.23 重複違規 | `rg -n "repeat|strike|累犯" -i internal/modules/seller` 無結果 | 沒有計次或暫停規則 | 延後；觸發：服務歐盟使用者前，或上線前營運要求 |

## 待拍板

- **D39 證據版本**：擁有模組快照＝下架當下版本，moderation 案件快照保留為被檢舉版本，兩者並存（建議）；替代：擁有模組快照改存檢舉當下版本（擁有模組讀不到已清除內容，不可行）、或下架時要求版本未變否則失敗（檢舉後被編輯就無法下架，違反目的）。
- **D40 im、review 是否納入**：D37 寫「一律由擁有模組」，計畫範圍只點名 social。`measure_contents` 要退掉 `snapshot_*`，CHAT_MESSAGE（im）與 REVIEW_REPLY（review）也必須改由擁有模組凍結，否則留兩條路徑。建議：一併納入 B4-5f（訂閱者已存在，加寫快照表）；擋住 B4-5f 的 seller 欄位退場。
- **D41 理由表範圍**：建議 `StoreRetention`（詐欺犯罪危害防制條例 §37 I）與 `AuthorityHold`（來函預設）也成為理由表的列，arch 守門照字面成立；替代：只換三處，守門只掃快照相關常數。

## 拍板結果（2026-11-30 Will）

D39 改為單一來源：快照只在擁有模組存一份，檢舉當下或措施當下凍結並保全，案件與措施只存參照，moderation `case_snapshots` 與 seller `snapshot_*` 都退場（取代 §① 的並存建議）。D40、D41 照建議。商品不能被檢舉（`rg -n "PRODUCT" internal/modules/moderation/db/schema.sql` 無結果），catalog 不加檢舉當下入口。步驟拆成 B4-5f1、B4-5f2，見計畫。
