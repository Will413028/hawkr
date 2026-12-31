# social 模組行為規格

本文是單體 `social` 模組行為的唯一來源。範圍：貼文、留言、讚、店家討論區、hashtag、計數、瀏覽與分享，以及社群內容的下架狀態。

## 1. 範圍與公開介面

- 模組目前只有根套件 API 與 job，沒有對外入口（Connect handler）。
- 資料在 schema `social`（`db/schema.sql`）：`posts`、`post_schedules`（排程發布，見 §2）、`post_hashtags`、`comments`、`comment_likes`、`post_likes`、`forum_entries`、`inactive_authors`（買家刪帳的複本）、`content_takedowns`（社群內容的下架狀態）、`match_holds`（重刊比對扣住的貼文）、`post_stats`、`comment_stats`、`forum_entry_stats`、`post_views`、`post_shares`、`evidence_snapshots`（報告與措施當下的 owner 證據）。貼文圖的資產 ID 是 UUID，資產由 media 擁有。函式與 trigger 在 `db/objects.sql`，沒有 view。
- migration 是兩支基線：`social_baseline`（Atlas 從 `schema.sql` 生成，含 `CREATE SCHEMA`）與手寫的 `social_objects`（`objects.sql` 的函式與 trigger）；部署後不得改已套用的 migration。
- 模組事件 `PostVisible`（貼文第一次讓買家看得到，§2；notification 通知追蹤者）、`PostPublished`（只供代行稽核；帶 `origin`：`DIRECT` 或 `SCHEDULED`，排程的另帶排程 ID 與發起者）、`PostScheduleCanceled{schedule_id, post_id, reason}`、貼文寫入事件 `PostCreated`、`PostUpdated`、`PostUnpublished`、`PostScheduled`、`PostUnscheduled`、`PostDeleted`（冪等 no-op 發 `PostPublishRepeated`、`PostUnpublishRepeated`、`PostUnscheduleRepeated`；每個成功的寫入一次，店主與代行都發，選用的 Actor 是代行者，A7-D27）、`CommentCreated`、`CommentReplied`、`PostLiked`、`CommentLiked`（留言被按讚，帶按讚者與留言作者的 (kind, id)；只在真的新增一列時發）只帶領域鍵。A7-3 的 legacy relay 另經 `Module.CommentForRelay`（不帶觀看者、按 ID 讀留言此刻的內容與計數）補通知的留言快照，隨 relay 在 A8 刪除。
- 對 moderation 提供 `ApplyTakedown`、`ReleaseTakedown`、`ContentOwner`（買家警告是 moderation 的措施）；證據以 owner freeze、snapshot ID 讀取與 `preservation` 模組的 holder API 管理。seller 讀取依 owner 公開 API 取摘要或完整快照。對 `httpapi` 提供 `AvailableLinks`（一批貼文 id 與討論串 `(店家, thread_id)` 此刻賣家點得進去的：貼文沒有軟刪就算，下架不擋，因為賣家中心讀自己的貼文看得到下架的；討論串只在對外讀得到時才算，與 `GetThread` 同一個算式、觀看者為未登入者，即頂層可見或是佔位項目而底下有可見回覆；每類一個查詢，唯讀不鎖；給賣家與後台讀措施快照的 `link_available`，Will 2026-11-19），對 `httpapi` 提供 `ContentPreviews`（依內容 ID 讀本文與貼文或店家 ID，組成買家的處分頁，見 `moderation.md` §3.2），對 httpapi 的封鎖入口提供 `ContentAuthorFor`（讀取者讀得到的留言或討論區留言的作者與所屬店家：套用列表的觀看者規則，含父列被封鎖排除；店主讀自己店的內容時不套個人封鎖；讀不到回 `Found` 為假，A7-2e）。
- `ApplyTakedown`（內容下架措施）不登記重貼樣本：措施帶 social 證據快照時（檢舉案件或重刊比對凍結的）沿用並加 `MEASURE` hold，即使貼文之後改過或軟刪；快照不存在或不屬於該店該貼文時回 `SnapshotNotOwnedError`，整個措施回滾。`RegisterViolatingImages` 依 `moderation` 帶入的圖片選擇從措施的證據快照登記（`contentmatch.md` §2），`CurrentImages` 回貼文的內容識別與圖片；`SeenIdentities` 與鎖後的識別不同回 `ErrContentChanged`。凍結快照時把圖片的 PDQ 寫進快照。
- 後台貼文列表 `ListAdminPosts`（A7-2f-5）：不含草稿與已刪除的貼文，建立時間新到舊（keyset `(created_at, id)`，預設 20、上限 50），`AdminPostFilter.TakenDown` 為真只列有下架列的貼文，每篇帶 `TakedownMeasureID`（同 `ListOwnPosts` 的規則）；授權在 `httpapi` 的後台 interceptor。貼文是店家的內容，沒有平台隱藏（A7-D5′）：解除下架走 `moderation` 的措施撤銷。對外是 `httpapi/social` 的 `SocialAdminService.ListPosts`（權限 `social.posts.list`），handler 組合本方法與 moderation 的 `OpenReportCounts`。
- 買家刪帳與店家退場各有實體清除 job；social 的 `StoreRetired` 訂閱者保留內容 purge 排程，purge 略過 active-held evidence snapshot，週期 sweep 為 backstop。此訂閱只處理內容 purge，不再更新 evidence holds；貼文的快取失效經 `platform/revalidate` 的 tag。
- 重刊比對（決定第 9 條）：賣家 `status` 只表達意圖，發布與編輯照常寫入；可見性由上面的公開可讀閘門擋。比對的排程與處置屬於 `moderation`（`moderation.md` §9）。`CreatePost`（`publish_now`）、`PublishPost`、到點的排程發布與已發布貼文改內文或圖片，在寫入的交易內以 `PublishRequired` 發 `PostContentChanged`（只帶貼文 ID；沒有 `moderation.post_content` 訂閱者時寫入失敗）。social 提供 `MatchContent`／`FreezeMatched`：內容識別是內文與圖片的雜湊（`internal/model.ContentIdentity`），只改標籤不改變它；`MatchContent` 在交易外讀貼文（草稿、已刪、沒圖，就回無命中），經 `contentmatch.Match` 比對；`FreezeMatched` 在呼叫方交易內鎖貼文，已是草稿、沒圖或識別不同就放棄，否則凍結內文與圖片（含 PDQ，新 `capture_id`）。`OpenMatchReview` 驗快照歸屬並掛 `MATCH_REVIEW` 保全；`RELEASED`、`VOIDED`（含撤銷措施連帶關閉的待審）與撤銷下架時，social 在同一個交易內以內容識別比較現況與事件帶的快照：不同、沒有快照參照或快照列讀不到才再發 `PostContentChanged`，相同、貼文不存在或非已發布就不發；比較在解除快照保全的同一個交易裡做。這裡讀貼文不鎖列（先鎖貼文會倒轉鎖序）：`moderation` 的結案與撤銷交易經 seller 持有貼文所屬帳號全部店家的 `FOR UPDATE`，比對工作要處置前得先在 `LockRepostParties` 取同一批鎖，所以在那之後讀到的待審一定是已結案的；讀之後才提交的修改由它自己的事件與工作處理。這兩個方法不在措施 transaction 裡鎖貼文：同一 transaction 之後的呼叫與事件可能鎖 catalog 的列，social 先鎖會倒轉全域鎖序（`TestProductionLifecycleEventsRespectLockOrder` 抓過）。確認待審建立的措施重用凍結快照：`ApplyTakedown` 依快照的內文與 PDQ 登記指紋（舊快照沒有 PDQ 時以原始資產的指紋補），即使貼文之後改過或軟刪。取消發布、編輯、發布與排程都不受待審影響。
- 依賴：`buyer`、`seller`、`media`、`catalog`（貼文能否掛商品由 `VerifyLinkable` 判斷）與 `contentmatch`；依賴圖的唯一來源是 `internal/arch/modules.go` 的 `InternalDependencies`。

## 2. 貼文與 hashtag

- 貼文生命週期：DRAFT → PUBLISHED → UNPUBLISHED → PUBLISHED；刪除是軟刪。公開有要件，商品經 port 驗證（存在、上架中、屬於這家店），圖片在寫入貼文的 transaction 內 `Confirm`（上傳者是操作的人：店主本人，或代行的管理員加被代行的店；兩者不能互用對方的 token），被換掉、清掉或整店退場清除的資產 `MarkDeleted`（軟刪保留圖片）。
- 追蹤者通知（ADR `docs/adr/2026-12-30-notices-follow-current-visibility.md`）：`social.notify_followers` 每分鐘找出未登入者讀得到、`published_at` 在 7 天內、`followers_notified_at` 為空的貼文，逐篇在自己的 transaction 內鎖列、重新確認、寫時間並發 `PostVisible`；一篇失敗不擋其他篇。每篇只通知一次，下架再發布不重發。`published_at` 是第一次發布的時間，所以第一次發布 7 天後才重新發布的貼文，即使沒通知過也不通知。7 天是猜測值（`post.NoticeWindow`）。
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
- 作者可編輯自己的內容（已被下架的內容不可編輯，不分作者是買家或店家）；作者或該店可刪除，刪除冪等。
- 頂層項目不可見而底下有可見回覆時，列表回佔位項目（只有 ID、時間、狀態；state 為 DELETED 或 HIDDEN），回覆照常顯示並計入；沒有可見回覆時整則不出現。
- 單一討論串（`GetForumThread`，A7-D29）：讀店 `store_id` 的一則頂層留言與回覆的第一頁，頂層的可見、佔位與封鎖規則同上（`reads.GetForumThreadTop` 與 `ListTopLevelForumEntries` 共用同一個查詢本體），回覆走 `ListForumReplies`；回覆的後續頁用 `ListForumEntries` 帶 `parent_id`，`next_page_token` 以該 RPC 的範圍簽發。頂層沒有列（不存在、別家店、回覆不是討論串、店家讀不到、被封鎖排除、已刪除或隱藏而沒有可見回覆）一律 NotFound，不區分原因。守門：`TestGetForumThreadReturnsOnlyThatThread`、`TestGetForumThreadShowsAPlaceholderForADeletedTopWithVisibleReplies`、`TestGetForumThreadIsNotFoundForOtherStoresMissingAndGoneThreads`。佔位只有刪除與下架，對所有觀看者一致。被內容下架的頂層留言或討論區留言：底下有可見回覆時回 state 為 HIDDEN 的佔位項目（不是 DELETED），回覆照常顯示並計入。
- 讚：貼文只有買家（`post_likes (post_id, buyer_id)`），留言與討論區帶 `actor_kind`。瀏覽每個台北日去重，觀看者鍵由 `internal/platform/viewerkey` 產生（登入者用帳號，訪客用 IP 與 User-Agent，雜湊含貼文 ID，每日換 salt）；分享同一位買家同一篇只算一次。
- 以 ID 取列：呼叫者看不到的留言或討論區留言，回應和不存在完全相同；看得到但不能做才回 permission_denied 或狀態錯誤。「看得到」是公開可讀且通過觀看者的封鎖規則；貼文店主另看得到自己貼文底下的每一則，討論區店主看得到自己店的每一則。取列函式在 `internal/fetch`，只憑 ID 的 sqlc 查詢由 `TestContentRowsAreOnlyLoadedByIDThroughTheFetchFiles` 限制呼叫者。
  - 修改：不存在、作者已刪除、非作者又看不到回 not_found；看得到但不是作者回 permission_denied；作者改自己已下架的回 failed_precondition。
  - 刪除：作者與店主取得到任何狀態（重複刪除照舊成功，店主可刪已下架的）；其他人看得到回 permission_denied，看不到回 not_found。
  - 按讚：看不到回 not_found。收回讚只刪自己的讚；不存在、看不到、沒按過讚、店家身分不是該貼文的店主都回同樣的成功。沒有買家也沒有店家身分回 permission_denied。
  - `CreateComment`、`CreateForumEntry` 的 `parent_id` 是請求內容的引用：不存在、屬於別篇貼文或別家店、看不到、已刪除、已下架都回 invalid_argument，違規欄位 `parent_id`；沒帶 `reply_to_id` 而討論串頂層讀不到時也回它。`reply_to_id` 不可用回 invalid_argument，欄位 `reply_to_id`。
  - `ListComments`、`ListForumEntries` 帶 `parent_id` 時，上層是讀取的對象：列表看不到它（含沒有可見回覆的已刪除或下架項目、被封鎖者的項目、不是頂層、屬於別篇或別家店）和不存在一樣回 not_found；貼文讀不到時先回貼文的 not_found。
- 使用者看得到的錯誤句子都在 `internal/text`（`zh-TW.json`、`en.json`，`make uitext` 生成 `text_gen.go`，不得手改），語系取自 `uitext.LocaleFrom(ctx)`。`apperr.*` 的參數不得有字串字面值，只許 `"%s", text.X(locale)`；商品驗證的 port 回 `ErrProductNotAvailable`／`ErrProductNotOwned`，句子由 social 給。

## 4. 公開可讀與讀取規則

- **公開可讀**：一則內容公開可讀，若且唯若店家可曝光（`seller.pub_exposable_stores`）、貼文已發布、沒有被內容下架、沒有重刊比對的扣住（`social.match_holds`）、內容自己的旗標 `counted` 為真；留言與討論區留言的旗標含「沒有被內容下架」，貼文底下的留言跟著父貼文。
- **重刊比對**：發布（含建立即發布與排程發布）、已發布貼文改內文或圖片、撤銷下架且內容與證據不同時，在寫入的交易內、鎖著貼文列時同步比對：高信心在 `social.match_holds`（貼文 ID、建立時間）寫一列扣住（已扣住不是錯誤），否則刪掉既有的扣住，扣住與解除之後讓貼文快取失效；草稿與沒有圖片的貼文不比對；比對失敗讓儲存失敗。比對之後才發 `PostContentChanged`。待審不影響可見性、發布與排程；`OpenMatchReview` 只掛 `MATCH_REVIEW` 證據保全。店家退場時刪除該店的扣住並清快取。給 `moderation` 的方法：`MatchContent`、`FreezeMatched`、`ReleaseHold`（鎖貼文列，內容識別相同才刪扣住）、`ListScreenable`（依帳號列出非草稿、未刪除、有圖片的貼文 ID，依 ID 翻頁）；取消發布的貼文屬於可比對內容。
- **內容下架**：社群內容被 `moderation` 的內容下架措施（`CONTENT_TAKEDOWN`，規格 `moderation/measures.md` §5）下架後，所有公開讀取都看不到它，措施被撤銷後立即回來。
  - 下架狀態：social 擁有 `content_takedowns(measure_id, post_id | comment_id | forum_entry_id)`，一列一個（措施，內容），恰好一個內容欄位非空（CHECK），內容欄位是外鍵，內容不存在時措施的建立回滾。同一則內容同時至多一個生效中的下架措施（三個部分唯一索引 `content_takedowns_post`、`_comment`、`_forum_entry`），撞到回 `CONTENT_TAKEDOWN_ACTIVE`；撤銷的 transaction 先刪舊措施的列，新措施才可能存在；(措施, 內容) 的唯一索引服務撤銷依措施找列。`TestSecondReplicaRowForTheSameContentViolatesTheUniqueIndex`、`TestSecondTakedownOfTheSameContentIsRejected` 鎖住它。
  - 寫入：`ApplyTakedown`、`ReleaseTakedown` 由 `moderation` 在建立與撤銷措施的同一個 transaction 直接呼叫，只處理帶 `Contents` 的內容下架。建立時插入並讓被下架的留言與討論區留言重新求值，排貼文與店面頁的快取失效；撤銷時只刪該措施的列並重新求值，另一個措施仍下架同一則內容時維持隱藏。呼叫方回滾時這些列跟著回滾。**建立時核對歸屬**：鎖住留言與討論區留言的列之後，核對每則存在的內容作者是 措施的店家（貼文的作者是所屬店家；留言與討論區留言的 `actor_kind = STORE` 且 `actor_id` 相同），不成立回 `TakedownContentError`（內容種類與 ID），整個措施回滾；每一條建立入口共用這一條。買家內容下架（`BuyerID`）只收留言與討論區留言，作者必須是該買家；內容已刪除或清除回 not_found；不登記內容比對，也不動證據 hold（`moderation.md` §3.1）。已軟刪的自家內容（被檢舉之後刪除）成立，但不寫下架列：沒有公開可見的東西要隱藏，措施照常記下；列已清除的內容同樣成立且不寫下架列（歸屬由 moderation 以案件快照核對）；存在但是別家店的內容仍回錯誤。貼文不加鎖：作者不可變，核對之後被店家軟刪只多一列下架列。不認得的內容種類（值域在 `platform/contentkind`）同樣是錯誤。守門：`TestTakedownRejectsContentThatIsNotTheMeasureStoresOwn`、`TestTakedownOfDeletedOwnContentSucceedsWithoutReplica`、`TestTakedownOfUnknownContentKindFailsTheCallersTransaction`。
  - 讀取：貼文沒有計入旗標，`visibility.ReadablePosts` 對 `post_id` 加 NOT EXISTS（走 `content_takedowns_post`；扣住另加 `match_holds` 的 NOT EXISTS；`TestTakedownPredicateKeepsTheReadPlansIndexed` 守住 feed、店面頁、hashtag 與單篇讀取的計畫）。留言與討論區留言走旗標，計數同旗標。
  - 店主讀自己的店（`OwnerPosts`、`ListOwnPosts` 等不套公開條件的讀取）仍看得到被下架的貼文，沒有標記；賣家端的下架標記在 A7-4。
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
- 買家限制（`backend/docs/modules/buyer.md` §6a）併在同一個身分解析：`actor.Resolver` 確認買家營運中之後檢查，涵蓋上列三個入口與分享（`ForSelfService`），受限回 `BUYER_RESTRICTED`。編輯也算寫入；刪除與取消讚、店家身分的互動不受影響。
- 不檢查店家封鎖的路徑：`ForSelfService`（分享）、刪除自己的內容、取消讚（不解析買家身分）；瀏覽不經身分解析。被店家封鎖的買家仍讀得到店家的公開內容。
- 封鎖檢查的來源是 `Deps.StoreBlocks`：必要依賴，`New` 缺它就 panic；型別是只含 `StoreBlocksBuyer` 的介面，正式組裝傳 `seller.Module`（`seller.Reader` 不提供它）。封鎖查詢的量測在 `git show 6647cbfdc:./backend/docs/plans/2026-10-18-a7-social/step-1b-perf/README.md`。

## 6. 計數

- 計數存在獨立的 stats 表（`post_stats`、`comment_stats`、`forum_entry_stats`），`CHECK (>= 0)`：維護出錯時寫入失敗，不漂移成負數。留言數含回覆，每則頂層留言另有回覆數；所有觀看者看到同一個數字。
- **維護路徑只有 trigger 與 reevaluate**（`db/objects.sql`）。寫入端不直接改 stats；重算例外：依 ID 由小到大 `SELECT … FOR UPDATE` 鎖一批 stats 列，再用另一個語句分組計數、只覆寫不同的列。
- 「是否計入」唯一的定義是 `social.reevaluate_comments`／`reevaluate_forum_entries`（`LANGUAGE sql BEGIN ATOMIC`）。輸入只有 social 自己的表：`deleted_at`、`content_takedowns`、`inactive_authors`。Go 沒有第二份述詞，`visibility.Counted` 只讀旗標。
- 每則留言與討論區留言存旗標 `counted`。reevaluate 對一批內容鎖定後求值，旗標不同才改旗標並加減貼文的留言數與父項的回覆數；冪等。
- trigger（留言與討論區留言的建立與 `deleted_at` 改變）、買家刪帳的訂閱者（`stats.MarkAuthorInactive`）與每日對帳都只呼叫 reevaluate。stats 是旗標之和，旗標只由 reevaluate 改，所以讀取與重算不重新推導。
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

## 8. 下架與證據

- 下架與解除先鎖目標內容列（與刪除相同的鎖），讓歸屬檢查和寫入看到同一個已提交的狀態。
- 店家與買家的名稱、頭像在讀取時由 seller、buyer 批次補，social 不存快照。
- `evidence_snapshots` 以案件或 measure ID 作 `capture_id`，依捕捉來源、內容種類、內容 ID 與內容雜湊去重；同案件同版本重報沿用 snapshot ID，案件措施另加 `MEASURE` hold。direct measure 以 measure ID 建新快照。Hold 期限由 `preservation` 模組 管理；建立快照與首個 hold 同 transaction。快照擁有其 SECURE 圖片副本；無 active preservation hold 時，cleanup 在刪快照的同一 transaction 呼叫 `MarkDeleted`。清除無 grace，最後一個 hold 結束後即可刪除；認領、略過有 hold 的快照、`MarkDeleted` 去重、刪列與 River job 的政策在 `internal/platform/evidence`，各模組只提供 claim 與刪列的 SQL。

## 9. 已知限制

- 標籤的「包含」搜尋沒有索引（子字串 `LIKE`）：10⁵ 貼文下完整的建議 query p95 ≤ 146 ms。量測結果在 `CARRYOVER.md`「pg_trgm spike 與效能量測」。包含搜尋的 p95 超過 300 ms 時要重新評估。
- keyset query 都是 Index Cond，包含 `ListHashtagPosts`（排序鍵複製在 `post_hashtags.published_at`，由 trigger 維護）。實測 p95 超過 300 ms 時要重新評估；量測在 `git show 6647cbfdc:./backend/docs/plans/2026-10-18-a7-social/step-1a-perf/README.md`。
- 商品驗證經 port 呼叫舊的 product-service（跨行程），在 transaction 之前呼叫。
