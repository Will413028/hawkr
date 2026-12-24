# 賣家報價不填稅，稅由平台在結帳時計算；未被接受的報價隨時可以撤回

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-23）；補充 `2026-12-23-rfq-general-goods-and-accept-through-checkout.md` 的賣家報價 |
| 領域 | ai-agent |
| 日期 | 2026-12-23 |
| 影響範圍 | `api/hawkr/procurement`、`backend/internal/modules/procurement`、`backend/internal/modules/ordering`、website 的比價、報價結帳與賣家詢價頁 |

## 脈絡

website 要補賣家報價畫面。既有契約讓賣家分開填稅額與「含稅／未稅」，但伺服器一律要求總額 = 貨款 + 運費 + 稅，「未稅」的總額其實也含稅，買家比價頁卻顯示「總額未含稅」。撤回受回覆期限限制，而買家在報價有效期內仍可接受，賣家因此收不回自己的報價。另有一套沒有畫面使用的報價草稿 API。

約束：
- 平台是全球的（ADR `docs/adr/2026-12-16-international-postal-address-model.md`、`docs/adr/2026-12-20-shipping-profiles-seller-zones-money-consolidated.md`），做法不能以單一國家的稅法為準。
- 賣家報價時只看得到收件地區，看不到完整地址與買家身分，無法可靠算出稅額。
- 一般商品訂單也沒有稅的欄位，平台目前沒有計算任何稅。
- 系統未上線，契約與資料表可以直接改。

## 選項

稅：
- **保留欄位，畫面固定送 0**：只動賣家畫面；契約留著意思不通的欄位。
- **賣家填未稅價與稅額**：買家看得到稅額；賣家要懂每個目的地的稅，與一般商品的標價方式不同。
- **刪欄位，賣家只填貨款與運費**：稅之後由平台在結帳時計算，一般訂單與報價訂單共用；契約、資料表、比價與結帳頁都要改，而且平台算稅完成前訂單沒有稅額。
- **現在就做平台算稅**：不必回頭改退款；會延後賣家報價、取消與退款。

撤回：
- **維持期限限制**：不改後端；賣家只能用婉拒停止買家接受，婉拒又無法復原。
- **回覆期限過後也不能接受**：兩邊對稱；買家比價的時間變短。
- **未被接受前都能撤回**：買家可能遇到報價被收回。

## 決策

1. 賣家只填貨款與運費，報價總額 = 貨款 + 運費；刪除 `tax_amount` 與 `tax_inclusion_basis`，畫面不寫含稅或未稅。
2. 稅由平台在結帳時依收件地址與賣家計算，一般訂單與報價訂單共用一套，在結帳頁與訂單各列一行。這是獨立的一步，排在 B8 的退款之後、上線之前；工具先評估 Stripe Tax。
3. 回覆期限只限制送出與修訂；有效且還沒被接受的報價都能撤回。
4. 賣家可以婉拒詢價，婉拒後不能再報價。
5. 刪除報價草稿的 API 與資料。
6. 詢價邀請除了站內通知與推播，加寄 email。

## 理由

稅取決於買家的地址與賣家的身分：Shopify 依買家地區決定價格含稅或在結帳另加，Etsy 由平台在結帳時計算並代收美國銷售稅，commercetools 的報價要有收件地址才有稅額。賣家手填的稅額既算不準，也和總額的意思衝突；取捨是平台算稅完成前，結帳金額不含另計的稅。稅會牽動結帳、訂單、退款與撥款，等退款流程定下來再一起設計，只改一次。commercetools 的報價在被接受前可由賣家撤回，買家的保障是接受當下就成立訂單；取捨是買家可能剛要接受就發現報價已撤回，畫面以伺服器回報的原因說明。

## 預期結果

- 報價、比價、結帳與訂單的總額相同；平台算稅完成後，結帳與訂單多一列稅。
- 過了回覆期限，賣家仍能撤回未被接受的報價。

## 後續

- 實作在計畫 `git show 92354b7f5:./backend/docs/plans/2026-12-16-b8-ordering.md` 步驟 8b；平台算稅列在 `backend/docs/plans/2026-09-24-go-modular-monolith.md` 的「B8 延後項」。
- 運費 ADR 的「運費以含稅金額儲存」在平台算稅那一步一起重新評估。
- 在哪些國家登記、代收與申報由稅務專業確認（上線前）。

## 撤銷條件

- 平台算稅上線後，若企業買家要在報價階段就看到稅額：改在報價內顯示平台算出的估計值，仍不由賣家填。
- 報價表單變長或賣家反映內容遺失：重新評估草稿。

## 相關

- `docs/adr/2026-12-23-rfq-general-goods-and-accept-through-checkout.md`
- `docs/adr/2026-12-16-rfq-orders-quote-source-and-request-ship-to.md`
- Shopify：https://help.shopify.com/en/manual/international/tax-inclusive
- Etsy：https://help.etsy.com/hc/articles/360000343968
- commercetools Quotes：https://docs.commercetools.com/api/projects/quotes
- Stripe Tax：https://docs.stripe.com/tax/tax-for-marketplaces
- commercetools 報價狀態：https://docs.commercetools.com/api/quotes-overview
