# ordering 售後主線細則：退款與轉帳經請求列非同步送出、退貨可再申請、賣家逾期視為收到

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-16）；N1 不設次數、N8、N9 的期限 superseded by `2026-12-23-aftersales-limits-without-platform-ruling.md` |
| 領域 | fulfillment |
| 日期 | 2026-12-16 |
| 影響範圍 | 未來的 `backend/internal/modules/ordering`；對 `backend/internal/modules/{payment,seller,coupon}` 的呼叫；`api/` 的 ordering 契約 |
| 相關 | 延伸 `docs/adr/2026-12-16-ordering-b8-checkout-lifecycle-decisions.md`（D1–D14）；`docs/adr/2026-11-23-payment-module-charges-refunds-transfers.md`；計畫 `git show 92354b7f5:./backend/docs/plans/2026-12-16-b8-ordering.md` 步驟 2、3、10、11；規格 `backend/docs/modules/ordering.md` |

## 脈絡

B8 步驟 2 寫 ordering 設計書時，D1–D14 沒有回答的九題（N1–N9）。

約束：
- external：消保法第 19 條 7 日解除權（同 D5 的出處）；Stripe 退款與轉帳是外部呼叫，可能逾時或失敗。
- inherited，仍成立：payment 的 `CreatePayment`、`CreatePaymentRefund`、`RequestPaymentTransfer`、`CloseOrderPayment` 在 DB transaction 內被呼叫時回 `errInTransaction`（`backend/internal/modules/payment/internal/charge/refund.go:76-78`、`create.go:25`、`transfer.go:24-26`），外部 provider 呼叫先寫 intent 再由 River job 送（payment ADR D5）；鎖序 payment 在 ordering 之前（`backend/internal/platform/lockorder/lockorder.go`）。不做平台介入裁決（主計畫 B9）。
- inherited，不再成立：Java 被拒的退貨仍佔唯一索引、只能走申訴（`aftersales-service` V1:89-90，申訴不做）；Java 賣家 48 小時自動確認收到退貨（`ReturnReceiptService.java:126-175`，期限口徑改依 D6）；確認收貨被未結案售後擋下（錯誤碼 9026，D5 把確認收貨降為事實欄位）。

業界基準：跨服務的「改本地狀態＋送外部命令」用 transactional outbox：同一個 transaction 寫業務列與待送命令，commit 後由背景程序送出、冪等重試（<https://microservices.io/patterns/data/transactional-outbox.html>）。

## 考慮過的方案

| 題目 | 方案 | 代價 | 判定 |
|---|---|---|---|
| N2 退款、轉帳怎麼送 | **A ordering tx 內寫請求列（pending，帶 RequestKey），commit 後 River job 呼叫 payment，結果經 payment 事件回寫** | 多一張表與一個 job；退款最終一致，UI 顯示「退款處理中」 | ✓ |
| | B 改 payment 接受外層 tx | 要重審 payment 的鎖序與「tx 內不呼叫外部」規則 | ✗ |
| N1 退貨被拒後 | **a 同一訂單同時只有一筆未結案；結案後、完成前可再申請** | 需要防濫用上限時再加 | ✓ |
| | b 一生一次 | 被誤拒時買家沒有救濟 | ✗ |
| | c 被拒只能找客服 | 沒有後台介入，等於無救濟 | ✗ |
| N3 日曆未涵蓋年度 | **a 回 unavailable，讓上游事件重試** | 營運要先匯入次年日曆 | ✓ |
| | b 期限欄 NULL 由 sweeper 補 | 期限欄可空，所有比對都要特判 | ✗ |
| | c 退回週一到週五 | 為單一情況加特判，國定假日算錯 | ✗ |
| N4 處理天數來源 | **a 擴充 `QuoteStoreShippingFee` 回傳處理天數與規則版本** | 改 seller 公開 API | ✓ |
| | b 另呼叫 `ShippingFee` | 兩次讀可能拿到不同版本 | ✗ |
| N5 全額退款後 | **a 主狀態照走到完成；完成時轉帳 0 略過、券 Release、不計銷量** | 已全額退款的單仍顯示到完成 | ✓ |
| | b 轉 cancelled | cancelled 同時代表「沒成交」與「成交後退款」 | ✗ |
| | c 加 refunded 狀態 | 違反 D3 | ✗ |
| N9 賣家不確認收到退貨 | **a 寄回起 7 天未確認，視為收到並全額退款** | 賣家可能在驗貨前被動退款 | ✓ |
| | b 不處理 | EXISTS 永遠擋住完成與撥款 | ✗ |

另三題只有一個不與既有決定衝突的做法，一併定案：
- **N6** 退貨申請：5 個原因碼（含 `CHANGE_OF_MIND`）、整單退、申請時一次最多 3 張證據、不補件；買家取消不需原因；賣家拒絕必填原因。要選品項時再加 `return_request_items`。
- **N7** admin 不做售後列表與卡住單覆寫；admin `GetOrder` 唯讀帶出售後與退款請求。卡住的單由 D6、N9 的期限推進。
- **N8** 有未結案「未收到」時買家仍可確認收貨；完成照樣被未結案子實體擋住，不自動撤回。

## 決定

N1 a、N2 A、N3 a、N4 a、N5 a、N6–N8 如上、N9 a（Will 2026-12-16）。

## 理由

- N2：payment 已把「外部呼叫不在 tx 內」做成硬規則，改它會動到已驗收的模組與鎖序；請求列就是業界 outbox，代價只是退款晚幾秒到幾分鐘送出。RequestKey 取自請求列 id，job 重試不會重複退款。
- N1、N9：沒有平台介入時，任何「卡住」都必須有期限出口，否則撥款永遠不發生；N9 沿用 D6 的 7 天口徑，不另立數字。
- N5：D3 讓主狀態只表達「錢與貨走到哪」，退款是子實體；讓全額退款的單走完原路，撥款金額自然為 0。
- N3：期限欄不可空，所有 job 只比對時間（D6）；日曆缺年度是營運缺漏，重試比錯算期限便宜。

## 預期結果

- ordering 沒有任何程式路徑在 transaction 內呼叫 payment 的命令方法（arch 或 integration 測試守）。
- integration 覆蓋：退款 job 重試不重複退款；被拒後可再申請、同時第二筆被唯一索引擋下；寄回第 7 天前一刻不動、後一刻視為收到並退款；日曆缺年度時付款事件重試而不寫錯期限。

## 撤銷條件

- 出現平台介入裁決（B9 重啟）：N7、N9 的期限出口改由後台裁決接手。
- 量到買家濫用重複申請退貨：N1 加每單累計上限。

## 修訂（2026-12-16，B8 步驟 2 設計審查）

N2 的「請求列」改為在 ordering transaction 內以 River 交易式入列 job（`ordering.submit_refund`、`ordering.submit_transfer`），不建 `refund_requests`、`transfer_requests` 表。理由：River 的 job 列本身就是 outbox，重試次數與錯誤由它記；payment 的命令也只是寫列再排 job，另建請求表會讓一筆退款的狀態存在四處，且與「ordering 不存 payment 狀態副本」衝突。退款結果只向 payment 讀。選項 A 與 B 的取捨不變。

## 修訂 2（2026-12-16，Will 拍板，B8 步驟 2 設計審查）

- **N3 改判**：原判「回 unavailable 讓上游事件重試」的前提錯誤。ordering 處理 `PaymentChanged` 是在 payment 自己的 transaction 內同步執行（`backend/internal/modules/payment/internal/charge/create.go:368`、`backend/internal/platform/events/bus.go:56-69`），失敗會連 payment 的付款紀錄一起回滾、影響同次結帳每一家店，付款同步 job 會一直重試到有人補日曆。改為：送出結帳時檢查營運日曆涵蓋「現在＋付款期限＋賣家最長處理天數」，不涵蓋就拒絕結帳（尚未付款，拒絕沒有代價）；下一年度日曆該匯入而未匯入時告警。被否決的另兩案：期限欄可空由 job 補算（違反 D6 期限寫進列）；照原 N3 接受回滾。
- **N10 付款期限**：送出結帳後 30 分鐘未付款即取消、歸還庫存與券，期限由 ordering 擁有、寫進訂單列。逾時取消後才付款成功的，由 payment 既有的自動退款（`AutoRefundCompleted`）退回，不另做補救流程。替代方案：較長期限（佔庫存更久）、取消前先向 payment 查付款狀態（舊 Java 做法，多一次同步呼叫，仍有競態，最後還是要自動退款兜底）。

- **N11 告警機制**（Will 2026-12-16）：單體目前沒有任何指標輸出。日曆次年未匯入與 job 重試耗盡先寫 error 等級結構化 log（固定事件名 `ordering.calendar_next_year_missing`、`ordering.job_discarded`），接告警的機制延後到上線前。替代方案：現在加 Prometheus 指標與規則（新依賴，且沒有規則與推送管道）；admin 列耗盡 job（與 N7 衝突）。

## 修訂 3（2026-12-23，架構審查修正計畫步驟 2）

原決策段保留歷史。N11 的 job 重試耗盡事件改由平台寫：`backend/internal/platform/jobs` 的 worker client 以 River 的 `ErrorHandler` 對所有模組統一寫 `jobs.job_discarded`，取代 `ordering` 專屬的 `ordering.job_discarded`。

- 理由：原做法靠每個 worker 自己包一層，只有 `ordering` 有包，其他模組的 job 被丟棄時沒有任何紀錄。放在 client 一處，新 worker 不必記得。
- 替代方案：把包裝函式搬到平台讓各模組呼叫（漏包仍然沒有聲音）；後台列出耗盡的 job（與 N7 衝突，維持否決）。
- 限制：程序當掉後由 River 的 rescuer 直接丟棄的 job 不經過 `ErrorHandler`，不會有這筆事件；接指標時以 `river.river_job` 的狀態計數補上。
- N11 的另一個事件 `ordering.calendar_next_year_missing` 與「告警在上線前接」不變。

## Followup

- 無（實作在計畫步驟 3、10、11）。
