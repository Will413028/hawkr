# 採購對話的刪除與到期清除

「§」指 `backend/docs/modules/procurement.md` 的章節。

- `DeleteConversation`：同一個 transaction 依序取買家送出鎖、`Canceller.CancelAllOfRequest`（需求還沒結束的 run，含等待輸入的，逐個走 `CancelRun` 的路徑，買家取消不退額度）、鎖需求的現行修訂、需求與對話列、刪除附件（`procurement/general-goods.md`「參考圖」），再清文字（ADR `docs/adr/2026-12-24-assistant-chat-retention.md`）：已發布的需求刪除 `turns`、`agent_runs`（輸入、事件、interrupt 隨 CASCADE）與沒執行的發布核准（含給賣家的備註草稿；執行過的保留），保留清空 `title`、`last_message_preview` 並設 `deleted_at` 的對話列；詢價的需求版本、給賣家的備註與接受單不動，之後賣家不能再寫入回價（`RFQ_REQUEST_CLOSED`，§11），買家不能再發布、看回價或接受（NOT_FOUND）。未發布的需求整筆刪除（run、核准、需求與連帶的版本、對話、turn）。鎖順序是送出鎖、run、修訂、需求、對話列。已刪除的重送回成功；不存在（含未發布而已整筆刪除的重送）或不是本人回 NOT_FOUND。刪掉的 run 不再算進每分鐘送出上限，月額度不受影響。
- 到期清除：每日週期 job（`procurement.expire_conversations_sweep`）處理最後一次活動滿 90 天（`conversations.updated_at`，且沒有更晚建立的 run）且下列皆不成立的未刪除對話：詢價回覆期限（台北日期）還沒過、任一賣家的目前版本報價仍在有效期內（未撤回、未停止寫入）、有訂單個資尚未清除的接受單。每段對話自己一個 transaction，取買家送出鎖、走與 `DeleteConversation` 相同的清除，鎖內重驗條件，不成立就回滾（取消的 run 一併回復）。一段失敗不擋其他段，下次再試。
