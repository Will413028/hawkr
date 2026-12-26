# 運送設定成為獨立模組 `shipping`，不再放在 `seller`

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，架構審查修正計畫步驟 9d）；取代 `docs/adr/2026-11-15-fulfillment-seller-managed-shipping.md` 2026-11-24 修訂的「運費設定放在 seller 模組」 |
| 領域 | fulfillment |
| 日期 | 2026-12-26 |
| 影響範圍 | `seller`、`catalog`、`cart`、`ordering` 模組，新模組 `shipping`，`backend/internal/platform/shipzone` |

## 脈絡

2026-11-24 決定把運費設定放在 `seller` 時，它是每店一列的固定運費。之後 `docs/adr/2026-12-20-shipping-profiles-seller-zones-money-consolidated.md` 把它改成設定檔、區域、成員、選項、費率五張表與一套報價規則，讀它的是 `catalog`、`cart`、`ordering`，和開店、身分認證、處分無關，只以店家外鍵相連。

約束：
- 內部：模組依賴要單向（`backend/internal/arch/modules.go`）；一張表只有一個擁有者。
- 內部：每個開張的店家一定要有一個運送選項：設定檔的每筆費率都要指到一個選項，沒有選項就編輯不了設定檔。報價另外需要店家建立設定檔；新店在建立之前，報價回「運費未設定」。
- 外部：系統未上線，schema 與模組分界可以直接換。

## 考慮過的方案

| 方案 | 代價 | 判定 |
|---|---|---|
| 基準：運送設定自成一個模組，商品以參照綁定，報價由它提供（Shopify 的 [`DeliveryProfile`](https://shopify.dev/docs/api/admin-graphql/latest/objects/DeliveryProfile) 是獨立於店家的物件，商品關聯到它） | 多一個模組與一次搬表；開店要跨模組建立預設選項 | 採用 |
| 留在 `seller` | 不必搬；但 `seller` 繼續同時管店家身分與商品報價，改運費規則會牽動最多人依賴的模組 | 否決 |
| 併進 `ordering` | 少一個模組；但 `catalog` 與 `cart` 要在下單之前讀它，會形成往上的依賴 | 否決 |

## 決策

- **D1** 模組 `shipping` 擁有五張表、賣家的運送設定寫入與讀取，以及運費報價。它依賴 `seller`；`catalog`、`cart`、`ordering` 依賴它。鎖順序在 `seller` 之後、`catalog` 之前。`internal/platform/shipzone` 只有它在用，併入模組。
- **D2** 開店的預設選項由 `shipping` 訂閱 `StoreOpened`，在開店的同一個交易建立；`seller` 以必須有具名訂閱者的方式發布，漏接時開店失敗。
- **D3** 寫入前的店家狀態檢查不上鎖。設定檔與選項的六支寫入先取同一把依店家的交易層級 advisory lock，由它守住每店上限、唯一預設、至少一個選項、每個區域都有費率。
- **D4** `catalog` 存商品時不再鎖運送設定的列。報價遇到已不存在的設定檔時改用店家的預設。
- **D5** 報價用一句 SQL 讀完店家預設、設定檔、區域、成員、選項與費率。交易是 READ COMMITTED，分句讀會混到賣家同時存檔前後的兩個版本；一句查詢只看到一個已提交的版本，不必和寫入互斥，也就不必公開鎖方法。一次結帳只報價一次，檢查、金額與訂單快照都用那個結果。
- **D6** 計價規則、快照進訂單的內容、錯誤原因與對外契約都不變；`docs/adr/2026-12-20-shipping-profiles-seller-zones-money-consolidated.md` 只有「歸 `seller`」的歸屬改變。

## 後果

- 剛被停權的店家，並行中的一次運費修改可能成功；停權的店家不能成交，後果只有設定值。
- 存商品與刪設定檔並行時，商品可能留著已刪除設定檔的引用。刪除時 `catalog` 在同一個交易放開已提交的引用；漏掉的在報價時用店家預設（D4），賣家下次存檔、送來的仍是原值時存成未指定，所以不會卡住存檔。
- 開店多一個必要的訂閱者：`shipping` 建立預設選項失敗會讓開店失敗，換來不會出現建不了設定檔的店家。
- 賣家在結帳報價之後、訂單提交之前改運費時，訂單用報價當下那一版。

## 重新評估的條件

- 接上物流商即時運費，或一個設定檔要由多個店家共用。
