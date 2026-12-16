# social 模組的沿用盤點 — 舊規則、傳輸層與差異

## 舊規則

第一步逐條列出的舊驗證與語意（出處是 social-service 的原始碼）；新程式照這些值，除非「新」欄另有說明。

| 規則 | 值 | 出處 | 新程式 |
|---|---|---|---|
| 貼文與留言的文字長度上限 | **舊碼沒有上限**：欄位是 `TEXT`（`db/schema/schema.sql:5,146,201`），gateway 只有 `binding:"required"`（`gateway/internal/handler/post.go:719,773,829`、`seller_forum.go:166,218,271`），client 也沒有 maxLength | 同左 | 設計書 §1 寫「照舊」，但舊的沒有值：Will 2026-10-23 定貼文、留言、討論區留言各 2200 個字元（`internal/model` 的 `MaxPostBodyRunes`、`MaxCommentBodyRunes` 與 `schema.sql` 的 CHECK 同值） |
| 每則貼文的圖片數 | 公開中的貼文恰好 1 張；多於 1 張一律拒絕 | `SI/grpc/handler.go:293-296`（建立）、`:354-357`（更新）、`usecase/post.go:111-125` | 新：恰好一張圖（一個 staged token），轉為 PUBLISHED 與已發布的貼文被編輯時驗證 |
| 公開要件 | 要有 1 張照片、內文非空白；草稿可以不完整；已發布或排程中的貼文編輯後仍要滿足 | `SI/usecase/post.go:111-125`、`:297-304` | 同 |
| 內文空白 | 留言、討論區留言、編輯一律 `strings.TrimSpace(content) == ""` 拒絕 | `SI/usecase/comment.go:164,285`、`forum.go:77,96,137` | 同（`trimtext.Trim`，同一個集合），並在寫入前去頭尾空白 |
| 標籤 | 最多 10 個、每個 1–40 個字元、字元集 a-z、0-9 與漢字（`unicode.Han`）；正規化：去頭尾空白與開頭的 `#`、NFC、名稱 ASCII 小寫；依名稱去重 | `SI/domain/hashtag/validator.go:5-12,17-45,47-81`、`normalizer.go:20-32` | 同；DB 不重寫一份 Han 的範圍，字元集只在 Go 驗證 |
| 每頁上限 | 預設 20、一般清單上限 50、後台 100 | `SI/domain/constants.go:6-13`、`usecase/post.go:98` | 預設 20、上限 50（後台的 100 屬於 moderation）；keyset，不回總數 |
| 標籤建議與熱門 | 建議預設 10、上限 20；熱門預設 20、上限 50、區間最長 1 年；「包含」搜尋用 pg_trgm 的 `%`（相似度）；熱門以綁定建立時間（`ph.create_time`）分窗 | `SI/usecase/hashtag.go:248-251,266-300,317-340`、`db/queries/hashtag.sql:53-75` | 建議預設 10、上限 20；熱門預設 20、上限 50，以 `published_at` 分窗（M6）；「包含」改成子字串 `LIKE`（需求是包含，相似度不是子字串比對），pg_trgm 的 spike 結果是現在不需要（見「pg_trgm spike 與效能量測」）；熱門的區間長度上限屬 A7-2 的請求驗證 |
| 重新發布時的 `published_at` | 轉為「已發布」的每一次命令都重寫為現在，包含已經是已發布時再發布一次；下架不清它；草稿為 NULL | `SI/db/queries/posts.sql:118-129,166-181` | **改（Will 2026-10-23）**：`published_at` 固定在第一次發布，下架再發布沿用原值，已經是 PUBLISHED 時再發布是冪等 no-op（不寫入、不發事件、不遞增 version）；理由：動態牆與熱門以它排序，不能讓店家靠下架再發布洗版（`SetPostStatus` 用 `COALESCE(published_at, now)`）。`PostPublished` 事件只在非 PUBLISHED 轉入時發（SD8）；`post_hashtags.published_at` 的反正規化也依賴這個不變性 |
| 頂層留言刪除後回覆的舊行為 | 回覆列留在 DB，列表 API 只列頂層留言並以頂層數當 total，所以回覆隨頂層一起消失 | `SI/usecase/comment.go:42-54,220-221` | 改成佔位符，見上一節 |
| 回覆的規則 | 回覆的父一律壓成頂層；**回覆只限貼文所屬的店**（買家不能回覆）；店家身分只用在自己的貼文與討論區；討論區的回覆沒有這個限制（買家也能回覆） | `SI/usecase/comment.go:178-198`、`actor.go:39-57`、`forum.go:105-130` | 同；新增：`reply_to` 只接受同篇、同一串（父本身，或同一個父底下的回覆）、沒有刪除、沒有隱藏、作者沒有停用的留言（SD4）；沒給 `reply_to` 時是父留言。舊碼對 `reply_to` 不做任何檢查（`comment.go:178-198` 把前端給的 `replyToID` 原樣存下，只用它取被回覆者的名字；`forum.go:105-130` 的 reply_to 就是前端給的父，壓平之前的那一個），所以串外的 `reply_to` 在舊資料裡是可能出現的；新規則由複合 FK（`thread_id`）保證 |
| 編輯與刪除 | 編輯只限作者本人（已刪除是 NotFound）；刪除限作者或貼文所屬的店（討論區同）；刪除沒有冪等（重複刪除重複扣數） | `SI/usecase/comment.go:284-350`、`forum.go:136-175` | 同；刪除冪等（SD5）；被隱藏的內容作者不能編輯（SD7） |
| 事件預覽 | 以位元組截斷到 100（`PreviewMaxLength`），中文會切在字中間 | `SI/domain/constants.go:14`、`usecase/post.go:197-200`、`comment.go:229-232,263-266` | 以 rune 截斷到 100（SD9） |
| 停權時被擋的寫入 | 只有店家身分在自己的貼文上留言與回覆、在自己的討論區留言與回覆（`ErrSellerSuspendedOperationBlocked`）；買家與對他人店家的寫入不受影響 | `SI/usecase/comment.go:196-198`、`forum.go:88-90,122-124`、`errors.go:29-32` | 見上一節的能力對應 |

## pg_trgm spike 與效能量測

詳細結果、環境與指令：`git show 6647cbfdc:./backend/docs/plans/2026-10-18-a7-social/step-1a-perf/`（`README.md`、`seed.sql`、`measure.go`、`spike-trgm.sql`）。環境：`postgres:18-alpine`（PostgreSQL 18.6，musl）、locale `en_US.utf8`（libc provider）、128 MB `shared_buffers` 的預設設定；資料是合成的（店家 10⁴、貼文 10⁵、標籤列 4×10⁵、留言 7×10⁵、讚 10⁶）。

- **「包含」搜尋用 `LIKE '%q%'`，不加 pg_trgm**：1–4 個漢字共 332 個查詢字串，`LIKE` 與 `strpos` 的列數全部一致；不用索引的謂詞掃描 14–17 ms（397,437 列，Parallel Seq Scan），完整的建議 query（含對每個比對到的列探測店家可曝光）p95 85–146 ms，低於 300 ms 的門檻。停止條件（CJK trigram 不可用而包含搜尋必要）不成立。
- **pg_trgm 在這個 locale 下可用，但對常見的查詢長度沒有幫助**：漢字被當成字詞字元切 trigram（`show_trgm('烘焙茶')` 有 4 個），3 個漢字的包含搜尋走 GIN 5 ms、4 個漢字 0.7 ms；1–2 個漢字抽不出 trigram，有索引也是 Seq Scan（16 ms）。在複本上加 GIN 與其他索引後整組量測反而更慢（建議 244–651 ms），所以沒有留索引、沒有 migration。重新評估的觸發：包含搜尋的完整 query p95 超過 300 ms 時，3 字元以上加 GIN、1–2 個字元靠限制最短長度；正式環境換成 glibc 的 Postgres 時重跑 `spike-trgm.sql` 的第 1 節（切分看 libc 的 `iswalnum`）。
- **10⁵ 貼文下的讀取情境**：初量 28 個中 27 個 p95 ≤ 300 ms，超過的是 `TrendingHashtags` 取近 365 天（392 ms）；主 session 2026-10-23 決定窗口上限降到 30 天（見 M6 的沿用盤點），近 30 天 p95 45–92 ms（三次量測，機器有雜訊）。每個 `pub_*` 都被內聯（沒有 Function Scan）。
- **keyset 游標是單一列比較**：`NOT has_cursor OR (row) < (...)` 在 generic plan 下是 Filter（成本與游標深度成正比，動態牆 90% 深度 54.78 ms 對第一頁 2.70 ms），所以 13 支 keyset query 全改成 `(a, id) < ($, $)`（Index Cond），第一頁由 `model.DescStart()`／`AscStart()` 給方向的極值游標（`TestKeysetQueriesCompareOneRowAndHaveNoBooleanSwitch` 擋回頭；`TestFirstPageEqualsSentinelCursorAndDeepPagesHaveNoGapsOrDupes`）。`ListHashtagPosts` 的排序鍵複製在 `post_hashtags.published_at`（索引 `post_hashtags_feed`：`(name, published_at DESC, post_id DESC)`，partial `published_at IS NOT NULL`），游標也是 Index Cond（熱門標籤第一頁 p50 78 ms → 4 ms）；唯一的例外是 `ListHiddenContentOf`，見下一列。細節與量測在 `step-1a-perf/README.md`。

## 傳輸層的沿用盤點

舊 gateway 的 handler 與 gRPC 的機制，以機制為單位（認證與身分、錯誤、分頁、快取、請求大小、限流、trace、下游呼叫的逾時與重試）。新的對外 API 照〈API 設計規範（Connect）〉。A7-1a 沒有對外入口（舊 social-service 照常服務），這一節只記已知的對應，Connect 的宣告表與 handler 在 A7-2。A7-2c 的 `SocialAppService` 能力宣告表在 `internal/httpapi/social/declaration.go`（key 是生成的 procedure 常數，涵蓋全部方法；店主方法宣告 `seller.Cap*`，買家與店家共用的方法寫「依資源判斷」豁免與理由，`NewApp` 時雙向對照）。它只記錄與對照，不執行：能力的檢查維持在 social 模組內（`seller.Authorize`，帳號路徑與代行路徑同一個入口，step-1a-design），宣告與模組的實際檢查由 `TestOwnerDeclarationsMatchTheModuleChecks` 對齊；店主的讀取（自己的貼文、店家範圍的留言、動態數）要 `CapContentContract`（只要求店家營運中，停權時放行；ADR 修訂「收縮需要的讀取放行」）。

| 沿用的機制 | 必要條件 | 今天是否成立 | 業界在同樣條件下的做法 | 決定 |
|---|---|---|---|---|
| 分頁用 page／pageSize 加 `COUNT(*)`（M20） | client 顯示總頁數 | 不成立 | AIP-158 keyset，不回總數 | 改：模組的列表都是 keyset 的 `After` 游標加 `Next`；要顯示留言數用貼文的 `comment_count` |
| 使用者面的錯誤句子是中文字串（`pkgerrors`、`bizcode`） | gateway 直接轉給 client | 部分：買家與賣家介面是 zh-TW／en | 伺服器句子進共用文案目錄（多語系 ADR） | 改：所有 `apperr` 訊息與 media 欄位錯誤的句子都在 `internal/text`（`zh-TW.json`、`en.json`，`make uitext` 生成；買家與賣家受眾在 default 段、處分與隱藏的後台員工受眾在 staff 段），Go 裡沒有使用者面的字面常數；語系取自 `uitext.LocaleFrom(ctx)`。en 還沒翻（非 required 語系，缺字以 zh-TW 補）。Go 端沒有「不得有字面常數」的守門（seller 也沒有）；觸發：多語系文案輪核准 en 時補 en.json |
| 留言／貼文 SSE 與 `counter.delta` 事件 | 即時推 | 不成立（計畫 Q3：不即時推） | 打開或下拉時才拉 | 刪：不建 |

## 與 social-service 的差異

資料沒有搬移（系統從未上線），schema 是新的 baseline。

- 標籤：`hashtags` 實體表與 `post_count` 刪除，改 `post_hashtags` 值的集合（不建 `hashtags` 表的理由：隨貼文整批讀寫、不被以 ID 指稱）。
- `comments` 與 `forum_entries` 不合併：容器不同（貼文與店家）、留言有讚而討論區沒有，合併要「容器恰好一個」的 CHECK 與兩套讀取。
- 買家的社群處分 `sanctions`：`kind` 目前只有 `WARNING` 一個值；沒有到期欄位（A7-D16：A7 只有永久效果，買家條款定出處罰階梯時再加欄位，並同時加到期解除的 job 與事件）。第二個種類落地時不必改欄位、`MySanctions` 的回傳形狀與 proto／uitext 的種類 enum。今天成立的只有「計畫已決定帶型別」，沒有第二個種類的需求，所以 `kind` 是預留，不是需要。觸發：買家條款寫好（有第二個種類）→ 值與規則加進 `SanctionKindValues` 與 CHECK；A7-2 定 proto 之前若 Will 決定不預留，刪 `kind`、`SanctionKind` 與 CHECK（改動範圍：schema、`model.Sanction`、`Warn`、`MySanctions`、測試）。
- 熱門（本週主題）`TopPosts`：照搬 website 現行算法（最新 30 篇公開貼文中依瀏覽數取前幾名），畫面不變；改算法（加權、時間窗）是產品題。
- 「計入」的單一定義在資料庫的 `reevaluate_comments`／`reevaluate_forum_entries`（`BEGIN ATOMIC`，只讀 social 自己的表：`deleted_at`、`hides`、`content_takedowns`、`inactive_authors`），結果存在每則留言與討論區留言的旗標 `counted`；讀取直接用旗標，重算是旗標的加總（`reads/recount.go`，一個 keyset 範圍一個語句、分組 COUNT、只覆寫不同的列）。trigger、買家刪帳的訂閱者與每日對帳都只呼叫 reevaluate（ADR `2026-10-23-social-counts-in-stats-tables.md` 文末兩則修訂）。舊的 `comment_counted` 函式與 view 刪除。資料集測試 `TestStatsMatchTheDatasetAfterRandomWrites` 以獨立寫的 SQL（對 `buyer.buyers` 的現況）對照計數與旗標。
- 買家刪帳的事實複本 `inactive_authors`（D-sync，Will 2026-10-23）：必要條件是「資料庫端維護的旗標依賴 buyer 擁有的事實，而函式不能參照別的模組」。業界：Discourse、Lemmy 的旗標由發動的請求同步寫入；replication of reference data 是模組化單體的標準做法。只增不刪（買家不會回到營運中）。觸發：`reevaluate_*` 改成不存旗標（讀取時推導）時複本不再需要；內容下架複本 `content_takedowns` 用同形狀但可刪除（下一列）。
- 內容下架複本 `content_takedowns`（D-sync，Will 2026-10-23；A7-1c）：必要條件同 `inactive_authors`（旗標與公開讀取依賴 seller 擁有的措施，而 social 的函式與讀取不能參照 seller 的內部表）。業界做法同上（發動的請求同步寫複本）。與買家那張不同：措施可撤銷，所以建立插入、撤銷刪除，並重新求值；同一則內容同時至多一個生效中的下架措施（seller 的 `measure_contents_one_enforced`，Will 2026-11-17），複本仍以 (措施, 內容) 為唯一鍵。每則內容一個外鍵欄位（比照 `hides`）加恰好一個的 CHECK，內容不存在時外鍵讓措施的建立回滾。歸屬（存在的內容作者是措施的店家；已軟刪的自家內容與已清除的內容成立但不寫複本，已清除內容的歸屬由 moderation 以 owner evidence snapshot 凍結的店家核對）由同一個訂閱者在寫入前核對，不成立回 `TakedownContentError`：「別家店的內容不得被下架」這條不變量放在擁有內容的 social、跟建立措施同一個 transaction，每個入口共用；「內容現存」不是不變量（已刪除與已清除的內容成立），由各入口自己核對：後台 handler 向 `ContentOwner` 核對現存與歸屬（欄位路徑指到那一則），moderation 以案件快照核對。內容種類代碼（`POST`、`COMMENT`、`FORUM_ENTRY`）只有一份，在 `platform/contentkind`，seller 的 `ContentKind` 是它的別名，未知種類是錯誤。貼文沒有計入旗標，公開讀取的述詞對 `post_id` 做 NOT EXISTS（`visibility.ReadablePosts`，走 `content_takedowns_post`，EXPLAIN 在 `TestTakedownPredicateKeepsTheReadPlansIndexed`）；貼文底下的留言跟著父貼文，不另寫列。每日對帳雙向核對 `seller.pub_content_takedowns()`（Go 查詢，單體規則 2 允許），不 join 它。觸發：同 `inactive_authors`。
- 批次寫入者的 stats 鎖（Q2/FDR3）：trigger 維持 row-level，必要條件是單列寫入各自求值最簡單；row-level trigger 對一批列會交錯取 stats 鎖，所以逐列寫入的批次寫入者（清除 job）一律經 `stats.Service.Lock` 依固定順序先鎖；`MarkAuthorInactive` 是一次集合呼叫 `reevaluate_*`，函式在寫入前自己依同一順序鎖整批，不需要 `Lock`（A7-1a C4-6，necessity：拿掉 `Lock` 後鎖的順序與取到的鎖都相同）。觸發：出現不能用 `Lock` 的逐列批次寫入者時，改 statement-level trigger（transition table；量測於 PG 18.6：一個 trigger 只能一個事件，所以約 9 個拆成 14 個；不能有欄位清單；WHEN 不能引用欄位值，要把 `deleted_at` 的比對搬進 body，並防 reevaluate 自己更新 `counted` 造成的遞迴；statement trigger 在零列時也會觸發）。
- 留言列表的頂層索引不排除已刪除的列：佔位項目要列出已刪除的頂層留言。
- 圖片資產 ID 是 `TEXT`（media 的資產 ID 是字串）。

## 帶可見性規則的讀取改用 go-jet（A7-1a，Will 2026-10-23）

| 沿用的機制 | 必要條件 | 今天是否成立 | 業界在同樣條件下的做法 | 決定 |
|---|---|---|---|---|
| 所有 query 都是 sqlc（單體「單體的結構」） | sqlc 能表達模組的全部讀取 | 不成立：24 支 query 共用同一組可見性規則，sqlc 沒有片段（#2244），資料庫物件被 migration 單獨套用擋住 | 可見性規則是應用層 query 層的可組合值（Mattermost、Gitea、Grafana、Lemmy），單一入口加測試保證完整 | 改：這些讀取用 go-jet；其餘 76 支 query 維持 sqlc；理由與重新評估條件見 ADR `2026-09-27-module-internal-structure.md` 的修訂 |
| 每支公開讀取各自 join 外部條件，`readpolicy_test.go` 數次數 | 規則散在多處 | 不成立 | 同上 | 刪：入口型別（`visibility.ReadablePosts`、`CommentsOf`、`ForumEntriesOf`），`reads` 的 AST 測試禁止直接引用 `table.Posts`／`Comments`／`ForumEntries` |
| 把「計入」推進 view 與 `BEGIN ATOMIC` 函式 | 規則要有單一的家 | 單一的家在資料庫的 `reevaluate_*`（先前改在 Go 加生成 plpgsql，同日被取代） | 同上 | 改：輸入全是 social 自己的表（買家刪帳的事實有複本），`BEGIN ATOMIC` 函式存旗標，Go 沒有第二份述詞；沒有生成器，也沒有規則 6 的第二個例外，見 ADR 兩則修訂 |

**已知取捨**（量測在 `step-1a-perf/README.md`）：jet 的結果欄位在編譯期不檢查（sqlc 會）：改由 `TestRegisteredQueriesDescribeTheirRowStructs` 對測試資料庫 Describe 比對（零列也查得到）；每支 query 的渲染 SQL 有 golden 檔，review 看得到 SQL 的差異。重新評估的觸發：go-jet 12 個月沒有新版本或與 pgx、PG 不相容 → 同一套述詞改用 bob；公開讀取 p95 超過 300 ms → 讀取模型。


## 公司時期未完成項

legacy-backlog「A7 social」段的 4 項（A7-5 對照現行程式碼）。#1632、#2779、#3513 屬於檢舉面，結論在 `moderation/CARRYOVER.md` 的同名段落，這裡只留對應。

| 項目 | 結論 | 依據 |
|---|---|---|
| #2692：`GET /public/posts/{id}` 不檢查發布狀態，未發布的貼文讀得到 | 修掉（SD1）：公開單篇套用公開可讀述詞（已發布、未刪、未被內容下架、店家可曝光），讀不到一律 NotFound；瀏覽數不在讀取裡累加 | `social.go:399` `PublicPost` → `internal/post/read.go:138` `Public`（`reads.GetPublicPost`，無列回 NotFound）；`TestSD1DraftIsNotPublic`（`visibility_integration_test.go:160`，匿名讀草稿與其留言回 NotFound）、`TestSD1SD2PublicReadabilityPredicate`（同檔 74，下架、貼文刪除、店家不可曝光等情境） |
| #1632：`AdminResolve BAN_USER` 用 `report.TargetID` 而不是解析後的 `TargetOwnerID` | 不再成立（SD10）：結論與依據見 moderation | `moderation/CARRYOVER.md`「公司時期未完成項」 |
| #2779：檢舉佐證在 DB commit 結果不明時盲目 Release | 不再成立：結論與依據見 moderation | 同上 |
| #3513：內容檢舉（31 號設計）稽核寫入沒有 logger、SLA 告警、整合測試、字典詞庫待補 | 逐子項處置，見 moderation；其中字典詞庫的 social 側是 `platform/textfilter`，見上方 M17 與「髒字詞典」列 | 同上 |
