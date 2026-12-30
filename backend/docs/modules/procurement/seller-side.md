# procurement 規格：賣家端（A9-3c，A9-D44、A9-D45）

`backend/docs/modules/procurement.md` 的第 11 節；「§n」指該檔的節。

`SellerProcurementAppService` 五支：`ListSellerPublications`、`GetSellerPublication`、`SubmitSellerResponse`、`WithdrawSellerResponse`、`DeclineRfqPublication`。實作在 `internal/sellerside`，handler 在 `internal/httpapi/sellerprocurement` 只推導店家身分；每個方法都要 `CAP_MARKETING`（宣告表只記錄對照，檢查在模組內）。理由與逐項沿用判定見模組 `CARRYOVER.md` 的「賣家端的沿用盤點」。

- 讀取以邀請列的 `store_id` 限定，不依賴發布的 `buyer_id`；不是被邀請的店、發布不存在一律 NOT_FOUND。買家已刪、已成交的詢價仍可讀，寫入依下述停止寫入原因拒絕。停權與等待刪除的店讀寫都被拒絕。讀取不建回價身分列（標 `NO_SIDE_EFFECTS`）；身分列由第一次寫入（送出、婉拒）從邀請列建立，只有被邀請的店插得進去。
- 寫入先不上鎖確認店家未退場（`RequireNotRetired`）、再讀店家此刻狀態檢查能力、再鎖回價身分列（與 `AcceptSellerQuote` 鎖同一列，兩者串行）；送出與撤回接著鎖需求的對話列（FOR SHARE，與刪除對話串行；帳號已刪時沒有這一列）再鎖發布列，鎖到之後才取現在時間。
- 店家列不上鎖，回價、撤回、婉拒與店家停權、關閉、退場不互斥：能力檢查通過後、提交前生效的停權或關閉，這一筆照常成立（等同早幾毫秒送出），接受報價時 `LockOpen` 仍擋、不會成交。退場店家的回價保留，不訂閱 `StoreRetired`。守門：`TestASellerQuoteCommittedAsItsStoreIsSuspendedCannotBeAccepted`（internal/app）。
- 停止寫入由列推導、不存（A9-D45(3)、D84）：六個原因各有自己的 reason，多個同時成立時依序回第一個，這個順序是對外契約：（1）賣家已婉拒（身分列 `write_closed_at` 非 NULL）→ `RFQ_DECLINED_BY_SELLER`；（2）詢價者已離開（發布 `buyer_id` 為 NULL，或買家在 `buyer.pub_closed_buyers()`）→ `RFQ_REQUESTER_DELETED`；（3）買家刪除了這筆詢價的對話 → `RFQ_REQUEST_CLOSED`；（4）需求有 `ACTIVE` 接受單 → `RFQ_CHECKOUT_ALREADY_ACTIVE`，賣家端不帶 `orderNo`；（5）需求在發布後已變更（判斷見 §10「舊報價作廢」）→ `RFQ_REQUEST_CHANGED`，賣家端只回原因，內容仍是發布當時的，不回傳變更後的內容；內容恢復後重新可寫；這個原因只擋送出，不擋撤回（內容恢復後舊報價又可被接受，賣家要能先收回）；（6）`response_deadline` 已過（台北時區當日結束）→ `RFQ_RESPONSE_DEADLINE_PASSED`（回覆期限，不是某份報價的有效期 `RFQ_RESPONSE_EXPIRED`）。`RFQ_RESPONSE_DEADLINE_PASSED` 同樣只擋送出與修訂，不擋撤回（接受報價不看回覆期限，有效且未被接受的報價都能收回）。婉拒本身不受這些限制；訂單取消解除 live 鎖後重新可寫。冪等重送的比對先於版本、停止寫入檢查。判斷只有 `sellerside` 的 `closureFacts.cause` 一處，寫入檢查（`checkWritable`）與讀取共用。
- 賣家端讀取暴露停止寫入原因：`SellerPublicationListItem.write_closed_reason` 與 `GetSellerPublicationResponse.write_closed_reason` 是 enum `WriteClosedReason`，值就是 `closureFacts.cause()` 的結果，順序與寫入錯誤相同：`DECLINED`、`REQUESTER_DELETED`、`REQUEST_CLOSED`、`ACTIVE_ACCEPTANCE`、`REQUEST_CHANGED`、`DEADLINE_PASSED`；`UNSPECIFIED` 表示仍可寫入。讀取與寫入錯誤因此永遠指向同一個原因（例如期限已過且有進行中成交，兩邊都是已有進行中成交）。`DEADLINE_PASSED` 是依 `response_deadline` 與請求當下時間算出的狀態，不另存。`SellerResponseClosure.write_closed_reason` 是同一個 enum，婉拒後是 `DECLINED`，撤回時未停止寫入是 `UNSPECIFIED`（DB 只存 `DECLINED`）。賣家自填的 `reason_code`（婉拒、撤回的備註）是另一回事、不解析。
- `UnverifiableFact.description` 是伺服器依請求語系、用買家填的值組出的顯示文字（例如需向賣家確認什麼），不是機器代碼；client 直接顯示、不分支（原名 `reason`，D84 改名以免被當成代碼）。
- 撤回與婉拒是目標狀態的方法，沒有 `client_request_id` 與收據：撤回指定版本已撤回即冪等回原結果，婉拒已婉拒即冪等。`withdrawn_version` 是單值：撤回版本 1 後送出版本 2 再撤回，版本 1 顯示 `SUPERSEDED`。`reason_code` 去頭尾空白、最多 64 字、空字串存 NULL。
- 成交資訊：`SellerPublicationListItem.acceptance` 與 `GetSellerPublicationResponse.acceptance`（`order_no`、`seller_response_version`）只在本店的回價有 `ACTIVE` 接受單時帶值，訂單取消後消失，不受停止寫入原因的順序影響；別家成交不帶任何資訊。清單以一次查詢取整頁。
- 報價欄位：處理天數 `handling_days`（工作日）必填、1–30，上下限定義在 `model.MinHandlingDays`／`MaxHandlingDays`，DB CHECK 是第二道。有效期由輸入 `valid_days`（只接受 7、14、30、60、90，其他回欄位錯誤）決定，到期時間 `valid_until_time` 是送出時刻（截到微秒）加該天數，只出現在回應。預計到貨日 `promised_delivery_date` 是日曆日（收件地的日期，沒有時區），選填，伺服器不比對今天。金額規則見 §10「金額與幣別」。
- 送出以 `quote.PayloadHash`（`rfqhash.SellerResponse`，版本 `v4`）比對冪等重送，重送的有效期用第一次的送出時刻重算；賣家可見內容的 hash 用 `rfq.SellerFacingOf`，與買家端同一份。`publication_version` 目前沒有重發、恆為 1，只有 `expected_seller_facing_payload_hash` 實際有效。
- 邀請沒有投遞狀態：通知有沒有送到只記在 notification 的投遞紀錄（A8 D30）；賣家端 summary 不帶它。
