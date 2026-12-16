# 通知模組 A8 的執行決定：呈現分類取代型別 enum、處分由擁有者發、送出文字保留到期

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-11-23 至 2026-11-26 分次決定） |
| 領域 | engagement |
| 日期 | 2026-11-23 |
| 影響範圍 | `backend/internal/modules/notification`、`api/hawkr/notification`、social、review、im、moderation、seller、payment、coupon 的通知事件，website 與兩支 App 的收件匣與推播 |
| 相關 | 通知的整體設計與 A8 計畫 D0、D0b、D2、D5、D7–D13、D17–D19、D21、D22、D26、D30 在 `docs/adr/2026-10-05-notification-module.md`（原決策與三次修訂），本檔不重複；本檔是 A8 執行計畫其餘決定的壓縮。行為規格在 `backend/docs/modules/notification.md` |
| 執行計畫 | A8 計畫與附件（已刪除，取回：`git show fc5131393:./backend/docs/plans/2026-11-23-a8-notification.md`，附件同目錄） |

## 脈絡

notification-service 由單體的 notification 模組取代（通知 ADR）。執行時要定的是：收件匣怎麼告訴 client 這是哪種通知、單體事件哪些做型別、moderation 結果由誰發、投遞紀錄存不存送出文字、深連結格式。約束：

- external：FCM token 管理建議（記最後註冊時間、過期清除）；iOS 對 data-only 背景推播會節流，顯示圖片要 Notification Service Extension；Stripe v2 帳戶只有 `requirements.summary.minimum_deadline.time`，沒有 `current_deadline`；個資法第 20 條只約束行銷；DSA Art.16、Art.20（通報人告知、申訴）。
- inherited，仍成立：根 `AGENTS.md`「同一個 enum 的對照表不在兩個 client 各寫」；多語系 ADR D1（伺服器產生的連結是帶語系前綴的 website URL）；backend 單體規則 4（同 tx 訂閱者只排 job）。
- inherited，不再成立：舊模板的 `data.type`（約 50 值）是 client 的互動契約；「處分結果由 moderation 統一通知」；舊服務以 `is_active`＋90 天停用殭屍 token。
- A8-0 查證（讀碼）：兩支 App 依型別做三種互動：點擊導航、推播後重讀訂單／售後／店家狀態、在聊天室時不彈 banner。
- 系統未上線，不受舊契約相容約束。

## 考慮過的方案

| 題目 | 方案 | 代價 | 判定 |
|---|---|---|---|
| 收件匣回應（D6） | **A 伺服器組字＋10 個呈現分類 enum＋深連結；推播與串流另帶狀態重讀提示 enum（`ORDER`、`AFTER_SALE`、`SELLER_STATUS`）**；業界基準：GitHub 通知回 `subject.type` 少量穩定值＋URL | client 不能依型別做新互動，需要時要加提示值 | ✓ |
| | B 每型別一個 proto enum（Discourse `notification_type`） | 各發送端搬進單體時每加型別都改契約、三端重生成 | ✗ |
| 深連結（D20） | **A website 相對路徑＋語系前綴，只用既有路由，沒有路由就空；App 把路徑對應畫面，不認得開收件匣** | App 要維護路徑對照 | ✓ |
| | B route kind＋id＋參數的結構化目的地 | 多一組 enum，與多語系 ADR D1 的 URL 形式重複 | ✗ |
| moderation 結果通知（D24） | **A 被處分者的通知由執行處分的模組發（social、review、im 的隱藏、警告、恢復事件；停權沿用 `accountsuspension.Suspended`、下架沿用 `seller.MeasureCreated`）；檢舉人的通知由擁有案件的模組發（`ReportReceived`、`CaseClosedEvent`）** | 三個模組各加事件 | ✓ |
| | B moderation 發「內容被隱藏、作者被警告、案件結案」 | 停權與下架重複通知；社群後台直接隱藏沒有通知 | ✗ |
| 投遞紀錄的送出文字含第三方名稱（D16） | **A 保留，受 180 天硬刪（D15）；只有收件人自己刪帳號時提前清**；業界：SendGrid、Postmark 的 message activity 保留到期 | actor 刪帳號後名稱最長留 180 天 | ✓ |
| | B 不存送出文字，需要時重組 | 客訴時無法證明送了什麼 | ✗ |
| | C actor 刪帳號時掃描清除 | 每次刪帳號全表掃描 | ✗ |
| 推播呈現（D14） | **A 可見通知（APNs alert）＋NSE 下載圖片，註冊表可選圖片欄位** | 多一個 App extension 與 App ID | ✓ |
| | B 沿用 data-only＋`flutter_local_notifications` | iOS 會節流 data-only 推播 | ✗ |
| coupon 到期提醒（D27） | **A 每張券一則，冪等鍵 `voucher_id`，送出前重查 `available`** | 多張同時到期時多則 | ✓ |
| | B 用聚合鍵合併 | 聚合鍵語意是 actor 清單，放不下不同到期時間 | ✗ |
| 補貨通知商品名（D28） | **A 參數存名稱快照（公開目錄資料），守門測試白名單** | 改名後舊通知顯示舊名 | ✓ |
| | B 讀取時回查 catalog | 收件匣讀取多一個跨模組依賴與 N+1 | ✗ |
| 收款帳戶補件提醒（D23） | **A payment 存 `minimum_deadline` 與首次啟用時間，每小時 job 在期限前 7 天、1 天排 `payout_account_deadline`** | payment 多兩欄與一個掃描 job | ✓ |
| | B 只靠每次同步的 `PayoutAccountChanged` | 期限前沒有事件，提醒不會發 | ✗ |

## 決策

- 範圍（D3、D3b）：只為單體事件做型別；原則是「使用者需要知道且有發送端」。不做：`product.viewed`、收藏、`MeasureRequestSubmitted`（管理員不是收件人）、賣家自己的操作（KYC 送出與取消、關店與恢復、資料變更）、`MeasureRequestClosed`（結束與撤銷已通知）。聊天只推播、不寫收件匣；`MeasureCreated(SUSPENSION)` 由 `StoreSuspended` 通知；接受申覆或解除請求時只送 `MeasureRequestDecided`。`StorePendingDeletion`、`BuyerDeletionRequested` 做確認信。
- 偏好分類（D4、D29）：交易必要（收件匣、email 不可關）、互動（聊天、評價、留言、讚、追蹤、追蹤的店發文，可關）、行銷（coupon、restock，預設開、可關）、`PROCUREMENT`（STORE，可關）、`ANNOUNCEMENT`；賣家 `shipment_anomaly` 推播不可關。表只存覆寫列，預設在註冊表。
- 文案（D1）：模組 `internal/text`，不進共用文案目錄（多語系 ADR 的目錄分界）。
- 呈現、深連結、推播圖片照上表 D6、D20、D14；路徑表在 `backend/docs/modules/notification.md`。
- 一個型別一個受眾：檢舉確認與結果依受眾各一版（`report_received`／`store_report_received`、`report_resolved`／`store_report_resolved`），參數只放參照，確認信地址在投遞時向 identity 讀。
- 處分事件只帶 ID、內容參照、`policy.Category`、`SourceRef`、`AppealPath`，不帶管理員說明；買家 `AppealPath` 一律 `NONE`（D25）。
- 投遞紀錄 180 天硬刪，與收件匣同一個清除 job（D15）；送出文字照 D16 A。
- 特性測試豁免（D31）：REST 側已刪、API 重新設計，由 integration 與 Connect 測試涵蓋（先例 A6-D27）。
- FCM `ThirdPartyAuthError` 告警延後到單體告警管道（D32），違反通知 ADR 決策 7，Will 接受；同一觸發承接未觸達率 metric。

## 理由

- D6：取捨是「client 失去依型別分支的自由」換「型別增加不動契約」。A8-0 查到的三種互動中，導航由深連結吸收、聊天抑制由深連結的聊天室判斷，只有狀態重讀推不出來，所以只加一個三值的提示 enum，不保留型別 enum。
- D24：處分的事實在擁有內容的模組，同一 tx 發事件才不會漏掉不經 moderation 的處分；代價是事件分散在三個模組。
- D16：送出文字是「送了什麼」的事實紀錄，有限保留期滿足最小化；C 為了縮短最多 180 天的殘留付出每次刪帳號的掃描。
- D27、D28：聚合與快照各自只在語意相符時用；券的到期時間不同、商品名是公開資料，不是個人姓名。
- D32：單體沒有告警管道，為單一錯誤先建管道是空投資；代價是憑證壞掉只能從 log 發現。

## 預期結果

- 新增通知型別不改 proto 的 enum（呈現分類固定 10 值）。
- 每個被訂閱的單體事件都有型別、每個型別都有訂閱或明列為公告（`subscriptions_test.go`，移除一個訂閱即紅）。
- 確認信地址不出現在任何 job 參數（integration 斷言）。

## 結果（2026-11-26）

A8 程式完成：PR #495、#499、#501、#502 等合進 dev，`ea0fd003a` 上 backend monolith、integration、API contract、TS／Dart、website、admin、兩支 App、mutation 全 success；A8-3 各子步驟的 mutation（封鎖略過、受眾 App 過濾、永久錯誤分類、訂閱覆蓋）全殺。待觀察：A8-6 真機推播（擋於 Firebase 專案與 NSE App ID）。

## Followup

- Will：Firebase 專案與 APNs key、NSE App ID、Resend 帳號與交易信子網域（買網域後）；部署設定 `EMAIL_SUPPRESSION_HMAC_KEY`、worker `MEDIA_ORIGIN`。
- 隨發送端搬遷：order、aftersales 接 `PublishSellerWorkspace`（B8、B9）；各服務的通知型別（主計畫「模組完成的定義」）；食安事件通知（B8）。
- 單體告警管道建立時或上線前：FCM 憑證告警與未觸達率 metric（D32）。
- 上線前：買家處分申訴流程（D25，DSA Art.20）。
- 後台重送按鈕與天數選擇器：Will 同意新 UI 時（現走 RPC，`RUNBOOK.md`）。

## 撤銷條件

- client 出現深連結與重讀提示表達不了的依型別互動：重議 D6。
- 出現營運團隊或客訴證明需求消失：重議 D16。
- 買家可以申訴處分：`AppealPath` 改為實際路徑（D25）。

## 決定對照（計畫 D0–D32）

D0、D0b、D2、D5、D7、D8、D10–D13、D17–D19、D21、D22、D26、D30 → 通知 ADR 修訂；D9 → 通知 ADR 決策 3、4；D1、D3、D3b、D4、D6、D14–D16、D20、D23–D25、D27–D29、D31、D32 → 本檔。D3 的逐列裁決表見上方取回指令；D20 的路徑表搬進 `backend/docs/modules/notification.md`。
