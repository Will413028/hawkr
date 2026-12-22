# procurement 模組的沿用盤點 — 傳輸層、詢價發布鏈與差異

## 傳輸層的沿用盤點

舊 gateway 的 handler 與 gRPC 的機制，以機制為單位。新的對外 API 照〈API 設計規範（Connect）〉；handler 在 A9-3b、3c 掛載，下表的「決定」是 3a 已能從 SSOT 定的部分，「3b／3c 定」的由該步開工時補。

| 沿用的機制 | 必要條件 | 今天是否成立 | 業界在同樣條件下的做法 | 決定 |
|---|---|---|---|---|
| 認證與身分（method policy、metadata 注入身分，M2） | 兩個進程之間要信任邊界 | 否：單體內 session 就是身分 | 入口層從 session 取身分，模組公開 API 收 `buyer.ID`、`store.ID` | Connect interceptor 宣告買家與賣家方法的權限（買家 service 帳號沒有買家角色回 `PERMISSION_DENIED`，不屬於呼叫者的需求、對話、run 回 `NOT_FOUND`，見 proto 檔頭）；買家面的 store 查詢一律帶 `buyer_id` 條件（`GetRequestForBuyer`、`GetRunForBuyer`、`GetPublication`、`ListRevisions` 等；沒有 `buyer_id` 欄的子表經父表 join 或 EXISTS，`ClaimApprovalForExecute` 另檢查 `expires_at`）。免 `buyer_id` 的只有系統內部與賣家面：`MarkOrderCreated`、`MarkOrderFailed`（建單 worker 以 job 引數的接受單 id 定位，買家關閉後接受單的 `buyer_id` 會是 NULL）、`MarkInviteSent`、`MarkInviteFailed`（發送 worker 以邀請 id 定位）、`MarkApprovalSucceeded`（`(id, version, state)` 已是 CAS，擁有者在 `ClaimApprovalForExecute` 驗過；帶 `buyer_id` 的話，BuyerDeleted 把它設 NULL 後核准會卡在 EXECUTING）、`InsertInvite`、`InsertSellerResponse`、`GetSellerResponse`（賣家面，以 `store_id` 定位；A9-3c 起加賣家身分條件）。BuyerDeleted 之後 `buyer_id` 為 NULL，現有的 `GetPublication` 等買家面查詢讀不到已發布的詢價，賣家與系統目前沒有可讀 publication 的查詢：A9-3c 加賣家面查詢（以 invite 的 `store_id` 限定） |
| 錯誤（bizcode 加 CodeMeta，M18） | 舊 REST 契約 | 否 | `ErrorReason` 加 Go 型別 | 全部轉 `ErrorReason`；3b、3c 補註冊表測試 |
| 分頁 | 清單有大小上限 | 成立：`ListConversations` 現有 `page_size` 上限、賣家與買家清單依契約 | keyset 分頁 | `ListConversations` 以 `(updated_at, id)` 排序、`LIMIT`（3b 定 keyset 游標）；其餘清單依 proto |
| 串流與逾時（舊 SSE 加 120 秒單輪上限） | 單體不限串流總時長 | 部分：website 經 Vercel rewrite 上限 120 秒 | server streaming 在 100 秒正常結束，client 以游標續看 | A9-D4、A9-D12：`SubmitTurn` unary、`WatchRun` 單一訂閱；3b 實作，單輪上限 120 秒由單體自己設 |
| 請求大小 | 防止超大輸入 | 成立 | 欄位長度上限寫在契約與 DB CHECK | 買家訊息 2000 字元、`buyer_note` 500 字元；DB 以 `char_length` CHECK 守第二道（`turns.buyer_message`、`rfq_publication_approvals.buyer_note`、`agent_run_inputs.buyer_message`），入口驗證 3b、3c |
| 限流與配額 | 保護 LLM 成本 | 成立 | 計數器加條件 UPDATE | A9-D9：`usage` 一列計數器；每位買家同時進行的輪次等記憶體上限（A9-D18 是助理的）採購的另訂，3b 定 |
| 快取 | 分類樹讀取成本 | 成立 | TTL | 見 B8 列（`resolver.TreeTTL`） |
| trace | 跨程序追蹤 | 否：單體 | 單一 trace | `agent_run_events.trace_id` 不建（沒有讀取者，3b 若要再補） |
| 下游呼叫的逾時與重試 | 外部 provider 要有 deadline | 成立 | 明確 timeout、retry | LLM 走 `internal/platform/llm`（M6）；分類樹讀取 `LoadTimeout`；ordering 建單的 River job 退避與重試用盡（轉 `ORDER_FAILED`）在 3c |

## 詢價發布鏈的沿用盤點（A9-3b-3c，A9-D31 Q3–Q6）

| 機制 | 當時為什麼 | 現在成立嗎 | 從零設計 | 結論 |
|---|---|---|---|---|
| 發布建一個 `PUBLICATION` run 與 `RFQ_PUBLICATION_RESULT` artifact | 買家的 replay 要看到這次發布 | 否：artifact 已刪（A9-D24(5)），快照改讀 `GetLatestPublicationByRequest` | 發布是同步命令，不是 agent run | 不建 run；刪 `run_type` 的 PUBLICATION 與 `agent_runs.publication_id`（Q3） |
| 發布 outbox（INVITE_CREATED／EXTERNAL）與 `rfq_publication_commands` | 跨服務可靠外送；冪等收據 | 否：單體規則 4（M11、S4） | 同 transaction 寫發布、邀請與一則模組事件，投遞由訂閱者做 | `model.RfqPublished` 在 `ExecuteRfqPublication` 的 transaction 內 `events.Publish`；relay 與通知在 A9-3c（Q4）。冪等鍵放在 `rfq_publications` |
| 邀請事件的 relay（`legacy/procurementrelay`）與邀請 `delivery_state` 的寫入者（A9-3c-5，A9-D45(6)） | 舊 outbox worker 先發 MQ、後標邀請 SENT，用盡標失敗；notification 在另一個進程 | 不成立：唯一消費者 notification-service 已刪（A8-7a），通知在單體內由 `rfq_invited` 訂閱者排意圖；通知有沒有送到只記在 notification 的投遞紀錄 | 刪（D30，Will 2026-11-25；A8-3f）：`procurementrelay`、`MarkInviteSent`／`MarkInviteFailed`、補掃、`rfq_publication_invites.delivery_state` 與其 `QUEUED` 部分索引、proto `InviteDeliveryState` 與 `SellerPublicationSummary.delivery_state`（欄位號 4 保留）、CodeMeta `ProcurementRfqInviteDeliveryState`、`procurement.events` exchange 與 `notification.procurement` queue | 領域物件不複製通知的投遞狀態（通知系統的 message log 是唯一紀錄）；賣家在自己的詢價列表只需要看到邀請本身 |
| 核准、確認快照、預覽各存 hash 與 canonical payload 複本，執行時比對存下的 hash | 被參照的列可變 | 否：參照的列不可變（S5） | hash 由不可變的列重算，比對「呼叫端帶來的」與「重算的」 | `internal/rfqhash`（SHA-256 對固定欄位順序的 JSON，原像含 `schemaVersion`）；預覽、執行與讀取端都用 `rfq.compile`／`rfq.SellerFacingHash` 同一個對照（Q5、A9-D35）。接受報價另以現行修訂重算並比對收件地址（`rfq.RequestChanged`，ADR `docs/adr/2026-12-16-rfq-orders-quote-source-and-request-ship-to.md` 2026-12-22 修訂） |
| 受眾與賣家可見內容兩種 hash 各自的原像（預覽範圍與確認快照的 hash 隨 A9-D35 刪除） | 各自獨立演進 | 成立 | 同演算法、各自一個型別，欄位不共用 | `rfqhash` 的 `Audience`、`SellerFacing`；`TestEvery*FieldChangesTheHash`、`TestAssembledSellerHashCoversEveryApprovalAndRevisionField` 守欄位覆蓋 |
| 核准存 `candidate_set_id` 並在執行時重驗（A9-D35 推翻 A9-D29(4) 的「候選集不存進核准」） | 當初的理由是「受眾已凍結在 `_recipients`，有效性在預覽時檢查過」 | 否：這只防到預覽當下，擋不住預覽之後同一版本重新搜尋、產生新的有效候選集 | 同意物件存它同意當時依據的候選集，執行時問它現在還是不是有效的 | 核准存 `rfq_publication_approvals.candidate_set_id`（`ON DELETE SET NULL`：買家關閉刪候選集時，保留的核准不連帶刪除）；`ExecuteRfqPublication` 以 `search.IsEffective` 重驗，失效回 `VERSION_CONFLICT`（`candidate_set`）。受眾 hash 只含有序店家 ID（候選集 ID 不進 hash：它不是賣家看到的內容） |
| EXTERNAL 站外收件人（prospect lane） | vendor portal | 否（A9-D1 刪） | 只有平台店家 | 邀請只有 `store_id` |
| 執行的 `canonical_request_hash` 判斷重送是否同一次請求 | 命令表存雜湊 | 否：沒有命令表 | 重送比對冪等鍵所在實體的欄位 | 比對需求、核准、核准版本、讀到的版本與 payload hash；核准版本存在 `rfq_publications.approval_version`（核准本身成功後版本已前進，不能從核准讀回）。發布預覽的重送另比對區間、補充說明、期限、候選集與受眾 |
| 單一仲裁者：`ClaimApprovalForExecute` 的 CAS（state、version、buyer、`expires_at`） | exactly-one 與零寫入 | 成立 | 同 | 過期、已執行、版本不符都只由這個 UPDATE 判定，Go 不重複檢查；拒絕路徑整筆 rollback，核准維持 PENDING |
| 預覽 15 分、快照與核准各 24 小時、`MaxBuyerNoteLen` 200 | 沿用 | 預覽與快照隨 A9-D35 刪除；核准的 24 小時是業界做法（單一同意物件加單一到期時間），不是限制；補充說明上限依 proto 與 DB CHECK 是 500（proto 勝） | 同 | `rfq.ApprovalTTL`、`MaxBuyerNoteRunes`；`expires_at` 之前有效、等於 `expires_at` 已過期（procurement.md §9） |
| 確認快照與價格預覽（A9-D35 刪除） | 快照原本是「被參照的列可以改，所以要凍結一份複本」；預覽是「伺服器先算總額給買家看」 | 否：參照的列已不可變（S5）；總額只是買家的單價區間乘版本數量，沒有外部價格，沒有會變舊的東西；快照的 `expires_at` 舊碼與新碼都沒人讀 | 可改的草稿（需求現行版本）加一個不可變、會到期、只能執行一次的同意；試算是不寫入的計算 | 刪 `ConfirmRfqSnapshot` RPC、`confirmed_rfq_snapshots` 與 `price_previews` 表；核准存單價區間與 `buyer_note`，賣家可見內容由核准組出；`AcceptSellerQuote` 改比對賣家實際收到內容的 hash（ADR `2026-11-23-seller-facing-hash-supersedes-snapshot-hash`） |

### 舊分支到新契約的對照（A9-3b-3c，A9-D35 後）

| 舊分支 | 新契約 | 守門 |
|---|---|---|
| 價格預覽：clientRequestId 必填、冪等命中 | 刪：試算不寫入，沒有冪等鍵（A9-D35） | `TestPreviewPriceComputesTheTotalAndWritesNothing` |
| 價格預覽：revision ≠ expected（STALE_REVISION） | ABORTED／VERSION_CONFLICT，conflictTarget `request_revision` | `TestPreviewPriceBranches` |
| 價格預覽：range 不合法（FAILED_PRECONDITION BUYER_REQUESTED_RANGE_REQUIRED） | INVALID_ARGUMENT，欄位 `buyer_requested_range.lower_bound_amount`／`upper_bound_amount`，先於版本檢查（新契約以 proto 註解為準） | `TestPreviewPriceBranches`、`TestCheckInputReportsEachInvalidInputOnItsField` |
| 價格預覽：有單位數量卻算不出（QUANTITY_UNIT_UNCONVERTIBLE） | FAILED_PRECONDITION，無 reason（只剩溢位） | `TestPreviewPriceOverflowIsAFailedPreconditionWithoutAReason`、`TestTotalReportsOverflow` |
| 價格預覽：`referenceBasis`（GRAM 每 1000） | 同 | `TestPreviewPriceBasisAndTotalByRequirement`、`TestBasis` |
| 價格預覽：沒有單位（舊程式留空的計價基準） | FAILED_PRECONDITION／REQUIREMENT_NOT_READY（SSOT 沒寫，取最窄的擋法） | `TestPreviewPriceRequirementWithoutAUnitIsNotReady` |
| 價格預覽：送達縣市欄位 | 刪（Q6）；賣家看到的送達地區取需求版本的地區代碼 | proto |
| 價格預覽：不屬於買家的需求 | NOT_FOUND（含已刪除的對話） | `TestPreviewPriceBranches` |
| 需求狀態不是 REQUIREMENT_READY 或 MATCHING（舊程式不查） | FAILED_PRECONDITION／REQUIREMENT_NOT_READY；試算、發布預覽與執行都查（A9-D35(5)） | `TestPreviewPriceRequiresAReadyOrMatchingRequest`、`TestPreviewPublicationRequiresAReadyOrMatchingRequestAndAUnit`、`TestExecuteRequiresAReadyOrMatchingRequest` |
| 確認快照：buyer_note 過長（200）、冪等、過期、預覽不符 | 刪（A9-D35）；補充說明移到發布預覽，INVALID_ARGUMENT 欄位 `buyer_note`，上限 500 字、先去頭尾空白，先於版本檢查 | `TestPreviewPublicationStoresTheRangeAndTheTrimmedNote`、`TestPreviewPublicationValidatesInputsBeforeTheRevisionCheck` |
| 發布預覽：revision ≠ expected | VERSION_CONFLICT `request_revision` | `TestPreviewPublicationStaleBranches` |
| 發布預覽：快照不屬於買家、snapshot.request／revision 不符（APPROVAL_STALE） | 刪：沒有快照（A9-D35） | — |
| 發布預覽：沒帶候選集或候選、候選重複 | INVALID_ARGUMENT，指向該欄位（含重複的索引） | `TestAudienceShape`、`TestPreviewPublicationShapeErrorsPointAtTheField` |
| 發布預覽：候選集不屬於買家或這個需求（舊：INVALID_ARGUMENT） | NOT_FOUND（與 ToggleSelection 一致） | `TestPreviewPublicationDirectBranches` |
| 發布預覽：候選集不是需求現行版本的（舊：`set.RequestRevisionID` ≠ active） | 改成有效候選集檢查（A9-D29(4)）：VERSION_CONFLICT `candidate_set`；核准存候選集，執行時重驗（A9-D35(4)） | `TestPreviewPublicationDirectOnlyAcceptsTheEffectiveCandidateSet`、`TestExecuteDirectRechecksTheEffectiveCandidateSet` |
| 發布預覽：候選不在候選集裡 | INVALID_ARGUMENT，欄位 `selected_candidate_ids[i]` | `TestPreviewPublicationDirectBranches` |
| 發布預覽：候選身分解析失敗（Internal） | 不存在：候選只有 `store_id`（NOT NULL、CHECK > 0） | schema |
| 發布預覽：回價期限格式 | handler 以 `google.type.Date` 驗證日曆日期，INVALID_ARGUMENT | `TestDateFromProto` |
| 發布預覽：回價期限早於今天（舊程式不查） | INVALID_ARGUMENT，欄位 `response_deadline`；今天以營業時區（台北）算，執行時再查一次（回 `publication_approval` 衝突，因為 Execute 請求沒有這個欄位） | `TestPreviewPublicationResponseDeadlineIsBoundedByTodayInTaipei`、`TestDeadlinePassedUsesTheTaipeiCalendarDay`、`TestExecuteRechecksTheResponseDeadlineInTaipei` |
| 發布預覽：冪等鍵撞到不同核准（IDEMPOTENCY_KEY_CONFLICT） | INVALID_ARGUMENT，欄位 `client_request_id`；內容相同回同一份核准；比對含區間、補充說明與候選集本身，期限在首次呼叫後過了也照回放 | `TestPreviewPublicationRejectsTheSameKeyWithDifferentContent`、`TestPreviewPublicationReplayIsNotBlockedByADeadlineThatPassedSinceTheFirstCall` |
| 執行：命令重送回原發布 | `Replayed` 為 true，不重複建邀請與事件（先於其餘檢查，過期核准也回放） | `TestExecuteReplaysTheFirstPublicationWithoutNewInvitesOrEvents` |
| 執行：同鍵不同內容（ErrPublicationCommandConflict） | INVALID_ARGUMENT，欄位 `client_request_id`；比對含 `approval_version` | `TestExecuteRejectsTheSameKeyWithDifferentContent`、`TestExecuteReplayComparesTheApprovalVersion` |
| 執行：revision ≠ expected | VERSION_CONFLICT `request_revision` | `TestExecuteStaleBranchesLeaveTheApprovalPending` |
| 執行：核准 CAS 失敗（版本、狀態、已執行）、核准不是這個需求的、payload hash 不符 | VERSION_CONFLICT `publication_approval` | `TestExecuteRejectsAnApprovalWhoseVersionMatchesButIsNotPending`、`TestExecuteRejectsAnApprovalVersionThatIsNotTheOnePreviewReturned`、`TestExecuteAnApprovalThatWasAlreadyExecutedIsAVersionConflict`、`TestExecuteStaleBranchesLeaveTheApprovalPending` |
| 執行：approval.revision ≠ active（舊：STALE_REVISION） | VERSION_CONFLICT `publication_approval`（核准凍的版本已過時） | `TestExecuteStaleBranchesLeaveTheApprovalPending` |
| 執行：核准過期（APPROVAL_STALE） | VERSION_CONFLICT `publication_approval`，核准維持 PENDING；`expires_at` 當下已過期 | `TestExecuteAnExpiredApprovalIsAVersionConflictAndLeavesItPending`、`TestExecuteApprovalExpiryBoundary` |
| 執行：DIRECT 受眾名單是空的／hash 不符 | 名單空：VERSION_CONFLICT `publication_approval`；hash 不再存，名單即來源，沒有「存下的 hash 不符」 | `Service.ExecutePublication` |
| 執行：核准不屬於買家 | NOT_FOUND（舊：CAS 失敗統稱 stale；新契約 not-owned → NOT_FOUND） | `TestExecuteStaleBranchesLeaveTheApprovalPending` |
| 執行：UnknownAudienceMode、PublicationNotFound（Internal） | 不存在：沒有受眾模式（A9-D44 之後受眾只有指定對象，欄位與列舉已刪），發布與核准在同 transaction 建立 | schema |
| 執行：建 ledger run 與 artifact | 不建（Q3） | `TestExecuteCreatesThePublicationOneEventAndNoRun` |
| 執行：invite 與 outbox 同 transaction | invite 與 `RfqPublished` 事件同 transaction；任何一步失敗全部還原 | `TestExecuteIsAtomicWhenTheEventSubscriberFails`、`TestExecuteIsAtomicWhenAnInviteInsertFails`、`TestExecuteConcurrentRetriesCreateOnePublicationAndOneEvent` |


整合測試（`-tags integration`）只寫、沒有在本機跑，待 CI。

## 賣家端的沿用盤點（A9-3c-1、A9-3c-2，A9-D44、A9-D45）

| 機制 | 必要條件 | 今天是否成立 | 從零設計 | 結論 |
|---|---|---|---|---|
| 讀取詳情時建回價身分列（舊 `ensureIdentity`） | 之後的寫入需要列 | 否：契約標 NO_SIDE_EFFECTS，列只有寫入需要 | 第一次寫入才建（`EnsureSellerResponse` 從邀請列 SELECT，只有被邀請的店插得進去） | 讀取不建列（`TestReadsCreateNoRows`）；Decline 也走同一條 |
| 回價身分列的列版本 CAS（舊 `seller_responses.version`） | 串行賣家與買家的寫入 | 否：新 schema 沒有該欄 | `SELECT … FOR UPDATE` 鎖身分列，與 `AcceptSellerQuote` 的 `LockSellerResponseForBuyer` 鎖同一列 | 寫入先鎖店家列（`LockNotRetired`）再鎖身分列（seller 在 procurement 之下）；`TestSubmitAndAcceptSerializeOnTheResponseRow` |
| 「已停止寫入」的儲存狀態（舊 `PUBLICATION_CLOSED`、`OTHER_WON`） | 有寫入者 | 否（S6 只留 `DECLINED`） | 由列推導，不存 | 已婉拒、需求有 ACTIVE 接受單、買家已刪（發布列 `buyer_id` 為 NULL）、`response_deadline` 已過（台北時區當日結束）、需求在發布後已變更（`rfq.RequestChanged`）；婉拒本身不受後四者限制；建單失敗解除 live 鎖後重新可寫（A9-D45(3)）。已知：不同店之間沒有互鎖，另一家店在接受提交的同時改價，改價版本會成為沒有讀取者的版本，無害 |
| 撤回與婉拒的 command 表（`reason_code` 存在 command 列） | 冪等與稽核 | 否（S4） | 目標狀態的方法，`reason_code` 存在身分列 | `withdrawn_reason_code`、`write_closed_reason_code`（去頭尾空白、最多 64 字、空字串存 NULL，登記在 `trimmedColumns`）；`withdrawn_version` 是單值：版本 1 撤回後送出版本 2 再撤回，版本 1 顯示 SUPERSEDED，買家端只看目前版本，不處理 |
| 版本表的 `outside_buyer_requested_range` 欄 | 讀取時用 | 否：買家端與賣家端都對核准區間現算（A9-D35(2)） | 不存 | 欄位刪除（migration `procurement_seller_side`）；賣家回應的 `outside_buyer_requested_range` 由 `quote.OutsideRange` 算 |
| 草稿 JSONB 無上限 | 形狀不固定 | 部分：形狀不固定，但大小必須有界 | 文字欄沿用正式回價的字數上限，整份 jsonb 文字 ≤ 16 KiB（只有 DB CHECK 量，違規對成 INVALID_ARGUMENT／`Draft`；Go 序列化與 jsonb 文字的位元組數不同，不在 Go 重算） | `NormalizeDraft` 去頭尾空白、驗列舉、負數與處理天數值域；`handling_days`（工作日，1–30）在 proto 是 `optional`，草稿可不填、正式送出必填 |
| 冪等重送的比對 | 重送不被判成已提交 | 成立 | 先於出版本、停止寫入與版本檢查 | 比對 `quote.PayloadHash`（`rfqhash.SellerResponse`，A9-D36）；數量正規化成三位小數、時間取 UTC 微秒，送出時算的 hash 才等於讀回來算的 |
| `publication_version`、`expected_publication_version` | 重發 | 否：沒有重發，版本恆為 1 | 日後有重發才有意義 | 先留（契約欄位）；目前只有 `expected_seller_facing_payload_hash` 實際有效，版本檢查只是形式 |
| 賣家可見內容的 hash 取法 | 與買家端同一份 | 成立 | `rfq.SellerFacingOf`（純函式，不載入受眾名單） | 賣家端與 `compile` 共用，不另寫一份 |
| 賣家能力檢查 | 停權的店不能回價 | 成立 | 模組內 `seller.Authorize`（`CAP_MARKETING`），handler 只推導店家 | 讀取在查詢前，寫入在 transaction 內鎖店家列後讀店家此刻狀態；宣告表 `httpapi/sellerprocurement/declaration.go` |

## 發布時的店家檢查與建單的沿用盤點（A9-3c-3、A9-3c-4，A9-D45(1)(4)、A9-D19 S6）

| 機制 | 必要條件 | 今天是否成立 | 從零設計 | 結論 |
|---|---|---|---|---|
| 發布時不查封鎖與營業中（舊服務沒有這個檢查，新行為） | 搜尋時過濾過的候選，到發布之間不會變 | 否：預覽與執行之間可以隔 24 小時，店家可能封鎖買家或打烊 | 同意物件凍結受眾，執行時重驗受眾仍可發布；失敗不透露誰封鎖 | `rfq.Service.Blocks`、`Open`（重用 `candidate` 的兩個 port，分批由根套件的 `blockingStores`、`openStores` 做）；預覽與執行都查，任何一家不合整筆 VERSION_CONFLICT（`candidate_set`），訊息與候選集失效相同；讀取失敗不放行；沒給 port 發布回組裝錯誤 |
| 舊建單 outbox（`order_provisioning_outbox`，`pkg/outbox.Worker`，5 次、退避 1 分到 1 小時） | 要可靠呼叫 ordering | 否：單體規則 4、5 | River job 在 tx 外呼叫 | `provisioning.Worker`（kind `procurement.order_provisioning`），`quote.OrderMaxAttempts` 5 次，退避用 River 預設（推論，未量測）；`Accept` 同 tx 排入並記下 `order_job_id` |
| `acceptance_id` 當 ordering 的冪等鍵（Java `orders.acceptance_id BIGINT`，A9-D45(1)） | Java 側以 BIGINT 唯一索引去重 | 成立到 ordering 搬進單體（B8） | ordering 在單體內就直接用接受單的 UUID | `buyer_quote_acceptances.order_ref BIGINT GENERATED ALWAYS AS IDENTITY UNIQUE`，只用在 `CreateRfqOrder`，隨 B8 刪欄；舊值域是 TSID（約 10^17），identity 從 1 起，並行期不撞鍵（推論） |
| 用盡重試後 outbox 列轉 failed 的 `OnTerminalFailed` hook（RETRY_EXHAUSTED） | 要有人把接受單標失敗 | 成立；單體的 `platform/jobs` 沒有 discard hook | 在 worker 內判斷最後一次嘗試，另有對帳保底 | `Work` 在 `Attempt >= MaxAttempts` 且錯誤是暫時性時先 `MarkOrderFailed`（解除 live 鎖）再回錯；關機取消不標失敗；標記本身失敗時留給 `provisioning.Reconciler` |
| 建單 job 死了的保底（舊服務靠 outbox claim lease 重領） | job 可能被丟棄、取消、救援丟棄，或 worker 沒標就結束 | 成立（A9-D22 同類） | 對帳掃 CREATING_ORDER，以 job 狀態判斷 | `provisioning.Reconciler`（每分鐘）：job 已 discarded、cancelled、completed 卻沒收尾或不存在，標 `ORDER_JOB_LOST`；為此需要 `order_job_id`（同 `agent_runs.job_id`）；每筆在持有接受單 advisory lock（`pg_try_advisory_xact_lock`，`TryLockOrderProvisioning`）的 transaction 內呼叫 ordering 並記下結果，必要條件：對帳可能重疊（多 pod、上一輪還在跑），沒有鎖時一個記下訂單、另一個把同一筆標成失敗；拿不到鎖就略過；代價：外部呼叫期間佔一條連線，由唯一的週期 job 限制成一條；沒有專屬的鎖競爭測試 |
| 回應分類：500 可重試，`FulfillmentCommerceModelUnknown`、`PlatformCollectionNotConfigured` 分成別的原因，其餘終態 | lane 與平台代收設定由 ordering 回報 | 部分：WISH_POOL 刪除後只剩平台 lane（A9-D44），單體不依賴 `go-pkg` 的 bizcode | 只分成功、可重試、終態；原因細節留在 log | `provisioning.Classify`：500 與傳輸錯誤重試，其餘非 0 碼與「成功卻缺訂單號或付款期限」終態 `ORDER_SERVICE_REJECTED`；9504、9505 不再單獨成因（原因不對外顯示，`order_failure_reason` 沒有讀取者，細節在 log） |
| 品名取自確認快照的 canonical payload（`ComposeRfqOrderLineName`） | 快照存在 | 否（A9-D35 刪快照） | 由需求版本與被接受的報價版本組出 | `GetOrderBasis` 取需求版本的品項（解析標籤優先）、報價版本的數量（`trim_scale` 去尾零）與單位，`provisioning.ItemName`；組不出是終態 `ITEM_NAME_UNAVAILABLE`，不用 sentinel |
| 外部 lane 的結算店（`PROCUREMENT_SETTLEMENT_STORE_ID`）與 lane 分歧 | 站外業者 | 否（A9-D1、A9-D44 刪） | 賣方就是被接受的店 | 不搬；`CreateRfqOrder` 的 lane 固定 `PLATFORM`（`internal/app` 轉接） |
| 買家已刪時的建單 | 舊服務的讀取一律帶買家範圍 | 否：BuyerDeleted 後 `buyer_id` 為 NULL（S10） | 沒有買家就不建單 | 直接標 `BUYER_DELETED`、不呼叫 ordering |
| 並行期單一生效者 | 舊 ai-service 到 A9-6 仍處理建單 | 已結束：A9-6 刪除舊服務與它的路由 | 同 | 單體是建單與邀請事件唯一的生效者：`internal/app` 的 `assembleWorkerGraph` 登記 `Module.AddOrderWorkers` 與 `OrderPeriodicJobs`，並以 `procurementOrders` 提供 `Deps.Orders`（`TestWorkerAssemblyRegistersRiverKindsPeriodicsAndDistinctConsumers` 透過 River client 驗證實際 job kinds），serve 與 worker 訂閱 `RfqPublished` 的 relay、worker 登記 relay 與補掃（`TestProductionLifecycleEventsRespectLockOrder`） |

標失敗之前再呼叫一次（A9-D45(1) 補充，Will 2026-11-24）：最後一次嘗試與 reconciler 在標 `ORDER_FAILED` 之前，先用同一個 `order_ref` 再呼叫一次 `CreateRfqOrder`；舊 order-service 對 `acceptanceId` 冪等（`OrderService.createRfqOrder` 回既有訂單），所以回應遺失而單已建好時取回訂單、標 `ORDER_CREATED`，不再有「標失敗後買家再接受而多一張訂單」。再呼叫仍失敗才標失敗（最後一次嘗試 `RETRY_EXHAUSTED`、reconciler `ORDER_JOB_LOST`）。回 `replayed` 時以 `GetOrderForAfterSales` 核對買家與店家：`order_ref` 從 1 起算，可能撞上舊 `orders.acceptance_id` 的別人的單，不符就標 `ORDER_SERVICE_REJECTED` 並以 error 記錄；買家與店家都相同但屬於別張單的撞號無法由回應判斷（`TestProvisionRejectsAReplayedOrderOfAnotherBuyerOrStore`、`TestLastAttemptRecallRecoversAnOrderWhoseResponseWasLost`、`TestReconcilerRecallsOrderingBeforeMarkingFailed`）。

## 與 ai-service 的差異

資料沒有搬移（系統從未上線），schema 是新的 baseline。每一項對外看得到或 schema 上的差異一行。

- 表：31 張收斂為 21 張業務表（A9-3a 曾建 4 張 ADK session 表，A9-D26 刪除）；刪 7 張（`conversation_commands`、`rfq_publication_commands`、`rfq_publication_outbox`、`seller_response_commands`、`order_provisioning_outbox`、`agent_run_commands`、`usage_reservations`），`candidate_selections` 併入 `candidates`，`answer_patches` 改為 `turns`。
- ID：自己的實體 UUIDv7（`uuid`），`buyer_id`、`store_id`、`order_no` 維持舊值；原本的 TSID BIGINT 不保留。
- 表名：加 `procurement.` schema 前綴、去掉 `procurement_` 前綴。
- 沒有 EXTERNAL lane、`prospect_id`、站外業者驗證四欄（A9-D1）；`candidate_leads`（AD4）、`controller_kind`（AD12）不建；`run_type` 刪 `QUOTE_APPROVAL`。
- 候選：無 `display_name`、`seller_name`、`logo_key`、`store_code`、`brand_*`（S9）；`selected`、`selected_at` 在 `candidates`（S11）；無 `policy_version`、lease、`fencing_token`（S1）。
- 需求：無 `active_revision_id`、`version`、`branch_id`、`slots_hash`、`slots_json`（slots 改九個具名欄位，S2、S3）；`revision.status` 只有 `ACTIVE`、`SUPERSEDED`。
- 對話：無 `adk_session_id`；`turns` 取代 `answer_patches`，訊息原文是具名欄位。
- 輪次（A9-D33）：`turns.turn_result`（TurnResult 的 wire JSON，NOT NULL）。必要條件：SubmitAnswer、Rewind 不經 run（A9-D31），重送沒有 run 事件可回放，重算會因 planner 或文案改動而與第一次不同；所以任何來源的 commit 都寫它，重送回放它。業界：Stripe idempotency key、AIP-155 存第一次回應。重送的比對是同需求、同來源、同欄位（`turns.command_slot`）、同買家回答、同讀到的版本（結果版本的前一號）。`command_slot`（A9-D34）存 SubmitAnswer 回答或 Rewind 倒回的欄位，其他來源 NULL；必要條件：不經 run 的指令重送要比對欄位，略過的回答沒有 `buyer_message`、`turn_result.question` 是下一題，兩者都帶不住欄位。CHECK 只能要求 REWIND 必填、LLM_EXTRACT 必空，因為 `source = 'ANSWER'` 也含 ResumeRun 的回答（欄位在中斷上）。SubmitAnswer 的輪次必帶 `command_slot` 是程式的不變量（DB 無法強制，由 integration 測試守）；ResumeRun 的回答 NULL，SubmitAnswer 不回放它。
- 略過已有值的選填欄（A9-3b-3b）：SubmitAnswer 對已填的 PACKAGING、BUDGET_PER_UNIT 送 `skip` 仍把它記進 `skipped_slots` 並寫一個內容不變的新版本；舊 ai-service 同（`services/ai-service/internal/procurement/usecase/answer.go:98-103` 的略過只擋必填與報價必填欄，不看現有值），照搬、不加拒絕。
- 版本祖先（A9-D33(3)）：`parent_revision_id` 是內容祖先而不是被取代者；Rewind 的新版（來源 REWIND）內容同目標版、祖先是目標版（git 在舊 commit 上開分支、LangGraph time travel），不重新啟用舊版；取代順序由 `revision_no` 與現行表示。目標沿祖先鏈計算：最近一個改動該格的版本的祖先，所以再倒回同一格會繼續往前退。沒有可倒回的內容回 FAILED_PRECONDITION，不加 ErrorReason。
- SubmitAnswer 只收確定性回答（A9-D33(1)）：選項、數量、略過、對到唯一末層的品項文字；提問卡與中斷永遠由 run 擁有（業界：LangGraph interrupt、OpenAI `required_action` 屬於 run／thread）。UNIT、ITEM_DISAMBIGUATION、ITEM_RESOLUTION 不是回答的欄位。
- 詢價：核准、發布無 hash 與快照複本、無 `candidate_set_policy_version`、`price_preview_version`；核准存 `candidate_set_id`（A9-D35，`ON DELETE SET NULL`）；沒有確認快照與價格預覽兩張表（A9-D35）；hash 由 Go 重算，S3、S5；接受單無 `version`、`request_hash`、`lane`。
- 狀態值收斂（S6）：發布 `PUBLISHED`；`write_closed_reason` 只有 `DECLINED`；接受單 `state` 為 `ACTIVE`、`ORDER_FAILED`（新增，A9-D19 修訂：建單失敗解除 live 鎖）；邀請沒有投遞狀態欄位（A8-3f，D30）。proto `PublicationState` 刪 `SUPERSEDED`、`CANCELLED`。
- 回價：版本無驗證欄位與 hash 複本；賣家回價身分列無 `buyer_id`、`version`；品相欄位（品級、檢驗備註）已換成選填 `spec_note`（A9-D44）；`conversion_basis` 仍是契約欄位。
- run：無 `controller_kind`、`version`、`domain_ref_type`、`domain_ref_id`（改 typed 外鍵）；`agent_run_inputs` 無 `retention_class`、`input_schema_version`，買家原文是具名欄位；`agent_run_events` 主鍵改 `(run_id, seq)`、無 `schema_version`、`trace_id`；`agent_run_interrupts` 無 `expires_at`、`response_schema_version`（3b 確認是否有寫入者）、`run_artifacts` 無 `domain_ref_*`、`updated_at`。
- 額度：`usage.usage_count` 改名 `used`，條件 UPDATE，無預約表（A9-D9）。只有 TURN 扣額度，`agent_runs.quota_period_start` 可為 NULL，退款只在非 NULL 時做（A9-D24(3)）。
- 每買家上限（A9-D24(6)）：進行中數與每分鐘送出數都對 `agent_runs` 計數，在買家的 advisory lock 內；舊 ai-service 的記憶體計數不搬（多 pod 與重啟會各算各的）。沒有「同需求一個進行中」的唯一索引：既有的 integration fixture 會對同一個需求種多個進行中的 run，而買家鎖已序列化同買家的送出（需求只屬於一位買家）。
- 回答中斷改回答成功才解決（A9-D26，取代 A9-D24(7) 的重新開放）：回答 run 失敗或取消不做還原，中斷與提問的 run 維持原狀；`RESUMED` 狀態、`resumed_into_run_id`、`resolved_by_child_run_id`、`reopenParent` 已刪。每個需求最多一筆 PENDING 中斷（部分唯一索引），提問的 run 被取消或取代時中斷轉 CANCELLED。
- RESOLVED 的中斷不記解決它的 run：重送回放看回答 run 的 `interrupt_id`，沒有讀取者需要反查，所以不留 `resolved_by_run_id`。
- 買家關閉：新增 `BuyerDeleted` 訂閱者，刪買家資料、匿名保留賣家可見的紀錄（S10）；ai-service 沒有任何刪帳處理。
- 候選同義詞：不沿用 851 筆農產別名與 `synonyms` map，空表起步（S8、AD3）。
- 變動：`procurement.proto` 的 `Candidate.display_name` 與沒有寫入者的 `PublicationState` 值刪除（上線前不留 `reserved`）。
- run 帳本的 integration test（A9-3b）：`internal/run/run_integration_test.go` 與 `procurement_integration_test.go` 的 R4 兩支，要 Postgres，待推後 CI。
- run 帳本外鍵（A9-D20 R4）：維持 CASCADE（A9-D31 Q3 刪了 `publication_id`）；BuyerDeleted 的 `run` 步驟排在第一（`TestRunsAreDeletedBeforeEveryOtherStep`）。
- 已決（A9-3b-2f）：`RunFinished.localized_message` 已刪除改為 `reserved`（A9-D30：失敗文字由 client 依 `failure_reason` 以共用文案目錄呈現，伺服器不填）。
- 待決（A9-3b 留下）：`Executor` 與 handler 接上後登記 `run.Dispatcher`、`run.Submitter`、`run.Canceller`（A9-3b-2）；`JobQueue` 的 River 實作（`CancelJob` 回傳取消後的 job 狀態）在 A9-3b-2 一併做；job 被 River 取消而 run 不在 CANCEL_REQUESTED 時一律標 `WORKER_LOST`（A9-D22 沒寫）。
- 待刪（手寫 TTL 快取）：`resolver` 的手寫快取在 catalog 搬進單體（B8）時刪除，改用模組 API，見 B8 列。
- 守門：`retention` 的清單由 `TestRetentionCoversEveryBuyerIdTable` 對 schema 檢查（含 `buyer_id` 的表必須登記或明列豁免與理由）。
