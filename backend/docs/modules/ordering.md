# ordering 模組行為規格（步驟 4 定稿）

本文是單體 `ordering` 模組行為的唯一來源（步驟 3a–4 已定稿骨架、多店一次結帳、付款與付款前取消群組生命週期、§1–§4、§6.4 `ordering.job_discarded`、§8.1 結帳、§8.2 3a／4 方法、§11 結帳原因；售後與後續步驟條文將於對應步驟完成定稿）。設計決定見 ADR `docs/adr/2026-12-16-ordering-b8-checkout-lifecycle-decisions.md`（D1–D14）、`docs/adr/2026-12-16-invoice-retirement-and-aftersales-in-ordering.md`、`docs/adr/2026-12-21-ordering-item-images-read-live-catalog.md`（D35）、`docs/adr/2026-12-21-ordering-multi-store-checkout-coupon-payment.md`（D37）與計畫決策紀錄（D36）。舊系統盤點見 `backend/docs/plans/2026-12-16-b8-ordering/inventory/`（快照 commit 698fc36f3）；對照關係由同目錄 `check_inventory.py` 檢查。

標記說明：「未決（D12）」是留給 Will 的一題，仍待決定；D8 已定案（§9.1）。盤點時發現 SSOT 沒寫的九個取捨（N1–N9）已由 Will 於 2026-12-16 定案，內容併入各節，定案紀錄見 §10。

## 子領域規格索引

本模組規格按子領域拆分為多份檔案，各節保留原本 `§N` 編號，改動時直接讀對應的子檔案：

| 子領域檔案 | 涵蓋主題 | 章節 |
|---|---|---|
| `backend/docs/modules/ordering/model.md` | 範圍與公開介面、資料與識別、訂單狀態機 | §1、§2、§3 |
| `backend/docs/modules/ordering/checkout-fulfillment.md` | 結帳、完成與撥款 | §4、§5 |
| `backend/docs/modules/ordering/aftersales.md` | 售後（取消、退貨、退款、未收到）、事件與訂閱 | §6、§7 |
| `backend/docs/modules/ordering/contract.md` | 對外契約、D8 與未決題、已定案的取捨 | §8、§9、§10 |
| `backend/docs/modules/ordering/errors-limits.md` | 錯誤原因、已知限制 | §11、§12 |
| `backend/docs/modules/ordering/internals.md` | 模組內部不變量與守門測試 | §13 |
