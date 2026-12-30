# 採購對話的刪除與到期清除

「§」指 `backend/docs/modules/procurement.md` 的章節。

- `DeleteConversation`：同一個 transaction 依序取買家送出鎖、`Canceller.CancelAllOfRequest`（需求還沒結束的 run，含等待輸入的，逐個走 `CancelRun` 的路徑，買家取消不退額度）、鎖需求的現行修訂、需求與對話列、刪除附件（`procurement/general-goods.md`「參考圖」），再清文字（ADR `docs/adr/2026-12-24-assistant-chat-retention.md`）：已發布的需求刪除 `turns`、`agent_runs`（輸入、事件、interrupt 隨 CASCADE）與沒執行的發布核准（含給賣家的備註草稿；執行過的保留），保留清空 `title`、`last_message_preview` 並設 `deleted_at` 的對話列；送出過的需求版本、給賣家的備註與接受單不動（其餘版本見下一條），之後賣家不能再寫入回價（`RFQ_REQUEST_CLOSED`，§11），買家不能再發布、看回價或接受（NOT_FOUND）。未發布的需求整筆刪除（run、核准、需求與連帶的版本、對話、turn）。鎖順序是送出鎖、run、修訂、需求、對話列。已刪除的重送回成功；不存在（含未發布而已整筆刪除的重送）或不是本人回 NOT_FOUND。刪掉的 run 不再算進每分鐘送出上限，月額度不受影響。
- 沒送給賣家的需求版本（沒有任何發布或已執行的發布核准引用；接受單經發布指到版本）：先刪掉沒有東西依賴的版本（不是現行版本、不是保留版本或核准候選集版本的祖先），其餘清空 `item`、`item_resolution_*` 與 `spec`。刪對話、到期清除與買家可清除的清除共用。賣家讀的是核准引用的版本，不受影響。
- 重送：刪 run 時把 `(buyer_id, client_request_id, deleted_at)` 寫進 `deleted_run_keys`（不含文字）；建 run 時命中回 NOT_FOUND，不建需求、不扣額度。到期清除 job 刪掉超過 24 小時的列；買家可清除的清除刪掉該買家的列。
- 到期清除：每日週期 job（`procurement.expire_conversations_sweep`）處理最後一次活動滿 90 天且下列皆不成立的未刪除對話。最後活動取這些時間的最新者：`conversations.updated_at`、run 建立、發布、選候選（`candidates.selected_at`）、加入比較、接受報價、賣家回覆（`seller_responses.updated_at`）。不得到期的條件：詢價回覆期限（台北日期）還沒過、任一賣家的目前版本報價仍在有效期內（未撤回、未停止寫入）、有訂單個資尚未清除的接受單、買家帳號或任一受邀店家（含店主帳號）被依法保留。每段對話自己一個 transaction，取買家送出鎖、走與 `DeleteConversation` 相同的清除，鎖內重驗條件，不成立就回滾（取消的 run 一併回復）。一段失敗不擋其他段，下次再試。

## 買家停用、可清除與依法保留

- 買家停用（`BuyerDeleted`）只停用與隱藏，不清資料：取消這位買家還沒結束的 run（走 `CancelRun` 的路徑）、排 `procurement.hide_buyer` 把所有需求參考圖改指私有副本並下架公開圖，不等訂單資料清除（`procurement.hide_sweep` 每 15 分鐘補排）。賣家端讀取與回價寫入時直接讀 `buyer.pub_closed_buyers()`：詢價者已關閉（或 `buyer_id` 已匿名）就顯示詢價者已離開、不能再寫入回價。
- 買家端的建立與寫入不鎖買家列：送出、續跑、回答、倒回、找候選、選候選、發布預覽、發布、加入與移出比較以 `buyer.RequireNotClosed` 檢查，停用後拒絕；只有接受回價鎖買家列。檢查通過後才提交的關閉不會被擋：晚寫入的詢價由賣家端的讀取判斷，晚建立的 run 在開始執行前與寫結果前各查一次買家，已關閉就轉 `CANCELLED`（不呼叫模型、不寫結果、不退額度，和買家取消相同），晚寫入的資料在買家可清除後由 `procurement.purge_sweep` 清掉。
- 買家可清除（`BuyerErasable`）排 `procurement.purge_buyer`（`procurement.purge_sweep` 每 15 分鐘補排）：先下架這位買家還公開的參考圖（與 `procurement.hide_buyer` 相同，兩個工作的先後不影響結果）；買家帳號被保留時全部保留；否則先刪 `agent_runs WHERE buyer_id`（輸入、事件、interrupt 隨 CASCADE），依序鎖住修訂與需求才刪對話（順序同發布與接受：修訂、需求、對話），刪除沒執行的發布核准（版本文字與送出鍵見本檔前段），最後把其他表的 `buyer_id` 設 NULL；`agent_runs.buyer_id` 維持 NOT NULL（A9-D31 Q3：發布不建 run）。受邀店家或其店主帳號被保留的需求，發布、核准（含沒執行的）、需求版本與文字、候選集、接受單、需求、參考圖與比較清單保留到解除。
  - 分批：一批最多 100 個需求、各自一個 transaction，每批重讀保留；不掛在需求上的列（送出鍵與額度）在最後一批處理。中途失敗時已提交的批次不回復，其餘由工作重試或 sweep 接著清；批次之間登記的保留留下尚未清的部分（`TestErasingABuyerWithMoreRequestsThanOneBatchCommitsEachBatchAndResumes`）。
- 依法保留也擋到期清除：接受單資料清除（買家帳號、受邀店家）與 run 事件清除（買家帳號）。
