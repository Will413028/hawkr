# 代行 session 的結束是單一狀態轉移：一個 finish、end_reason、到期由掃描工作落地，結束摘要由事件觸發

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-13） |
| 領域 | identity |
| 日期 | 2026-12-13 |
| 影響範圍 | `backend/internal/modules/delegation`（session、schema、River 週期工作）、`backend/internal/modules/notification`（結束摘要）、賣家代行活動頁 |
| 相關 | 原 B4 計畫（已刪除，歷史見 `git show 73f1ed967:./backend/docs/plans/2026-11-24-b4-catalog.md`） D94、B4-6b2f；`docs/adr/2026-12-10-delegation-reason-per-session-and-seller-activity-log.md`（D76） |

## 脈絡

D76 要求每個 session 結束時發一則摘要。現況 session 狀態只存 ACTIVE 與 REVOKED，到期只在讀取時推導，七條結束路徑各自寫 SQL。到期原本只需要擋住過期請求，不需要「過期那一刻做事」；D76 之後沒有寫入事件就沒有東西可觸發摘要。

約束帳：
- SELF-IMPOSED：兩值狀態加讀取推導。
- REAL：delegation 不得 import notification（改以事件銜接）；事件只能在交易內發布；D76 的「每個 session 結束發一則摘要、操作者不能關閉」；通知參數不存第三方名稱的守門（個資清除與保留期）。

## 選項

- **結束觸發**：A 加 `summary_sent_at` 旗標加週期工作，七條路徑各自比對再寫入並發事件／B 讀取時補發（賣家沒開頁就沒通知，違反 D76）／C 狀態機收斂：單一 `finish`，以 `ended_at IS NULL` 轉移並在同一交易發 `delegation.SessionEnded`，週期工作掃描過期 session 呼叫 `finish`。
- **摘要的人**：參數存 session_id 並在渲染時讀顯示名／通知只寫「平台人員」加理由類別加動作計數／放寬名稱守門。
- **通知分類**：沿用 `CategoryAccount`／新增安全分類。
- **結束原因**：儲存粗（賣家看得到的三類）／儲存細、顯示粗。
- **revoke_reason**：回傳給賣家／不回傳。

業界基線（憑記憶整理，未逐一查證）：session 是狀態機，終止一次寫入並記原因與時間，下游由轉移觸發；到期由掃描工作落地（Stripe Checkout Session 到期事件）；平台人員代操作時客戶看到角色與理由（Google Access Transparency、Shopify 支援）；安全與帳號存取類通知站內與 email 不可關；終止原因存細（CloudTrail、Okta）；客服自由文字預設內部備註。

## 決策

- B1：採 C。單一 `finish`，`UPDATE … SET ended_at, end_reason WHERE ended_at IS NULL RETURNING`，七條路徑都經它；新增 River 週期工作（每 1 分鐘）掃過期與閒置 session。不加 `summary_sent_at`：`ended_at` 轉移本身就是唯一的只發一次保證。
- B2：通知文字不寫名字，只寫平台人員加理由類別加動作計數；活動頁照 D76 顯示管理員真名，不匿名（Will 2026-12-13）。
- B3：歸 `CategoryAccount`，站內與 email 鎖定，推播賣家可關（現有 D4 行為，零改動）。
- B4：`end_reason` 儲存細（操作者結束、登出、店家不可用、撤銷、操作者授權被撤、店家授權被撤、到期、閒置到期），對賣家顯示粗（已結束／已到期／平台撤銷）。
- B5：`revoke_reason` 不回傳賣家，賣家看到的撤銷原因由 `end_reason` 對照文案。

## 理由

取捨：C 要一次 schema migration 與七個呼叫點，A 較小；但 A 把通知狀態放進 delegation，且七處各自比對。系統未上線，現在是成本最低點。periodic job 的必要條件是「到期沒有任何寫入事件」，成立。通知不寫名字符合基線，也不碰個資守門。

## 預期結果

- 單一結束寫入點與單一事件型別；掃描停擺只造成到期摘要延遲，讀取推導仍擋請求。

## 後續

- 實作在 B4-6b2f；mutation：`finish` 去掉 `ended_at IS NULL` → 重複摘要紅；到期掃描不結束過期 session → 紅。
- 之後新增第八條結束路徑必須經 `finish`。

## 撤銷條件

- 決定摘要不涵蓋到期：不需要掃描工作。
- 新增獨立安全分類：把此型別移過去。
- 賣家需要具體撤銷理由：另加「給賣家的說明」欄，不重用 `revoke_reason`。
- 活動頁改匿名代號：另開決策修訂 D76。

## 相關

- `docs/adr/2026-12-10-delegation-reason-per-session-and-seller-activity-log.md`（D76）
- `docs/adr/2026-10-05-notification-module.md`
- 決策簡報：簡報未進版控；要點已摘於本檔

## 補充（2026-12-13）

成功讀取的稽核列一律附被讀資源的 ID（單體 `DelegatedRead` 與 gateway 一致），賣家活動頁可看到讀了哪一筆；比照 Google Access Transparency、AWS CloudTrail 記到被存取資源。不選：讀取列都不帶 ID（改動小，但賣家只看得到次數，削弱 D76 的透明度目的）。Will 2026-12-13（照建議）。

## 補充（D92，2026-12-13）

授權調降時進行中的代行 session 跟著縮減：每次請求以 session 開始時的能力與「當下」授權能力的交集判斷，比照 AWS 在請求時評估權限；授權不存在、已撤回或已過期時有效能力為空，被移除的能力的請求被拒。不選：保留 session 開始時的能力直到撤回或過期（調降後仍可用已被收回的能力，賣家調降授權的意圖不即時生效）。Will 2026-12-13（照建議）。行為規格見 `backend/docs/modules/delegation.md`。
