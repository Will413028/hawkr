# coupon 模組 B7 的決定：錢包模型、結帳介面在呼叫方 transaction 內、限店以 store_id 為唯一依據

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-11-23 至 2026-12-05 分次決定）；「MEMBER 資格（D3、D17）」由 `docs/adr/2026-12-22-coupon-membership-and-crm-stats-read-ordering.md` 取代 |
| 領域 | engagement |
| 日期 | 2026-12-05 |
| 影響範圍 | `backend/internal/modules/coupon`、`backend/internal/legacy/couponserver`、`backend/internal/legacy/couponconsumer`、`api/` 的 coupon 契約、website、admin、buyer-app、seller-app 的券畫面 |
| 相關 | 單體 ADR `2026-09-24-go-modular-monolith.md`；通知 A8 ADR（到期提醒 D27）；店家公開身分 ADR `2026-10-03-public-store-identity-and-visibility.md`（D11 的放行條件）；沿用盤點 `backend/internal/modules/coupon/CARRYOVER.md` |
| 執行計畫 | 已刪除，取回：`git show f4182d3f6:./backend/docs/plans/2026-11-23-b7-coupon.md`；附件（`decision-brief.md`、`defects.md` 的 BD1–BD34 等）：`git show f4182d3f6:./backend/docs/plans/2026-11-23-b7-coupon/<附件>` |

## 脈絡

Java coupon-service 改寫成單體模組。約束：

- external：無（沒有外部 provider；系統未上線，不搬資料、不受舊契約相容約束）。
- inherited，仍成立：B8／B9 之前結帳與售後還在 Java，必須跨進程呼叫 coupon（主計畫的搬遷順序：payment 先於 ordering）；依賴方向 ordering→coupon（`internal/arch/modules.go`）；backend 單體規則（同 tx 訂閱、`internal/legacy/` 只放轉接）。
- inherited，不再成立：Java 的三張表（templates、instances、claims）、Redis 快取、自動過期與反查訂單的對帳排程、失敗回空的降級、MQ 處理刪帳與停權。
- 業界基線：促銷規則與買家持有的券分兩層（蝦皮、淘寶的領券；Stripe `Coupon`＋`PromotionCode` 以 `max_redemptions` 原子計數）；折扣在下單的同一個 transaction 內鎖定或核銷；資格一份判定；到期由 `end_at` 推導；系統發的券以來源事件身分冪等。

## 考慮過的方案

| 題目 | 方案 | 代價 | 判定 |
|---|---|---|---|
| 資料模型（D2） | **A 錢包：`coupon_campaigns`＋`coupon_vouchers`，領券、發放、補償都是建立券；狀態 available／locked／redeemed／voided，到期推導** | 要支援輸入代碼的公開碼時另加 promotion code 表 | ✓ |
| | B 保留兩表只修缺陷 | 每條規則要在 claim 與 instance 兩處同步（BD3、BD4、BD6、BD18） | ✗ |
| 結帳介面與 B7 期間的釋放（D1、D3） | **A 模組 API 在呼叫方 transaction 內執行 `Lock`／`Redeem`／`Release`，以 `order_no` 冪等；B7 期間 `couponserver` 包一層給 Java；鎖不到期，只有持鎖訂單能解除，漏送 Release 由 admin 作廢單張券** | Java 漏送 Release 時券卡住，靠人工 | ✓ |
| | B 推導式釋放（鎖逾時自動放） | 已寫入折扣的 Java 訂單不再重驗，被奪鎖後會核銷兩次或付款沒折扣 | ✗ |
| | C 反查訂單狀態的對帳 job | 多一個反向依賴與 port，B8 就丟 | ✗ |
| Java 結帳送模板 id（D1） | **A 轉接層對到該買家可用、最早到期的券；沒領過回「未領取」，不當場發券** | B8 前結帳要先領券 | ✓ |
| | B 現在就改傳 voucher id | Java 與兩個 client 共 9 處改動，B8 會丟掉 | ✗ |
| MEMBER 資格（D3、D17） | **A coupon 持有 `store_buyer_membership` 投影，B7 期間由 Java `order.completed` 經 `couponconsumer` 餵入；全額退款排除延到 B8** | B7 期間全額退款的買家仍是會員；B8 要 backfill | ✓ |
| | B 同步 port 查 order | order 掛掉時領券跟著失敗（BD28） | ✗ |
| 補償券冪等（D4） | **`(source_type, source_id)` UNIQUE，轉接 RPC 加必填 `source_id`**；沒有真正的替代方案（不加鍵就無法防重複） | 兩份 proto 與 Java aftersales 同一變更修改 | ✓ |
| 提前結束（D5） | **A 擋新的領取與鎖定，locked 照常完成，available 作廢** | 上線後作廢無法補救 | ✓ |
| | B 已領的保留到期 | 賣家因預算或設定錯誤停活動時，成本仍持續 | ✗ |
| 停權與刪帳（D8） | **A 刪帳同 tx 訂閱 `BuyerDeleted`；停權不訂閱，資格判定時查 seller** | 判定時多一次 seller 讀取 | ✓ |
| | B 停權事件改寫活動狀態 | 解除停權要還原，狀態與停權紀錄不同步（舊 `disabled_by_suspension`） | ✗ |
| 限店活動的店家（D11、D16） | **A 建立前要求店家已記下 `first_exposed_at`；`Campaign.store_id` 是限店唯一依據，店家卡片只是可缺的展示資料，讀不到不影響回應** | 契約多一個欄位與卡片並存 | ✓ |
| | B 契約只留卡片，以卡片推斷限店 | 卡片暫時讀不到時誤判限店、寫入後回失敗（B7-5c 審查實際發生） | ✗ |
| 平台活動範圍（D15） | **A admin 活動不綁店家，只收 ALL／DESIGNATED；限店的平台發行只有系統補償** | 平台補貼特定店家要另做聯合出資 | ✓ |
| | B admin 可建限店與 MEMBER 活動 | 出資方未定義，等於未審核的單店補貼 | ✗ |
| 購物車折扣（D12） | **A 購物車變更後以 `ListMyVouchers(checkout)` 取伺服器算的折扣** | 多一次請求 | ✓ |
| | B client 依契約自算 | 規則兩份實作 | ✗ |

## 決策

- D2、D1、D3、D4、D5、D8、D11、D15、D16、D12 照上表 A。admin 只做營運必要的能力（建立、發布、提前結束平台活動，指定發放，作廢單張券，賣家配額，三支唯讀查詢；D6）。到期提醒每張券一筆提醒紀錄，與 `VoucherExpiring` 同 transaction（D7）。mutation runner 先在未變異程式碼確認至少一個測試執行且通過（D14）。seller-app 建券表單共用一個模型（D13）。
- D18（Will 2026-12-05）：店家等待刪除期間比照停權擋賣家活動的領券與鎖券，取消刪除後恢復；回答店家曝光 ADR 留給 B7 的待決題（該 ADR 同日修訂）。
- B7-6 設計審查後（Will 2026-12-05）：刪除沒有寫入入口的補償來源 `ADMIN_COMPENSATION`；seller 的 port 收斂成只帶事實的 `StoreFacts`，「店家存在＋首次曝光」只有一份檢查；建立活動的卡片由 httpapi 在寫入成功後讀取（D16）。

## 理由

取捨是「B7 期間多一層轉接與人工處理漏送的 Release」換「B8 時結帳直接在同一個 transaction 內呼叫，不留對帳、不留推導式釋放」。轉接層、`couponconsumer` 與 Java 的重試任務都是過渡，刪除觸發寫在主計畫 B8、B9 段。限店依據與展示資料分離，讓讀取路徑不必因展示資料暫時缺少而失敗，代價是契約多一個欄位。

## 預期結果

- B8：結帳在一個 transaction 內鎖券，`couponserver` 的 order 部分、`couponconsumer` 刪除，MEMBER 投影改同 tx 事件並 backfill，全額退款排除。
- B9：補償在售後 transaction 內呼叫 `IssueCompensation`，整個 `couponserver` 與 `internal/legacy/proto/coupon` 刪除。

## 撤銷條件

- 產品要「輸入代碼就能用」的公開碼：在 D2 上加 promotion code 表，不推翻錢包模型。
- 出現平台補貼特定店家的營運需求：重新評估 D15，另做聯合出資。
- B8 開工時結帳仍無法在單一 transaction 內完成：重新評估 D3 的釋放方式。

## Followup

- 已移至主計畫 `backend/docs/plans/2026-09-24-go-modular-monolith.md` B8、B9 段：轉接層、consumer、MEMBER 投影的刪除與改寫。
- website e2e 的 B7 證據在 dev→main 的 PR 由 CI 跑。

## 修訂：補償券退場（2026-12-16，Will 決定）

脈絡：B8 決定賣家取消與售後主線都不發補償券，步驟 9 刪 `couponserver` 後 `IssueCompensation` 沒有呼叫者。決策：刪除 `IssueCompensation`、`SourceAftersalesCase` 與券、活動上的 `source_type`／`source_id` 與 UNIQUE；D4 與 Followup「B9 補償呼叫 `IssueCompensation`」由 `docs/adr/2026-12-16-ordering-b8-checkout-lifecycle-decisions.md` D13／D14 取代，D15 的「限店的平台發行只有系統補償」不再成立。原決策段保留歷史。
