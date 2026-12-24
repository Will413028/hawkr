# 2026-12-23 架構審查的發現

快照 dev `c2de84baf`。路徑相對 `backend/`。「複核」欄：主＝計畫撰寫者自己讀過引用的行；審＝只有唯讀審查者讀過。

| 編號 | 發現 | 證據 | 複核 | 處置 | 步驟 |
|---|---|---|---|---|---|
| F1 | 退款與關閉付款的 job 重試 7 次後丟棄，沒有補送；買家一直看到退款處理中 | `internal/modules/ordering/internal/lifecycle/jobs.go:20,110-121`；入列點 `fulfillment/cancel.go:220`、`aftersales/service.go:234`、`lifecycle/lifecycle.go:296,616` | 主 | 修：指令由已提交的列推到終態，機制依 D6 | 1 |
| F2 | 沒有人看被丟棄的 River job | `internal/platform/jobs/jobs.go:47-58` 沒有 `ErrorHandler` | 審 | 修 | 2、3 |
| F3 | 單體沒有部署產物 | 沒有單體的 Dockerfile；`.github/workflows/` 沒有部署 | 審 | 修 | 14、15 |
| F4 | 觀測資料沒有送出去 | `internal/httpapi/server.go:682-684` 的 tracer 沒有 exporter；`go.mod` 沒有指標或錯誤回報套件 | 審 | 修 | 3 |
| F5 | dev 管理員 token 沒有 production 開關 | `internal/app/identity.go:43-45` | 審 | 修 | 4 |
| F6 | 10 條執行期的跨模組呼叫不在依賴表（9 條反向、1 條漏登記的正向）：buyer→catalog（`SKUs.LockForSubscription`）、seller→catalog（`ProductStores`、`ProfileProducts`）、seller→ordering（`Orders.HasOpenStoreOrders`）、payment→seller（`Owners`）、payment→ordering（`Orders.OrderForPayment`）、coupon→ordering（`Spending.HasStoreSpending`）、ordering→notification（`SellerWorkspace`）、social→delegation（`ScheduleAuthorizer`）、social→catalog（`socialProducts.VerifyProduct`） | `internal/app/app.go:376-418`、`internal/app/buyer_ports.go:74-83`、`seller_events.go:20-32`、`payment.go:154-170`、`payment_orders.go:14-24`、`coupon.go:52-55`、`ordering.go:54-63`、`social.go:25-40`；`internal/arch/check.go:197-245` 允許 `internal/app` import 一切 | 主（接線）、審（各 port） | 修：6 條消除、3 條進只能變短的允許清單、1 條補登記 | 6、7、8、9、10 |
| F7 | `seller` 含至少 7 個能力、51 張表 | `internal/modules/seller/db/schema.sql`；子套件 `prospect`、`views`、`block`、`shipprofile` 與其他子領域沒有 Go 耦合 | 審 | 修：seller 只留店家身分、KYC、封鎖名單、限制狀態 | 6、9、10、11 |
| F8 | 依賴表有 11 條邊沒有 Go import（其中至少 6 條經 `internal/app` 的轉接器在執行期使用，依賴表的語意因此不明）：assistant→{buyer,catalog}、coupon→{identity,seller}、discovery→{buyer,catalog,ordering,review}、im→ordering、review→ordering、procurement→catalog；`preservation`、`contentmatch` 兩個鍵沒有模組目錄 | `internal/arch/modules.go:5-34` 對照 Go import 與 `pub_*` SQL | 審 | 修：邊的定義改成執行期呼叫方向 | 6、7 |
| F9 | 內容下架的規則在底層的 seller 寫死六種內容類型與四個擁有者 | `internal/modules/seller/db/schema.sql:602-621` | 主 | 修：決定歸 `moderation`，下架狀態歸內容擁有者 | 11 |
| F10 | 依賴檢查沒涵蓋帶 `integration` tag 的測試檔；29 個測試 import 在表外 | `internal/arch/arch_test.go:38-41` | 主（指令）、審（29 個） | 修 | 6、7 |
| F11 | 限流用的來源驗證與 client IP header 是選填 | `internal/app/app.go:289-294`、`internal/httpapi/subject.go:32-42` | 審 | 修 | 4、15 |
| F12 | 買家端 RPC 的擁有權沒有逐支宣告（抽樣未發現漏洞） | 約 15 個各套件的 helper，例如 `internal/httpapi/ordering/app.go:124` | 審 | 修：逐支宣告，缺宣告不能啟動 | 13 |
| F13 | `assistant` 的對話暫存與限流在記憶體 | `internal/modules/assistant/CARRYOVER.md:30-31,52` | 審 | 接受到第二個副本前 | 延後 |
| F14 | 付款成功但對不上訂單時查無訂單直接略過、金額不符只寫 log | `internal/modules/ordering/internal/lifecycle/lifecycle.go:235-253`；能否到達未證實 | 審 | 修：付款建立不再回頭拉資料，查無訂單的分支消失；金額不符與查無訂單只退那一張（Will 2026-12-24） | 8 |
| F15 | 沒有全域 DB 逾時；連線池預設 10、worker 12 槽 | `internal/platform/db/db.go:33-48`、`internal/app/app.go:260` | 審 | 修，另加死結重試 | 5 |
| F16 | `contentmatch`、`preservation` 是有 schema 的業務模組卻放在 `internal/platform`；另：跨模組鎖介面 12 個、`seller.pub_lock_content_takedowns` 是 `pub_*` 裡的鎖；migration 一檔一個 transaction | `internal/platform/contentmatch`、`internal/platform/preservation`、`internal/modules/seller/db/objects.sql:337-346`、`internal/platform/migrate/migrate.go:149-171` | 審 | 修：兩者成為一般模組；鎖依後果分級；migration 延後 | 6、11、12 |
| F17 | 金流商確定拒絕或查無紀錄的退款成為 `FAILED` 後沒有後續：`ordering` 仍算它已退、補送跳過，後台只能列出，沒有重送或改用其他方式退款的動作 | `internal/modules/payment/internal/charge/refund.go:230-232`、`internal/modules/ordering/db/objects.sql:1-20`、`api/hawkr/admin/payment/v1alpha1/payment.proto:60-66` | 主 | 修：退款義務和嘗試分開（Will 2026-12-24，ADR `docs/adr/2026-12-24-refund-obligation-separate-from-attempts.md`） | 6b |
| F18 | 關店、終止與刪帳號在交易外查未完成的訂單，進交易後不重查；結帳不鎖店家。查完到關閉之間成立的訂單會留在已關的店或已刪的買家名下（讀碼，未實測） | `internal/modules/seller/internal/closing/closing.go:197`、`termination.go:37`、`internal/modules/accountdeletion/internal/request/request.go:146-148`、`internal/modules/ordering/internal/checkout/checkout.go:384` | 主、審 | 修：結帳鎖店家並重查可接單；關閉改成先停止接單、了結後才關 | 6a |

不列為發現（審查結論是有意的取捨或已被保護）：同交易事件、重複扣款與退款的防護、webhook inbox、import 方向、鎖順序、後台權限宣告、cookie 的 CSRF、入口層沒有業務規則。
