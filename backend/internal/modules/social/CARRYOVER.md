# social 模組的沿用盤點

<!-- 決策紀錄：不放進 AGENTS.md，因為 AGENTS.md 每次在這個目錄工作都會載入。模組現行的規則寫在 AGENTS.md。 -->

來源：social-service（`backend/services/social-service`，簡稱 `SI`），盤點 `git show 6647cbfdc:./backend/docs/plans/2026-10-18-a7-social/domain-inventory.md`（簡稱 M 編號），設計 `step-1a-design.md`。M1–M27 中屬於 social 的項目逐項寫在「M1–M27 逐項」，pg_trgm spike 與效能量測的結果在「pg_trgm spike 與效能量測」，特性測試在 `internal/httpapi/social/characterization`。

## 檔案索引

本模組沿用盤點依主題分檔存放於 `carryover/`，改動或移除沿用機制前先讀對應檔案：

| 檔案 | 涵蓋章節 |
|---|---|
| [沿用盤點與 M1–M27](./carryover/core-and-m1-m27.md) | 沿用盤點；M1–M27 逐項（盤點 `domain-inventory.md` §2） |
| [舊規則、傳輸層與差異](./carryover/rules-transport-and-diffs.md) | 舊規則；pg_trgm spike 與效能量測；傳輸層的沿用盤點；與 social-service 的差異；帶可見性規則的讀取改用 go-jet（A7-1a，Will 2026-10-23）；公司時期未完成項 |
