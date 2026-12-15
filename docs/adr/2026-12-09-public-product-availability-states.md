# 公開商品的供貨狀態：有貨、暫時缺貨、已停售三值，由伺服器決定

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-09） |
| 領域 | catalog |
| 日期 | 2026-12-09 |
| 影響範圍 | `api/hawkr/catalog/v1alpha1/catalog.proto`（`ProductAvailability`）、`api/hawkr/buyer/v1alpha1/buyer.proto`（收藏卡片、`SubscribeRestock`）、`backend/internal/httpapi/catalog`、`backend/internal/modules/buyer`、`backend/internal/platform/uitext/catalog`、website 商品頁、卡片與 JSON-LD |
| 相關 | 原 B4 計畫（已刪除，歷史見 `git show 73f1ed967:./backend/docs/plans/2026-11-24-b4-catalog.md`） D70、B4-6b1c4；D24 Q10（下架商品頁保留）、Q14（公開訊息不帶賣家狀態） |

## 脈絡

公開契約的 `ProductAvailability` 只有可買與不可買。公開讀得到卻不可買的情況只有兩種：賣家下架（ARCHIVED）與上架中但庫存 0。兩者合成同一個值，契約又要求 client 不由庫存推導，website 只好由庫存推「已售完」：下架又庫存 0 的商品頁顯示「已售完」並提供到貨通知，`SubscribeRestock` 也接受下架商品。合併不是有意的決定：Q14 決定的是不帶賣家狀態 enum，不是不區分原因。

業界基線：

- schema.org `ItemAvailability` 以同一個 enum 區分 `InStock`、`OutOfStock`（暫時缺貨）、`Discontinued`（不再供應）（https://schema.org/ItemAvailability）。
- Google Merchant Center：不再販售的商品不標 out of stock（https://support.google.com/merchants/answer/6337960）。
- Baymard：先區分暫時缺貨與永久停售；停售清楚標示並主打替代商品；到貨通知不是缺貨的主要處理（https://baymard.com/blog/handling-out-of-stock-products）。

## 考慮過的方案

| 方案 | 代價 | 判定 |
|---|---|---|
| **A 三值 enum：`IN_STOCK`、`OUT_OF_STOCK`、`DISCONTINUED`，伺服器依商品狀態與庫存決定** | 只關心能不能買的 client 比對 `IN_STOCK` 一個值 | ✓ |
| B 保留可買與不可買，另加原因欄位 | 可表示「可買但原因是停售」這類不合法組合，要靠規則擋；與 schema.org 不是一對一 | ✗ |
| C 契約不改，文案改成「暫不可購買」 | 下架商品仍可訂閱到貨通知；售完失去提示；與基線相反 | ✗ |
| D 下架商品回 not_found | 推翻 Q10，收藏與分享連結失效 | ✗ |

## 決策

- `ProductAvailability` 改成 `IN_STOCK`、`OUT_OF_STOCK`、`DISCONTINUED`。`Product`、`ProductSummary`、`Sku` 都用它；下架商品與其每個 SKU 都是 `DISCONTINUED`，否則 SKU 依庫存，商品至少一個 SKU 有貨即 `IN_STOCK`。收藏卡片的可買布林改用同一個 enum。
- 下架商品不收新的到貨通知訂閱（`failed_precondition`，新的錯誤原因）；已有的訂閱保留，下架可還原，重新上架且有貨時照補貨偵測通知。
- client 不由庫存推導供貨狀態；顯示文字走共用文案目錄。停售頁顯示「此商品已停售」並帶類似商品，JSON-LD 輸出 `Discontinued`。
- 以後若要預購或延後出貨，加值對應 schema.org `PreOrder`、`BackOrder`。
