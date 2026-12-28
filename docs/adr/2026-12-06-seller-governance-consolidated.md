# 單體裡的商家治理（整合版）：通報與案件、認定與措施分開、效果由措施推導、通知走事件

| 項目 | 值 |
|---|---|
| 狀態 | accepted（整合並取代 `2026-10-18-seller-governance-consolidated.md` 的原決策與 9 則修訂；原檔保留歷史）；歸屬、分案與通報去重段落由 `2026-12-28-moderation-owns-review-and-enforcement-consolidated.md` 取代 |
| 領域 | seller |
| 日期 | 2026-12-06 |
| 影響範圍 | `backend/internal/modules/seller`（治理子套件、停權推導）、`backend/internal/modules/social`、`backend/internal/httpapi`、`backend/internal/platform/{policy,adminaudit}`、`admin/`、`website/` |
| 取代 | `2026-10-18-seller-governance-consolidated.md`（原檔亦取代 `2026-10-02-seller-governance-in-monolith.md` 及 `2026-09-18-seller-governance-schema-and-enforcement.md` 之決策二、三、七、八） |
| 計畫 | `git show daf9601ae:./backend/docs/plans/2026-09-29-a3-buyer-seller.md` 步驟 7b、10c、10e、10f-2 |

> 本檔整合 `2026-10-18-seller-governance-consolidated.md` 的全部有效決策與修訂；已隨範圍裁切或後續決策退場的機制（FDA 轉報、`case_referrals`、匿名食安檢舉與匿名聯絡方式保留清除、單獨 `seller_notification_log`）不再保留，歷史見原檔。原舊 ADR `2026-09-18-seller-governance-schema-and-enforcement.md` 的決策一（治理與內容檢舉分開）、五（partial UNIQUE 去重）仍有效；決策六之匿名與每 IP 限額已隨匿名入口刪除。

## 脈絡

- 治理（檢舉、違規、措施、申訴、案件詢問、主管機關來函）由 `seller-service` 搬進單體 `seller` 模組，解決舊實作的結構問題：處分嵌於違規列、多張通報表無法合併分頁、通知送往未宣告 exchange、以及 `sellers.rating` 副本亂序覆寫。
- 約束：
  - 外部：參照歐盟 DSA Art.16（處理結果告知通報人）、Art.17（每個限制附理由通知被處分者）、Art.20（申訴）、Art.23（防濫用）、Art.9(5)/10(5)（主管機關來函告知被指名者）。
  - 繼承：依賴表 `seller → identity, media, payment`（`backend/internal/arch/modules.go`）；停權以帳號為單位（新 stint 繼承舊 stint 措施）；`suspension.Recompute` 為唯一推導點；系統未上線，不受相容性約束。

## 考慮過的方案

| 決定 | 基準（採用） | 否決方案 |
|---|---|---|
| 通報入口 | 登入買家統一入口（`SellerReportAppService.CreateReport`），依類別決定優先序（一般電商如 Shopee／momo／Amazon 基準） | 保留匿名食安入口（已隨 FDA 轉報刪除）；沿用雙表雙狀態機 |
| 通報與處理單位 | 通報（`reports`）與案件（`cases`）分離，同店同類別同時最多一個進行中案件 | 一筆通報即一個處理流程 |
| 認定與限制 | 認定（`violations`）與措施（`measures`）分離，措施引用認定並含理由、期間、申覆與覆核 | 處分嵌在違規列、管理員停權另開表、或保留六種空殼處分 |
| 停權狀態 | 檢查時以 `ends_at` 比對時鐘推導，不存衍生狀態 | 存推導值再由 worker 推回 |
| 措施目前值與歷史 | 主表 `measures` 存目前值、歷史表 `measure_revisions` 存不可變快照，單一 SQL CTE 雙寫 | 只存版本表（讀取必須 join）或用 trigger 補寫 |
| 通知與評分 | 同 transaction 發模組事件交 `notification` 訂閱；評分歸 `review`、呈現層組裝 | 保留 `seller_notification_log` 或寫死評分副本 |
| 佐證與後台稽核 | 機敏檔只經擁有者端點先記再讀；後台動作總帳歸 `internal/platform/adminaudit` | 公開圖片、短效簽章網址、或各模組自建獨立總帳介面 |
| 內容下架跨模組讀取 | `social` 以同 transaction 訂閱者維護自己 schema 的 `content_takedowns` 複本（D-sync） | 每次公開讀取跨 schema join `seller.pub_content_takedowns` |

## 決策

### 1. 通報（`reports`）與案件（`cases`）

- **僅限登入買家通報**：`reports.reporter_buyer_id` 為 `NOT NULL` 且大於 0（原匿名食安入口 `SellerReportPublicService`、`SubmitFoodSafetyReport`、匿名聯絡欄位與清除 job、每 IP 限額已隨範圍裁切刪除）；匿名不可附佐證，登入買家不能檢舉自己的店。通報人不可填嚴重度；通報結果（`已採取措施`、`未違規`、`內容不足`、`重複`、`濫報`）設定後不可改。僅能通報曾公開過的店（從未公開與不存在同回 `NotFound`），額度以帳號計兩個時間窗（10 分鐘 5 次、1 小時 10 次）。
- **案件聚合**：`cases` 是平台對「同店、同平台判定類別」的處理單位，同時最多一個進行中（`cases_one_open`）。嚴重度（開案決定）、決定、內部註記 `governance_notes` 與導出措施（`measures.source_case_id` 或依據認定的來源成員）掛在案件上；結案即終態，未設結果的成員帶入「已採取措施」或「未違規」。
- **分案、移動與決定制約**：待分案通報可分入進行中／新開案件或直接設結果；移動即改平台判定類別，已是認定來源的通報不能移，通報移空的案件以 `NO_REPORTS` 自動關閉。案件須已有作為才可選「已採取措施」，未有未撤銷導出措施與已採取措施成員才可選「不採取措施」。
- **去重與補充**：沿用 partial UNIQUE 對未設結果通報依台北時間日去重（原匿名電話／email 的 ISO 週去重索引已隨匿名入口刪除）；同檢舉人再送為補充（`report_supplements`，最多 10 則、超過回 `failed_precondition`），只推原通報版本，案件顯示未讀提醒。
- **事件**：每次送出發 `ReportReceived`（僅帶 `ReporterBuyerID`，無聯絡信箱或 `Discarded`），每筆通報有了結果發 `ReportResolved`。動作可用性由 `ReportFacts.Availability`、`CaseFacts.Availability` 單一來源推導。

### 2. 案件詢問（`case_inquiries`）

- 掛在 `cases`（複合外鍵 `(case_id, store_id)`），種類 `RECORDS`（條款 11.3）與 `EXPLANATION`，同案件同時最多一筆未結束詢問（`case_inquiries_one_open`）。
- 期限 `due_at` 預設 72 小時（可指定 24 小時～14 天）；回覆即結束（一筆一則，與撤回互斥，依實際收到時間計「待決定」起算）；管理員可撤回未回覆詢問，案件結案時同 tx 由系統撤回（`CASE_CLOSED`）。
- 只轉述管理員說明，不轉交通報原文與通報人；附件走機敏上傳並以 `GOVERNANCE_EVIDENCE` 登記，先寫 `evidence_accesses` 再讀。店家關閉不擋詢問（僅個資已清理 `pii_purged_at` 擋新建）。不發事件，建／覆／撤推動案件 `version`。

### 3. 主管機關來函與保存（`authority_orders`）

- 來函為獨立收件（機關、文號、收文時間、種類、摘要、期限 48/72h 自訂 1h–30d、指名對象與完成狀態）；對象（`authority_order_targets`）可為任何帳號（含已刪墓碑），選填店家與商品（`UNIQUE NULLS NOT DISTINCT (order_id, account_id, store_id)`）。
- **保存期限（`hold_until`）**：預設收文後 4416 小時（184 天），僅可延長（`authority_order_hold_extensions` 只新增；調取資料完成時延至 `max(目前, 提供時間 + 4416 小時)`）；完成不解除保存。保存條件統一由 `StoreHolds` 回答，`preservation_hold` 只擋兩段清理與食品登錄審核紀錄刪除，不擋恢復營業；寫入／延長先鎖指名帳號店家列，清理於鎖定候選後重驗。
- **撤銷登記與告知**：完成前可用 `RevokeAuthorityOrder` 撤銷（帶原因與 etag，管理員範圍冪等），撤銷即解除保存並禁作措施來源；完成時每個對象必填告知狀態（已告知、暫不告知待確認日、或由導出措施告知），`authority_target_notice_history` 保留異動歷史。措施可透過 `measures.source_authority_order_id` 或 `finding_authority_orders`（最多 5 筆）追溯來函。

### 4. 政策分類、認定、措施與效果

- **分類**：共用 `hawkr.common.v1alpha1.PolicyCategory` 與 `backend/internal/platform/policy`；通報子集 `ReporterSelectable`（不含 `PLATFORM_ABUSE`）、認定子集 `Assessable`（不含 `OTHER`，含社群類別 `SPAM`、`HARASSMENT`、`HATE`）；`violations` 與 `cases` CHECK 各自綁定。
- **措施種類**：`WARNING`（無 `ends_at`）、`SUSPENSION`（認定依據必有 `ends_at`；RISK 管理員停權無固定結束時間、必填 30 天內複審期限）、`TERMINATION`（有 `termination_ground`，無複審與 `EndMeasure`）、`CONTENT_TAKEDOWN`（不限制帳號、不算 `Restrictive`、立即永久生效、僅能申訴或撤銷、對象寫入 `measure_contents` 後不可變）。
- **版本與入口**：`measures` 存目前值、`measure_revisions` 存不可變歷史快照（`InsertMeasure`／`AdvanceMeasureRevision` CTE 雙寫）；`governance_notes` 掛在措施或案件且不改 etag；`CreateInTx` 供跨模組同 tx（如 `moderation`）呼叫；`request_id` 採先鎖帳號全部 stint、查重送、再 `ON CONFLICT DO NOTHING`。
- **效果與鎖**：生效中單一定義 `ENFORCED ∧ kind IN (SUSPENSION, TERMINATION) ∧ starts_at <= now ∧ (ends_at IS NULL ∨ ends_at > now)`（`EffectiveMeasures` 與 `model.StateOf` 一致）；只有 `suspension.Recompute` 產生停權期間與事件。升級規則（90 天第 3 次 medium 升 high）以帳號 `ENFORCED` 認定計算。鎖順序：identity 帳號 → 店家全部 stint → 通報 → 案件 → 詢問 → 措施（跨帳號依 `account_id` 升序）。

### 5. 申訴、補正、凍結、終止合作與關聯帳號

- **申訴與補正**：VIOLATION 僅限一次申訴，接受即撤銷措施（可連帶撤認定）；RISK 可重複補正，接受即寫 `ends_at = now` 結束措施（發 `MeasureEnded`）；同時最多一筆待處理請求；被駁回累計超過兩次起算冷卻 7/14/28 天；待裁定或已駁回申訴凍結加重理由與期間，待處理補正凍結加重與 `EndMeasure`。
- **終止合作（第 21 條）**：預告終止 `starts_at = created_at + 720h`、申覆期為生效後 4416 小時（184 天）；生效且無未結訂單時由 `seller.termination_effect` 關店，退場前（一般關店為 30 天，`TERMINATION` 為 `greatest(30 天, 未撤銷終止最晚申覆期限 184 天)`，且受 `appeal_hold` 擋下兩段清理）撤銷可於同 tx 恢復店家（`closing.Reopen`）。`closing.close()` 將未結束預告終止寫入 `ends_at = 關店時間`（`system_cause = STORE_CLOSED`）。
- **防詐身分命中與共用銀行提醒**：單一 SQL 定義 `seller.identity_effect_measures`（停權與非預告終止）、`seller.measure_identity_sources(at)`、`seller.measure_identity_hits(at)`（整合處分快照與帳號現有 `account_identity_hashes`）。因平台不再收集身分證號與明文銀行帳號（`docs/adr/2026-11-13-payment-onboarding-provider-port-stripe.md`），僅統編命中可建關聯終止（`LINKED_ACCOUNT`），銀行帳號 fingerprint 命中僅列出（`can_create_linked_termination = false`）並透過 `seller.review_shared_bank_account(at)` 推導進後台待辦（168 小時期限、僅存處置 `seller.measure_linked_reviews` 與 `MarkLinkedAccountReviewed`）。

### 6. 內容下架跨模組複本、佐證與後台稽核總帳

- **social 複本**：`social` 透過同 tx 訂閱者維護自己的 `content_takedowns`（`CONTENT_TAKEDOWN` 建立插入、撤銷刪除），公開讀取只看自己的表（`seller.pub_content_takedowns()` 供每日對帳）。
- **佐證與總帳**：機敏佐證以 `(id, position)` 經擁有者端點先記再讀（`is_secure`）；後台寫入動作統一由 `backend/internal/platform/adminaudit` 在領域寫入同 tx 記錄總帳，統一以 `hawkr admin-audit` 檢視（seller 舊讀取／修改紀錄表於上線前遷入）。

## 後果與重新評估

- 所有衍生狀態（停權、可用性、申覆冷卻、案件等待態、共用銀行待辦）皆於讀取時推導，消除狀態不同步。
- 保留與關店清理期限接續 `docs/adr/2026-11-13-seller-platform-review-and-identity-matching.md`（關店 30 天退場、184 天清個資、`StoreHolds` 與防詐雜湊 5 年保存期）。
- **已知限制與法遵待辦**：治理佐證、案件詢問與不轉報／主管機關來函目前尚未訂定法定／隱私保存政策（列於上線前法遵檢查清單）；條款第 21.2–21.4 條與告知事項尚未經律師審閱；seller 後台寫入目前宣告 `auditPending`，連同舊讀取／修改紀錄表於上線前遷入 `internal/platform/adminaudit`。
- **重新評估**：多店／店員模型出現時重評帳號級停權歸屬；第二位管理員或非 OWNER 角色出現時開出 `admin-audit` UI 與細粒度稽核；新增請求種類時擴充 `RequestKind` 與 `Can*`；出現罰款或部分停權等需執行者的新措施種類時加新種類與對應執行點。
