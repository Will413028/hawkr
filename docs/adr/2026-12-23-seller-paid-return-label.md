# 賣家負擔退貨運費時必須附退貨單，沒回覆就免寄回退款

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-23）；取代 `2026-12-23-aftersales-limits-without-platform-ruling.md` 第 5 點的「平台不代收付運費」作法，以及三類賣家責任原因逾期未回覆時「視為同意退貨」 |
| 領域 | fulfillment |
| 日期 | 2026-12-23 |
| 影響範圍 | `api/hawkr/ordering`、`api/hawkr/admin/ordering`、`backend/internal/modules/ordering`、website 買家退貨進度頁與賣家同意退貨視窗、admin 訂單詳情 |

## 脈絡

現行規則寫「瑕疵、寄錯、與描述不符由賣家付退貨運費」，但系統沒有付款方式：買家自己寄回、自己先付錢，退款又以訂單的可退金額為上限，運費拿不回來。規則說賣家負擔，實際是買家負擔。

約束：
- external：退款不能超過原付款金額（<https://docs.stripe.com/refunds>），所以不能用「多退一點」補運費。
- external：平台沒有串接物流商，不能代產退貨單。
- external：目前沒有客服人力逐案裁決（沿用 `2026-12-23-aftersales-limits-without-platform-ruling.md`）。
- 系統未上線，契約與規則可以直接改。

## 選項

- **業界基準：賣家提供預付退貨單**。Shopify 讓賣家上傳退貨單或附連結，並記物流公司與追蹤號（<https://help.shopify.com/manual/orders/refunds-returns/creating-returns>）；eBay 由平台產生，或由賣家上傳（<https://www.ebay.com/help/selling/managing-returns-refunds/return-shipping-sellers?id=4703>），與描述不符時由賣家負責運費（<https://www.ebay.com/help/policies/ebay-money-back-guarantee-policy/ebay-money-back-guarantee-policy?id=4210>）。代價：賣家要自己向物流商買退貨單。
- **買家先墊、平台再補**：買家不必等退貨單。代價：要另做付款管道、收據審核與向賣家追討，而且需要人工判斷。
- **維持原規則，只在文案說明**：不用改程式。代價：承諾做不到，瑕疵品的買家還要倒貼運費。
- **退貨單選填**：賣家較方便。代價：沒附時問題原封不動，等於維持原規則。

## 決策

1. 運費由賣家負擔時，同意退貨必須附退貨單檔案（圖片或 PDF）、物流公司與追蹤號碼；不想附的賣家選「免寄回直接退款」。運費由買家負擔時不收退貨單。
2. 有退貨單時，寄回的物流公司與追蹤號取自退貨單，買家只需確認已寄出。
3. `DEFECTIVE`、`WRONG_ITEM`、`NOT_AS_DESCRIBED` 逾期未回覆：免寄回，全額退款。
4. `CHANGE_OF_MIND`、`OTHER` 逾期未回覆：視為同意，運費由買家負擔，地址用店家地址；店家缺地址時維持免寄回全額退款。
5. 退貨單含地址個資，存成私有資產，只有該訂單的買家與賣家看得到，後台要選理由揭露；清除訂單個資時一併刪除。

## 理由

退款有原付款金額的上限，平台又不付運費，能讓賣家真的負擔運費的只剩賣家先買好退貨單。賣家沒回覆時沒有退貨單可用，要買家墊錢寄回違反第 1 點，所以只能免寄回。

取捨：買家可能謊稱瑕疵，賣家三天沒看就損失商品與貨款；以每單退貨次數上限、三天期限與申請時的通知降低風險，接受剩下的。賣家多一個取得退貨單的步驟，換來買家不用墊款。

## 預期結果

- 運費標示為賣家負擔的退貨，買家一定拿得到退貨單，或不必寄回。
- 沒有任何一種逾期結果要求買家替賣家墊運費。

## 後續

- 實作在計畫 `git show 92354b7f5:./backend/docs/plans/2026-12-16-b8-ordering.md` 步驟 11-4。

## 撤銷條件

- 串接物流商、能由平台自動產生退貨單並向賣家收費：第 1 點改由平台產生，第 3 點改回視為同意退貨。
- 有客服人力裁決謊稱瑕疵：重新評估第 3 點。

## 相關

- `docs/adr/2026-12-23-aftersales-limits-without-platform-ruling.md`
- `docs/adr/2026-12-22-order-recipient-pii-reveal-reason-masking-retention.md`
