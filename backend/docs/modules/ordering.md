# ordering 模組行為規格

本文是單體 `ordering` 模組行為的唯一來源。設計決定見 ADR `docs/adr/2026-12-16-ordering-b8-checkout-lifecycle-decisions.md`（D1–D14）、`docs/adr/2026-12-16-invoice-retirement-and-aftersales-in-ordering.md`、`docs/adr/2026-12-21-ordering-item-images-read-live-catalog.md`（D35）與 `docs/adr/2026-12-21-ordering-multi-store-checkout-coupon-payment.md`（D37）。從舊服務沿用或改掉的機制見 `backend/internal/modules/ordering/CARRYOVER.md`。

文中的 D-n 是舊 `order-service` 的缺陷編號，原始盤點取回：`git show 92354b7f5:./backend/docs/plans/2026-12-16-b8-ordering/inventory/defects.md`。N1–N10 見 §10。

## 子領域規格索引

本模組規格按子領域拆分為多份檔案，各節保留原本 `§N` 編號，改動時直接讀對應的子檔案：

| 子領域檔案 | 涵蓋主題 | 章節 |
|---|---|---|
| `backend/docs/modules/ordering/model.md` | 範圍與公開介面、資料與識別、訂單狀態機 | §1、§2、§3 |
| `backend/docs/modules/ordering/checkout-fulfillment.md` | 結帳、完成與撥款 | §4、§5 |
| `backend/docs/modules/ordering/aftersales.md` | 售後（取消、退貨、退款、未收到）、事件與訂閱 | §6、§7 |
| `backend/docs/modules/ordering/contract.md` | 對外契約、詢價成交訂單、已定案的取捨 | §8、§9、§10 |
| `backend/docs/modules/ordering/errors-limits.md` | 錯誤原因、已知限制 | §11、§12 |
| `backend/docs/modules/ordering/internals.md` | 模組內部不變量與守門測試 | §13 |
