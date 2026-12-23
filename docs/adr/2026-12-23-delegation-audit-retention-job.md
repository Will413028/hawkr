# 代行稽核保留 730 天，由每日工作清理

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-23）；修訂 `2026-09-18-adm-delegation-service-ownership.md` §5 的「清理一律走維運 SQL，不寫排程任務」，session 永不硬刪仍有效 |
| 領域 | identity |
| 日期 | 2026-12-23 |
| 影響範圍 | `backend/internal/modules/delegation`、`backend/internal/app`、規格 `backend/docs/modules/delegation.md` |
| 相關 | `2026-12-08-delegation-module-consolidated.md` |

## 脈絡

後台對管理員顯示稽核保留 730 天，但 repo 裡沒有刪除這張表的 SQL 或工作，這個承諾沒有執行者。原決策不寫排程，是因為當時的規範不准應用程式做清理，也沒有排程器。

約束：
- 單體已有 River 週期工作，其他模組用它做到期清理（讀程式：delegation 的到期掃描、`platform/idempotency` 的清除）。
- session 列是結束狀態的正確性前提，不能刪（原 ADR §5）。

## 選項

- **維持維運 SQL**：不用改程式；沒有人執行，畫面的承諾就是假的。
- **不刪，拿掉畫面的天數**：最簡單；資料無限成長，也留著不需要的操作紀錄。
- **（業界基線）固定保留期，由系統自動清理**：Google Workspace 的管理員紀錄固定保留 6 個月，Google Cloud 的紀錄可設 1 到 3650 天。代價是多一個週期工作，且刪除不可復原。

## 決策

選第三個。每日工作分批刪除 `created_at` 早於 730 天的 `admin_operation_audit_logs`；天數與後台顯示用同一個常數。session 與授權歷史不刪。

## 理由

承諾要由程式履行。週期工作的基礎設施已經存在，原本不做的理由不再成立。

## 預期結果

- 超過 730 天的稽核列在兩天內被刪除，未滿的與 session 不受影響。

## 撤銷條件

- 法遵或合約要求更長的保留期時，改常數或改為封存。
