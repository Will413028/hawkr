# im/internal/write

寫入路徑：送出、已讀、內容下架的訂閱者。

## 不變量

- 訊息可被 `moderation` 的內容下架措施（`CHAT_MESSAGE`）下架：生效中的下架存在 `im.content_takedowns`（每則訊息至多一列），讀取述詞 `hidden` 只看它。建立與解除在呼叫方 transaction 依 id 升序鎖訊息列，核對寄件方是措施的店家或買家（不符回 `TakedownContentError`），對可見度改變的訊息發 NOTIFY。守門：`TestStoreChatTakedownTombstonesAndRevokeRestores`、`TestTakedownRejectsAMessageThatIsNotTheMeasureStores`、`TestABuyerTakedownRefusesAStoreMessage`。
- 送出冪等：`SendInput.RequestID`（必填、UUIDv4）；鍵是 `UNIQUE (conversation_id, sender_kind, request_id)`（`messages_request_key`）。重送判定（`MessageByRequest`）在對話解析與授權之後、守門 G1–G5 之前：回第一次寫入的那則（同 ID、seq），不配 seq、不 NOTIFY、不發事件、不排 job、不碰 staged 圖片；Type 不同或文字正規化後不同回 InvalidInput 指向 `RequestID`（圖片只比 Type）。
- 送出冪等的並行：以入口的 advisory lock 序列化（B1-D26）：Send 的 transaction 第一句 `LockSendRequest`（`pg_advisory_xact_lock`，鍵是 (買家, 店家, 寄件方, request_id) 的雜湊，不在鎖序裡），取得後在 transaction 內重做重送判定，之後才取守門鎖、`Confirm` 圖片、`AllocateSeq`、寫入；輸家等贏家提交後走重送判定回第一則，不會先撞到 `Confirm` 的 token 認領（B1-D23）。
- 送出冪等的快速路徑與最後防線：transaction 外另有一次重送判定當快速路徑，只因守門在 transaction 外而重送不能被之後才發生的封鎖擋下。`messages_request_key` 唯一鍵留作最後防線，撞到回 Internal，沒有重試迴圈。守門：`TestConcurrentSameRequestIDWritesOnce`、`TestConcurrentSameRequestIDImageSendsConfirmOneAsset`。
- 買家寄件在寫入 transaction 內檢查 `buyer` 的買家限制（店家寄件不查）。守門：`TestRestrictedBuyerCannotSendButTheStoreCanStillReply`。
