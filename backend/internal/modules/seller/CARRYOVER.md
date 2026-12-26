# seller 模組的沿用盤點

從 seller-service 沿用的每個機制重新判斷的結論（遷移計畫「模組完成的定義」），以及與 seller-service 的差異。模組現行的職責、資料與不變量在同目錄的 `AGENTS.md`，行為規格在 `backend/docs/modules/seller.md`。

## 檔案索引

本模組沿用盤點依主題分檔存放於 `carryover/`，改動或移除沿用機制前先讀對應檔案：

| 檔案 | 涵蓋章節 |
|---|---|
| [沿用盤點（1/5）](./carryover/core-1.md) | 沿用盤點 |
| [沿用盤點（2/5）](./carryover/core-2.md) | 沿用盤點 |
| [沿用盤點（3/5）](./carryover/core-3.md) | 沿用盤點 |
| [沿用盤點（4/5）](./carryover/core-4.md) | 沿用盤點 |
| [沿用盤點（5/5）](./carryover/core-5.md) | 沿用盤點 |
| [曝光規則與 7c 結論](./carryover/exposure-and-7c.md) | A′(i)：曝光規則搬進 seller 的 SQL（2026-10-19）；7c 審查後的結論 |
| [傳輸層的沿用盤點（1/3）](./carryover/transport-1.md) | 傳輸層的沿用盤點 |
| [傳輸層的沿用盤點（2/3）](./carryover/transport-2.md) | 傳輸層的沿用盤點 |
| [傳輸層的沿用盤點（3/3）](./carryover/transport-3.md) | 傳輸層的沿用盤點 |
| [實作決定與差異](./carryover/decisions-and-diffs.md) | 10e 第 5a 刀：賣家端收款開通狀態由伺服器推導（2026-10-21）；10e 第 5b 刀：admin 對店家動作的可用性與原因（2026-10-21）；10e 目錄 enum 文字守門（第 2、3 刀，2026-10-22）；改成一般電商：食品業者登錄與 FDA 轉報（2026-10-28）；A7-1c：內容下架措施的特例（2026-10-29）；8b：平台不收身分與銀行資料（收款開通 ADR D22、D37、D38）（2026-11-12）；10f-1：賣家端的詢問與檢舉清單（2026-11-22）；Will 的決定（2026-10-01）與能力表的對照；與 seller-service 的差異；特性測試；架構審查步驟 11-2 |
