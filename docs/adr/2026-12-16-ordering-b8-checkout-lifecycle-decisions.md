# ordering 模組 B8 的決定：先建單再付款、鑑賞期滿才完成與撥款、售後由子實體推導、刪除補償券

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-16）；D6 的「未收到」拒絕後期限與 D13 出貨後不能退款 superseded by `2026-12-23-aftersales-limits-without-platform-ruling.md` |
| 領域 | fulfillment |
| 日期 | 2026-12-16 |
| 影響範圍 | 未來的 `backend/internal/modules/ordering`；`backend/internal/modules/{payment,coupon,catalog}` 的呼叫；admin 訂單頁；`api/` 的 ordering 契約 |
| 相關 | `docs/adr/2026-12-16-invoice-retirement-and-aftersales-in-ordering.md`；`docs/adr/2026-11-23-payment-module-charges-refunds-transfers.md`；`docs/adr/2026-11-15-fulfillment-seller-managed-shipping.md`；修訂 `docs/adr/2026-12-05-coupon-b7-execution-decisions.md` D4、D15；計畫 `git show 92354b7f5:./backend/docs/plans/2026-12-16-b8-ordering.md` |
| 簡報 | `git show 92354b7f5:./backend/docs/plans/2026-12-16-b8-ordering/decision-brief.md`；本檔已收錄基準、選項與理由 |

## 脈絡

Java order-service 與 aftersales-service 從零改寫成 ordering 模組（被取代的程式在 B8 步驟 9 全部刪除，在它們上面的修補 100% 會丟）。

約束：
- external：消保法第 19 條，通訊交易的消費者收受商品後 7 日內可無理由解除契約，約定排除無效；《通訊交易解除權合理例外情事適用準則》第 2 條列七類經告知可排除的商品（<https://law.moj.gov.tw/LawClass/LawSingle.aspx?pcode=J0170001&flno=19>、<https://law.moj.gov.tw/LawClass/LawAll.aspx?pcode=J0170012>）。Stripe 不收 0 元的一次性付款。
- inherited，仍成立：出貨是賣家自寄，沒有送達事件（ADR 2026-11-15 D1）；不做平台介入裁決（主計畫 B9，Will 2026-11-23）；收款是 separate charges and transfers，轉帳由訂單完成觸發（ADR 2026-11-23）。
- inherited，不再成立：Java 的 4 碼狀態與 `DELIVERED`、`DELIVERY_FAILED_NO_REFUND`（物流已退場）；售後狀態以 11 種事件暫停倒數（售後已併入 ordering）；訂單上的政策常數欄（恆為單值，發票已退場）；`OrderNoGenerator` 取模訂單號（約 3.7 萬筆過半機率撞號）。

業界基準：marketplace 在送出結帳時建立待付款訂單並保留庫存（Shopify 的 checkout 完成成為 order、Medusa 由 cart 轉 order，皆見簡報）；訂單主狀態少，付款、出貨、退貨拆成子實體或獨立欄位（Shopify 的 financial／fulfillment status）；撥款給賣家前保留買家申請退貨的期間。

## 考慮過的方案

| 題目 | 方案 | 代價 | 判定 |
|---|---|---|---|
| D1 建單時機 | **A 送出結帳即建待付款訂單、扣庫存、鎖券，再以 Stripe deferred intent 付款，逾時取消歸還** | 未付款前佔住庫存 | ✓ |
| | B 付款成功才建單 | Stripe 即時扣款下可能超賣，「付了錢扣不到庫存」的自動退款成為常態路徑 | ✗ |
| D2 訂單號 | **A 獨立 `UNIQUE` 隨機碼，衝突重試** | 不可排序 | ✓ |
| | B 序號格式化 | 可推估訂單量 | ✗ |
| D3 狀態機 | **A `pending_payment → paid → shipped → completed`＋`cancelled`；退貨、取消、「未收到」是子實體；「進行中售後」由未結案子實體推導，自動完成與開單都先鎖訂單列** | 每次判斷多一次 EXISTS | ✓ |
| | B 售後狀態放進主狀態或另存旗標 | 狀態數倍增；旗標與子表可能不一致 | ✗ |
| D5 完成與撥款 | **C 確認收貨後 7 天完成（未確認時出貨後 14 天），完成時撥款；進行中售後擋住完成；確認收貨只是事實欄位** | 賣家每張單多等 7 天拿錢；比只看確認收貨就完成的平台保守 | ✓ |
| | A 確認收貨即完成並撥款 | 法定 7 天多落在撥款後，要反轉轉帳拿回錢，賣家餘額不足時沒有流程 | ✗ |
| | B 完成後另設退貨期，撥款延到期滿 | 覆蓋與 C 相同，多一個時間點與排程 | ✗ |
| D13／D14 賣家取消與補償券 | **只能取消未出貨訂單，必填原因，全額退款，不發補償券；刪除 `IssueCompensation`、`SourceAftersalesCase` 與券、活動上的 `source_type`／`source_id` 與 UNIQUE** | 之後要補償時重新設計出資方 | ✓ |
| | 保留補償券功能不用 | 步驟 9 後沒有呼叫者，死程式要一直維護 | ✗ |
| | 賣家取消自動發券 | 要先決定平台或賣家出資；找不到可驗證的業界預設 | ✗ |

## 決定

- **D1** 如上 A。**D2** 如上 A。**D3** 如上 A，`completed` 意思是「鑑賞期結束、可以撥款」。
- **D4** 銷量在完成時累計，取消與全額退款不計（catalog `RecordSales` 只能加）。
- **D5** 如上 C。完成期限以「事件時間＋期限」寫進列，job 只比對時間，測試注入 clock。
- **D6** 未出貨取消：賣家處理天數（工作日，`internal/platform/bizcalendar`）屆滿；確認收貨後 7 天、未確認時出貨後 14 天完成；賣家 3 天未回應退貨視為同意；買家同意後 7 天未寄回視為撤回，售後單結案時完成期限 = max(原期限, 結案 + 3 天)；「未收到」賣家 3 天未回應視為同意並退款，拒絕時完成倒數從拒絕起算 7 天。
- **D7** 刪除 `commerce`、`collection`、`invoice_model`、`policy_version`。
- **D9** 特性測試只寫 Connect driver；完成定義的 REST driver 以「Java 結帳在本機已壞且將刪除，修它 100% 丟棄」為退場理由。
- **D10** 0 元訂單在結帳 transaction 內直接成立為 paid，不建 payment 記錄。
- **D11** 刪 admin `orders/abnormal` 與 `retry_grant`；撥款重試歸 payment 的 job，異常看 payment 的失敗列表。
- **D13／D14** 如上。B7 ADR 的 D4（補償券冪等）與 Followup「B9 補償呼叫 `IssueCompensation`」由本決定取代，D15 的「限店的平台發行只有系統補償」不再成立。

## 理由

- D1：Stripe 是即時扣款，B 的超賣退款會是常態；A 的庫存佔用由付款期限回收，與結帳單一 transaction 的既有不變量一致只是附帶結果。
- D5：差別是量化的覆蓋率與撥款天數，不是合規與否；解除權是買家對賣家的權利，不因平台撥款消失。C 讓法定期間大多落在錢還在平台時，換賣家多等 7 天；A 把爭議推到撥款後，而 hawkr 沒有賣家負餘額的處理。兩案資料模型相同，之後只改期限即可互換。
- D3：旗標是第二份事實，與子表不同步時會讓自動完成誤觸發撥款；鎖訂單列已足以序列化。
- D13／D14：沒有呼叫者的功能是技術債；補償的必要條件（平台出錢換留存）目前沒有人提出。

## 預期結果

- ordering 的 schema 沒有政策常數欄、履約模式欄、售後旗標欄；完成期限欄由三種事件寫入。
- integration 覆蓋各期限邊界（前一刻不動、後一刻動）、確認收貨後 7 天內仍可申請退貨、完成後不可申請、撥款只觸發一次。
- 步驟 9 後 `rg -n 'IssueCompensation|SourceAftersalesCase' backend` 為零。

## 撤銷條件

- 接上物流商、拿得到送達時間：「出貨後 14 天」改為「送達後 7 天」。
- 商品加入準則第 2 條的例外類別（賣家事先告知）：該類訂單改為確認收貨即完成。
- 量到撥款等待是賣家流失主因：改 D5 A，並先建反轉轉帳失敗的墊付與催收流程。
- Will 決定作品集不以消保法為準：改 D5 A。

## Followup

- 完成後才發生的退款（晚確認、運送超過 7 天、chargeback）走 `CreatePaymentRefund`＋`ReversePaymentTransfer`；賣家餘額不足時沒有處理流程，記在計畫「延後」。

## 修訂（2026-12-21）

D5、D6 的「未確認收貨時出貨後 14 天完成」改為 max(出貨＋`transit_days_max`＋7 天, 出貨＋14 天)，以符合消保法第 19 條自收受起算的 7 天。原決策段保留歷史。新決策見 `docs/adr/2026-12-21-ordering-lifecycle-notifications-and-completion-deadline.md`（D38）。
