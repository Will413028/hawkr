# notification 模組的沿用盤點

<!-- 決策紀錄：不放進 AGENTS.md，因為 AGENTS.md 每次在這個目錄工作都會載入。模組現行的規則寫在 AGENTS.md。 -->

來源：A8 計畫附件 inventory（已刪除，取回：`git show fc5131393:./backend/docs/plans/2026-11-23-a8-notification/inventory.md`） §2–§6 每一列（機制欄開頭的 `§n#k` 是盤點的節與列號；§5.4 的 94 列模板，尚未搬進單體的發送端 72 列合成一列、其餘逐列），決定欄取自盤點的「去向」欄；A8 計畫 D0–D16（對照見 `docs/adr/2026-11-23-notification-a8-execution-decisions.md`）。本檔對應 A8-1a（骨架、schema、註冊表）；決定欄寫明步驟的項目在該步驟才實作。

## 檔案索引

本模組沿用盤點依主題分檔存放於 `carryover/`，改動或移除沿用機制前先讀對應檔案：

| 檔案 | 涵蓋章節 |
|---|---|
| [沿用盤點](./carryover/core.md) | 沿用盤點 |
| [傳輸層、管線與差異](./carryover/transport-and-diffs.md) | 傳輸層的沿用盤點；意圖管線（A8-1b）；渠道 job 與 token（A8-3a）；治理與交易側型別（A8-3c）；A8-8 設計審查的處置；公司時期未完成項；與 舊服務的差異 |
