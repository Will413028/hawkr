# 代行的理由只記在 session，賣家透明度改成一律可見的活動頁＋結束摘要

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-10）；取代 `2026-09-18-adm-delegation-suspension-and-notification.md` §2 的「每筆可選的站內通知」與「讀取、揭露不通知」中賣家看不到的部分，以及 `2026-12-08-delegation-module-consolidated.md` 冪等內容雜湊含理由與通知的部分 |
| 領域 | contract |
| 日期 | 2026-12-10 |
| 影響範圍 | `api/hawkr/common/v1alpha1/delegated_operation.proto`、social 與 catalog 的代行寫入、`backend/internal/modules/delegation`（session、稽核列、冪等雜湊）、`backend/internal/modules/notification`（`delegationOperationCompleted`）、admin 建立代行 session 的表單、website `OperationConfirmDrawer` 與賣家中心 |
| 相關 | 計畫 `backend/docs/plans/2026-11-24-b4-catalog.md` D76；`2026-12-10-delegated-access-same-resource-service.md` |

## 脈絡

每筆代行寫入都帶 `DelegatedOperation{request_id, 逐筆理由（必填）, notify_seller（選填，預設 true）}`：理由存在稽核列，通知觸發一則只含「時間＋動作名稱」的站內訊息與推播，理由從不給賣家看；兩者都算進冪等雜湊。建立 session 時已記 `reason_code`（三值）、`case_reference`（schema 與契約允許 null，但三個理由碼的規則都要求必填）、能力與至多 30 分鐘期限；店家授權另記 `source`、`source_reference`。賣家端沒有任何代行紀錄畫面，稽核只在 admin。B4-6b2 讓代行改走店主 service（`2026-12-10-delegated-access-same-resource-service.md`），每筆專屬欄位會讓店主契約帶代行欄位。

約束：
- 每次代行都要可追溯理由與工單（external：NIST SP 800-53 AU-3、AC-6；OWASP Logging Cheat Sheet）。
- 逐筆理由與逐筆通知開關（inherited：公司時期 UI；未上線，不再成立）。
- 賣家合約與平台條款是否要求逐筆即時告知：repo 內查無條款，未上線可自訂（external，待條款確認）。

## 選項

- **理由**：逐筆填（現況；操作者會重複填「同上」，資訊量低）／只記在 session，`case_reference` 必填（業界基線：GitHub Enterprise impersonation、Zendesk、Salesforce Login-As、AWS Support 皆在開始存取時記理由與工單）／只記在店家授權（太粗）。
- **賣家透明度**：逐筆可選通知（現況；被稽核者可關掉透明度）／一律可見的活動紀錄＋每個 session 一則摘要（業界基線：Google Access Transparency 一律產生、客戶可查；Shopify 員工活動紀錄；Stripe 團隊稽核紀錄）／逐筆都通知（批次洗版，已需特例）。
- **傳輸**：若仍有逐筆資料，放 header 而非資源請求；採基線後無逐筆資料，不需要。

業界對照依公開資料的記憶整理，決策當下未逐一查證。

## 決策

- 理由只記在 session：`case_reference` 改必填；逐筆操作稽核列以 `session_id` 取理由，移除逐筆 audit row 的理由欄位與 `case_reference` 副本。授權治理稽核的 `delegation_authorization_audit_logs.operation_reason` 不變。
- 刪 `common.v1alpha1.DelegatedOperation`、`notify_seller`、`notified_at`；冪等雜湊只含請求內容；代行與店主送同一份請求。
- 賣家中心新增唯讀的代行活動頁：列出每個 session 的管理員、理由、時間與其中每筆動作（含讀取與個資揭露），不能由操作者關閉。
- 通知：每個 session 結束時發一則摘要（誰、為什麼、做了哪些事）；讀取與揭露只進活動頁，不另發通知。

## 理由

取捨：失去「每筆動作各自的說明」與「操作者決定不打擾賣家」；換來理由集中在一處、透明度不由被稽核者決定、店主契約沒有代行欄位。一個 session 內做與理由無關的事，由 30 分鐘上限與能力範圍收斂，並在活動頁攤開。

## 預期結果

- 代行寫入的請求與店主相同；逐筆代行欄位只留在 migration 歷史，授權治理稽核的 `operation_reason` 保留在自身表、查詢、型別與文件。
- 賣家能在賣家中心看到所有代行 session 與動作，並在 session 結束時收到摘要。

## 後續

- social 的 `SocialDelegatedService` 仍是獨立 service（請求只剩 `request_id`），收斂成店主 service 列在計畫「延後」。
- 已移至計畫 `backend/docs/plans/2026-11-24-b4-catalog.md` B4-6b2a1（理由移到 session、刪逐筆欄位）與 B4-6b2f（賣家活動頁與結束摘要）。

## 撤銷條件

- 賣家合約或法規要求逐筆即時告知或逐筆理由。
- 單一 session 內混合多個不相干案件成為常態：改為逐案件開 session 或回到逐筆理由。

## 相關

- `docs/adr/2026-09-18-adm-delegation-suspension-and-notification.md` §2、§3
- `docs/adr/2026-12-08-delegation-module-consolidated.md`「代行 Connect」冪等
- 決策簡報：主 session scratchpad `b4-6b2-brief2.md`，未進版控；要點已摘於本檔
- Google Access Transparency：https://cloud.google.com/assured-workloads/access-transparency/docs/overview

## 補充（2026-12-13）

結束摘要的觸發、結束原因與通知內容的細節見 `docs/adr/2026-12-13-delegation-session-end-state-machine.md`；活動頁維持顯示管理員真名。
