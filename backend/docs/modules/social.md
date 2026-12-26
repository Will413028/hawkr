# social 模組行為規格

本文是單體 `social` 模組行為的唯一來源。範圍：貼文、留言、讚、店家討論區、hashtag、計數、瀏覽與分享，以及買家的社群處分與隱藏紀錄。

## 1. 範圍與公開介面

- 模組目前只有根套件 API 與 job，沒有對外入口（Connect handler）。
- 資料在 schema `social`（`db/schema.sql`）：`posts`、`post_schedules`（排程發布，見 §2）、`post_hashtags`、`comments`、`comment_likes`、`post_likes`、`forum_entries`、`hides`、`sanctions`、`inactive_authors`（買家刪帳的複本）、`content_takedowns`（seller 內容下架措施的複本）、`post_stats`、`comment_stats`、`forum_entry_stats`、`post_views`、`post_shares`、`evidence_snapshots`（報告與措施當下的 owner 證據）。貼文圖的資產 ID 是 UUID，資產由 media 擁有。函式與 trigger 在 `db/objects.sql`，沒有 view。
- migration 是兩支基線：`social_baseline`（Atlas 從 `schema.sql` 生成，含 `CREATE SCHEMA`）與手寫的 `social_objects`（`objects.sql` 的函式與 trigger）；部署後不得改已套用的 migration。
- 模組事件 `PostPublished`（帶 `origin`：`DIRECT` 或 `SCHEDULED`，排程的另帶排程 ID 與發起者）、`PostScheduleCanceled{schedule_id, post_id, reason}`、貼文寫入事件 `PostCreated`、`PostUpdated`、`PostUnpublished`、`PostScheduled`、`PostUnscheduled`、`PostDeleted`（冪等 no-op 發 `PostPublishRepeated`、`PostUnpublishRepeated`、`PostUnscheduleRepeated`；每個成功的寫入一次，店主與代行都發，選用的 Actor 是代行者，A7-D27）、`CommentCreated`、`CommentReplied`、`PostLiked`、`CommentLiked`（留言被按讚，帶按讚者與留言作者的 (kind, id)；只在真的新增一列時發）只帶領域鍵。A7-3 的 legacy relay 另經 `Module.CommentForRelay`（不帶觀看者、按 ID 讀留言此刻的內容與計數）補通知的留言快照，隨 relay 在 A8 刪除。
- 買家的社群處分（`sanctions`）與隱藏紀錄（`hides`）對 moderation 提供 `Hide`、`Restore`、`Warn`、`ContentOwner`；證據以 owner freeze、snapshot ID 讀取與 `platform/preservation` holder API 管理。seller 讀取依 owner 公開 API 取摘要或完整快照。對 `httpapi` 提供 `AvailableLinks`（一批貼文 id 與討論串 `(店家, thread_id)` 此刻賣家點得進去的：貼文沒有軟刪就算，下架不擋，因為賣家中心讀自己的貼文看得到下架的；討論串只在對外讀得到時才算，與 `GetThread` 同一個算式、觀看者為未登入者，即頂層可見或是佔位項目而底下有可見回覆；每類一個查詢，唯讀不鎖；給賣家與後台讀措施快照的 `link_available`，Will 2026-11-19），對作者提供 `MySanctions`、`MyHiddenContent`，對 httpapi 的封鎖入口提供 `ContentAuthorFor`（讀取者讀得到的留言或討論區留言的作者與所屬店家：套用列表的觀看者規則，含父列被封鎖排除；店主讀自己店的內容時不套個人封鎖；讀不到回 `Found` 為假，A7-2e）。
- `MeasureCreated` 的 `CONTENT_TAKEDOWN` 訂閱者登記貼文圖片指紋與貼文本文：措施帶 social 證據快照時（檢舉案件或重刊比對凍結的）依快照登記，即使貼文之後改過或軟刪，與 catalog 相同；快照不存在或不屬於該店該貼文時回 `SnapshotNotOwnedError`，整個措施回滾；沒有快照時讀現況，只登記存在且屬於該店的貼文。只登記品質大於 49 的指紋。seller 的 `MeasureLinkedAccountIDs` 回傳處分 owner 當下的關聯帳號 ID，登記時快照到 contentmatch bank。bank 條目保存措施的根來源（有 `DerivedFromMeasureID` 時取其值，否則取措施自身）與適用的內容種類（主要認定類別適用種類與條目自身種類的聯集，由 `contentmatch.Register` 併入）。撤銷刪除該措施的 bank 條目，正常結束後 180 天只供原 owner 比對，清除 job 會刪除關聯帳號 ID。
- 後台貼文列表 `ListAdminPosts`（A7-2f-5）：不含草稿與已刪除的貼文，建立時間新到舊（keyset `(created_at, id)`，預設 20、上限 50），`AdminPostFilter.TakenDown` 為真只列有內容下架複本的貼文，每篇帶 `TakedownMeasureID`（同 `ListOwnPosts` 的規則）；授權在 `httpapi` 的後台 interceptor。貼文是店家的內容，沒有平台隱藏（A7-D5′）：解除下架走 seller 的措施撤銷。對外是 `httpapi/social` 的 `SocialAdminService.ListPosts`（權限 `social.posts.list`），handler 組合本方法與 moderation 的 `OpenReportCounts`。
- 買家刪帳與店家退場各有實體清除 job；social 的 `StoreRetired` 訂閱者保留內容 purge 排程，purge 略過 active-held evidence snapshot，週期 sweep 為 backstop。此訂閱只處理內容 purge，不再更新 evidence holds；貼文的快取失效經 `platform/revalidate` 的 tag。
- 重刊比對（B4-5g1c-4c，決定第 9 條）：賣家 `status` 只表達意圖，發布與編輯照常寫入；可見性由上面的公開可讀閘門擋。`CreatePost`（`publish_now`）、`PublishPost`、到點的排程發布與已發布貼文改內文或圖片，在寫入的 transaction 內排 `social.screen_post`。worker 在 transaction 外讀貼文（未發布、已刪或沒圖就略過），以圖片指紋與 `contentmatch.Candidates`／`BestMatch` 計分；命中後在同一個 transaction 內凍結被計分的內文與圖片（含 PDQ，新 `capture_id`）並呼叫 `seller.AssessRepostInTx`，以 `EvidenceRef` 交出快照（凍結只做不鎖列的 INSERT，之後才是 seller → social 的鎖序）。`AssessRepostInTx` 回 `AssessActionNone` 時（含貼文已有 `OPEN` 待審或生效下架）整個 transaction 回滾，不留快照與 SECURE 副本列；開待審時快照與 `MATCH_REVIEW` 保全在同一 transaction 提交，沒有 grace。`MatchReviewOpened` 訂閱者驗快照歸屬並掛 `MATCH_REVIEW` 保全、清貼文快取；`MatchReviewClosed` 清快取，放行或作廢時排帶待審快照的篩選 job，`MeasureRevoked` 也排帶措施快照的篩選 job；worker 比對內文與圖和快照相同就不篩。訂閱者不在 seller 的 transaction 裡鎖貼文：同一 transaction 之後的事件可能鎖 catalog 的列，social 先鎖會倒轉全域鎖序（`TestProductionLifecycleEventsRespectLockOrder` 抓過）。確認待審建立的措施重用凍結快照：`OnMeasureCreated` 依快照的內文與 PDQ 登記指紋（舊快照沒有 PDQ 時以原始資產的指紋補），即使貼文之後改過或軟刪。有 `OPEN` 待審時 `PublishPost`（含已發布的重送）與 `SchedulePost` 回 `FailedPrecondition`＋`CONTENT_MATCH_REVIEW_PENDING`，不寫入、不排 job；取消發布、編輯與刪除照常。
- 依賴：`buyer`、`seller`、`media`、`catalog`（貼文能否掛商品由 `VerifyLinkable` 判斷）與 `platform/contentmatch`；依賴圖的唯一來源是 `internal/arch/modules.go` 的 `InternalDependencies`。

## 2. 貼文與 hashtag

- 貼文生命週期：DRAFT → PUBLISHED → UNPUBLISHED → PUBLISHED；刪除是軟刪。公開有要件，商品經 port 驗證（存在、上架中、屬於這家店），圖片在寫入貼文的 transaction 內 `Confirm`（上傳者是操作的人：店主本人，或代行的管理員加被代行的店；兩者不能互用對方的 token），被換掉、清掉或整店退場清除的資產 `MarkDeleted`（軟刪保留圖片）。
- 排程發布：`post_schedules` 一次排程一列、不重用，`state` 是 `PENDING` → `PUBLISHED` 或 `CANCELED`，取消原因（`AUTHORITY_LOST`、`DELETED`、`TAKEN_DOWN`、`REPLACED`、`OWNER_CANCELED`、`DELEGATION_CANCELED`、`NOT_PUBLISHABLE`、`RETRY_EXHAUSTED`、`EXPIRED`）凍結在列上；同一篇貼文同時最多一個 `PENDING`。可排程的是 `DRAFT`、`UNPUBLISHED`，時點距現在 5 分鐘到 90 天，仍要滿足公開要件；排程中的貼文可以編輯，編輯後仍要滿足公開要件；排程與取消排程（店主或代行，取消原因分別是 `OWNER_CANCELED`、`DELEGATION_CANCELED`，代行可取消任何人建立的排程；帶讀取時的版本；沒有待發布排程時冪等、不檢查版本）都遞增貼文版本並把新版本回給呼叫方，所有系統取消（授權失效、下架、不可發布、過期、重試用盡、刪除）也由取消的那一處恰好遞增一次；被內容下架的貼文不能排程。排程與到點的 River job（只帶 `schedule_id`；店主的由 social 排，代行的由 delegation 收到 `PostScheduled` 時排）同 transaction 寫入；到點時 job 先鎖貼文列、再鎖排程列，不是 `PENDING` 就不做事，先做 social 自己的檢查（已刪 `DELETED`、已下架 `TAKEN_DOWN`、已公開 `REPLACED`、到點已超過 24 小時 `EXPIRED`），再判斷授權（沒有授權就取消為 `AUTHORITY_LOST` 且不重試，讀取錯誤重試；`OWNER` 只有「沒有這項權利」與「店家不存在」是永久拒絕，前置條件暫時不滿足重試），再在任何寫入之前檢查公開要件（不滿足 `NOT_PUBLISHABLE`，不重試），通過才經手動發布的同一條路徑發布；發布與訂閱者的任何錯誤都回滾並重試。最後一次嘗試失敗時，另開 transaction 把排程取消為 `RETRY_EXHAUSTED` 並記 error log。手動發布、重排、刪除、內容下架、店家清除、店主或代行取消都在鎖貼文列之後取消 `PENDING` 的排程；沒有保底掃描（job 與排程同 transaction 寫入）。根套件 API：`SchedulePost`、`CancelPostSchedule`、`CancelScheduledBy`、`CancelDelegatedSchedulesOfStore`、`PendingSchedulerRefs`。
- `CreatePost` 的發布方式是 `oneof release`：不帶是草稿、`publish_now` 立即發布、`publish_time` 排程（ADR `docs/adr/2026-12-23-post-composer-shared-schedule-on-create.md`）。排程時貼文、排程、事件、稽核與冪等紀錄同一個 transaction；時間界限與 `SchedulePost` 同一套規則；時間超出界限或貼文不滿足公開要件時什麼都不留下（公開要件的錯誤與 `publish_now` 相同，是欄位錯誤的 `INVALID_ARGUMENT`）。
- 店主端的 `Post`（`GetMyPost`、`ListMyPosts` 與寫入回應）帶 `pending_schedule`（發布時間、排程者是店主或代行）；公開回應一律不帶。`ListMyPosts` 的 `has_pending_schedule` 可只列有或沒有待發布排程的貼文，與狀態篩選疊加，在 SQL 篩選。
- `GetStoreSocialSummary` 對每個貼文狀態回一項（沒有貼文時是 0，已刪除的不算）：`count` 是該狀態的篇數，`scheduled_count` 是其中有待發布排程的篇數（`count` 的子集），兩者由同一個查詢算出。website 列表的分頁互斥：已排程是各狀態 `scheduled_count` 的合計，草稿與已下架是該狀態的 `count` 減 `scheduled_count`，已發布是 `PUBLISHED` 的 `count`。
- hashtag 隨貼文整批替換；標籤以值的集合 `post_hashtags` 存，沒有 `hashtags` 實體表。
- 熱門標籤的窗口最長 `model.MaxTrendingWindow`（30 天），超過是 InvalidInput；預設窗口是 `model.DefaultTrendingWindow`。
- 軟刪保留內容與圖片引用，直到隱私權政策訂出保留期；可清除買家的清除 job 是例外（見 §6）。

## 2a. 店主與代行共用的 `SocialAppService`（B4-7c，D74）

- 貼文的店主管理與代行營運呼叫同一支 `SocialAppService`（ADR `docs/adr/2026-12-10-delegated-access-same-resource-service.md`）；沒有 `SocialDelegatedService`。請求帶 `X-Delegation-Session`（加管理員的 Bearer）就是代行：目標店家只來自 session，以 session 的代行能力授權；沒帶就是店主，以帳號的賣家能力授權。
- 可代行的方法與代行能力在 `internal/httpapi/social/declaration.go`：`GetStoreSocialSummary`、`ListMyPosts`、`GetMyPost` 是 `posts.read`；`CreatePost`、`UpdatePost` 是 `posts.write`；`PublishPost`、`UnpublishPost`、`SchedulePost`、`CancelPostSchedule` 是 `posts.publish`；`DeletePost` 是 `posts.delete`（高風險、不在預設授權）。`CreatePost` 帶 `publish_now` 或 `publish_time` 時代行另需 `posts.publish`（稽核動作仍是 `POST_CREATE`），缺能力回 `permission_denied` 並記一列失敗稽核。其餘方法（`ListStoreComments`、買家互動）不可代行：帶代行憑證回 `permission_denied`。
- 所有寫入必填 `request_id`（UUIDv4，AIP-155）：`CreatePost`、`UpdatePost`、`PublishPost`、`UnpublishPost`、`SchedulePost`、`CancelPostSchedule`、`DeletePost`；`UpdatePost` 另必填 `post.etag`、`PublishPost`／`UnpublishPost`／`SchedulePost`／`CancelPostSchedule` 必填 `etag`（AIP-154），`DeletePost` 的 `etag` 代行必填、店主選填，缺少回 `INVALID_ARGUMENT`。API 層冪等鍵是（被操作的店家、Connect 方法全名、`request_id`），店主與代行共用，存第一次的回應並重播，語意同 catalog 規格 §9a；同鍵內容不同回 `INVALID_ARGUMENT`＋`IDEMPOTENCY_KEY_REUSED`。
- 代行寫入的回應不帶稽核編號；稽核列照舊在同一個 transaction 內寫入。
- 這是貼文寫入唯一的冪等層：模組的貼文表沒有 `request_id`、`request_hash`，`CreatePostInput` 沒有 `RequestID`，也沒有重送分支（留言與討論區的 `request_id` 範圍是發文者，不經 API 層，另行保留）。代行的 `CreatePost` 帶 `publish_now` 或 `publish_time` 時，建立事件與發布（或排程）事件都帶代行者，寫兩列 `SUCCEEDED` 稽核（`POST_CREATE`／`posts.write`，加 `POST_PUBLISH` 或 `POST_SCHEDULE`／`posts.publish`）；第二列的稽核 ID 由建立列的 ID 確定性推導（`delegatedactor.Actor.ForEvent`），不需要新欄位，重送由 API 層冪等回第一次的結果、不再執行也不新增列。

## 3. 留言、討論區與互動

- 留言與店家討論區都是兩層。互動者 (kind, id) 由伺服器依資源歸屬推導；店家身分只用在自己的貼文與自己的討論區。
- 作者可編輯自己的內容（已被隱藏的內容不可編輯）；作者或該店可刪除，刪除冪等。
- 頂層項目不可見而底下有可見回覆時，列表回佔位項目（只有 ID、時間、狀態；state 為 DELETED 或 HIDDEN），回覆照常顯示並計入；沒有可見回覆時整則不出現。
- 單一討論串（`GetForumThread`，A7-D29）：讀店 `store_id` 的一則頂層留言與回覆的第一頁，頂層的可見、佔位與封鎖規則同上（`reads.GetForumThreadTop` 與 `ListTopLevelForumEntries` 共用同一個查詢本體），回覆走 `ListForumReplies`；回覆的後續頁用 `ListForumEntries` 帶 `parent_id`，`next_page_token` 以該 RPC 的範圍簽發。頂層沒有列（不存在、別家店、回覆不是討論串、店家讀不到、被封鎖排除、已刪除或隱藏而沒有可見回覆）一律 NotFound，不區分原因。守門：`TestGetForumThreadReturnsOnlyThatThread`、`TestGetForumThreadShowsAPlaceholderForADeletedTopWithVisibleReplies`、`TestGetForumThreadIsNotFoundForOtherStoresMissingAndGoneThreads`。佔位只有刪除與隱藏，對所有觀看者一致。被內容下架的頂層留言或討論區留言與被隱藏相同：底下有可見回覆時回 state 為 HIDDEN 的佔位項目（不是 DELETED），回覆照常顯示並計入。
- 讚：貼文只有買家（`post_likes (post_id, buyer_id)`），留言與討論區帶 `actor_kind`。瀏覽每個台北日去重，觀看者鍵由 `internal/platform/viewerkey` 產生（登入者用帳號，訪客用 IP 與 User-Agent，雜湊含貼文 ID，每日換 salt）；分享同一位買家同一篇只算一次。
- 使用者看得到的錯誤句子都在 `internal/text`（`zh-TW.json`、`en.json`，`make uitext` 生成 `text_gen.go`，不得手改），語系取自 `uitext.LocaleFrom(ctx)`。`apperr.*` 的參數不得有字串字面值，只許 `"%s", text.X(locale)`；商品驗證的 port 回 `ErrProductNotAvailable`／`ErrProductNotOwned`，句子由 social 給。

## 4. 公開可讀與讀取規則

- **公開可讀**：一則內容公開可讀，若且唯若店家可曝光（`seller.pub_exposable_stores`）、貼文已發布、沒有被內容下架、沒有 `OPEN` 重刊比對待審（`seller.pub_open_match_reviews()`）、內容自己的旗標 `counted` 為真；留言與討論區留言的旗標含「沒有被內容下架」，貼文底下的留言跟著父貼文。
- **內容下架**：社群內容被 seller 的內容下架措施（`CONTENT_TAKEDOWN`，規格 `seller.md` §5）下架後，所有公開讀取都看不到它，措施被撤銷後立即回來。
  - 複本：social 有 `content_takedowns(measure_id, post_id | comment_id | forum_entry_id)`，一列一個（措施，內容），恰好一個內容欄位非空（CHECK），內容欄位是外鍵，內容不存在時措施的建立回滾。同一則內容同時至多一個生效中的下架措施（seller 的 `measure_contents_one_enforced`），複本以內容為唯一鍵（三個部分唯一索引 `content_takedowns_post`、`_comment`、`_forum_entry`，每則內容至多一列），schema 鏡射 seller 的唯一索引：撤銷的 transaction 先刪舊措施的列，新措施才可能存在，合法路徑不會撞到；(措施, 內容) 的唯一索引服務撤銷依措施找列與冪等寫入。`TestSecondReplicaRowForTheSameContentViolatesTheUniqueIndex` 鎖住它。這是複本而不是讀取時 join `seller.pub_content_takedowns()`：旗標與 `reevaluate_*` 是資料庫函式，不能參照 seller 的表。
  - 訂閱者：`OnMeasureCreated`、`OnMeasureRevoked` 在 seller 建立與撤銷措施的同一個 transaction 執行，只處理帶 `Contents` 的內容下架。建立時插入並讓被下架的留言與討論區留言重新求值，排貼文與店面頁的快取失效；撤銷時只刪該措施的列並重新求值，另一個措施仍下架同一則內容時維持隱藏。呼叫方回滾時複本跟著回滾。**建立時核對歸屬**：訂閱者鎖住留言與討論區留言的列之後，核對每則存在的內容作者是 `MeasureCreated.StoreID`（貼文的作者是所屬店家；留言與討論區留言的 `actor_kind = STORE` 且 `actor_id` 相同），不成立回 `TakedownContentError`（內容種類與 ID），整個措施回滾；每一條建立入口共用這一條，買家寫的內容走 `Hide`。已軟刪的自家內容（被檢舉之後刪除）成立，但不寫複本：沒有公開可見的東西要隱藏，措施照常記下；列已清除的內容同樣成立且不寫複本（歸屬由 moderation 以案件快照核對後才呼叫 seller）；存在但是別家店的內容仍回錯誤。貼文不加鎖：作者不可變，核對之後被店家軟刪只多一列複本。不認得的內容種類（值域在 `platform/contentkind`）同樣是錯誤。守門：`TestTakedownRejectsContentThatIsNotTheMeasureStoresOwn`、`TestTakedownOfDeletedOwnContentSucceedsWithoutReplica`、`TestTakedownOfUnknownContentKindFailsTheCallersTransaction`。
  - 讀取：貼文沒有計入旗標，`visibility.ReadablePosts` 對 `post_id` 加 NOT EXISTS（走 `content_takedowns_post`；待審另加 `seller.pub_open_match_reviews()` 的 NOT EXISTS，走 seller 的 `match_reviews_open_content`，`content_kind` 是 SQL 常數 `'POST'`；`TestTakedownPredicateKeepsTheReadPlansIndexed` 守住 feed、店面頁、hashtag 與單篇讀取的計畫）。留言與討論區留言走旗標，計數同旗標。
  - 店主讀自己的店（`OwnerPosts`、`ListOwnPosts` 等不套公開條件的讀取）仍看得到被下架的貼文，沒有標記；賣家端的下架標記在 A7-4。
  - 對帳：每日對帳（`Reconcile` 與 `RecountAll`，在修旗標之前）雙向核對 `seller.pub_content_takedowns()`：複本缺的補上（`TakedownsAdded`）、多的刪除（`TakedownsRemoved`），都計入漂移。seller 有、但 social 找不到內容的列略過（插入會違反外鍵）。補漏不核對歸屬（措施已生效，內容之後可以被作者刪除）。補漏的 transaction 第一句（`LockActiveTakedownsOfMeasure`，在鎖貼文列之前，seller 先於 social）呼叫 `seller.pub_lock_content_takedowns(measure_id)`，鎖住措施列與對象列的 `FOR SHARE`；撤銷尚未提交時補漏等它，提交後寫入的語句（同一個函式）讀不到已撤銷的列，所以不會寫回（`TestReconcileInsertRechecksThatTheMeasureIsStillActive`、`TestReconcileInsertWaitsForAnUncommittedRevokeAndWritesNothing`）；補漏持鎖期間撤銷等它，再刪這些列。「多」那一步保留作漂移偵測與修復。
- 容器的規則（店家可曝光、貼文已發布）與觀看者的規則在 `internal/visibility` 寫一次（`ReadablePosts`、`ReadableForum`、`CommentsOf`／`ForumEntriesOf` 的 `Where`）；帶這些規則的讀取（`internal/reads`）用 go-jet 在上面組成；沒有 view。
- 讀取不 join `buyer.pub_inactive_buyers`：買家刪帳的事實是 social 自己的複本 `inactive_authors`，只有佔位項目的 state（DELETED 或 HIDDEN）才讀它。
- 公開表（posts、comments、forum_entries）只經 `visibility` 的入口取得；原始 SQL 的逃生口只許出現在 `pubsql` 的生成檔。
- 每支 jet query 登記在 `reads.Registry()`，有 golden SQL（`testdata/golden`）、邊界檢查（`platform/querycheck`）與對測試資料庫的 Describe 形狀測試。
- 固定代碼（`PUBLISHED`、`BUYER`）是 SQL 常數，不是 bind 參數：generic plan 無法用 `$1` 證明 partial index 的述詞。
- 時間一律是請求的 clock（`now` 參數），不用 `now()`。
- **keyset 的游標條件是單一列比較，沒有布林開關**：`(a, id) < (sqlc.arg(after_a), sqlc.arg(after_id))`；第一頁由 `model.*Cursor.Key()`（nil 回 `DescStart`／`AscStart` 的極值）給參數，所有頁同一個 prepared statement。`NOT has_cursor OR (…)` 在 generic plan 下是 Filter。
- **回覆的 partial index 的述詞是旗標**：`comments_replies`、`forum_entries_replies` 是 `WHERE counted`。讀取只看 `counted`，planner 無法從它證明 `deleted_at IS NULL`，述詞寫成後者索引就用不上。改讀取的述詞時重量效能（`git show 6647cbfdc:./backend/docs/plans/2026-10-18-a7-social/step-1a-perf/README.md`）。

## 5. 個人封鎖與店家封鎖

- 個人封鎖是依觀看者的獨立條件，不併進 `counted`、不影響計數。觀看者是買家（`visibility.Viewer{BuyerID}`，零值是未登入；公開讀取帶呼叫者的 `Caller.BuyerID`）。
- 條件由入口型別必帶（`Posts`、`Comments`、`ForumEntries` 的 `Where`），不是呼叫端另外 AND 的第二個條件。匿名讀取的語句文字沒有封鎖子句（不用 `$v IS NULL OR …`）；有觀看者的語句另存 `.viewer` golden。
- 觀看者封鎖的店（`buyer.pub_blocked_stores()`）：它的貼文、留言與討論區對觀看者整個不出現。
- 與觀看者任一方向有個人封鎖的買家作者（`buyer.pub_blocked_buyers()`）：他的頂層項目連同底下的回覆整則不出現，不變成佔位項目。被排除的列不進「有可見回覆」的判斷；回覆的讀取要求父列沒被排除（`Admits`）。
- 不套個人封鎖的讀取：店主以店家身分讀自己的店（`OwnerPosts`、`ListOwner*`、`actor.ViewerFor` 對自己的店回零值）、治理讀取（`GetCommentOwner` 等）、hashtag 的全域彙總。
- 寫入端的讀取類前置檢查（貼文公開可讀、回覆目標可讀、讚的對象可讀、討論區可讀）帶呼叫者本人的觀看者，讀不到就不能寫。
- 店家封鎖（`seller.StoreBlocksBuyer`，單向，不發布 `seller.pub_*`）併在寫入的身分解析：買家身分的寫入一律經 `actor.Resolver` 的 `ForWrite`（留言、討論區發言、留言讚）、`ForAuthor`（編輯自己的留言與發言）、`ForBuyerWrite`（貼文讚）。這三個入口先確認買家營運中，再檢查這家店有沒有封鎖他（PermissionDenied）。
- 不檢查店家封鎖的路徑：`ForSelfService`（分享）、刪除自己的內容、取消讚（不解析買家身分）；瀏覽不經身分解析。被店家封鎖的買家仍讀得到店家的公開內容。
- 封鎖檢查的來源是 `Deps.StoreBlocks`：必要依賴，`New` 缺它就 panic；型別是只含 `StoreBlocksBuyer` 的介面，正式組裝傳 `seller.Module`（`seller.Reader` 不提供它）。封鎖查詢的量測在 `git show 6647cbfdc:./backend/docs/plans/2026-10-18-a7-social/step-1b-perf/README.md`。

## 6. 計數

- 計數存在獨立的 stats 表（`post_stats`、`comment_stats`、`forum_entry_stats`），`CHECK (>= 0)`：維護出錯時寫入失敗，不漂移成負數。留言數含回覆，每則頂層留言另有回覆數；所有觀看者看到同一個數字。
- **維護路徑只有 trigger 與 reevaluate**（`db/objects.sql`）。寫入端不直接改 stats；重算例外：依 ID 由小到大 `SELECT … FOR UPDATE` 鎖一批 stats 列，再用另一個語句分組計數、只覆寫不同的列。
- 「是否計入」唯一的定義是 `social.reevaluate_comments`／`reevaluate_forum_entries`（`LANGUAGE sql BEGIN ATOMIC`）。輸入只有 social 自己的表：`deleted_at`、`hides`、`content_takedowns`、`inactive_authors`。Go 沒有第二份述詞，`visibility.Counted` 只讀旗標。
- 每則留言與討論區留言存旗標 `counted`。reevaluate 對一批內容鎖定後求值，旗標不同才改旗標並加減貼文的留言數與父項的回覆數；冪等。
- trigger（留言與討論區留言的建立與 `deleted_at` 改變、隱藏的新增與還原）、買家刪帳的訂閱者（`stats.MarkAuthorInactive`）與每日對帳都只呼叫 reevaluate。stats 是旗標之和，旗標只由 reevaluate 改，所以讀取與重算不重新推導。
- 鎖的順序固定：內容列 → 貼文的 stats → 父項的 stats，各自依 ID 由小到大（reevaluate 自己取，不依呼叫方）。
- 排程的鎖順序：貼文列 → 排程列。所有取消都先鎖貼文列（多篇依 ID 由小到大；內容下架與店家清除先鎖貼文、再鎖留言與討論區留言）；別的模組的呼叫在自己的 transaction 內、鎖或改自己的列之前呼叫取消（social 在 delegation 之前）。授權實作用不鎖的讀取。
- 每日對帳依序：核對複本與 `buyer.pub_inactive_buyers`（缺的補上，`AuthorsAdded`）；讓全部內容重新求值（修旗標，`FlagsFixed`）；用 `reads` 的批次重算語句（500 列一批，一批一個 transaction）覆寫計數。手動全量重算是 `hawkr social-recount`。
- 瀏覽數是只增的事件計數，不重算。
- 讚、分享、瀏覽是單列加減，不經 reevaluate。

## 7. 買家刪帳

- 買家刪帳的事實在 social 有複本 `inactive_authors(buyer_id PK, since)`，只增不刪（`ON CONFLICT DO NOTHING`）。
- `OnBuyerDeletionRequested` 與 `OnBuyerDeleted` 在買家刪帳的同一個 transaction 只呼叫 `stats.MarkAuthorInactive`：插入複本，扣掉他的讚與分享，讓該作者的全部內容（含已刪除的）集合式重新求值，不排清除 job、不刪資料。沒有開啟中訂單的買家直接從營運中關閉，只發 `BuyerDeleted`。回覆停用作者的留言回 not_found；店家刪它是不動作的成功（和清除後一樣），作者本人在刪帳申請期間仍可刪自己的留言。
- 清除只由 `BuyerErasable` 排入；`social.purge_sweep` 只讀 `buyer.pub_erasable_buyers()` 與 `seller.pub_retired_stores()`。
- 依法保留：買家帳號被保留就整份不清；被保留店家（店家或店主帳號）底下，該買家的留言、討論區內容、讚與分享留著。店家退場的清除保留被保留買家寫的討論區內容；被保留的店整家不清（貼文與圖片一併留著）。對外仍隱藏，解除後由 `social.purge_sweep` 清掉。瀏覽紀錄是匿名雜湊，認不出買家，照原本期限刪。
- `MarkAuthorInactive` 先依 id 鎖內容列，再以 `FOR UPDATE` 依序鎖該買家的貼文讚、分享、留言讚列，才鎖 stats（與取消讚同為先讚列後 stats，同時取消只扣一次）；求值是一次集合呼叫，`reevaluate_*` 在寫入前依同一個順序鎖整批 stats（貼文 stats → 父留言 stats → 討論區 stats，各依 id），不需要 `stats.Service.Lock`。
- 資料庫與 API 的讀取、計數在申請提交的同一刻改好，沒有 job 的延遲。網站的快取頁由同一個 transaction 排入的快取失效處理，快取 TTL 保底。
- `buyer.pub_inactive_buyers` 只給每日對帳的核對查詢（`MissingInactiveAuthors`）。
- **買家的寫入與刪帳序列化**：讚、分享、留言、編輯在寫入的 transaction 內先 `buyer.LockActive`（買家列的 `FOR KEY SHARE`，持有到提交）；編輯用不加鎖的讀取確認作者，再鎖買家列，最後才鎖內容列。刪帳申請（`BeginDeletion` 的排他鎖）要等它們提交，之後才開始的寫入被擋。鎖的順序：identity → buyer → seller → social。
- **清除 job**：鎖 stats 列的順序固定為貼文的 stats、留言的 stats、討論區留言的 stats，各自依 ID 由小到大（`stats.Service.Lock`，在這一批的第一個寫入之前），與 trigger 的順序相同。停用買家的內容、讚與分享在停用的 transaction 已經不計入（trigger 與重算都排除停用作者），job 的差額是 0。軟刪做完之後，把他全部已刪除的留言與討論區留言的內文設為 NULL（`scrubBodies`，墓碑列保留；`comments_scrubbed_check`：NULL 只出現在已刪除的列）。

## 8. 隱藏、還原與處分

- 隱藏與還原先鎖目標內容列（`FOR UPDATE`，與刪除相同的鎖，服務層的 `lockTarget`），讓歸屬與可讀的檢查和寫入看到同一個已提交的狀態；trigger 的 reevaluate 自己也先鎖內容列，所以繞過服務層直接寫 `hides` 也與刪除序列化。
- 隱藏、還原、警告的理由文字與來源參照先 `trimtext.Trim`；DB 以 `trimtext.Check` 的 CHECK 為後備（`trimmedColumns` 登記）。
- 處分 `sanctions` 的 `kind` 目前只有 `WARNING`，`ends_at` 可為空。警告是紀錄，作者讀得到，不限制參與。
- 案件以不透明的 `source_ref` 參照；social 只存隱藏與警告的紀錄。
- 店家與買家的名稱、頭像在讀取時由 seller、buyer 批次補，social 不存快照。
- `evidence_snapshots` 以案件或 measure ID 作 `capture_id`，依捕捉來源、內容種類、內容 ID 與內容雜湊去重；同案件同版本重報沿用 snapshot ID，案件措施另加 `MEASURE` hold。direct measure 以 measure ID 建新快照。Hold 期限由 `platform/preservation` 管理；建立快照與首個 hold 同 transaction。快照擁有其 SECURE 圖片副本；無 active preservation hold 時，cleanup 在刪快照的同一 transaction 呼叫 `MarkDeleted`。清除無 grace，最後一個 hold 結束後即可刪除；認領、略過有 hold 的快照、`MarkDeleted` 去重、刪列與 River job 的政策在 `internal/platform/evidence`，各模組只提供 claim 與刪列的 SQL。

## 9. 已知限制

- 標籤的「包含」搜尋沒有索引（子字串 `LIKE`）：10⁵ 貼文下完整的建議 query p95 ≤ 146 ms。量測結果在 `CARRYOVER.md`「pg_trgm spike 與效能量測」。包含搜尋的 p95 超過 300 ms 時要重新評估。
- `ListHiddenContentOf` 的游標條件是 join 上的 Filter：作者自己被隱藏的內容是有界集合，成本與游標深度無關。其餘 keyset query 都是 Index Cond，包含 `ListHashtagPosts`（排序鍵複製在 `post_hashtags.published_at`，由 trigger 維護）。實測 p95 超過 300 ms 時要重新評估；量測在 `git show 6647cbfdc:./backend/docs/plans/2026-10-18-a7-social/step-1a-perf/README.md`。
- 商品驗證經 port 呼叫舊的 product-service（跨行程），在 transaction 之前呼叫。
