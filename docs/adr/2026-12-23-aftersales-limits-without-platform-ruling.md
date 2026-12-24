# 售後規則改版：平台不裁決時，用上限、期限與禁止拒絕避免買賣雙方卡死

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-23）；取代 `2026-12-16-ordering-aftersales-mainline-rules.md` 的 N1 不設次數、N8、N9 期限，`2026-12-16-ordering-b8-checkout-lifecycle-decisions.md` 的 D6「未收到」拒絕後的期限、D13 出貨後賣家不能退款，以及 `2026-12-21-ordering-lifecycle-notifications-and-completion-deadline.md` Q5 的完成期限 |
| 領域 | fulfillment |
| 日期 | 2026-12-23 |
| 影響範圍 | `backend/internal/modules/ordering`、`api/hawkr/ordering`、`api/hawkr/admin/ordering`、website 訂單與售後頁、admin 訂單詳情 |

## 脈絡

動工前把取消與售後規則逐條對照 eBay、Etsy、Shopee、Shopify，找到幾個會讓一方白白損失的洞：賣家收回退貨後可以退 0 元；瑕疵品也能一直被拒到撥款；「未收到」被拒後完成期限可能提前；確認收貨後未收到單仍會自動全額退款；退貨沒有收件地址；寄回 7 天就自動退款，跨國包裹還沒到。

約束：
- 平台是全球服務，不以單一國家的法規或物流天數為前提。
- 目前沒有客服人力做逐案裁決。
- 平台不串物流商，沒有送達事件，追蹤號不驗證。
- 平台代收款，信用卡爭議款先從平台帳戶扣（<https://docs.stripe.com/connect/disputes>）。
- 系統未上線，規則與契約可以直接改。

業界基準：eBay、Etsy、Shopee 都由平台裁決爭議（<https://www.ebay.com/help/policies/ebay-money-back-guarantee-policy/ebay-money-back-guarantee-policy?id=4210>、<https://help.etsy.com/hc/en-us/articles/5745586898199-How-to-Open-a-Case>、<https://help.shopee.sg/portal/4/article/77152-Refunds-and-Return-Policy>）；「未收到」都要等預計送達日；商品不符時由賣家負擔運費。eBay 讓合格賣家對使用過或損壞的退貨最多扣 50%（<https://www.ebay.com/sellercenter/selling/start-selling-on-ebay/seller-protections>）。

## 選項

- **維持原規則**：不用改；上述的洞全部留著。
- **加平台裁決**：與業界相同；需要後台流程與客服人力，現在沒有。
- **不裁決，但限制單方權力**：用扣款上限、禁止拒絕、期限出口消除卡死；剩下的糾紛只能走發卡銀行，由平台先承擔。

## 決策

1. **扣款上限**：賣家收到退貨後最多扣可退金額的 50%，扣款必填原因並附至少一張照片。
2. **不能拒絕的原因**：`DEFECTIVE`、`WRONG_ITEM`、`NOT_AS_DESCRIBED` 只能同意退貨或免寄回直接退款；`CHANGE_OF_MIND`、`OTHER` 可以拒絕。
3. **未收到**：出貨日加最長配送天數過後、且買家未確認收貨才能回報；拒絕後完成期限取 `max(原期限, 拒絕＋7 天)`；確認收貨時自動撤回未結案的回報。
4. **寄回期限**：賣家確認期限是寄回日加該訂單最長配送天數再加 7 天；賣家可按一次「還沒收到」延長 14 天；到期仍視為收到並全額退款。
5. **退貨地址與運費**：同意時把退貨地址存成快照；第 2 點的三類原因由賣家付運費，其他原因由賣家在同意時選誰付。平台不代收付運費。
6. **買家取消**：一般訂單出貨前可直接取消；詢價訂單付款後買家不能取消，由賣家取消。
7. **賣家主動退款**：出貨後、完成前，賣家可全額或部分退款，不需寄回，必填原因。
8. **完成期限**：未確認收貨時是 `max(出貨＋最長配送天數＋14 天, 出貨＋21 天)`；確認收貨後 7 天。
9. **不做平台裁決**，等有客服人力再加。
10. 每筆訂單最多申請退貨 2 次、回報「未收到」2 次，分開計算，撤回的也算。

## 理由

沒有裁決者時，任何一方都不能單獨決定讓對方損失全部。扣款上限與禁止拒絕把最大損失從全部降到一半，期限出口保證款項一定會流動。取捨：買家寄回壞掉的東西時賣家仍要退一半；買家可能亂選原因；假追蹤號仍會在期限後退款；賣家最多晚 7 天收到款。

第 6 點只限制詢價訂單，因為訂製品的投入在付款後就開始，一般商品沒有這個問題。

## 預期結果

- 沒有任何流程能讓賣家同時留下貨與全部的款。
- 確認收貨後不會再因同一筆未收到回報自動退款。
- 每個未結案的狀態都有期限，且期限到了一定有結果。

## 後續

- 實作在計畫 `git show 92354b7f5:./backend/docs/plans/2026-12-16-b8-ordering.md` 步驟 10、11；畫面與文案在 `git show 92354b7f5:./backend/docs/plans/2026-12-16-b8-ordering/cancellation-aftersales-screens.md`。

## 撤銷條件

- 有客服人力，或信用卡爭議損失超過平台能承擔的金額：加平台裁決，重新評估第 1、2 點。
- 串接物流商有送達事件：第 3、4、8 點改以送達日計算。

## 相關

- `docs/adr/2026-12-16-ordering-aftersales-mainline-rules.md`
- `docs/adr/2026-12-21-ordering-lifecycle-notifications-and-completion-deadline.md`
