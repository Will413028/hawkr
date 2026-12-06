# procurement 模組行為規格

本文是單體 `procurement` 模組行為的唯一來源。目前有資料層與 run 帳本（第 2 節）：買家採購（RFQ）與賣家報價；採購的另一半（賣家回報價）也在這裡。

## 1. 範圍與公開介面

- 來源是 ai-service；搬遷決定見 ADR `docs/adr/2026-11-19-ai-service-monolith-scope.md`（邊界 A9-D3）與 `docs/adr/2026-11-20-ai-service-a9-execution-decisions.md`（其餘 A9-D 編號）。
- 依賴：ordering、catalog、buyer、seller；不依賴 notification（notification 依賴 procurement，方向見 `internal/arch/modules.go`）。
- 公開介面與行為隨 A9-2 到 A9-4 的實作補上。

## 2. run 帳本與串流（A9-3b）

- 送出（`run.Submitter`）在同一個 transaction：以 `(buyer_id, client_request_id)` 冪等建 run（重送回第一次的 run，內容不同回 INVALID_ARGUMENT，不再扣額度）、`ConsumeUsage` 扣一次額度（用完回 RESOURCE_EXHAUSTED／`AGENT_MONTHLY_QUOTA_EXCEEDED`，run 一併回滾）、寫輸入與 `run_accepted` 事件、排入 River job（`MaxAttempts` 1）。只有 TURN 的送出取代同一個需求（`request_id`）裡等待輸入的 run（A9-D23(2)）：它們轉 CANCELLED（不退額度）、PENDING 中斷轉 CANCELLED，進行中的回答 run 一併要求取消；其他 run 類型不動它們。取消、取代、`settleFailure`、reconciler 依同一個鎖順序：提問的 run、中斷、回答的 run；回答 run 的提交順序於 CLARIFICATION_RESUME executor 接上時定。模組內的完整順序是「買家送出鎖→run→中斷→版本列→需求列」：送出之後鎖 run 的路徑一律先鎖 run，TURN 與 CANDIDATE_SEARCH 的提交在 run 之後依序鎖現行版本列（取代現行版本）、再由條件式 UPDATE 鎖需求列；兩者順序相同，才與彼此串行而不互鎖。額度的上限與期間由呼叫端依買家方案給。
- worker（`run.Dispatcher`）領走 QUEUED（條件式 UPDATE）、呼叫 `Executor`（LLM 與 provider 呼叫在 transaction 外）；執行失敗標 FAILED 並退回額度：job 的 ctx 被關機或 Timeout 取消（不是買家取消）是 `WORKER_LOST`，其餘候選搜尋 `SEARCH_FAILED`、其他 `TURN_PIPELINE_ERROR`（executor 回 `run.FailureError` 時用它帶的原因，例如 TURN 的 `MODEL_UNAVAILABLE`）；已要求取消的收斂到 CANCELLED。已終結或已被刪除（BuyerDeleted）的 run 再派一次不動作。送出時同一個對話裡等待輸入的舊 run 在同一個 transaction 轉 CANCELLED（不退額度，A9-D23）。
- 事件：序號由 run 列配發，run 是否還活著由 River job 的狀態決定，不看 `updated_at`；狀態轉終態與 `finished` 事件在同一個 transaction，所以看得到終態就讀得到結尾。串流只有一個結尾事件 `finished`（帶狀態，失敗時帶失敗原因；成功、失敗、取消都以它收尾），送出後結束；串流中途 run 被刪除回 NOT_FOUND。每條最長 `Window`（100 秒）。cursor 是事件序號的十進位字串。
- 保留：run 結束 7 天後（`RetentionPeriod`）由每小時的週期 job 刪事件並把 `min_available_seq` 推到 `last_event_seq + 1`。需要的第一筆事件（cursor + 1）小於 `min_available_seq` 回 `REPLAY_CURSOR_EXPIRED`（含從頭開始但事件已清掉）；cursor 大於 `last_event_seq` 回 `REPLAY_CURSOR_AHEAD`。
- 狀態轉換：唯一的守衛函式（公開入口 `Ledger.Transition`，`Ledger.Interrupt` 與回答的提交點共用同一個內部轉換），允許的邊 QUEUED→RUNNING、CANCEL_REQUESTED、FAILED；RUNNING→WAITING_FOR_INPUT、SUCCEEDED、FAILED、CANCEL_REQUESTED；CANCEL_REQUESTED→CANCELLED、FAILED；WAITING_FOR_INPUT→SUCCEEDED（只由回答的提交點寫）、CANCELLED（沒有逾時，interrupt 不設到期）；其餘是終態，終態吸收，之後的事件寫入回 `ErrRunTerminal`。公開的 `Transition` 拒絕轉入 WAITING_FOR_INPUT（只能經 `Interrupt`，要同時有中斷）與 WAITING_FOR_INPUT→SUCCEEDED（只在回答的提交點，要同時解決中斷）。
- job：每個 run 一個 River job（同交易排入，job id 存在 run，`MaxAttempts` 1，Timeout 2 分，River 的 `RescueStuckJobsAfter` 3 分）；ResumeRun 開普通的回答 run 與新 job。取消＝轉 CANCEL_REQUESTED 並在同交易取消 job，executor 收到 ctx 取消後轉 CANCELLED；River 回報 job 已是 cancelled（還沒被領走）的同交易直接轉 CANCELLED；等待輸入的 run 沒有 job，直接轉 CANCELLED；買家取消不退額度。
- reconciler：每分鐘，只看 QUEUED、RUNNING、CANCEL_REQUESTED 的 run，逐列交易、錯誤記錄後繼續，讀 River job 的狀態：job discarded 或不存在標 FAILED／`WORKER_LOST` 並退額度；job 已完成而 run 未終態（executor 違約）標 FAILED 並退額度；CANCEL_REQUESTED 且 job 已取消、完成、discarded 或不存在轉 CANCELLED（不退額度）；job 還在進行中略過；WAITING_FOR_INPUT 沒有 job，不對帳。每個終態轉換同交易寫 `finished`。沒有時間門檻。
- 共用 listener：一條專用連線 `LISTEN procurement_run`，通知只是提示，事件以資料庫為準；訂閱先於讀取，之後不漏；重連後喚醒全部訂閱者。**每程序上限 500 條訂閱**（`run.MaxSubscriptions`），超過回 RESOURCE_EXHAUSTED。500 是推論值：連線數與訂閱數無關，上限擋的是 goroutine、channel 與每次通知的事件查詢。
- run 類型與額度（A9-D24）：只有 TURN 扣額度；CANDIDATE_SEARCH 與回答中斷的子 run（CLARIFICATION_RESUME）不扣。`agent_runs.quota_period_start` 只在扣額度時有值（CHECK：`run_type = 'TURN'` 等價於它非 NULL），所有退款路徑（Dispatcher 失敗、reconciler 的 WORKER_LOST 與違約、`FailAndRefund`）都經 `Ledger.FailAndRefund`，只在它非 NULL 時退。不寫 run 產出（沒有 artifact 表）。
- 每買家上限（A9-D24(6)）：同時進行中的 run 最多 2、每分鐘送出最多 10（`run.Limits`，零值取預設），同一個需求同時只有一個進行中的 run（先檢查需求，再檢查買家的進行中數）。進行中指 QUEUED、RUNNING、CANCEL_REQUESTED，WAITING_FOR_INPUT 不算（沒有 job、不佔 LLM 與 worker，算進去會讓買家被自己放著的提問擋住新的送出）。檢查在送出的 transaction 內、同一位買家的 advisory lock（`LockBuyerSubmits`）之下，對資料庫計數，所以多 pod 並發也不超過；每分鐘數用 `agent_runs.created_at`（含子 run）而不是記憶體計數，避免重啟或多 pod 時各算各的。買家的進行中已滿或每分鐘已滿回 RESOURCE_EXHAUSTED（帶 retry-after），同需求已有進行中回 FAILED_PRECONDITION／`PROCUREMENT_RUN_IN_PROGRESS`。冪等重送在上限檢查之前回放，不受上限擋。
- 回答中斷（`Submitter.Resume`）：回答成功才解決中斷（A9-D26）。送出只建回答 run（`interrupt_id` 指向所答的中斷、CLARIFICATION_RESUME、不扣額度、新 job、以 `(buyer, client_request_id)` 冪等），不解決中斷也不動提問的 run，提問的 run 維持 WAITING_FOR_INPUT。提交點在 `Ledger.Transition`：回答 run 轉 SUCCEEDED 或寫入自己的新中斷（`Ledger.Interrupt`）的同一個 transaction 內，被回答的中斷轉 RESOLVED、提問的 run 經一般守衛轉換由 WAITING_FOR_INPUT 轉 SUCCEEDED（寫 `finished`）；鎖順序提問的 run、中斷、回答的 run（提交點與取消都照這個順序，回答 run 轉換前先鎖提問的 run 與中斷）。提交時中斷已不是 PENDING（提問的 run 在回答期間被取消）回 `ErrInterruptNotPending`，整個提交回滾，回答 run 留在原狀態由 executor 標失敗。回答 run FAILED 或 CANCELLED 不做任何還原：中斷仍 PENDING、提問的 run 仍等待，買家用新的 `client_request_id` 再答。重送：同 `client_request_id` 回放（不論回答 run 的狀態）；回答進行中新的 `client_request_id` 回 `PROCUREMENT_RUN_IN_PROGRESS`（同需求單一進行中 run）；成功後回 `APPROVAL_ALREADY_RESOLVED`；中斷已被取消或提問的 run 不在等待輸入回 `RUN_NOT_ACTIVE`；別人的中斷回 NOT_FOUND，不另設 `interrupt_id` 唯一索引。
- 回答中斷的入口（`Module.ResumeRun`，A9-D30）：輸入是 `ClarificationResponse` 的 `OptionID`、`FreeText` 加中斷與 `ClientRequestID`。同步檢查形狀（不讀分類樹）：`OptionID` 與 `FreeText` 恰一個、文字去空白後非空且不超過 2000 字元、選項在該中斷 payload 的卡上，不合回 INVALID_ARGUMENT 並指出欄位（`OptionID`、`FreeText`），不新增 ErrorReason、不建 run；之後依上一條建回答 run（輸入存 `agent_run_inputs`：文字回答存 `buyer_message`、選項回答存 `option_id` 且 `buyer_message` 為空字串，CHECK 要求恰一個），立即回傳 run ID 與當下狀態，不等結果（`ResumeRunResponse.result` 已 `reserved` 刪除（A9-D30），client 用 WatchRun 或 GetRuntimeSnapshot）。
- CLARIFICATION_RESUME executor（`turn.AnswerExecutor`，只需要分類樹，不呼叫模型）：`ApplyAnswer` 套用到中斷 payload；解析成功寫 `source = ANSWER` 的新版本（存 `item_resolution_category_id`）與輪次（買家訊息是選項標籤或文字原文），經 TURN 的 commit 到 SUCCEEDED 或新的中斷；答案被拒（`OutcomeInvalid`）run 以 `ANSWER_REJECTED` 失敗，中斷維持 PENDING、不還原；不扣額度。TURN 與回答 run 共用的 commit 在 transaction 開頭先 `Ledger.LockAskingOf`，回答 run 的鎖順序因此是提問的 run、中斷、回答的 run。
- 中斷（`Ledger.Interrupt`）：同一個 transaction 寫 `turn_result` 事件（可省）、把 RUNNING 的 run 轉 WAITING_FOR_INPUT（回答 run 在此提交所答的中斷）、再新增 PENDING 的 CLARIFICATION 中斷（payload 是接續的唯一狀態）。`agent_run_interrupts.request_id` 加部分唯一索引，每個需求最多一筆 PENDING。狀態 PENDING／RESOLVED（回答成功）／CANCELLED（提問的 run 被取消或被同需求的新一輪 TURN 取代，同交易轉，不佔索引；正在回答它的 run 在同交易要求取消，同 CancelRun 的路徑：CANCEL_REQUESTED 並取消 job，job 已死直接 CANCELLED）；`closed_at` 是離開 PENDING 的時間。讀取只認 WAITING_FOR_INPUT 的 run 的 PENDING 中斷（`OpenInterruptForRun`、`OpenInterruptForRequest`），並回 `Processing`：有回答它的 run 在 QUEUED、RUNNING 或 CANCEL_REQUESTED 時為真（讀取模型呈現「處理中」，否則「等回答」）。
- 執行者登記：`Dispatcher.Executors` 依 run 類型登記；領到沒有登記執行者的類型，記 log 並依該類型的 pipeline 失敗收斂（TURN 退額度，其餘不退），不留在 RUNNING 等 reconciler。接線：`internal/app` 的 `addProcurementWorkers`（worker 角色）登記執行 run 的 worker、reconciler 與清除；`startProcurementHub`（serve 角色）啟動共用 LISTEN；兩個角色的 `newProcurement` 都給 job client。
- BuyerDeleted：先刪 `agent_runs WHERE buyer_id`（輸入、事件、interrupt 隨 CASCADE），再把其他表的 `buyer_id` 設 NULL；`agent_runs.buyer_id` 維持 NOT NULL（A9-D31 Q3：發布不建 run，`agent_runs` 沒有 `publication_id`）。

## 3. TURN 執行（A9-3b-2c）

- executor（`internal/turn`）由 `procurement.New` 在給了 `Deps.LLM` 與 `Deps.Taxonomy` 時登記（只給其中一個 panic；`Executors` 已有 TURN 的項目則保留）。worker 角色的 `internal/app` 給採購用的 `llm.Procurement` 與 catalog 的 `Categories`（平台分類，ID 是 UUID，名稱用繁體中文）轉成的分類樹；serve 角色不執行 run，不給。
- 一輪：一次模型呼叫（`internal/extract`：Gemini 走 response schema、DeepSeek 走強制 tool call；買家訊息截 2000 rune；單次 30 秒、含退避總預算 70 秒，呼叫內最多重試一次，只對逾時、429、5xx、連線層錯誤、格式錯誤與 ErrorCode 為 OTHER／MALFORMED_FUNCTION_CALL（輸出不明或壞掉）；4xx、停用與安全類 ErrorCode（SAFETY、PROHIBITED_CONTENT、RECITATION、BLOCKLIST、SPII、MAX_TOKENS、content_filter）不重試；抽取結果不做簡轉繁）→ 套用欄位 → 品項變更或未解析時查分類樹 → 規劃與渲染 → 單一 transaction 提交。模型沒有給出可用答案（含重試用盡）一律失敗並退額度：逾時、429、5xx 用盡是 `MODEL_UNAVAILABLE`，其餘（含帶 ErrorCode 的回應用盡後）`TURN_PIPELINE_ERROR`；空抽取是成功。沒有降級。
- 提交：新版本（`request_revisions`，品項解析存 `item_resolution_category_id`，BUYER_DESCRIBED 為 NULL）、`turns`、需求狀態、對話預覽與自動標題（`品項｜縣市`，40 rune，只在 `title_source = 'AUTO'` 時寫）、`turn_result` 事件與 run 的終態轉換同一個 transaction；等待輸入時改寫中斷（`InterruptInput.ID` 由呼叫端預先產生，事件內的 `interrupt.interrupt_id` 等於它）。
- 需求狀態：依齊全與否在 CLARIFYING 與 REQUIREMENT_READY 之間；需求在 MATCHING 時，只有品項解析改了才退回，其餘（數量、單位、縣市、交期、預算等）維持 MATCHING，因為候選搜尋只用品項解析當輸入（A9-D29(2)）。
- 語系：送出時存進 `agent_run_inputs.locale`（`ZH_TW`／`EN`），executor 用它渲染伺服器句子。
- 事件：TURN 只有 `run_accepted`、一個 `turn_result`、`finished`；不發 step 與 activity。

## 4. 候選搜尋（A9-3b-2d，A9-D29）

- 開始：`Module.StartCandidateSearch`（`internal/search` 的 `Starter`），經 `run.Submitter` 的送出路徑，在買家的送出鎖之內同一個 transaction 先驗證需求屬於買家且狀態允許（別人的需求不因對方有進行中的 run 而洩漏），再檢查同需求的進行中 run 與買家上限，最後讀現行版本並建候選集（不鎖需求列）（指向需求當下的現行版本）與 `CANDIDATE_SEARCH` run 並排入 job。需求不屬於買家回 `NOT_FOUND`；需求不在 `REQUIREMENT_READY` 或 `MATCHING`（或現行版本沒有品項解析）回 `FAILED_PRECONDITION`／`REQUIREMENT_NOT_READY`；同需求已有進行中 run 回 `PROCUREMENT_RUN_IN_PROGRESS`；每買家上限同 TURN；不扣額度；Start 不改需求狀態；CANDIDATE_SEARCH 沒有買家訊息，不寫 `agent_run_inputs`（executor 不讀它），重送只比對需求與 run 類型。冪等以 run 的 `(buyer_id, client_request_id)` 為準，重送回同一個 run 與它的 `candidate_set_id`，內容不同回 `INVALID_ARGUMENT`。
- executor（`internal/search`）由 `procurement.New` 在給了 `Deps.Search`（商品搜尋 port）時登記，必須同時有 `Deps.Sellers` 與 `Deps.Taxonomy`（否則 panic）；worker 角色的 `internal/app` 以 catalog 的 `ListPublicProducts` 實作商品搜尋（只含 ACTIVE 且店家此刻可曝光的商品）。
- 輸入只取自候選集所指需求版本的品項解析：`CATEGORY_CONFIRMED` 用分類 ID、不帶關鍵字；`BUYER_DESCRIBED` 用解析的 `Label` 當關鍵字。搜尋前以分類樹確認已確認的分類仍是末層：一律用 `Resolver.LeafAsOf(分類 ID, notBefore)`，`notBefore` 是候選集所指版本的 `created_at`：快取樹開始讀取的時間早於 `notBefore` 或已超過 TTL 時同步重讀（不論快取答案是肯定或否定），只有夠新的樹才能判定分類失效；拿不到這樣的樹回錯誤，run 以 `SEARCH_FAILED` 收斂，不清解析。
- 翻頁：只取上架商品、依銷量（`SALES`）排序、每頁 50 筆、keyset 翻頁（`Searcher.Page` 收上一頁回的不透明游標，第一頁給空字串）；每頁處理後累計不重複且通過過濾的店，滿 20 家（`candidate.MaxStores`）、最後一頁（回應沒有下一頁游標）或翻滿 5 頁（`candidate.MaxPages`）即停；任一頁失敗整次搜尋失敗。一店只留第一次出現的商品（`source_id` 是商品 ID），`rank` 從 0 起依出現順序。20 與 5 是推論值。
- 過濾（transaction 外，fail-closed）：先 `candidate.KeepOpen`（只收 seller 判定可公開曝光的店），再排除封鎖這位買家的店（`seller.StoresBlockingBuyer`，依 `seller.MaxBatchSize` 分批）；「滿 20 家」以過濾後計。任一讀取失敗即搜尋失敗。
- 提交（單一 transaction）：`LockRun`（取消搶先時整筆回滾）→ 鎖現行版本列（`LockActiveRevision`）並確認它的 ID 仍等於候選集的 `request_revision_id`（不等回錯誤，run 以 `SEARCH_FAILED` 收斂、需求狀態不動）→ 寫各候選 → 需求轉 `MATCHING`（條件式 UPDATE 鎖需求列，順序在版本列之後）（來源 `REQUIREMENT_READY` 或 `MATCHING`）→ run 轉 `SUCCEEDED`。零結果也是成功。外部呼叫（搜尋、店家狀態、封鎖、分類樹）都在 transaction 外。
- 失敗原因：搜尋或過濾失敗、版本已變、提交失敗是 `SEARCH_FAILED`（CANDIDATE_SEARCH 不扣額度，沒有額度可退）；已確認的分類不再是末層是 `ITEM_CATEGORY_UNAVAILABLE`：同一個 transaction 寫一個清掉品項解析的新版本（品項文字保留）、需求轉 `CLARIFYING`、run 轉 `FAILED`，executor 回傳 nil。
- 事件：只有 `run_accepted` 與終態轉換寫的 `finished`，不發 step 與 activity。
- 有效的候選集：需求在 `MATCHING` 時最新一筆 run 成功的候選集；重搜後新候選集從未勾選開始。候選不存事實：符合與需向賣家確認的事實讀取時由需求現行版本組出（`reply.CandidateFacts`：有品項→符合「品項」；預算、數量、縣市、交期有值→各一筆需向賣家確認），`facts_time` 是這次搜尋完成的時間。讀取端與 `ToggleSelection` 由 A9-3b-3 接。

## 5. 讀取模型 GetRuntimeSnapshot（A9-3b-2e，A9-D30）

- `Module.GetRuntimeSnapshot(buyerID, conversationID)`（`internal/snapshot`）在一個唯讀 REPEATABLE READ 快照內讀齊；對話不存在、已刪除或屬於別的買家回 NOT_FOUND。回傳 `model.RuntimeSnapshot`（對應 `GetRuntimeSnapshotResponse`，狀態、角色、類型是 proto enum 值名去掉前綴的代碼）。
- 訊息：每一輪（`turns`，依時間）拆成買家與助理兩則，空的不出；買家訊息的 ID 是該輪的 `client_request_id`，助理訊息的 ID 是輪次 ID（等於 `turn_result.message_id`）；回答中斷的一輪，買家訊息是答案（選項標籤或文字）。`steps` 不填。
- `runs`：目前需求的 run，新到舊，最多 20 筆，不分頁；`last_cursor` 是 `last_event_seq` 的 cursor；`terminal` 依狀態。`active_run_id`：需求目前 QUEUED、RUNNING 或 CANCEL_REQUESTED 的最新一個 run（等待輸入的 run 不算），沒有時不填。
- `open_confirmation`：`OpenInterruptForRequest` 的 PENDING 中斷，問題取自 payload 的 `question`，`processing` 為真代表有回答它的 run 進行中。
- `published_rfq`：需求最新一次發布（`published_at` 新到舊）的 ID、版本、時間、受眾數（核准凍結的受眾列數）、邀請數與 `seller_facing_hash`；`seller_facing_hash` 由發布的核准與它凍結的需求版本以 `rfq.SellerFacingHash` 重算，與 `ExecuteRfqPublicationResponse.seller_facing_payload_hash` 同值（A9-D35）。

## 6. SubmitTurn（A9-3b-2f，A9-D13、D24、D26）

- 入口 `Module.SubmitTurn`（`internal/turn.Submitter`）：輸入是買家 ID、選填的 `RequestID`、訊息、`ClientRequestID`（冪等鍵）與語系；回需求 ID、對話 ID 與這一輪 TURN run 的 ID，立即回傳，結果從 WatchRun 取得。handler 的 `request_id` 接受任何有效 UUID（伺服器以 UUIDv7 建需求），空字串表示新建；`client_request_id` 必須是 UUIDv4。
- 訊息去頭尾空白後不得為空、不得超過 2000 字元（`MaxMessageRunes`，與 `agent_run_inputs.buyer_message` 的 CHECK 一致），不合回 INVALID_ARGUMENT，欄位 `Message`。
- 沒有 `RequestID`：在同一個 transaction 新建需求與對話（兩者 ID 都是 UUIDv7）；之後送出若失敗（額度、買家上限、同需求進行中），需求與對話一起回滾，不留空需求。
- 有 `RequestID`：需求不存在、屬於別的買家或需求沒有（未刪除的）對話都回 NOT_FOUND。
- 額度：transaction 內先取買家的送出鎖（`LockBuyerSubmits`）、解析需求與對話（含重送偵測），非重送才讀買家模組的有效權益（`Deps.Entitlements`，沒給時 SubmitTurn 回內部錯誤，不當成不限額；重送不讀，所以買家關閉或權益讀取失敗時重送仍回放），然後經 `run.Submitter` 建 run、扣一次額度、排入 job；額度用完、買家上限、同需求進行中依 `run.Submitter.Submit`。
- 重送同一個 `ClientRequestID`：回第一次的需求、對話與 run，不再建需求、不再扣額度；沒指定 `RequestID` 時沿用第一次的，指定了別的需求或內容不同回 INVALID_ARGUMENT（指定的需求不存在、不屬於買家或沒有對話則回 NOT_FOUND，先於內容比對）；重送時對話已被刪除回 NOT_FOUND（與非重送路徑一致）。

## 7. 讀取與對話管理（A9-3b-3a，A9-D31 Q7–Q9）

- `GetSnapshot(buyerID, requestID)`（`snapshot.Reader.GetByRequest`）以需求為鍵：現行版本的欄位（`slots.FromRevision`）、`MissingRequired`、run、進行中的 run、待回答的中斷與最新的發布結果。需求不存在、不屬於買家，或它的對話已被買家刪除回 NOT_FOUND（契約沒寫刪除對話後需求能否由 request_id 讀取，這裡取較保守的 NOT_FOUND）。`PublishedRfq.SellerFacingHash` 與 `GetRuntimeSnapshot` 相同，由發布的核准與它凍結的需求版本重算（`rfq.SellerFacingHash`，SHA-256 對固定欄位順序的 JSON），與發布預覽、執行回的是同一個值。
- `GetConversationMessages` 與 `GetRuntimeSnapshot` 的訊息同源（`snapshot.messagesOf`）。
- `ListConversations`：keyset `(updated_at DESC, id DESC)`，走索引 `conversations_buyer_active`；`page_size` 0 是 20、超過 50 以 50 計、負數與壞 `page_token` 回 INVALID_ARGUMENT（欄位 `page_size`、`page_token`）；token 是 `(updated_at 微秒, id)` 的 base64url JSON，不透明。
- `RenameConversation`：去頭尾空白後 1 到 40 字元、不含 `\n`、`\r`，否則 INVALID_ARGUMENT（欄位 `title`）；DB 的 `conversations_title_check` 同為 40。目標狀態的方法，不建收據。
- `DeleteConversation`：同一個 transaction 依序取買家送出鎖、`Canceller.CancelAllOfRequest`（需求還沒結束的 run，含等待輸入的，逐個走 `CancelRun` 的路徑，買家取消不退額度）、軟刪除對話；已發布的詢價與接受單不動。已刪除的重送回成功，不存在或不是本人回 NOT_FOUND。
- `GetCandidateSearch(buyerID, requestID, runID, locale)`（`search.Reader`）：run 不存在、不是本人、不是 CANDIDATE_SEARCH 或不屬於該需求回 NOT_FOUND。候選集在建 run 時就建好，所以每個狀態都有 `CandidateSetID`；只有 SUCCEEDED 有候選（事實由需求現行版本讀取時組出，`FactsAsOf` 是 run 完成的時間），FAILED 帶失敗原因，其餘狀態只回狀態。店家卡片在 httpapi 組（`seller.Module.StoreCards`）；沒公開過的店沒有卡片，候選照列、不設 `store`。

## 8. 需求編輯（A9-3b-3b，A9-D31 Q1–Q2、A9-D33）

- `ToggleSelection`（`search.Selector`）：目標狀態的方法，重送結果相同。同一個 transaction 鎖需求列，需求不屬於本人、對話已刪除、候選集不屬於這個需求或候選不在候選集裡回 NOT_FOUND；候選集不是有效的候選集（需求不在 MATCHING，或不是最新一筆成功搜尋的候選集）回 ABORTED／`VERSION_CONFLICT`，`conflictTarget` 是 `candidate_set`。
- `SubmitAnswer`、`Rewind`（`turn.Direct`）同步、不建 run、不扣額度。transaction 內依序鎖買家的送出、現行版本、需求列；先看重送（輪次存在才回放），再守衛：待回覆的中斷 FAILED_PRECONDITION／`APPROVAL_PENDING`、同需求進行中的 run `PROCUREMENT_RUN_IN_PROGRESS`、讀到的版本不是現行版本 ABORTED／`VERSION_CONFLICT`（`conflictTarget` 是 `request_revision`）；需求不屬於本人或沒有對話 NOT_FOUND。分類樹讀取在 transaction 外。
- 重送回放 `turns.turn_result`，位元組與第一次相同；同一個 `client_request_id` 內容不同（需求、來源、回答、欄位（`turns.command_slot`）、讀到的版本任一不同，或鍵已被 run 用掉）回 INVALID_ARGUMENT（`client_request_id`）。
- SubmitAnswer 的欄位：ITEM（文字，須唯一對到一個末層分類，否則 INVALID_ARGUMENT `free_text`）、QUANTITY（數字文字與單位選項至少一個；缺的一邊現況要已有）、PACKAGING、BUDGET_PER_UNIT（整數文字）、DELIVERY_CITY（選項或文字）、DELIVERY_DATE（文字）。選項只認 `planner.BuildFor` 的白名單；略過只給可略過的欄位（PACKAGING、BUDGET_PER_UNIT），記進 `turns.skipped_slots`；值被 `slots.Apply` 拒絕不是錯誤，記在 `TurnResult.rejected`。
- Rewind 的欄位同上（UNIT 視同 QUANTITY）。新版本內容同目標版，問題是倒回那一格（`planner.BuildFor`），連續選填計數歸零；需求狀態依 `nextStatus`：MATCHING 時品項解析變了才退回。

## 9. 詢價發布鏈（A9-3b-3c，A9-D31 Q3–Q6，A9-D35）

詢價鏈是「可改的草稿（需求現行版本）＋唯一一個不可變、會到期、只能執行一次的發布核准」。沒有確認快照與價格預覽（A9-D35 刪 `ConfirmRfqSnapshot`、`confirmed_rfq_snapshots`、`price_previews`）。

- 三支方法（`internal/rfq`）。寫入的兩支（發布預覽、執行）各自一個 transaction，依序鎖現行版本與需求列（順序同 `turn.Direct`）；`PreviewRfqPrice` 是純計算，在唯讀快照內讀、不鎖、不寫。三支共同的檢查（`settle`）依序是：需求不屬於本人或對話已刪除 NOT_FOUND；讀到的需求版本不是現行版本 ABORTED／`VERSION_CONFLICT`（`conflictTarget` 是 `request_revision`）；需求狀態不是 `REQUIREMENT_READY` 或 `MATCHING`（與 `search.Start` 同一個判斷，`search.Searchable`）FAILED_PRECONDITION／`REQUIREMENT_NOT_READY`。狀態改變不產生新版本，所以預覽與執行都要查。輸入檢查（區間、補充說明長度、受眾形狀、期限是合法日期）先於任何讀取與鎖，所以輸入錯誤不會被過時的版本蓋掉。
- `PreviewRfqPrice`：區間下界與上界是正整數且下界不大於上界（INVALID_ARGUMENT）；需求沒有單位（算不出計價基準）FAILED_PRECONDITION／`REQUIREMENT_NOT_READY`；GRAM 以每 1000 計價，其餘每 1；有數量時總額 = 單價 × 數量 ÷ 計價基準四捨五入到元，溢位 FAILED_PRECONDITION（無 reason）；沒有數量不設總額。標 `NO_SIDE_EFFECTS`，沒有冪等鍵、沒有到期。
- `PreviewRfqPublication`：輸入是需求現行版本、買家的單價區間與補充說明（去頭尾空白，上限 500 字元）、受眾與回價期限。先驗輸入，再先看冪等鍵（核准上 `(buyer_id, client_request_id)`，命中就回第一次的核准，先於需要讀取的檢查；內容含需求、讀到的版本、區間、補充說明、期限、候選集 ID 與受眾，不同回 INVALID_ARGUMENT（`client_request_id`）），然後：回價期限早於今天（營業時區，`twtime.Day`，台北）INVALID_ARGUMENT（`ResponseDeadline`，期限就是今天不算過）；版本與狀態檢查；需求沒有單位 `REQUIREMENT_NOT_READY`。候選集不屬於本人的這張需求 NOT_FOUND；不是有效的候選集（同 `ToggleSelection`，`search.IsEffective`）`VERSION_CONFLICT`（`candidate_set`）；候選不在候選集裡 INVALID_ARGUMENT（`selected_candidate_ids[i]`）；受眾依選擇順序凍結店家 ID。受眾只有指定對象（A9-D44 刪除公開池）：發布時凍結的邀請列是賣家可見性的唯一依據；受眾裡有封鎖這位買家或不是營業中的店（`rfq.Service.Blocks`、`Open`；執行時對核准凍結的受眾再查一次）整筆 `VERSION_CONFLICT`（`candidate_set`），訊息與候選集失效相同、不透露是哪一家；查詢失敗不放行，回一般錯誤（A9-D29(5)、A9-D45(4)）。核准存單價區間、補充說明、回價期限與 `candidate_set_id`；賣家可見內容（`compile.go` 的 `assemble`）由核准的這些欄位加上它對應的不可變需求版本組出，兩個 hash 由此重算。
- 核准的有效期：`ApprovalTTL`（24 小時）。核准在 `expires_at` 之前有效，等於 `expires_at` 的那一刻起已過期（`ClaimApprovalForExecute` 是 `expires_at > now`，`TestExecuteApprovalExpiryBoundary` 鎖住邊界）；planner 讀「未過期的待執行核准」也是同一個邊界。
- `ExecuteRfqPublication`：重送（鍵已有發布）先於其餘檢查，回第一次的發布（`replayed`），不再建邀請與事件；內容含需求、核准、`approval_version`（存在發布上）、讀到的版本與 `payload_hash`，不同回 INVALID_ARGUMENT（`client_request_id`）。其後：版本與狀態檢查；核准不屬於本人 NOT_FOUND；核准是別的需求的、`ClaimApprovalForExecute` 的 CAS（PENDING、版本、有效期）沒命中、核准凍的需求版本已不是現行版本、核准的回價期限已早於今天（營業時區，執行時再查一次）、`payload_hash` 不等於重算的賣家可見內容 hash、受眾名單是空的，都回 `VERSION_CONFLICT`（`publication_approval`）；`candidate_set_id` 已不是有效的候選集（`search.IsEffective` 重驗，A9-D35 推翻 A9-D29(4) 的「候選集不存進核准」）回 `VERSION_CONFLICT`（`candidate_set`）。任何一個拒絕都整筆 rollback，核准維持 PENDING（領取一起還原）。成功時同一個 transaction 寫發布（不建 run）、依受眾順序寫 QUEUED 的邀請、把核准標 SUCCEEDED、發 `RfqPublished` 事件（含每個邀請）；任何一步失敗全部還原。`procurement.New` 要求 `Deps.Events`，沒給 panic。
- planner 的詢價階段（`turn.loadPrior`）讀需求最新的、未過期的 PENDING 核准：對應現行版本且這一輪沒有改內容是「待核准」（`PUBLICATION_APPROVAL_REQUIRED`），有核准但對應的不是現行版本或內容變了是「過期」（`RFQ_RECONFIRM_REQUIRED`），沒有是無。「已試算」階段（`PRICE_PREVIEW_AVAILABLE`）刪除：試算不再存，沒有可以讀的訊號。
- hash（`internal/rfqhash`）：SHA-256 對固定欄位順序的 JSON，原像含 `schemaVersion`（`rfq_publication_approvals.schema_version`、`rfq_publications.schema_version`），欄位集合依版本分派，不認得的版本回錯誤；受眾、賣家可見內容各一個原像型別。賣家可見內容的 hash 是 `AcceptSellerQuote` 比對的對象（`expected_seller_facing_hash`，3b-3d 實作），原像涵蓋賣家看到的全部欄位，`TestEverySellerFacingFieldChangesTheHash` 與 `TestAssembledSellerHashCoversEveryApprovalAndRevisionField` 守住（ADR `2026-11-23-seller-facing-hash-supersedes-snapshot-hash`）。

## 10. 賣家回價的比較與接受（A9-3b-3d，A9-D31 Q10–Q12，A9-D35(3)，A9-D36）

回價的寫入者（賣家送出、撤回、婉拒）在 A9-3c；3b-3d 只讀回價列，測試直接寫表。實作在 `internal/quote`。

- `ListSellerResponses`：每位賣家只列目前版本（`latest_version > 0`；撤回的目前版本照列、標 `WITHDRAWN`），依回價身分列的 `(created_at DESC, 回價 ID DESC)` keyset 分頁（身分列不可變，賣家改版不會讓列換位置；token 是上一頁最後一列的 `(created_at, id)`）。`page_size` 0 是 50、超過 100 以 100 計，負數與壞 token 回 INVALID_ARGUMENT（`page_size`、`page_token`）；發布不存在、不屬於本人或不屬於這張需求回 NOT_FOUND。查詢本身也帶擁有者條件（經發布的 `buyer_id`）；擁有者的守門是先讀發布（`GetPublication` 帶 `buyer_id`）。status 由列推導（撤回、被取代、過期、進行中），可否接受：已撤回 `WITHDRAWN`、被新版取代 `SUPERSEDED`、過期 `EXPIRED`；其餘（進行中）在賣家沒停止寫入、這張需求沒有進行中的成交時是 `ACCEPTABLE`，否則 `INELIGIBLE`。`outside_buyer_requested_range` 對發布核准凍結的單價區間現算：報價數量的單位與需求的計價單位（`rfq.Basis`）相同時，區間依報價數量等比放大（整數運算、四捨五入到元，與 `rfq.Total` 同規則，數量不必是基準的整數倍），貨款（不含運費與稅）與放大後的區間比；單位不同（`conversion_basis` 是自由文字，讀不出換算）或數量不是正的有限數時不標示；表上的 `outside_buyer_requested_range` 欄不讀。`payload_hash` 是 `rfqhash.SellerResponse`（A9-D36）。店家卡片在 httpapi 組。
- `PutShortlistEntry`：回價不屬於本人這張需求、或沒有這個版本回 NOT_FOUND，版本號不是正數回 INVALID_ARGUMENT；同一則回價換版本時覆蓋舊版本（唯一鍵 `(request_id, seller_response_id)`）。`DeleteShortlistEntry`：需求不屬於本人回 NOT_FOUND（`GetRequestForBuyer`），其餘冪等，以回價為單位移除，回被移除那一筆掛的版本（不在清單時回請求帶的版本），`present` 都是 false。
- `AcceptSellerQuote`：版本號與 `expected_seller_facing_hash` 必填。同一個 transaction：先以冪等鍵找第一次的接受單（內容含需求、回價、版本、hash，相同回第一次的結果與 `replayed`，不同回 INVALID_ARGUMENT `client_request_id`），再鎖回價身分列（`FOR UPDATE`，不屬於本人 NOT_FOUND），依序檢查：目前版本不是期望的版本、或該版已撤回 → ABORTED／`seller_response`；賣家已停止寫入 → `RFQ_RECIPIENT_CLOSED`；版本過了 `valid_until`（等於不算過）→ `RFQ_RESPONSE_EXPIRED`；`expected_seller_facing_hash` 與伺服器從這次發布的核准與核准凍結的需求版本重算的 `rfq.SellerFacingHash` 不符 → ABORTED／`publication`（不比對任何存下的 hash，也不是 ID 加 hash）。通過後寫接受單（成交價取自被接受的那一版，接受單記下 `seller_facing_hash` 與 `rfqhash.SellerResponse` 的 hash），撞冪等鍵時回放、撞 live 鎖時回 `RFQ_CHECKOUT_ALREADY_ACTIVE`（既有接受單已有訂單時 metadata `orderNo`）；`RFQ_ALREADY_AWARDED` 已從契約刪除（A9-D31 Q11）。接受單寫入成功的同一個 transaction 排入建單的 River job（`OrderProvisioningArgs{AcceptanceID}`，kind `procurement.order_provisioning`）：接受單的唯一索引就是排入的閘門（重送走回放不再排入），所以 job 層不設唯一鍵；排入時 `MaxAttempts` 為 `quote.OrderMaxAttempts`（5），並把 job ID 記在 `order_job_id`；排入不需要已註冊的 worker（serve 角色的 jobs client 是 insert-only）。
  - worker（`internal/provisioning`）在 tx 外組出品名（需求版本的品項加被接受版本的數量與單位）、以接受單的 `order_ref`（identity 欄，只當舊 ordering 的冪等鍵，A9-D45(1)）呼叫 `CreateRfqOrder`：成功記下訂單號與付款期限，500 與傳輸錯誤重試，其餘非 0 碼、成功卻缺訂單號或付款期限、組不出品名、買家已刪都直接標 `ORDER_FAILED`；標 `ORDER_FAILED` 同時解除 live 鎖，買家可再接受（同家或別家）。只有明確拒絕或傳輸失敗才能標失敗（A9-D45 補充，2026-11-24）：最後一次嘗試與 reconciler 在標之前先用同一個 `order_ref` 再呼叫一次（舊 ordering 對它冪等，回應遺失而單已建好時取回既有訂單），仍是暫時性失敗才標 `RETRY_EXHAUSTED`（reconciler 標 `ORDER_JOB_LOST`）。回 `Replayed` 的訂單要經 `OrderParties` 驗證：買家與店家都對、狀態是待付款（`0`）、回應的付款期限還沒過，否則不採用，標 `ORDER_SERVICE_REJECTED` 並以 error 記下命中的訂單號（舊 order-service 的 `orders.acceptance_id` 可能已有同值的別人的單或已取消的單）。「已拿到訂單號但記不進去」（確認既有訂單失敗、寫入暫時失敗）是獨立的結果：絕不標失敗，留在 `CREATING_ORDER` 等重試或 reconciler。終態答案已知但標記沒寫成時，之後只重試標記、沿用那個原因，不再呼叫 ordering；最後一次的再呼叫期間關機（context 被取消）不標失敗，job 逾時則用新的 context 收尾。`provisioning.Reconciler` 是 job 死了的保底：週期 job 以 River 唯一鍵（kind 加未結束狀態）同時只有一個，每一列在持有接受單 advisory lock 的 transaction 內呼叫 ordering 並記下結果（拿不到鎖就略過），重疊的對帳不會一個記下訂單、另一個標成失敗；只有真的轉換了的列才計入。並行期單一生效者：worker 與 reconciler 只有測試登記（`Module.AddOrderWorkers`），A9-6 才在 `internal/app` 接上。任何一步失敗全部還原：沒有接受單，也沒有 job。

## 11. 賣家端（A9-3c，A9-D44、A9-D45）

`SellerProcurementAppService` 六支：`ListSellerPublications`、`GetSellerPublication`、`UpsertSellerResponseDraft`、`SubmitSellerResponse`、`WithdrawSellerResponse`、`DeclineRfqPublication`。實作在 `internal/sellerside`，handler 在 `internal/httpapi/sellerprocurement` 只推導店家身分；每個方法都要 `CAP_MARKETING`（宣告表只記錄對照，檢查在模組內）。理由與逐項沿用判定見模組 `CARRYOVER.md` 的「賣家端的沿用盤點」。

- 讀取以邀請列的 `store_id` 限定，不依賴發布的 `buyer_id`；不是被邀請的店、發布不存在一律 NOT_FOUND。買家已刪、已成交的詢價仍可讀不可寫。讀取不建回價身分列（標 `NO_SIDE_EFFECTS`）；身分列由第一次寫入（草稿、送出、婉拒）從邀請列建立，只有被邀請的店插得進去。
- 寫入先鎖店家列（`LockNotRetired`）、再讀店家此刻狀態檢查能力、再鎖回價身分列（與 `AcceptSellerQuote` 鎖同一列，兩者串行）。
- 停止寫入由列推導、不存（A9-D45(3)）：已婉拒、需求有 `ACTIVE` 接受單、買家已刪（發布 `buyer_id` 為 NULL）、`response_deadline` 已過（台北時區當日結束）回 `RFQ_RECIPIENT_CLOSED`；婉拒本身不受後三者限制；建單失敗（`ORDER_FAILED`）解除 live 鎖後重新可寫。冪等重送的比對先於版本、停止寫入檢查。
- 撤回與婉拒是目標狀態的方法，沒有 `client_request_id` 與收據：撤回指定版本已撤回即冪等回原結果，婉拒已婉拒即冪等。`withdrawn_version` 是單值：撤回版本 1 後送出版本 2 再撤回，版本 1 顯示 `SUPERSEDED`。`reason_code` 去頭尾空白、最多 64 字、空字串存 NULL。
- 草稿的大小由 DB CHECK 限制（整份 jsonb 文字 ≤ 16 KiB，違規對成 INVALID_ARGUMENT／`Draft`），Go 端不重算；`lead_time_days` 是 `optional`，0 是當天出貨。
- 送出以 `quote.PayloadHash`（`rfqhash.SellerResponse`）比對冪等重送；賣家可見內容的 hash 用 `rfq.SellerFacingOf`，與買家端同一份。`publication_version` 目前沒有重發、恆為 1，只有 `expected_seller_facing_payload_hash` 實際有效。
- 邀請沒有投遞狀態：通知有沒有送到只記在 notification 的投遞紀錄（A8 D30）；賣家端 summary 不帶它。
