# 步驟 11-8 實作設計：檢舉、案件與買家處分合成一套

**依據**：讀程式（`2b88cfab4`），沒有跑測試、沒有起容器。標「推論」的沒有實測。決策：`docs/adr/2026-12-26-unified-moderation-cases-and-buyer-restrictions.md`、`docs/adr/2026-12-27-unified-moderation-case-rules.md`、`docs/adr/2026-12-27-buyer-enforcement-as-measures.md`。

**路徑縮寫**：M = `backend/internal/modules/moderation`，H = `backend/internal/httpapi`，schema = `M/db/schema.sql`，N = `backend/internal/modules/notification`。

**先看這幾點**
1. 共 11 個子步驟（S1 到 S11）。改 `moderation` schema 的步驟必須一個接一個做，其餘可平行。
2. 一次送出是一列：`report_submissions` 取代 `reports` 的內容欄與 `report_supplements`。
3. 隱藏的申覆掛在認定上，不必為隱藏另開處分表。
4. 店家的檢舉先切換寫入，再刪舊表，三段在同一個分支做完才推。
5. 店家處分的申覆期限也是 184 天（Will 2026-12-27）。
6. 獨立設計審查第 1 輪 20 個發現（blocking 5），已併入本文。

---

## 1. 目標 schema

共通規則：自由文字的 CHECK 用 `trimtext.Check`，並登記在 `internal/app` 的 `trimmedColumns`。CHECK 裡的範圍寫 `>= AND <=`，不寫 `BETWEEN`（`.claude/rules/monolith-db.md`）。

### 1.1 `cases`
| 欄位 | 型別與規則 |
|---|---|
| id | UUID PK |
| target_kind | POST、COMMENT、FORUM_ENTRY、CHAT_MESSAGE、REVIEW、REVIEW_REPLY、PRODUCT、BUYER、STORE |
| content_id | UUID NULL |
| subject_buyer_id、subject_store_id | BIGINT NULL，剛好一個；被檢舉方（內容作者、商品的店、對象本身） |
| severity | LOW、MEDIUM、HIGH、CRITICAL，NOT NULL |
| severity_set_at | NULL；管理員改過才有值 |
| due_at | NOT NULL |
| paused_at | NULL；等賣家回覆的起點 |
| version、opened_at、updated_at | version ≥ 1 |
| decision | VIOLATION、NO_VIOLATION，NULL 是進行中 |
| decision_note | 給檢舉人的說明，選填，1 到 2000 字 |
| closed_at、closed_by_admin_id | 與 decision 同時有或同時無 |

CHECK：
- `cases_subject_check`：兩個 subject 剛好一個，且大於 0。
- `cases_target_check`：BUYER 與 STORE 的 content_id 必須是 NULL，其餘必填。BUYER、REVIEW 是買家主體；STORE、PRODUCT、REVIEW_REPLY 是店家主體；其他種類兩者皆可。
- `cases_paused_check`：`paused_at` 有值時案件必須進行中，而且是店家主體。
- `cases_closed_together_check`：`closed_at >= opened_at`。

唯一與索引：
- partial UNIQUE（`closed_at IS NULL`）三個：`(target_kind, content_id)`、`(subject_buyer_id) WHERE target_kind='BUYER'`、`(subject_store_id) WHERE target_kind='STORE'`。
- UNIQUE `(id, subject_store_id)`，給詢問的外鍵用。
- 索引：`(due_at, id) WHERE closed_at IS NULL AND paused_at IS NULL`、`(opened_at DESC, id DESC)`、兩個 subject 各一個 `(…, opened_at DESC, id DESC)`、`(closed_at) WHERE closed_at IS NOT NULL`。

期限規則（全部在一個純函式 `model.Clock`）：

| 事件（時間 t） | due_at | paused_at |
|---|---|---|
| 開案或送出，類別 c | `LEAST(目前期限, t + 時限(c))`；原本暫停時，先把目前期限加上已暫停的時間 | NULL（回到待辦） |
| 管理員改嚴重度 | `t + 時限(新嚴重度)` | 原本暫停則改成 t |
| 發詢問，案內沒有食安送出 | 不變 | t |
| 發詢問，案內有食安送出 | 不變 | 不變 |
| 回覆或撤回 | 加上暫停的時間 | NULL |

管理員改嚴重度之前，嚴重度取案內各類別預設的最高者；改過之後不再自動變動（推論：ADR 沒寫自動提高）。

### 1.2 `reports`
- 欄位：id、case_id FK、reporter_buyer_id／reporter_store_id（剛好一個）、mark（DUPLICATE、INSUFFICIENT、ABUSIVE）、marked_at、marked_by_admin_id、created_at。三個標記欄同時有或同時無。
- UNIQUE `(case_id, reporter_buyer_id)`、`(case_id, reporter_store_id)`。
- 索引：`(case_id, id)`，與兩個檢舉人的 `(…, created_at DESC, id DESC)`。
- 結果不存：`mark` 優先，否則由 `cases.decision` 推導。
- 沒有自己的 version，一律用案件的版本。

### 1.3 `report_submissions`（取代 `report_supplements`）
| 欄位 | 規則 |
|---|---|
| report_id、seq | PK；seq 0 是原檢舉，1 到 10 是補充 |
| category | 17 類去掉 PLATFORM_ABUSE；是否適用對象由 Go 判斷 |
| description | NULL 或 1 到 2000 字；商品與店家必填，由 Go 判斷 |
| order_no | NULL；驗證過的訂單（`orders.order_no` 是 UNIQUE，`ordering/db/schema.sql:59`） |
| evidence_owner_kind、evidence_snapshot_id | 同時有或同時無；seq 0 必填。值多 CATALOG、SELLER |
| created_at、cleared_at | 有 cleared_at 時，description 與 order_no 必須是 NULL |

索引：`(evidence_owner_kind, evidence_snapshot_id)`，與 `(report_id) WHERE cleared_at IS NULL`。

### 1.4 `submission_evidence`（取代 `report_evidence`）
- 舊的 `report_evidence`、`report_supplements` 外鍵指向 `store_reports`，店家檢舉切換前不能動：S8 新建這張表，S9 刪除兩張舊表並改指 `evidence_accesses`。S5 不支援附件。
- PK `(report_id, submission_seq, position)`，position 0 到 4；FK 指向 `report_submissions`。
- asset_id 與 object_key 改成可空，加 cleared_at。CHECK：未清除時兩者必填，已清除時兩者為 NULL。列保留，因為 `evidence_accesses` 指向它。
- 單筆合計 20 個由 Go 在鎖住檢舉列後計算。

### 1.5 `report_requests`、`reporter_daily_counts`
- `report_requests` 加 submission_seq，FK 指向 `report_submissions`。`request_id` 對外改必填，否則重送會變成多一則補充。
- `reporter_daily_counts` 不變，所有對象共用 20 筆。

### 1.6 詢問與註記
- `case_inquiries`：FK 改成 `(case_id, store_id)` → `cases (id, subject_store_id)`。「只有店家主體能詢問」由資料庫保證，其餘不變。
- `case_inquiry_reply_evidence` 不變。
- `governance_notes.case_id`：FK 改指 `cases`。

### 1.7 `violations`（認定）
| 變動 | 規則 |
|---|---|
| store_id 改可空，加 buyer_id | 剛好一個；account_id 仍必填 |
| 加 case_id | FK `cases`，可空（直接處分、來函） |
| origin_measure_id 改可空 | |
| 加 hide_owner_kind（SOCIAL、REVIEW、IM）與 hide_id | 同時有或同時無，只限買家主體；UNIQUE `(hide_owner_kind, hide_id)` |
| `violations_origin_check` | 措施與隱藏剛好一個。內容已刪時不提供隱藏，要處分就用警告，所以沒有「兩者都沒有」的認定 |
| `violations_buyer_check` | 買家主體不能有 escalated_from 與 cascade 欄 |

- `violations_escalation` 索引與 `CountRecentMediumViolations`（`measures.sql:26`）、`QualifyingCitedFindings`（`:527`）都加 `store_id IS NOT NULL`。
- 檢舉來源由 case_id 推導，兩張 finding 表都刪。計畫寫「合成一張」，這裡改成不需要。

### 1.8 `case_measures`
- 欄位：case_id FK、measure_id FK、relation（CREATED 本案建立、REUSED 本案沿用既有處分當結論、LINKED 直接處分時連上）、linked_by_admin_id、linked_at。PK `(case_id, measure_id)`。
- partial UNIQUE `(measure_id) WHERE relation='CREATED'`；索引 `(measure_id)`。
- 主體必須和案件相同，由 Go 在鎖住案件後核對。
- 直接處分（不帶 case_id）時，只連「對象就是這個買家或店家」的進行中案件，不連他的內容或商品的案件。在寫自己的列之前鎖該案件，寫 LINKED，不寫 `violations.case_id`，案件版本前進。
- 結成未違規時，只有本案建立（CREATED）且仍生效的處分會擋；REUSED、LINKED 不擋。

### 1.9 `measures`
| 變動 | 規則 |
|---|---|
| store_id 改可空，加 buyer_id | 剛好一個 |
| kind 加 BUYER_RESTRICTION、ACCOUNT_SUSPENSION | 不重用 SUSPENSION，現有 `kind IN ('SUSPENSION','TERMINATION')` 的查詢與索引自然排除買家 |
| statement_to_seller 改名 statement | `measure_revisions` 同步 |
| 加 end_notified_at | 只限買家的限制與停權；到期通知已發出的時間。是否生效一律看 status 與 ends_at，不看這一欄 |
| 刪 source_case_id 與它的外鍵（`:507`、`:526`）、索引（`:606`） | 改用 `case_measures` |
| `measure_revisions.system_cause` 加 ACCOUNT_DELETED | |

`measures_subject_check`：
- 買家：種類只有 WARNING、BUYER_RESTRICTION、ACCOUNT_SUSPENSION；basis 是 VIOLATION；終止、風險、衍生、系統建立、取消訂單、連帶撤銷的欄位都是空。
- 店家：種類是現有四種，end_notified_at 為 NULL。

其他：
- `measures_period_check`（`:567`）的店家規則不變。買家的 ends_at 為 NULL 就是「直到解除」。
- 新索引：`(buyer_id, created_at DESC, id DESC)`，與到期補救用的 `(ends_at) WHERE buyer_id IS NOT NULL AND status='ENFORCED' AND end_notified_at IS NULL`。

### 1.10 `measure_requests`
- measure_id、basis、revision 改可空，加 hide_violation_id FK `violations`；measure_id 與 hide_violation_id 剛好一個。
- 有 measure_id 時 basis 與 revision 必填。REMEDIATION 只能掛 measure_id。
- `one_appeal`、`one_pending` 各多一個 `(hide_violation_id)` 版本。

### 1.11 限制表
| 表 | 新形狀 |
|---|---|
| `buyer.restrictions` | measure_id UUID PK、buyer_id FK、restricted_at、ends_at（NULL 是直到解除）、released_at（≥ restricted_at；撤銷或刪帳號時才寫）；索引 `(buyer_id) WHERE released_at IS NULL` |
| `identity.account_suspensions` | measure_id UUID PK、account_id FK、suspended_at、ends_at、released_at；索引同型。`accounts.suspended_at` 彙總刪除：是否停權由未解除且未到期的列推導，session 驗證時一併讀 |

兩者都不建跨 schema 外鍵。遷移時刪掉兩表的開發資料。

**到期在檢查時比對**：入口與 session 檢查以 `released_at IS NULL AND (ends_at IS NULL OR ends_at > 呼叫方的現在時間)` 判斷，和店家停權的既有決策相同（`docs/adr/2026-12-06-seller-governance-consolidated.md`）。背景工作只負責到期通知，工作遲到或失敗不會讓人多受限。

### 1.12 `seller.evidence_snapshots`（新）
- 欄位照 `buyer.evidence_snapshots`；`content` 只收店名、頭像、簡介、公開連絡資訊。
- `preservation.holds_subject_owner_check` 與 `validSnapshotOwner` 都要加 seller。

### 1.13 舊表到新表（schema.sql 行號）
| 現在 | 行 | 處置 |
|---|---|---|
| cases | 6 | 保留改形；decision_category、decision_action、measure_id、reversed_* 刪除 |
| reports | 62 | 保留；category、description、evidence_* 移到 `report_submissions` |
| report_requests | 85 | 保留，加 submission_seq |
| reporter_daily_counts | 100 | 保留 |
| store_cases | 113 | 併入 `cases`，刪除；類別改記在認定，NO_REPORTS 消失 |
| store_reports | 151 | 併入 `reports`＋`report_submissions`，刪除；分案、結果、已讀欄位消失 |
| report_supplements | 205 | S5 建 `report_submissions`（只給 `reports`）；S9 刪除 |
| report_evidence | 219 | 換成 S8 建的 `submission_evidence`；S9 刪除 |
| report_case_moves | 234 | 刪除（沒有移案） |
| case_inquiries | 251 | 保留，改外鍵 |
| case_inquiry_reply_evidence | 297 | 保留 |
| violations | 307 | 保留改形 |
| finding_reports | 350 | 刪除 |
| finding_moderation_reports | 357 | 刪除 |
| authority_orders | 364 | 保留 |
| authority_order_targets | 404 | 保留 |
| authority_order_prepurged_stores | 433 | 保留 |
| authority_order_prepurged_accounts | 439 | 保留 |
| authority_order_missing_evidence | 446 | 保留 |
| authority_target_notice_history | 452 | 保留 |
| authority_order_hold_extensions | 469 | 保留 |
| finding_authority_orders | 485 | 保留 |
| measures | 492 | 保留改形 |
| measure_findings | 612 | 保留 |
| measure_contents | 619 | 保留（只有店家下架） |
| measure_revisions | 642 | 保留，改名與系統事由 |
| governance_notes | 669 | 保留，改外鍵 |
| measure_requests | 692 | 保留改形 |
| match_reviews | 727 | 保留（店家專屬） |
| measure_request_evidence | 776 | 保留（買家申覆不寫） |
| evidence_accesses | 786 | 保留；S9 改指 `submission_evidence` |
| measure_linked_reviews | 806 | 保留 |
| social.sanctions | `social/db/schema.sql:222` | 併入 `measures` WARNING，刪除 |
| social.hides | `social/db/schema.sql:180` | 保留 |
| review.hides、im.hides | `review/…:51`、`im/…:54` | 保留 |
| buyer.restrictions | `buyer/db/schema.sql` | 重做 |
| identity.account_suspensions | `identity/db/schema.sql:94` | 重做 |

### 1.14 鎖順序
全域：identity 帳號 → media（確認附件）→ 買家 → 店家 → 商品 → 訂單 → 評價、聊天 → 社群 → 案件 → 檢舉（id 升序）→ 送出與附件 → 詢問 → 認定 → 措施（id 升序）→ 請求 → 計數與冪等 → `preservation`。

- ADR 沒寫 media。`lockorder.Modules` 把它排在 buyer 之前，所以附件必須在鎖檢舉人之前確認。
- 冪等重送先不上鎖讀，命中就回傳，不確認附件。
- `Decide` 現在最後才更新案件（`M/internal/handle/handle.go:123`），與新順序相反。改法見第 7 節風險 1。

---

## 2. Go 內部切法

| 套件 | 責任 | 來源與刪除 |
|---|---|---|
| `model` | 案件、檢舉、送出、標記、期限 `Clock`、事件、可用動作 | 併入 `sanction/report_case.go`、`case_inquiry.go` 還有用的部分；分案、移案、逐筆結果的型別刪除 |
| `report` | 送出、補充、凍結分派、額度、冪等、我的檢舉 | 併入 `governance/report.go` 的附件與補充；它的去重、已讀、後台清單刪除 |
| `handle` | 決定、嚴重度、單筆標記、註記、隱藏與撤銷隱藏 | 併入 `governance/case.go`；`Reverse` 改成對認定操作 |
| `governance` | 來函、詢問、讀佐證 | 刪 `triage.go`、`move.go`、`resolve.go`、`seen.go`、`report.go`、`case.go` |
| `ledger`（新） | 只寫列：措施、版本、認定、請求、`case_measures`；不判斷主體 | 從 `measure/create.go`、`update.go`、`appeal.go` 抽出 |
| `measure` | 店家措施、比對待審、終止、解除請求 | 行為不變，改用 `ledger` |
| `buyermeasure`（新） | 買家措施的建立、修改、撤銷、到期、申覆、刪帳號收尾；隱藏的申覆 | |
| `retention` | 清除說明、附件、訂單參照與冪等 | 刪「檢舉人刪帳號就清說明」 |
| `view`、`retain`、`repost`、`text`、`store` | 不變，`view` 擴充 | |

依賴：`handle → measure, buyermeasure, ledger, view`；`measure`、`buyermeasure → ledger`，兩者互不 import。`internal/arch/modules.go` 加 `moderation → ordering`，不成環，因為 review 與 im 已依賴 ordering。

### 建立、生效、撤銷的入口
| | 店家 | 買家 |
|---|---|---|
| 建立 | `measure.Create`／`CreateInTx` | `buyermeasure.Create`／`CreateInTx` |
| 上鎖 | `lockStints` | `identity.LockAccount` → `buyer`；停權另查 `seller.CurrentStore`，有店回 `ACCOUNT_HAS_STORE` 並指引改用限制 |
| 生效 | `writeRestriction`、`RecomputeSuspension` | WARNING 無；限制 `buyer.Restrict(measureID)`；停權 `identity.Suspend(measureID)` |
| 改期 | `UpdateMeasure` | 同一 RPC；可把「直到解除」改成有期限；同時改限制表的 ends_at，並重排通知工作 |
| 撤銷 | `measure.Revoke`（連帶、重開店、重開比對） | `buyermeasure.Revoke`：解除效果 → 撤措施 → 一律撤認定 → 關閉待決申覆 |
| 送出申覆 | 照店家現有流程 | 同一交易把相關快照改成不定期保留，裁定後才設回期限 |
| 申覆成立 | 走店家撤銷 | 走買家撤銷；隱藏則由擁有者 `Restore`，再撤認定 |

根套件依措施的主體分派一次，兩條路徑裡沒有主體的 if。`internal/arch/restricted_calls.go` 的名稱同步更新。

### 工作
| 工作 | 做法 |
|---|---|
| `moderation.notify_buyer_measure_end`（新） | 參數是 measure_id 與 ends_at。鎖帳號與買家後重讀；狀態不是 ENFORCED、期限與參數不同、已通知，都直接結束。否則寫 end_notified_at、發結束事件；不改限制表，因為到期已在檢查時生效 |
| `moderation.notify_buyer_measure_end_sweep`（新，15 分鐘） | 補排已到期但未通知的措施 |
| `moderation.purge_expired_reports` | 改寫，規則見 S10 |
| `moderation.erase_reporter`、`_sweep` | 只刪冪等與每日計數；說明不提前清 |
| `seller.evidence_cleanup`（新） | 照 `buyer` 的快照清理 |

`identity.AccountDeleted` 的具名訂閱者 `moderation.account_deleted` 只排一個冪等工作，不在刪除交易內寫 `moderation`：事件發出時 `offboarding` 已寫過自己的列，直接寫會讓鎖順序顛倒。工作另開交易，依帳號、買家、措施的順序：生效中的限制與停權以系統版本結束，待決申覆（含隱藏）關閉為 ENDED；警告沒有期間，只關閉申覆。限制與停權的效果已由 `buyer`、`identity` 在刪除交易內解除。

---

## 3. 對外契約

### 後台：全部併入 `hawkr.admin.moderation.v1alpha1.ModerationAdminService`
| RPC | 處置 |
|---|---|
| `ListCases` | 改：篩選 state、target_kinds、store_id、buyer_id、awaiting_seller（依未回覆的詢問判斷，不看 paused_at）；排序為期限或開案時間 |
| `GetCase` | 改：回 severity、due_time、認定、措施（附關聯）、檢舉（含各次送出、附件、標記）、can_* |
| `DecideCase` | 改：decision、note，加選填的 `oneof action { HideAction, MeasureSpec }`；已先建立處分時不帶 action。下架帶 `submission` 指定快照 |
| `ReverseHide` | 改名 `RevokeHide`，參數是 violation_id |
| `ChangeCaseSeverity`、`CreateCaseNote`、`ListCaseNotes`、`CreateCaseInquiry`、`ListCaseInquiries`、`RecordCaseInquiryReply`、`WithdrawCaseInquiry` | 從 `SellerGovernanceAdminService` 搬入 |
| `MarkReport` | 新：設定或清除標記，帶案件 etag |
| `CreateMeasure` | 改：主體是 store_id 或 buyer_id；買家期間是 `oneof { end_time, until_lifted }`；`source_case_id` 改名 `case_id` |
| `ListMeasures`、`GetMeasure`、`UpdateMeasure`、`RevokeMeasure` | 改：支援買家；刪 source_report_id 篩選 |
| `DecideAppeal` | 改：以 request_id 找申覆，同時服務措施與隱藏 |
| `ListReports`、`GetReport`、`MarkReportSupplementsSeen`、`TriageReport`、`ResolveReport`、`MoveReport`，與舊的 `ListCases`、`GetCase`、`DecideCase` | 刪；整個 `SellerGovernanceAdminService` 消失 |
| `IdentityAdminService.ListAccounts` | 不改。受限中與停權中的名單改由 `ModerationAdminService.ListEnforcedBuyers` 提供（資料來源是生效中的措施，有自己的分頁與總數），後台放在同一頁的分頁籤；和關鍵字、信箱、角色篩選不併用 |
| `IdentityAdminService.GetAccount` | 加 buyer_id、buyer_restricted、has_store |

- `MeasureKind`：後台用自己的六值列舉，賣家契約維持四值，網站賣家頁不必處理買家種類。
- 檔案路由改成 `/api/files/admin/moderation/reports/{id}/submissions/{seq}/evidence/{position}` 與 `/api/files/admin/moderation/case_inquiries/{id}/evidence/{position}`。
- 權限 `seller.reports.*`、`seller.cases.*`、`seller.case_*` 改成 `moderation.*`。

### App
| RPC | 處置 |
|---|---|
| `ModerationAppService.SubmitReport` | 改：對象加 PRODUCT、STORE；加 order_no、evidence_staged_tokens；request_id 必填；回應加 `supplemented` |
| `AddReportSupplement`、`GetMyReport` | 從 `SellerReportAppService` 搬入；前者加 category、request_id |
| `ListMyReports`、`ListMyStoreReports` | 改：單一形狀，不再有兩種 subject |
| `ListMyEnforcements`、`GetMyEnforcement`、`SubmitEnforcementAppeal` | 新：買家措施與隱藏合成一份清單。申覆宣告為 `EffectSelfService`（停權中可用）與 `restrictedBuyerAllowed`，只收文字 |
| `SellerReportAppService` | 整個刪除 |
| `SocialAppService.ListMySanctions` | 刪（沒有找到任何 client 使用） |
| `SocialAppService.ListMyHiddenContent` | 刪，由 `ListMyEnforcements` 取代 |
| `SellerAppService.ListMyMeasures`、`GetMyMeasure`、`SubmitAppeal` | 契約不變，查詢只取店家主體 |

隱藏的理由存在擁有者，由 httpapi 組裝讀取，不複製到 `violations`。

### 消費端
| 消費端 | 要改的檔 |
|---|---|
| website | `features/report/`：`api.ts`、`hooks.ts`、`report-logic.ts`、`ReportDialog.tsx`、`CommunityReportDialog.tsx`、`SupplementDialog.tsx`、`ReportFormParts.tsx`；`features/account/screens/reports/` 三檔；新增處分清單與詳情頁；`tests/e2e/helpers/mock-gateway.ts` |
| admin | `reports/page.tsx`；`moderation/` 全部；`violation-reports/` 刪除，其中詢問、改嚴重度的對話框搬到 `moderation/cases/[id]/`；`queue/queue-item.ts`；`measures/`；`members/` 加詳情頁；`merchants/[id]/SourceReportsField.tsx` 刪除；`governance/notes.ts` |
| iOS | 只有生成檔（四個 `hawkr_*moderation*`、`hawkr_seller_*report*`）與 UIText；沒有找到手寫的使用處 |
| reviewqueue | `db/queries/items.sql`、`review_queue.proto`、handler |
| notification | `subscriptions.go`、`internal/intake/subscribers.go`、`subscribers_governance.go`、`governance_intents.go`、`internal/registry/account.go`、`governance.go`、`resolver.go`、文字檔 |
| httpapi | `effects.go`、`buyer_restrictions.go`、`server.go`、`adminauth/adminauth.go`、`moderation/`、`seller/governance*.go`、`reports.go`、`evidence.go` |

---

## 4. 事件、通知與待辦

| 現在 | 處置 |
|---|---|
| `ReportReceived` | 保留，加 submission_seq；補充也發 |
| `StoreReportReceived` | 合併到上一個，刪除 |
| `ReportResolved`（逐筆） | 刪；結果由 `CaseClosedEvent` 扇出，`CaseReporters` 多帶 mark |
| `CaseClosedEvent` | 保留，category 改成 categories |
| — | 新 `ReportMarkedInsufficient`：立即通知 |
| `CaseInquiryCreated` | 保留 |
| `MeasureCreated`、`Revised`、`Ended`、`Revoked`、`MeasureRequest*` | 保留，只發店家主體 |
| — | 新 `BuyerMeasureCreated`、`Revised`、`Ended`（到期、撤銷、刪帳號以 cause 區分）、`EnforcementAppealDecided`；都帶 `other_active` |
| `buyer.BuyerRestricted`、`BuyerRestrictionLifted` | 刪（只有 notification 使用） |
| `identity.AccountSuspended` | 保留，只用來清推播 token |
| `identity.AccountUnsuspended` | 刪（只有 notification 使用） |
| `social.BuyerWarned` | 刪 |
| `social.ContentHidden`、`review.ReviewHidden`、`im.MessageHidden` 與各自的還原 | 保留，刪 AppealPath；`platform/policy/appeal.go` 刪除 |

- 通知名稱刪除：`account_suspended`、`account_unsuspended`、`buyer_restricted`、`buyer_restriction_lifted`、`author_warned`、`seller_report_resolved`。
- 通知名稱新增：`buyer_measure_issued`、`buyer_measure_revised`、`buyer_measure_ended`、`enforcement_appeal_decided`、`report_insufficient`。
- 刪帳號造成的結束不發通知，因為收件人已不存在（ADR 已寫成例外）。
- 待辦：刪 `REPORT_TRIAGE`、`CASE_DECISION`；`MODERATION_CASE` 改讀 `due_at`，暫停的不列；`MEASURE_APPEAL` 涵蓋隱藏，隱藏的項目帶 case_id。

---

## 5. 子步驟

**每步共同驗收**：本機跑完 CI 同一組檢查（integration 只編譯），integration 與 mutation 由 CI 驗收；更新受影響的 mutation 清單、`trimmedColumns`、`named_subscriptions.txt`、模組規格與 `AGENTS.md`。

```
S1 ───────────────┐
S2 → S3 → S4 ─────┴→ S5 → S6 → S8 → S9 → S10
                          └→ S7     └→ S11
```
可平行：S1 與 S2 到 S4；S7 與 S8；S10 與 S11。

### S1 基礎資料
- 模組：platform/policy、preservation、seller、ordering、assembly。相依：無。
- 補充規則：全是新增，不接任何入口。
- 範圍：適用表加 REVIEW、BUYER、STORE；每個類別的預設嚴重度與時限；函式 `ReporterSelectableFor(kind)`、`DefaultSeverity`、`ResponseLimit`。
- 不做：不改任何入口。
- 測試：逐類別對照 ADR 的表；食安只適用 PRODUCT 與 STORE；可檢舉的類別等於適用類別去平台濫用、加其他。
- mutation：食安時限改 24 小時；漏掉「其他」；留下平台濫用。
- 範圍：1.12 的表、`LockReportEvidenceTarget`、`FreezeReportEvidence`、讀取、清理工作。
- 不做：不接檢舉。
- 測試：只含公開欄位；曾公開、已關店可凍結；從未公開或已清除回 NotFound；內容沒變不多一列；有 hold 時不清。
- mutation：把電話放進快照；拿掉「曾公開」；清理略過 hold。
- 範圍：`ReportableOrder(ctx, buyerID, storeID, productID, orderNo)`，在呼叫方交易內驗證。
- 測試：別人的、別家店的、不含該商品的、不存在的，回同一種錯誤。
- mutation：四個條件各拿掉一個。

### S2 措施表容得下買家
- 模組：moderation、social、api、httpapi、admin。相依：無（排在其他改 `moderation` 的步驟之前）。
- 補充規則：第一個 commit 先加 `moderation` 表層級的鎖順序檢查：現有檢查器只看 schema 之間的順序，「案件 → 檢舉 → 認定 → 措施」寫反了抓不到；反證是把案件鎖移到措施之後會失敗。順便刪沒有 client 使用的 `ListMySanctions`。動到的後台寫入 RPC 改成記稽核（以下各步同）。
- 範圍：1.7 與 1.9 的主體欄、改名 statement、後台 `MeasureKind`；`measure` 改用 `ledger`；加重與引用認定只算店家主體。
- 不做：買家的建立路徑。`source_case_id` 暫留，因為它指向 `store_cases`。
- 測試：既有措施測試全過；直接插入的買家認定不影響店家加重；CHECK 逐條。
- mutation：加重查詢拿掉主體條件；CHECK 放行買家 TERMINATION。

### S3 買家的限制、停權與警告
- 模組：moderation、buyer、identity、social、notification。相依：S2、11-6c。
- 補充規則：含修改到期日，以及檢查時比對到期時間。限制買家只做模組方法，入口與 `case_measures` 在 S4。
- 範圍：`buyermeasure` 的建立與撤銷；兩張限制表重做；案件的 BAN 改走措施，並放寬 `cases_measure_check`（schema:47）；每筆通知；賣家清單只取店家主體。1.9 的 end_notified_at 與 ACCOUNT_DELETED 也在這步加。
- 不做：到期通知、申覆、後台入口。
- 測試：兩筆限制撤一筆仍受限；每筆都有通知並標明 `other_active`；有店不能停權；撤銷同時撤認定；賣家清單看不到買家措施；開店與停權並行。
- mutation：撤銷不撤認定；第二筆不發事件；先寫自己的列再呼叫 identity。
- 範圍：WARN 建立買家 WARNING 措施；刪 `social.sanctions`、`Warn`、`MySanctions`、`ListMySanctions`、`BuyerWarned`。
- 測試：警告有認定、措施與通知；`rg social.sanctions` 在程式碼為零。
- mutation：警告不寫認定。

### S4 決定搬到認定
- 模組：moderation、api、httpapi、admin、notification。相依：S3。
- 補充規則：鎖順序的掛點與三組並行測試先單獨 commit 並過 CI，再改契約；測試要斷言檢查器沒有記到死結，因為 `InTx` 會自動重試。
- 店家類別：店家層級的處分與檢舉收全部類別（其他除外），因此刪掉 `store_assessable` option、生成的清單與 `policy.StoreAssessable()`，改用 `policy.Assessable()`；S1 加的「STORE 必須等於 store_assessable」檢查一起刪，STORE 補上四類。
- 範圍：建 `case_measures`（直接處分的關聯規則見 1.8）；決定可選「限制買家」並填期限；隱藏寫認定；`cases` 刪 decision_category、decision_action、measure_id、reversed_*；`DecideCase` 與 `RevokeHide` 新契約；結案事件帶多個類別；`Decide` 改鎖順序；買家決定要填嚴重度。
- 測試：先建兩筆措施再結案；沿用既有下架記 REUSED 且不加認定；VIOLATION 沒有任何認定或沿用時拒絕；NO_VIOLATION 而本案有生效處分時拒絕；內容已刪時選隱藏被拒絕、選警告成立；撤銷隱藏後認定已撤銷。
- mutation：REUSED 寫成 CREATED；撤銷隱藏漏撤認定；案件版本不核對。

### S5 送出模型與期限
- 模組：moderation、api、httpapi、website、reviewqueue。相依：S1、S4。
- 補充規則：同時改三條清除路徑（檢舉清除、檢舉人刪帳號、店家退場）到新表，先維持現行期限。補充的短時限流在這一步就接上。
- 範圍：`report_submissions`、重送算補充、request_id 必填、嚴重度與 `Clock`、subject 欄、類別改由適用表推導、說明上限 2000、待辦讀 `due_at`。對象仍是現有七種。
- 測試：`Clock` 表格測試；補充不計額度、使舊畫面的決定衝突；第 11 則拒絕；內容沒變不多快照；對象讀不到時只收文字；同一 request_id 並行只有一列。
- mutation：補充不前進版本；`LEAST` 換成覆寫；暫停時間沒加回；食安也暫停。

### S6 到期通知、刪帳號、申覆
- 模組：moderation、buyer、identity、api、httpapi。相依：S5。
- 補充規則：測試加：工作沒跑時到期仍準時失效；接近清除期限才送的申覆不失去快照。
- 範圍：第 2 節的到期工作、補救、`moderation.account_deleted`。
- 測試：延長後舊工作不解除；縮短後新工作解除；重跑不重複通知；另一筆仍生效時維持受限；刪帳號後措施結束、申覆關閉。
- mutation：不比對 ends_at；不檢查 end_notified_at；補救不排已到期的。
- 範圍：1.10、`ListMyEnforcements` 等三支、`DecideAppeal` 支援隱藏；刪 `ListMyHiddenContent`。
- 測試：184 天前後各一；每筆一次；停權與受限者能送；別人的回 NotFound；成立等於撤銷（四種各一）；駁回不變。
- mutation：期限不檢查；宣告改成 `EffectWrite`；成立只改請求狀態。

### S7 通知連結與網站申覆頁
- 模組：review、im、social、notification、website。相依：S6。
- 補充規則：兩段一起上，避免通知連到還不存在的頁面。
- 範圍：刪 AppealPath；通知附處分頁連結與申覆期限。
- 測試：每種處分通知都有連結；`rg AppealNone` 為零。
- 範圍：清單、詳情、申覆表單；受限與停權提示連到這裡。
- 版面（Will 2026-12-28 同意；申覆放在詳情頁與 Mastodon 的 `disputes/strikes` 相同）：
  - 會員中心「帳戶」選單在「我的檢舉」之後加「措施與申覆」，一律顯示，路徑 `/account/enforcements`。
  - 清單一筆一張卡片，樣式同「我的檢舉」：種類、狀態、原因類別、起訖時間。
  - 詳情頁：平台說明、起訖時間、影響範圍、被隱藏的內容（只有隱藏才有）、申覆期限；申覆表單（一個文字欄加送出）在同一頁，送出後改顯示申覆內容與結果。
  - 停權橫幅改連到這裡，受限時顯示同款橫幅；設定頁的「帳號受限」區塊移除。每則處分通知連到該筆的詳情頁。
- 測試：停權帳號走完申覆的 e2e；各狀態的元件測試。

### S8 商品與店家對象（模組內）
- 模組：moderation、arch、assembly。相依：S1、S6。
- 補充規則：對外仍關閉。測試加：店家身分檢舉商品、店家各被拒絕一次。
- 接店家快照時，`retainCaseEvidence`（`internal/handle/handle.go`）要加上 `seller`，否則案件掛的保存登記不會到期，快照永遠清不掉；要有測試。
- 直接處分店家時，連上對象是該店的進行中案件（S4 只有買家對象可連）。
- 範圍：新建 `submission_evidence`；送出支援 PRODUCT、STORE、附件與訂單參照；商品案件可做店家層級處分；下架指定快照；依賴表加 ordering。
- 不做：對外仍拒絕這兩種對象。
- 測試：食安從商品與店家進來都是 4 小時；附件 5 與 20 的上限；不能檢舉自己的店；快照不屬於本案時拒絕；鎖順序檢查。
- mutation：附件在鎖檢舉人之後確認；略過 `ReportableOrder`；快照歸屬不核對。

### S9 切換入口並刪除舊的一套
- 模組：後端：moderation、api、httpapi、notification、reviewqueue；前端：website、admin。相依：S8。
- 補充規則：同一個分支、前後端兩份派工，一次審查與 CI，做完才推 `dev`：中途新案件不能發詢問、寫註記、改嚴重度或標記。
- 範圍：`SubmitReport` 開放兩種對象；刪 `SellerReportAppService`；兩個對話框與我的檢舉改用新 API；後台案件頁顯示商品與店家快照；停訂 `StoreReportReceived`、`ReportResolved`；店家檢舉的短時限流移到新入口。
- 測試：網站檢舉商品後案件是商品對象且有快照；限流仍在；舊 RPC 在 `rg` 為零。
- mutation：漏掉限流宣告；商品送成 STORE。
- 範圍：外鍵改指 `cases`（先清開發資料）；七支 RPC 搬移並補稽核；新 `MarkReport`；詢問接上 `Clock`；聊天案件發詢問前的提醒；對話框搬到新案件頁。
- 測試：買家主體發詢問被外鍵擋下；暫停與恢復；INSUFFICIENT 立即通知且補充後清除；全部被標記也不自動結案。
- mutation：結案不撤回詢問；補充不清標記；標記不核對版本。
- 範圍：`evidence_accesses` 改指 `submission_evidence`；刪 `report_supplements`、`report_evidence`、`store_cases`、`store_reports`、`report_case_moves`、兩張 finding 表、`measures.source_case_id`；刪 `SellerGovernanceAdminService`、`violation-reports/`、舊待辦種類；更新 devseed。
- 測試：舊表、舊 RPC、舊待辦種類在程式碼 `rg` 為零（歷史 migration 除外）。

### S10 清除規則與剩餘稽核
- 模組：moderation、httpapi、arch。相依：S9。
- 補充規則：店家處分的申覆期限 184 天也在這一步，連同賣家頁的說明與模組規格。
- 範圍：起算點是結案與本案各處分申覆截止（含隱藏）的較晚者，再加 184 天。待決申覆不清；依法保留同時查檢舉人、被檢舉方與帳號。說明、訂單參照、附件一起清，列保留。`REPORT_CASE` hold 用同一個起算點。
- 測試：每個條件剛好到期與差一秒；任一方依法保留都不清；讀取紀錄仍可讀；檢舉人刪帳號不提前。
- mutation：只查檢舉人；忽略待決申覆；取較早者。
- 範圍：`ModerationAdminService` 剩下的 `auditPending`（來函與措施）全改成 audited，`frozenAuditPending` 同步減少。
- 測試：每支寫入在同交易留一列；寫入失敗時沒有稽核列。

- 實作時定下的規則：申覆期限從措施建立時間起算，改版不重算；案件所有處分（含已撤銷與由它衍生的）的期限都算進清除起算點，只會延後清除；店家退場不提前清檢舉人的說明與附件；店家停權改成每個措施各發一則通知，結束時依是否還有其他停權寫明「仍停權」或「已解除」；終止合作生效時另發一則，已申覆過就不寫期限。

### S11 後台畫面
- 模組：api、httpapi、identity、buyer、admin。相依：S9。
- **13a（admin）**：合併列表的篩選與排序，待辦連結。
- **13b（api、httpapi、identity、buyer、admin）**：會員列表篩選、詳情頁、直接下處分。受限清單由 `moderation` 分頁、httpapi 向 `identity` 補顯示資料，不跨模組查表。測試：翻頁不漏不重；期間沒選不能送出。
- **13c（admin、httpapi）**：措施頁支援買家與解除，案件頁裁定隱藏的申覆。
- S4 留下的兩項，在 13c 做：`ListMeasureNotes` 支援買家措施（`CreateMeasureNote` 寫得進去，讀取卻回找不到）；決定對話框加「給檢舉人的說明」輸入欄（`decision_note` 已能儲存與顯示）。
- 13a、13b、13c 的檔案不重疊，前提是各自只改 `reports/`、`members/`、`measures/` 與案件頁。案件頁只由 13c 改。
- 實作時定下的規則：進行中依期限排序，已結案依開案時間新到舊；檢舉與案件的摘要讀最新一次送出的凍結快照，不讀對象現值；「內容已清除」與「沒有文字內容」分開顯示；買家管理的搜尋字不寫進網址；賣家頁的措施歷史只列店家處分。

---

## 6. 決策文件沒寫到的地方

### 執行細節，我建議這樣做
| 題目 | 建議 |
|---|---|
| finding 表 | 計畫寫合成一張，我建議兩張都刪，由 `violations.case_id` 推導 |
| 「補充已讀」 | 刪；補充會讓案件版本前進，已能防止用舊畫面決定 |
| 買家認定的嚴重度 | 必填，由管理員選；不自動帶案件的 |
| 買家措施的「解除」 | 就是撤銷；處分沒錯但想提早結束，改到期日 |
| 結案後再送 | 開新檢舉、計額度；結案後不能補充 |
| 店家退場後，店家檢舉人的說明 | 比照買家，不提前清 |
| 「直到解除」 | 契約必須明選；資料庫只存 ends_at 為 NULL |
| iOS | 只重新生成；處分與申覆先走網站連結，因為 iOS 目前沒有檢舉或處分畫面 |

### 已決定
- 店家的警告、停權、下架也訂 184 天申覆期限，和買家同一條規則；終止合作仍從生效日算（Will 2026-12-27）。理由：清除的起算點是申覆截止，沒有期限就永遠清不掉檢舉的說明與附件。

### 本設計自加、ADR 沒寫的規則
- 結成未違規時，本案建立且仍生效的處分會擋。
- 結案後不能補充，只能重新檢舉。
- 管理員改過嚴重度之後，新送出不再自動提高嚴重度，只會提前期限。
- 內容已刪時不提供隱藏。

---

## 7. 風險最高的三處

**1. 結案與建立處分的鎖順序**
- 風險：`measure.create` 在一個函式裡先改其他模組、再寫自己的列；案件現在最後才鎖。新順序要求案件先於措施。
- 做法：沿用 `revoke` 已有的 `ownRows` 參數（`M/internal/measure/revoke.go`）。`CreateInTx` 加同樣的掛點，在其他模組寫完、自己的列寫入之前，由 `handle` 鎖案件並核對版本。
- 先驗證：S4 開工第一件事，只加掛點與測試。跑 `sanction_lockorder_integration_test.go`，加上「決定與補充」「決定與直接下處分」「決定與刪帳號」三組並行測試。過了才改契約。

**2. 店家檢舉的入口切換（S9）**
- 風險：舊流程的限流、附件、曾公開、不能檢舉自己的店，任何一條漏搬都不會編譯失敗。
- 先驗證：S8 開工前，從 `governance_integration_test.go` 與 `backend/docs/modules/moderation/governance.md` §7 列出每條現有規則，逐條標「搬到哪個測試」或「依 ADR 刪除」。清單沒填滿不切換。

**3. 清除會刪掉無法復原的證據（S10）**
- 風險：起算點跨案件、多筆處分與隱藏，還有待決申覆與雙方的依法保留。算早了，食安案的證據就沒了。
- 先驗證：把「何時可清」寫成一個純函式，先做真值表測試；清除查詢只選候選，刪除前在鎖內用同一個函式再判一次。再用 integration 對同一批資料比對「SQL 候選」與「函式結果」，兩個方向都要有反例，並含「期滿前才送出申覆」。不出只列出的暫時版本。
