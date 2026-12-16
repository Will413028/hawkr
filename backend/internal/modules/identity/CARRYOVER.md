# identity 模組的沿用盤點

從 account-service 沿用的每個機制重新判斷的結論（遷移計畫「模組完成的定義」），以及與 account-service 的差異。模組現行的職責、資料與不變量在同目錄的 `AGENTS.md`，行為規格在 `backend/docs/modules/identity.md`。

## 檔案索引

本模組沿用盤點依主題分檔存放於 `carryover/`，改動或移除沿用機制前先讀對應檔案：

| 檔案 | 涵蓋章節 |
|---|---|
| [沿用盤點](./carryover/core.md) | 沿用盤點 |
| [自建登入、傳輸層與差異](./carryover/auth-transport-and-diffs.md) | 自建登入的沿用盤點（ADR `2026-10-30-identity-self-hosted-federated-login.md`）；傳輸層的沿用盤點；與 account-service 的差異；特性測試 |
