# review 模組

## 職責

訂單項目的買家評價：提交（訂單資格與快照取自訂單）、店家回覆、平台內容下架、公開與作者與店家的讀取、評價統計。給 httpapi/{review,ordering}、httpapi/blocks（`GetReview` 解析 review_id 封鎖參照）、moderation（呼叫 `ApplyTakedown`／`ReleaseTakedown`）、discovery 與 seller 的店家評分（`StoreRatingStats`）使用。行為規格：`git show 79c5bfa41:./backend/docs/plans/2026-11-19-a6-review-im-crm/step-1-design.md`；對外入口在 `httpapi/review`（Connect：ReviewPublicService、ReviewAppService）；`internal/app` 只接刪帳訂閱者與 worker。

## 擁有的資料

schema `review`（`db/schema.sql`）：`reviews`（`order_item_id` UNIQUE）、`review_images`（最多 4 張）、`content_takedowns`、`evidence_snapshots`（評價及店家回覆證據，依 `capture_id` 去重，由 `internal/platform/preservation` 管理）、`rating_recompute_queue`。附圖資產 ID 是 UUID，由 media 擁有。讀取模型：無。回覆的下架狀態（`content_takedowns`）由本模組擁有。

## 發布的讀取介面

無。

## 模組內部結構

- 根套件只保留 `Module`、`New`、轉呼叫方法、對外型別別名與事件。
- `internal/write`（提交、回覆、下架、解除下架）、`internal/read`（列表、單筆、統計）、`internal/rows`（列轉對外型別）、`internal/purge`（刪帳的訂閱者邏輯與清除 job）、`internal/rating`（評分投影的 worker 與對帳）、`internal/text`（伺服器句子目錄）、`internal/model`、`internal/store`（sqlc）。
- 依賴圖的唯一來源是 `internal/arch/modules.go` 的 `InternalDependencies`。
- 依賴收具體型別；訂單由 `*ordering.Reader` 取（`adapters.go`）。

## 不變量

- 公開可讀 = 本文沒有下架（`content_takedowns` 沒有 `REVIEW` 列）、作者不在 `buyer.pub_inactive_buyers()`（join，不複製狀態）；`db/queries/public.sql` 每支查詢以同一段述詞開頭（`testdata/public_predicate.sql`），讀 `review.reviews` 的非公開查詢要列在 `nonPublicReads`（`TestEveryPublicQueryCarriesThePublicPredicate`、`TestNonPublicReviewReadsAreListed`）。新的公開讀取一律放進 `public.sql`。
- 觀看者的封鎖（買家之間任一方向、封鎖店）在 SQL 述詞內、keyset 之前；匿名與有觀看者分兩支查詢；統計不過濾觀看者；店家封鎖買家不影響可見性。
- 一個訂單項目至多一則評價（`reviews_order_item_key`）；鍵是 `ordering.order_items.id`；`product_id`、`sku_name`、`price` 只取自訂單項目，`SubmitInput` 沒有這些欄位；不存商品圖，顯示規則見 `backend/docs/modules/review.md` §3；`currency` 寫入時取評價店家的 `stores.currency`（CHECK 限幣別表）；評價建立後不變。
- 長度以字元計（上限 1000）；附圖最多 4 張（`review_images_position_check`、`MaxImages`）；超過回 InvalidInput，不截斷。
- 訂單不是提交者的，回與不存在相同的 NotFound（A6-D10，先於狀態檢查）；只有訂單狀態 `COMPLETED` 能評價，期限 30 天；`Orders` 回 `ErrOrderNotFound` 才是 NotFound，其他錯誤一律 Unavailable。
- `content_takedowns` 以 `content_kind` 分開記評價本文（`REVIEW`）與店家回覆（`REVIEW_REPLY`），各至多一列；只鎖評價自己的列。本文下架在同 transaction 登記商品評分待重算並排快取失效。守門：`TestReviewBodyAndSellerReplyAreTakenDownAndRestoredIndependently`。
- 店家回覆可被 `moderation` 的內容下架措施（`REVIEW_REPLY`，`content_id` 是評價 ID，A6-D21）下架：生效中的下架存在 `review.content_takedowns`（每則回覆至多一列，重複回 `CONTENT_TAKEDOWN_ACTIVE`），回覆、診斷與 `TakenDownReplyIDs` 只讀它，列表與單筆讀取把 `Reply` 設為 nil（店家自己的視圖也一樣），評價照常、統計不變；`OnMeasureCreated`／`OnContentReleased` 同 transaction 依 id 升序鎖評價列並核對評價屬於措施的店家（不符回 `TakedownContentError`），同一交易寫入或刪除 `content_takedowns`，不發事件（回覆不進評分彙總）（`TestReviewReplyTakedownHidesOnlyTheReply`）。
- 附圖在提交的 transaction 內（買家守門鎖之後）`Confirm`，刪帳清除評價時同 transaction 把附圖 `MarkDeleted`；提交回滾時附圖仍是暫存。守門：`TestRD7AtMostFourImages`、`TestRolledBackSubmitLeavesTheImagesStaged`、`TestSubmitRefusesATokenStagedByAnotherAccount`、`TestRD4PurgeDeletesRowsAndImagesAndMarksTheAssetsDeletedAndIsRerunnable`。
- 買家刪帳：停用事件只排 `review.hide_author`（附圖換加密副本），不刪列；`OnBuyerErasable` 才排 `review.purge_author`，分批刪列與附圖、登記評分重算，任一方有保留的不刪；`review.purge_sweep` 只讀可清除買家（A6-D13）；`review.hide_sweep` 只重排隱藏。守門：`TestDeactivationHidesReviewsImmediatelyViaThePubJoin`、`TestPurgeKeepsReviewsOfHeldPartiesUntilReleased`、`TestDeletionLocksBuyerAndSellerBeforeReviewRows`（offboarding）。
- `Submit` 的 insert transaction 第一句 `Buyers.LockActive`（買家列 `FOR KEY SHARE`，與買家轉移的 `FOR UPDATE` 互斥），NotFound 與 FailedPrecondition 都回 `ReviewAuthorInactive`；清除 job 的唯一性不含執行中的狀態。守門：`TestSubmitIsRejectedAfterDeletionRequestAndWaitsForTheGuard`。
- 本步的 transaction 內不呼叫 provider；`Submit` 撞唯一鍵用 `ON CONFLICT DO NOTHING`，不 catch 23505。

## 不負責

買家名稱與頭像（httpapi 以 `buyer.BatchDisplay` 補）；隱藏的決定與審核（moderation，A6-4）；退款後評價的排除（刻意不做：送出後才全額退款的評價照常計分，見規格 §2）。

## 決策紀錄

review-service 沿用盤點見 `CARRYOVER.md`；改動前先讀相關列。
