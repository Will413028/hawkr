# 含退款的代行授權必須有賣家同意的依據

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-22）；補充 `2026-12-22-delegation-own-admin-identity-and-order-actions.md` 的 D4 與 `2026-12-23-delegated-refunds-execute-the-sellers-request.md` 的 D3，兩者仍有效 |
| 領域 | identity |
| 日期 | 2026-12-24 |
| 影響範圍 | `backend/internal/modules/delegation`、admin 的授權視窗、規格 `backend/docs/modules/delegation.md` §4 |
| 相關 | `2026-12-23-delegated-refunds-execute-the-sellers-request.md`（代行只執行店家要求的退款） |

## 脈絡

管理員可以自己替店家開通代行授權，再自己開始代行。授權依據可選「平台政策」時，沒有賣家同意也能退店家的錢。目前只有一位管理員，沒有第二人可以覆核。

## 選項

- **A：不限制依據。** 流程最簡單；代價是退款授權可以完全不經過賣家。
- **B：含 `ORDERS_REFUND` 的授權，依據只能是合約或工單。** 每次授權都指得出賣家同意的文件；代價是平台不能只憑政策代按退款。
- **C：退款授權由第二位管理員核准。** 防得最完整；目前沒有第二位管理員，做了等於沒有人能授權。

## 決策

選 B。開通、重新開通與調整共用同一個檢查，`PLATFORM_POLICY` 加 `ORDERS_REFUND` 一律拒絕。後台視窗改選平台政策時自動取消並鎖住這項能力，並說明原因。

## 理由

代行退款只執行店家的要求，授權就要指得出店家的同意。系統只核對依據的種類與編號格式，不查證文件內容，所以仍靠稽核與授權歷史追查。

## 撤銷條件

- 有第二位管理員時：加上「開通授權的人不能用它開始代行」，並重新評估 C。
