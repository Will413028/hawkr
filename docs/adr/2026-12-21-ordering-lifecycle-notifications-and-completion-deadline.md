# 訂單生命週期通知目錄與未確認收貨的完成期限（D38）

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-21）；Q5 的完成期限 superseded by `2026-12-23-aftersales-limits-without-platform-ruling.md` |
| 領域 | fulfillment |
| 日期 | 2026-12-21 |
| 影響範圍 | `backend/internal/modules/ordering`（狀態轉移事件、完成期限）、`backend/internal/modules/notification`（訂單型別）、`backend/internal/modules/payment`（轉帳結果事件）；規格 `backend/docs/modules/ordering.md`、`backend/docs/modules/notification.md` |
| 相關 | 修訂 `docs/adr/2026-12-16-ordering-b8-checkout-lifecycle-decisions.md` D5、D6 的未確認收貨完成期限；延伸 `docs/adr/2026-10-05-notification-module.md` 決策 8、`docs/adr/2026-12-21-ordering-multi-store-checkout-coupon-payment.md`（D37）；計畫 `git show 92354b7f5:./backend/docs/plans/2026-12-16-b8-ordering.md` 步驟 5、11；簡報 `git show 92354b7f5:./backend/docs/plans/2026-12-16-b8-ordering/step5-notification-brief.md` |

## 脈絡

B8 計畫原本只在步驟 5 裁決「出貨與完成」的通知型別。現況是 ordering 已經在同一個 tx 內發布 `OrderPlaced`、`OrderPaid`、`OrderCancelled`，但 notification 沒有任何訂單型別，步驟 3、4 的付款與取消因此沒有通知，計畫裡也沒有任何一步補上。逐步加的話，受眾、粒度、渠道、深連結、冪等鍵這些共用問題每一步都要重答一次。

同一份簡報檢查生命週期時發現：消保法第 19 條的 7 天解除權從「收受」起算。D5 規定未確認收貨時，訂單在出貨後 14 天完成，退貨只能在完成前申請；實際送達晚於出貨後第 7 天時，買家可用的期間會少於 7 天。

約束：
- external：消保法第 19 條（[J0170001 §19](https://law.moj.gov.tw/LawClass/LawSingle.aspx?pcode=J0170001&flno=19)）；賣家自行出貨，沒有承運商送達資料（`docs/adr/2026-11-15-fulfillment-seller-managed-shipping.md`）。
- inherited，仍成立：notification 的同 tx 訂閱者只寫意圖列、River 交易式入列，交易分類 ORDER／PAYOUT／AFTERSALES 的收件匣與 email 不可關、推播可關（`internal/modules/notification/internal/model/model.go`）。
- self-imposed：計畫把步驟 5 的範圍限在出貨與完成，屬計畫分段，不構成約束。

## 考慮過的方案

| 題 | 方案 | 代價 | 判定 |
|---|---|---|---|
| Q1 範圍 | **A 一次設計整個訂單生命週期的通知目錄；步驟 5 實作售後以外的部分（含回補成立、付款、取消），售後在步驟 11 照目錄實作** | 步驟 5 範圍變大 | ✓ |
| | B 步驟 5 只做出貨與完成，付款與取消另開一步；C 照計畫各步自決 | 共用問題重答、付款與取消無人承接 | ✗ |
| Q7 多店粒度 | **A 買家的成立、逾時取消、停權群組取消按結帳群組一則（ordering 發群組事件 `CheckoutPaid`）；出貨以後與賣家端一律按訂單**（[Shopify](https://help.shopify.com/en/manual/fulfillment/setup/notifications/customer-notifications) 一次結帳一封確認信） | ordering 要在同 tx 判斷整組最後一張成立 | ✓ |
| | B 一律按訂單；C 按訂單發、收件匣以 `checkout_id` 聚合 | 一個動作 N 則推播與 N 封信 | ✗ |
| Q5 完成期限 | **A 未確認收貨：完成期限 = max(出貨＋`transit_days_max`＋7 天, 出貨＋14 天)；確認收貨＝確認＋7 天；晚到由買家申報「未收到」擋住完成**（蝦皮新加坡以備貨＋預估配送推算保證期，[Shopee Guarantee Period](https://help.shopee.sg/4/article/77354-Shopee-Guarantee-Period)） | 不保證合規：賣家低報配送天數且買家沒申報未收到時，仍可能不足 7 天 | ✓（殘餘風險 Will 接受） |
| | B 買家可延長一次；C 完成後仍可在收受＋7 天內解約（撥款前保留款項或撥款後追回） | B 要多一個命令與期限欄位，且蝦皮的延長功能現況不明；C 撥款變慢或要新的追回機制，會改 payment | ✗ |
| | D 維持 D5 | 法遵風險完全沒處理 | ✗ |
| Q2、Q3、Q4、Q6 | 見決策 | — | — |

## 決策

**D38**（Will 2026-12-21，全部照簡報建議）：

1. Q1=A。通知目錄以簡報「1a 建議目錄」為準，寫進 `backend/docs/modules/notification.md` 的訂單段（每個事件：受眾、渠道、深連結、Presentation、分類）。只通知非操作方；email 只寄有金錢結果或需要對方行動的。訂單完成不發通知，賣家端由轉帳完成代替；已送達不做（沒有資料來源）。轉帳完成由 payment 的轉帳結果事件觸發。每個改變賣家訂單列表的轉移都另外發 `PublishSellerWorkspace`。
2. Q2=A：付款失敗、待付款即將逾期都不通知（結帳頁當下已告知，付款期限只有 30 分鐘）。
3. Q3a=B、Q3b=B：不做「自動完成即將到期」提醒，買家確認收貨也不通知賣家，只發 workspace 訊號。
4. Q4=A：出貨期限前 1 個工作日提醒賣家，渠道為收件匣與推播。
5. Q5=A：以上面的公式取代 D5、D6 中「未確認時出貨後 14 天」。期限照 D6 寫進訂單列。
6. Q6=A：賣家新訂單 email 不可關（交易分類）。
7. Q7=A。冪等鍵：群組通知用型別＋`checkout_id`；`QUOTE` 單沒有 `checkout_id`，改用型別＋`order_id`；按訂單的通知一律用型別＋`order_id`。

## 理由

- 只改計畫分段就能免去同一組決定重複拍板；程式成本是附加型別，不丟棄既有程式。
- 群組粒度只用在成立與整組取消：這兩種情況下整組狀態一致；出貨以後各店狀態不同，群組通知代表不了。
- Q5 的唯一 REAL 約束是缺送達資料。C 能保證合規，但要改 payment 的撥款或追回；Will 選 A，以快照的配送天數推估，並由「未收到」承接晚到。

## 預期結果

- 訂單生命週期每個轉移在規格都有明確「發／不發」的一列。
- 出貨後在推估的送達日加 7 天內不會完成，賣家撥款最晚為出貨後 max(`transit_days_max`＋7, 14) 天。

## 撤銷條件

- 接上承運商追蹤、拿得到送達時間：完成期限改為「送達＋7 天」。
- 出現「已收貨但完成時不足 7 天」的申訴或主管機關要求：改採 Q5-C。
- 新增非同步付款方式（ATM 等）或付款期限變長：重新評估 Q2。

## Followup

- 實作細節與第 2 輪審查的未修項（`CheckoutPaid` 判斷最後一張的並行條件、`transit_days_max` 下限在 ordering 是 0、seller 是 1–90、ordering bus 接線核對）：寫進計畫步驟 5 的範圍。

## 修訂（2026-12-21，D39）

步驟 5a 實作時，有兩個規格沒寫的取捨交 Will 決定：
- 承運商：proto enum 固定清單加 OTHER 自填名稱（Shopify、Etsy 都是固定清單加「其他」，屬推斷、未查證），不用自由文字。代碼統一才產生得了追蹤連結，資料也一致；退貨自寄（`ShipReturn`）共用同一份清單。
- `transit_days_max` 以工作日計，與處理天數一致：算出的期限比用日曆天晚，對 7 天解除權比較保險。
