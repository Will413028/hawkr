# offboarding 模組行為規格

本文是單體 `offboarding` 模組行為的唯一來源。帳號刪除與店家關閉的流程管理者：解析帳號、買家與店家，協調等待訂單了結、關閉參與者與刪除帳號，並推進關閉中的店家；App、後台與本模組自己的 job 共用同一組公開 API。

## 1. 範圍與公開介面

- 根套件公開 `Module`（申請、完成等待中的申請、推進關閉與它們的事件訂閱）、型別別名 `RequestInput`、`Requester`、`State`，以及唯讀的 `Reader`。`Reader.AccountsWithOpenRequest(ctx, accountIDs)` 只需要 `*db.DB`，回傳其中有 `PENDING_ORDERS` 申請的帳號（依 ID 排序），給不備齊整個模組的組裝使用（本機種子的前提檢查）。
- 根套件的 `Orders`（`HasUnsettledOrders(buyerID, storeID)`，沒有的一方傳 0，由 `ordering.Reader` 實作）與 `Ordering`（`ListPaidStoreOrderIDs`、`CancelTerminatedStoreOrder`，由 `ordering.Module` 實作）是對 ordering 的直接依賴。取消的 transaction 由 offboarding 持有。
- **了結條件**（買家刪帳號與店家關閉共用，只在 ordering 判斷）：沒有待付款、已付款、已出貨的訂單，也沒有未結案的退貨（`REQUESTED`、`APPROVED`、`SHIPPED_BACK`）與未收到通報（`REPORTED`）。售後只能在訂單完成前申請，所以仍在售後期限內的訂單就是已出貨的訂單。每個狀態都有逾期自動推進：`PENDING_PAYMENT`（`ordering.cancel_expired_payments`）、`PAID`（`ordering.cancel_overdue_shipments`）、`SHIPPED`（`ordering.complete_due_orders`）、退貨 `REQUESTED` 與未收到（`ordering.respond_due_after_sales`）、退貨 `APPROVED`（`ordering.lapse_unshipped_returns`）、`SHIPPED_BACK`（`ordering.confirm_due_returns`）。款項（退款義務、撥款、銀行爭議）不擋關閉。
- 依賴 identity、buyer、seller、ordering；notification 訂閱它的 `StoreDeletionPending`；依賴圖的唯一來源是 `internal/arch/modules.go`。`internal/request` 執行申請，`internal/model` 定義輸入與狀態，`internal/store` 是 sqlc 生成的查詢。
- 無讀取模型；公開 API 回傳流程 `State`。

## 2. 資料表與約束

- schema `offboarding`，沒有跨 schema FK；`account_id` 是 bigint。
- `deletion_requests`（流程狀態）：`status` 為 `PENDING_ORDERS` 或 `COMPLETED`，`COMPLETED` 若且唯若有 `completed_at`；同帳號只有一筆 `PENDING_ORDERS`（partial UNIQUE `deletion_requests_one_pending`），歷史申請可有多筆。
- `request_attempts`（append-only 申請紀錄）：每次受理追加一筆，記 `requester`（`ACCOUNT_OWNER` 或 `ADMIN`）、`operator_admin_id`、`reason`、時間；`requester = 'ADMIN'` 若且唯若有 `operator_admin_id`；理由長度 ≤ 1000，管理員的理由非空且前後無空白。
- 申請 id 與 attempt id 是應用層產生的 UUIDv7，無 DEFAULT。

## 3. 申請的受理

- 買家是帳號唯一的買家（一個帳號一生一個買家）。未刪除的帳號沒有現任買家是不變量被破壞：回 internal、記 error log，不查訂單、不寫入、不刪帳。
- 了結條件在受理的 transaction 內、鎖住帳號列、買家列與店家列之後由 `Orders` port 查一次，帶 `buyer_id` 與帳號目前店家的 `store_id`（申請與 `CompletePending` 都一樣）。結帳與接受報價鎖同樣的列，所以查完到寫入之間不會成立新訂單。查詢失敗回 unavailable、不寫入、不完成（fail-closed）。`TestAnOrderPlacedWhileTheAccountIsBeingDeletedIsNeverOrphaned`。
- 沒有未結訂單：同一個 transaction 關閉買家與店家（有店家時）、刪帳號並把申請標為完成。
- 有未結訂單：買家保留並進入 PENDING_DELETION、店家（有店家時）以帳號刪除這個原因進入關閉中（`CLOSING`），申請為 `PENDING_ORDERS`；同一個 transaction 讓帳號進入 PENDING_DELETION（`identity.BeginDeletion`），之後 identity 拒絕授予角色，所以等待期間不會開出新店。有店家時同一個 transaction 發 `StoreDeletionPending`（店家原本已在關閉中也發；同一筆 pending 申請只發一次），notification 據此寄刪帳通知。
- 同一個 pending 流程的重送沿用同一筆申請，追加 attempt，不覆寫先前的申請者與原因；管理員接續本人的 pending 申請（或反過來）也追加。

## 4. 申請者

- 帳號本人與管理員的申請走同一條路徑，差別只在稽核欄位：`requester`、`operator_admin_id` 與理由（本人的理由選填，管理員的必填，見 §8）。
- 帳號本人有店家時，店家與管理員的申請一樣是參與者（§5）。

## 5. 店家

- 店家是參與者：交易內讀帳號目前的店家，停權的店家也一樣。沒有未結訂單時，同一個 transaction 關閉買家、關閉店家、刪帳號。店家的關閉與 seller 的關店共用同一個 `close`。
- 店家的訂單與買家的訂單一樣阻擋刪帳；任一側未了結時帳號、買家與店家一起進入等待，兩側都了結才完成。沒有覆寫旗標，管理員也不能略過店家的訂單。
- 交易內重讀店家；與交易前讀到的不是同一個店家（其間店家關閉又重新入駐，或才開店）時回 unavailable 請重試，不寫入。
- 店家進入關閉中後，賣家不能自己關店或換店（關閉中的店家沒有 `CAP_ACCOUNT_CLOSE`）。完成時只關閉關閉中的店家；等待中的申請遇到不在關閉中的店家是不變量被破壞，回 internal。
- 交易內都讀帳號目前的店家：有店家卻沒有 SELLER、或有 SELLER 卻沒有店家，都是不變量被破壞，回 internal、記 error log、不寫入。

## 6. 完成等待中的申請（CompletePending）與對帳

- 先確認有 `PENDING_ORDERS` 申請才發任何訂單 RPC；沒有待辦的帳號直接回 FailedPrecondition。
- 兩側都了結才在同一個 transaction 關閉 buyer（與店家）、刪帳號並標記申請完成。仍有未結訂單則維持等待。
- 推進以店為單位：job `offboarding.advance_closing_store`（唯一鍵 `store_id`，逾時 5 分鐘）。入列時機與觸發事件同一個 transaction：店家新增一列關閉原因（`seller.StoreClosingReasonAdded`，包含已在關閉中又多一個終止或帳號刪除）、訂單完成或取消、售後結案、賣家代行退款（這些事件只讀店家狀態判斷是否關閉中）；以及付款成功時店家仍在關閉中且要取消未出貨的訂單（終止當下還沒付款的訂單）。沒有訂單的店主關店在 job 執行後就關閉。
- job 內容：任何一列關閉原因要求取消未出貨訂單時（終止處分的 `cancel_unshipped_orders`），依訂單 id 游標逐筆取消該店已付款未出貨的訂單（排入全額退款），每筆一個 transaction：先鎖店家並重讀旗標，處分已撤銷就立即停止，已取消的不還原；單筆失敗收集錯誤、繼續下一筆，最後一起回報讓 job 重試。待付款訂單不在這裡取消。之後一個 transaction：鎖帳號列、鎖店家列、重查了結條件，成立才 `CloseIfClosing`，有等待中的刪帳申請就同時入列完成。
- 刪帳完成以帳號為單位：job `offboarding.complete_account`（唯一鍵 `account_id`，逾時 5 分鐘），沒有等待中的申請時什麼都不做，有就呼叫 `CompletePending`，一個帳號失敗不影響其他帳號與店家的 job。入列時機與觸發事件同一個 transaction：訂單完成或取消、售後結案、賣家代行退款而該訂單的買家帳號有等待中的申請；店家關閉而店主帳號有等待中的申請。
- 每小時的掃描（啟動時補跑一次）只補漏：為每一間 `CLOSING` 的店入列推進 job，依 `account_id` 有界 keyset 為每一筆 `PENDING_ORDERS` 申請入列完成 job，不在掃描裡取消訂單、關店或刪帳。
- 店家因帳號刪除進入關閉中時，店家一側可能比買家一側先了結而先關閉；帳號的申請仍等到兩側都了結。
- 帳號只由本模組刪除，不訂閱 identity 的 `AccountDeleted`。

## 7. 交易、鎖與序列化

- 交易內先 `identity.LockAccount`（與授予角色、移除角色、刪帳號同一把帳號列鎖）序列化，再重讀帳號與買家；一個帳號只有一個買家，所以交易外查訂單用的 `buyer_id` 在交易內不比對、不重試。
- 店家與 SELLER 即使在遠端查詢後才出現也不寫入（交易內與交易前的店家不同，回 unavailable；有 SELLER 沒有店家，回 internal）；已被刪除的帳號記完成；完成狀態只在帳號同交易刪除或已刪時提交。
- 關閉買家只有本模組這一條路徑：鎖完帳號列後呼叫 buyer 的 `BeginDeletion`／`CloseForDeletion`（它們不自己鎖帳號），完成時同交易刪帳號。鎖順序：帳號列、買家列、店家列、上層模組（單體規則 4）。處分、申覆、到期通知與開店不鎖買家列（或只確認存在），靠帳號列鎖和關閉排隊（`TestClosingABuyerWaitsForAHeldAccountLockBeforeTouchingTheBuyer`）。完成時先寫申請列與嘗試紀錄，最後才呼叫 `identity.DeleteAccount`：它的事件訂閱者寫排在 offboarding 之後的模組（notification 刪裝置 token），之後不得再寫 offboarding。
- 買家的刪除事件有同 transaction 的訂閱者（social 鎖作者的內容與 stats，在 seller 的上層），所以派發事件之前先 `Buyer.LockForDeletion`、`Seller.LockForDeletion` 鎖完買家與店家列（`lockParticipants`）。
- 買家刪帳時兩個方向的封鎖都刪：`closeParticipants` 在鎖完買家與店家之後、買家的刪除事件派發之前，先呼叫 `Seller.ClearBlocksAgainstBuyer`（seller 擁有的 `store_blocks` 中以他為對象的列），再呼叫 `Buyer.CloseForDeletion`（他發起的兩種封鎖與以他為對象的買家封鎖買家）；同一個 transaction，不留半套。

## 8. 管理員的理由

- 管理員的理由由本模組驗證與正規化（`platform/auditreason`：去掉前後空白，1 到 1000 字，與 seller 的後台關店理由同一條規則），錯誤帶欄位 `Reason`，傳輸層只對應到請求的路徑。
- 理由是管理員的稽核文字，個資清理不動它。

## 9. 已知限制

- 推進與完成兩種 job 的去重都包含尚未結束的狀態（含執行中與等待重試）：某店或某帳號的 job 還沒結束時又有事件，不會再排一個，由下一次每小時掃描補上。只影響關閉與刪帳完成的時間，不影響訂單與款項。
