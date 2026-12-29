# moderation 模組的沿用盤點

<!-- 決策紀錄：不放進 AGENTS.md，因為 AGENTS.md 每次在這個目錄工作都會載入。模組現行的規則寫在 AGENTS.md。 -->

來源：social-service 的檢舉部分（`backend/services/social-service` 的 `reports`、`moderation_actions`、`usecase/report.go`、`usecase/dispatcher.go`，簡稱 `SI`），盤點 `git show 6647cbfdc:./backend/docs/plans/2026-10-18-a7-social/domain-inventory.md`（M12、M17、M24），決定 A7-D7、A7-D13、A7-D14、A7-D20（計畫 `git show 6647cbfdc:./backend/docs/plans/2026-10-18-a7-social.md`）。對外 API 與特性測試在 A7-2。

## 沿用盤點

social-service 的每個機制，搬進來時都重新判斷過（遷移計畫「模組完成的定義」）：ID 方案、extension、套件、共用 helper、舊的檢查邏輯、schema 慣例、CodeMeta 的值域與錯誤碼。從零設計會不同的，完成前提出來決定。對外 API（舊 gateway 的 handler）的機制在下一節。

| 沿用的機制 | 必要條件 | 今天是否成立 | 業界在同樣條件下的做法 | 決定 |
|---|---|---|---|---|
| 內容擁有者在下架時自動登記重貼樣本 | 下架的每張圖都是違規圖片 | 不成立 | 管理員選定要列入比對庫的媒體（ADR `2026-12-29-curated-violation-samples.md`） | 改：`moderation` 帶管理員的選擇呼叫擁有者的 `RegisterViolatingImages`，自動下架不登記 |
| 主鍵 BIGINT tsid（`reports`、`moderation_actions`，M1） | Java 消費者要以數字 ID 讀 | 不成立：沒有別的模組以 bigint 指稱檢舉或案件；seller 的認定以不透明參照引用檢舉 | 應用層 UUIDv7（ADR 2026-09-25-row-identity-by-data-kind） | 改：案件、檢舉、快照都是 UUIDv7；檢舉人與買家對象用 buyer 的 BIGINT 業務鍵 |
| 一筆檢舉一列、各自帶 `status` 與 `resolved_action`，處置逐筆（`SI/schema.sql:85-97`） | 逐筆處置 | 不成立：同一對象的 30 筆檢舉要處置 30 次，結果不一致；seller 的通報可在分案前逐筆判掉，社群檢舉一律掛案 | 檢舉掛案，一案一個決定（A7-D14） | 改：案件的鍵是對象（內容 `(target_kind, content_id)`、買家 `buyer_id`，兩個 partial UNIQUE `WHERE closed_at IS NULL`，不用生成欄）；決定只存在案件（`decision`、`decided_by_admin_id`、`closed_at`，CHECK 同為 NULL 或同不為 NULL；類別與處置在認定與 `case_measures`）；檢舉不存結果，由案件推導；結案是終態，不重開、不改判 |
| `moderation_actions` 審核動作 audit log，寫失敗被丟棄、沒人讀（M12、SD12，`SI/schema.sql:118-133`） | 稽核每次處置 | 不成立：處分的紀錄歸擁有效果的模組（10e R12，A7-D9） | 處置與紀錄同一個 transaction、可讀取 | 刪：不建處置紀錄表；案件的 `decision` 是決定紀錄，處分本身的紀錄是本模組的認定與措施，內容模組只存下架紀錄（`content_takedowns`）；處置與結案同一個 transaction，寫失敗整個回滾（SD12） |
| `AUTO_REJECT` 與 `REOPEN` 動作（系統自動駁回、重開） | 系統建立者與重開 | 不成立：A7-D7 第 3 項不新增系統建立者；結案是終態 | 重開用新案件 | 刪：不沿用 `AUTO_REJECT`；沒有重開，結案後的新檢舉開新案件 |
| 處置 dispatcher 依 `target_type` 分流，作者解析沒有 kind，先當店家（M12、SD10，`SI/usecase/dispatcher.go:42-89`） | 對象種類決定處置 | 不成立（缺陷）：撞號時猜錯人 | 對象帶 (kind, id)，作者由擁有者回報 | 改：檢舉帶 `(target_kind, id)`；作者向 social 讀（`ContentOwner`），買家作者轉帳號只在 `BAN` 呼叫 identity 之前由 buyer 的 `AccountIDByBuyerID` 做一次；店家不能被停權，店家的內容走本模組的內容下架措施，且內容必須經擁有者驗證屬於指定的店家 |
| `WARN_USER` 只寫稽核，對使用者沒有任何效果（SD11，`SI/usecase/report.go:235-237`） | 警告要有效果 | 不成立（缺陷） | 警告是使用者讀得到的處分紀錄 | 改：警告是本模組的 `WARNING` 措施，作者在「我的處分」讀得到類別與理由 |
| 檢舉原因 8 種 `SPAM`、`SEXUAL`、`FRAUD`、`HARASSMENT`、`FOOD_SAFETY`、`POLITICAL`、`FAKE_NEWS`、`OTHER`（CodeMeta `ReportReasonCode`，`SI/schema.sql:95`） | CodeMeta 的舊契約 | 凍結，不新增值域；政策分類是平台共用的一份（Q5） | 平台政策分類加各入口的子集 | 改：用 `PolicyCategory`，可選項由 `ReporterSelectableFor(種類)` 依適用表推導。對映：`SPAM`→`SPAM`、`HARASSMENT`→`HARASSMENT`、`FRAUD`→`FRAUD`、`OTHER`→`OTHER`、`SEXUAL`→`SEXUAL_CONTENT`（新增）、`POLITICAL`→`OTHER`、`FAKE_NEWS`→`MISLEADING_INFO`、`FOOD_SAFETY` 只在商品與店家可選；`HATE` 新開放（業界檢舉選單都有仇恨言論）；`POLITICAL` 不是平台政策類別，歸 `OTHER` |
| 每人每天 20 筆、24 小時去重，先查再寫（M24、SD23，`SI/usecase/report.go:35,100-112`） | 防濫用 | 成立（濫用防護仍需要），但先 count 再比較有並行空窗，24 小時去重讓結案後與跨日行為不一致 | DB 唯一約束加原子計數；速率限制交給入口 | 改：每日上限 20 保留（`reporter_daily_counts` 單列 upsert，台北日換日重算，未達上限才加一，原子）；去重是 `UNIQUE (case_id, reporter_buyer_id)`，進行中案件重送回傳既有檢舉且不吃額度，結案後可再檢舉；速率限制在 `httpapi` 入口，不在本模組 |
| 檢舉人 `reporter_id` 依 active role 存 buyer_id 或 store_id，查不到現任時退回 account_id（`SI/schema.sql:106`） | 店家與買家都能檢舉 | 不成立：只有買家檢舉社群內容；退回 account_id 讓同一欄混了三種身分空間 | 單一鍵 | 刪：不沿用 reporter fallback；`reporter_buyer_id` 單一鍵，買家對象存 `buyer_id` |
| 提交不驗證對象存在、不禁止檢舉自己；`target_snapshot` 欄位從未寫入（SD21、SD23，`SI/schema.sql:86`） | 無（缺陷） | 不成立 | 提交前驗證，凍結當時內容 | 改：對象必須存在而且公開可讀（被下架的回 NotFound）；不能檢舉自己（含同一帳號的其他身分與店家所屬帳號）；送出時凍結快照（A7-D20） |
| 快照內容的保留（舊：無期限，欄位從未寫入） | 申訴與稽核要看當時的內容 | 申訴期至少六個月（DSA 第 20 條）；seller 措施申覆期限 184 天 | 保留期後刪除個資 | 新：owner 以案件 ID 作 `capture_id`，同 transaction 凍結快照並放置首個 `REPORT_CASE` hold；案件結案把此 hold 設為結案加適用的最晚 `APPEAL` 期限。案件措施對同一 snapshot 加 `MEASURE` hold，撤銷時獨立更新；case 與 measure hold 共存。owner 無 grace cleanup 在最後一個 preservation hold 到期或釋放後刪快照，並同 transaction 對 snapshot 擁有的 SECURE 副本呼叫 `MarkDeleted`；案件與檢舉列留著，moderation 只存 owner 種類與 snapshot ID |
| 案件 `version` 樂觀鎖欄 | 管理員看到的檢舉集合要等於結案時的集合 | 成立：決定與（內容下架的）來源檢舉都基於管理員看過的集合；`closed_at IS NULL` 只保證一次轉移，不保證集合沒變 | 樂觀並行控制（讀到的版本在寫入時還是同一版） | 保留並補完：新檢舉掛進既有案件時 `version` 加一（`AttachToCase`，同 transaction，鎖案件列；開案的那筆不加，版本從 1 起），結案以版本比對，掛入與結案互相等待，所以來源檢舉 ID 不必另外鎖（`TestAReportAttachedAfterTheAdminReadMakesTheCloseConflict`） |
| 內容下架引用最早的 20 筆來源檢舉 | seller 認定的來源上限 | 不成立：檢舉來源由認定的 `case_id` 推導 | 引用案件 | 刪：備註寫真正的檢舉數（`TestTakedownNoteCountsEveryReport`） |
| `cases_open_by_time` 索引（`opened_at, id` WHERE 進行中） | 後台待辦依開案時間讀進行中的案件 | 不成立：待辦與依期限的清單讀 `due_at`，依開案時間的清單用 `cases_by_time` | 索引隨讀它的查詢建 | 刪（11-10）：同時把 `cases_due`、`cases_by_due` 併成 `cases_due (due_at, id) WHERE closed_at IS NULL`；依期限排只開放進行中案件（`TestOpenCasesByDueTimeUsesTheDueIndex`） |
| moderation 快照 job（`moderation.purge_snapshots`） | 檢舉說明與冪等資料到期後清理 | 成立 | moderation 清自有資料，owner 清證據 | 改：moderation 只清檢舉說明與冪等資料；各 owner 以 `FOR UPDATE SKIP LOCKED` 刪除沒有 active preservation hold 的快照，立即符合資格、不設 grace；snapshot 的 SECURE media 副本只在刪除快照的同一 transaction 呼叫 `MarkDeleted` |
| moderation 複製並保全報告圖片 | 檢舉版本須含可重現的圖片 | 不再成立：快照與媒體副本由 social、im、review、buyer 各自擁有 | owner 在檢舉 transaction 複製安全副本並保全，rollback 隨呼叫方 transaction 回滾 | 改：moderation 不讀媒體、不建立或清除圖片副本；owner evidence API 保存 secure asset ID；snapshot 擁有自己的 SECURE media 副本；`preservation` 模組是唯一 hold registry，只有 owner cleanup 刪除 snapshot 時才對副本呼叫 `MarkDeleted`；社群與 moderation 的測試覆蓋交易邊界與 holder 引用 |
| 檢舉人的說明文字與每日計數無保留期（A7-D21） | 個資最小化（GDPR 5(1)(e)） | 說明是自由文字，可能含個資 | 依保存理由定期清除 | 說明、訂單編號與附件只在案件可清時清（`retain.ClearableAt`），刪帳號不提前清；刪帳號清除放行（`BuyerErasable`）時只刪冪等紀錄與每日計數，檢舉列與 `reporter_buyer_id`（假名鍵）留著（ADR `docs/adr/2026-12-27-unified-moderation-case-rules.md`） |
| 髒字詞典（M17） | 預先過濾 | 屬於 social 的寫入路徑（A7-1a 已放在 `platform/textfilter`） | 詞庫有擁有者與後台維護 | 不在本模組：詞庫的擁有者與後台維護是另一個決定，觸發是營運要求新增詞 |
| moderation 擁有所有種類的快照 union | 每個內容的 owner 保有內容與保全生命週期 | 不成立：owner snapshot 是寫入者、清除者與圖片保全者 | owner 回傳自己的 immutable snapshot，API composition 依 target 選擇 | 改：`GetCase` 依 owner 種類與 snapshot ID 呼叫 owner 公開 API，回傳相應快照 oneof；讀取以 ID 為鍵，moderation 不定義或保存內容 schema |
| 隱藏表在內容模組、moderation 只存案件 | 同（處分紀錄與效果同模組，10e R12） | 不成立：隱藏與內容下架是同一件事的兩套機制 | 一個處分模型加一份內容可見性狀態 | 改（11-11，ADR `docs/adr/2026-12-28-buyer-content-hides-are-content-takedowns.md`）：買家內容下架是 moderation 的措施，內容模組只存 `content_takedowns` |
| HIDE 遇到已清除內容視為成功 | 讓案件不卡住 | 不成立：買家措施可處理這種案件，寫一筆沒有效果的下架沒有意義 | 對不存在的對象拒絕處置 | 刪：內容已刪除、清除或已下架時回 FailedPrecondition、什麼都不寫（`TestTakedownOfDeletedBuyerContentIsRefused`、`TestTakedownOfAPurgedReviewIsRefusedAndAWarningStillWorks`、`TestTakedownOfAlreadyHiddenContentIsRefused`） |
| 聊天前後文凍結檢舉人自己的訊息與圖片 | 證據要重現被檢舉訊息的對話情境（A6-D3） | 成立；前後文仍是對話證據 | 報告時凍結相鄰訊息，並在保留期內保全相關媒體 | 記錄：被檢舉訊息前後各 5 則與圖片在 `im.evidence_snapshots` 同 transaction 凍結；隱藏或抹除的上下文只存墓碑，不帶內容。它含檢舉人自己的訊息，隨 owner snapshot 保留期一併保留；觸發：上線前法務與隱私審查時重評是否遮蔽 |
| 處分終態、不重開不改判（`Decide`），更正在擁有處分的模組做 | 處分可撤銷，撤銷記在原決定旁並留稽核（DSA 第 20 條申訴後撤銷） | 成立 | 撤銷紀錄與原決定同處 | 改（11-11）：撤銷措施，案件維持結案、決定不改 |
| 內容下架與解除要不要取擁有者的守門 | 守門擋停用身分產生新資料；處分不產生新資料 | 不成立：取了會讓已停用作者的處分失敗 | 處分不被作者狀態擋 | 不取（`LockActive`、`LockNotClosed`、`LockNotRetired` 都不呼叫，`TestTakedownWorksWhileTheAuthorIsDeactivated`） |
| 檢舉人只有買家 | 平台雙邊都能檢舉（聊天是雙方私訊） | 買家單方檢舉下，聊天案件的作者全是店家，HIDE 回 `DecideHideStoreContent` | 雙邊 | 改（A6-4c，A6-D21 W2、W3 (a)，Will 2026-11-21）：`reports`、`report_requests`、`reporter_daily_counts` 加 `reporter_store_id` 與恰好一欄 CHECK，額度 20 依檢舉人種類各算；店家只收 CHAT_MESSAGE；店家寄的訊息與評價回覆走 seller 內容下架措施。沒有員工角色模型：能回聊天的店家帳號就能檢舉。拒絕的替代：`reporter_kind` 加 `reporter_id` 兩欄；選互斥的兩欄（exclusive arc）是因為買家與店家的 ID 各自是擁有模組的業務鍵、跨 schema 不建外鍵，一欄 ID 配種類欄沒有地方表達「這個 ID 屬於哪個表」的約束，兩個可空欄位加恰好一個的 CHECK 由資料庫保證形狀，去重鍵與每日計數也能各用自己的唯一索引 |
| 檢舉人刪帳或退場時清冪等紀錄與每日計數（買家與店家兩條路徑） | 冪等紀錄含請求雜湊，帳號清除後不需重播 | 成立 | 帳號清除時刪 | 沿用：買家走 `OnBuyerErasable`、店家走 `Sanctions.OnStoreRetired`，都在 `internal/retention`；說明與附件不提前清，由保存期工作清 |
| 買家警告寫在 social | 警告要有擁有者 | 不成立：處分都在本模組 | 單一處分紀錄 | 刪：警告是本模組的 `WARNING` 措施（ADR `docs/adr/2026-12-27-buyer-enforcement-as-measures.md`） |
| 前後文窗格固定 5 則 | 依時間窗或依則數 | A6-D3 | 同 | 沿用 `model.ChatContextWindow = 5` |
| 重刊比對在 catalog、social 各有一份 job 與 worker（步驟 11-3 搬入） | 寫入後非同步比對、命中要凍結證據並處置；商品依 `(product_id, version, trigger)` 去重，social 不去重 | 比對需求成立；兩份流程不成立（相同）；唯一鍵不成立：job 執行時才讀現行內容，任何內容鍵都可能把需要的 job 併進已讀到舊內容的 job，重複的 job 由店家列鎖序列化、後到的回 `AssessActionNone` | 決定者訂閱內容事件、排自己的工作（Trust and Safety 的 rules engine 由事件驅動，內容系統只發變更事件） | 一種 job `moderation.screen_content`（內容種類是 args，流程相同，分兩種只會多一份登記），不設唯一鍵；鎖店家、擁有者以內容識別核對並凍結、`AssessRepostInTx` 同一交易。觸發只有內容變更事件；結案與撤銷後的重比由內容擁有者在解除快照保全的同一交易比較（延到 job 比會遇到快照已清掉，沒改的內容被再開待審）。系統未上線，舊 job kind 不留相容 worker。守門：`TestRepostedPostIsReviewedOrTakenDownByTheDecider`、`mutation/arch-fixes-step11-3.json` |
| 待審讓內容隱藏、擋上架與發布；背景工作是唯一的比對時點 | 重刊內容在判定前不該公開 | 不成立：高信心可在儲存時同步比對扣住，低信心隱藏誤傷正常賣家 | 上傳時比對、高信心擋下、其餘公開複審 | ADR `docs/adr/2026-12-29-hold-high-confidence-reposts-at-save.md`：擁有者扣住高信心，`screen_content` 接手扣住；新增 `backfill_repost` 回掃新樣本 |
| 以快照編號定址快照圖片（`evidence_snapshots/{snapshot_id}/images/{asset_id}`），不比照附件以檢舉與位置定址 | 同一份快照被案件、措施、待審多處引用，一個網址就夠；授權看快照有沒有被本模組引用 | 成立 | 證據檔以證據物件與檔案 ID 定址，授權與讀取紀錄在伺服器端（推測） | 改：快照圖片以快照與資產定址；讀取紀錄另存 `snapshot_image_accesses`，不擴充 `evidence_accesses`（它以複合外鍵指向附件） |
| 以「撤銷舊處分加建立新處分」做來源替換 | 觸發內容與靠停用樣本成立的自動下架要換來源、中間不公開 | 成立：兩個處分各有依據與申覆期限，不能原地改寫；但撤銷事件要分得出是解除還是替換 | 決定紀錄不改寫，以新決定取代舊決定並指向它（推測） | 沿用兩步；`MeasureRevoked.ReplacedByMeasureID` 標示替換，取代者存在時不發「措施已撤銷」 |
| 撤銷流程以回呼讓呼叫方寫自己的列（`ownRows.review`、`ownRows.request`） | 待審結案與申覆裁定要和撤銷同一交易，且依全域鎖序寫在固定位置 | 成立：待審列在內容釋放後、處分列寫入前關閉，申覆列在撤銷列之後寫，移到呼叫方會改變鎖序。替換來源的凍結與建立已改成 `revoke` 的明確階段（`freezeReplacement`、`placeReplacement`） | 同一交易的流程由一個協調者按固定順序呼叫各步（推測） | 保留兩個回呼。重新評估：鎖序改變，或出現第三個需要插入自己列的呼叫方 |
| 撤銷事件與通知的對應只看撤銷原因 | 使用者要知道內容是否恢復公開 | 不成立：替換時內容仍下架 | 通知反映最終狀態（推測） | 改：再看 `ReplacedByMeasureID` |

## 傳輸層的沿用盤點

舊 gateway 的 handler 與 gRPC 的機制，以機制為單位（認證與身分、錯誤、分頁、快取、請求大小、限流、trace、下游呼叫的逾時與重試）。新的對外 API 照〈API 設計規範（Connect）〉。Connect 的宣告表與 handler 在 `internal/httpapi/moderation`。

| 沿用的機制 | 必要條件 | 今天是否成立 | 業界在同樣條件下的做法 | 決定 |
|---|---|---|---|---|
| 檢舉人身分由 gateway 解析 principal，失敗退回原值（M18） | 跨服務時 gateway 才有身分 | 不成立：同一個程序，入口解析 session 後直接帶 buyer_id | 入口認證、模組收已解析的業務鍵 | 改：`SubmitReport` 收 `ReporterBuyerID`，handler 從 session 解析 |
| 錯誤用 CodeMeta 錯誤碼與字串訊息 | 舊契約 | 不成立：新 API 用 `apperr` 的 kind 與 `ErrorReason` | 結構化錯誤 | 改：`apperr`（InvalidInput、NotFound、FailedPrecondition、ResourceExhausted、VersionConflict）；伺服器句子在模組 `internal/text`（檢舉人受眾 zh-TW、en；管理員受眾只有 zh-TW），語系取自 context，`TestUserErrorSentencesComeOnlyFromTheCatalog` 守門 |
| 列表分頁 page／pageSize 加 `COUNT(*)`（M20） | client 顯示總頁數 | 不成立 | AIP-158 keyset | 後台待辦在 A7-1e、案件列表（`Cases`）在 A7-2f-4 用 keyset |
| 每日 20 筆在入口限流（M24） | 防濫用 | 上限是業務規則，在模組內強制；入口另有一般限流 | 業務上限在資料層原子強制 | 改：上限在模組內單一 upsert 強制，入口限流不負責 |
| 我的檢舉清單由組裝層合併兩個模組的分頁 | 檢舉人有兩個來源 | 不成立：店家檢舉併入本模組，只剩一個來源 | 單一來源直接 keyset | 刪合併：`ListMyReports` 只讀本模組（`backend/docs/modules/moderation.md` §8） |

## 與 social-service 的差異

資料沒有搬移（系統從未上線），schema 是新的 baseline。

- 檢舉對象：貼文、留言、討論區留言、買家、評價與聊天訊息（舊：`REVIEW`、`POST`、`POST_COMMENT`、`SELLER_FORUM`、`CHAT_MESSAGE`、`USER`）。
- 檢舉不存 `status`、`resolved_action`、`resolved_by`、`resolved_at`：結果由案件推導。
- 沒有 `evidence` 欄：證據是送出時凍結的快照。
- 檢舉說明 `description` 選填，最多 2000 字，頭尾沒有空白。
- 處置種類：`BUYER_CONTENT_TAKEDOWN`、`WARN`、`RESTRICT`、`BAN`、`TAKEDOWN`（舊：`HIDE_TARGET`、`WARN_USER`、`BAN_USER`、`DISMISS`）；`DISMISS` 對映案件決定 `NO_VIOLATION`；兩種下架都建內容下架措施（`BUYER_CONTENT_TAKEDOWN` 收買家寫的內容，`TAKEDOWN` 收店家寫的）。
- 每次處理只有一種處置；同一案件組合多種處置是終態（見規格 §6）。
- 內容下架的認定只記 `case_id`，檢舉來源由案件推導。

## 公司時期未完成項

legacy-backlog「A7 social」段裡屬於檢舉面的 3 項（A7-5 對照現行程式碼）；#2692（公開單篇不檢查發布狀態）屬 social，見 `social/CARRYOVER.md`。

| 項目 | 結論 | 依據 |
|---|---|---|
| #1632：`AdminResolve BAN_USER` 用 `report.TargetID` 而不是解析後的 `TargetOwnerID` | 不再成立（SD10）：停權是本模組的 `ACCOUNT_SUSPENSION` 措施，只接受買家作者，作者取自擁有者或案件快照凍結的作者，再轉帳號；不使用檢舉的對象 ID 當帳號；店家作者回 FailedPrecondition | `internal/handle`、`internal/buyermeasure`；`TestBuyerBranchActionsLeaveRecordsInTheOwningModules`、`TestWarnAndBanUseTheFrozenAuthorWhenTheContentIsGone`、`TestBanRefusesAnAccountThatOwnsAStore` |
| #2779：檢舉佐證在 DB commit 結果不明時盲目 Release | moderation 不再擁有檢舉圖片或其清理；owner 在呼叫方 transaction 內 `CopyToSecure` 並建立 snapshot，失敗會回滾證據列與媒體副本；snapshot 擁有 SECURE 副本，保全只由 `preservation` 模組 登記 | moderation 不做媒體 Release 或 MarkDeleted；到期由各 owner cleanup 在刪除 snapshot 的同一 transaction 對 SECURE 副本呼叫 `MarkDeleted` | `TestReportFreezesOwnerSnapshotAndCaseHoldsReference`、`TestPurgedContentStillHasReportedSnapshot`、`TestBuyerReportSnapshotSurvivesPIIClear` |
| #3513 稽核寫入沒有 logger | 修掉（SD12）：`moderation_actions` 表刪除；後台處置的紀錄由 platform 的 `adminaudit` 在結案的同一個 transaction 寫，寫失敗整個回滾，不再 best-effort 丟棄，有讀取端（營運子命令 `List`），不需要另外的 logger | `internal/handle`（`audit`）；`TestDecideWritesTheAdminAuditRecordInTheSameTransaction`、`adminaudit` 的 `TestRecordRollsBackWithTheCallersTransaction` |
| #3513 整合測試 | 修掉：本模組有 integration 測試（submit、decide、lifecycle、list、schema 等），CI 的 backend-monolith integration job 執行（A7-1d 完成列的 run 43680980602） | `internal/modules/moderation/*_integration_test.go` |
| #3513 SLA 告警 | 延後（Will 2026-11-19），觸發：單體的告警管道建立時或上線前，屆時以「逾期待辦數」指標加告警規則。原狀：待辦列有期限（`pub_review_items`：期限是 `cases.due_at`，到期前 24 小時起算警示窗），但沒有主動告警的程式，計畫也沒有決定；A7-D14 只延後「依檢舉數或觸及量提高優先度」，不是告警 | `db/objects.sql` 的 `review_moderation_case`；計畫 A7-D14 |
| #3513 字典詞庫 | 延後，有觸發：詞庫不在本模組，擁有者與後台維護是另一個決定，觸發是營運要求新增詞（上方沿用盤點「髒字詞典（M17）」列）；social 側的詞表是過渡內容（`social/CARRYOVER.md` M17） | 本檔沿用盤點 M17 列；`social/CARRYOVER.md` M17 |

## 架構審查步驟 11-4：處分、治理與比對移入

從 seller 搬來的機制（措施與版本、認定、治理的通報與案件、來函、重刊比對待審、待辦）沿用時的判斷原文留在 `../seller/carryover/`；表名改為本模組 schema（店家檢舉與案件併入 `reports`、`cases`）。

| 機制 | 結論 |
|---|---|
| 內容下架、解除、待審開啟與結束、來函的證據 | 由同 transaction 事件訂閱改為直接呼叫擁有者的公開方法（ADR `docs/adr/2026-12-26-module-dependencies-as-concrete-types.md`），順序 catalog → review → im → social；下架回傳證據參照，不改寫傳入的 map |
| 限制、停權推導、身分快照、店家狀態 | 留在 seller，本模組經公開方法寫 |
| 開店、關店、退場的處分效果 | 仍是指名訂閱，在 app 層接線，排在內容模組與代行之後 |
| 社群的 `cases`、`reports` 與店家的案件、檢舉 | 合併成一組 `cases`、`reports`；見 ADR `docs/adr/2026-12-26-unified-moderation-cases-and-buyer-restrictions.md` |

## 架構審查步驟 11-6a：停權編排併入

`accountsuspension` 刪除；逐項重新判斷它的機制（原盤點：`git show e8cebfe88:backend/internal/modules/accountsuspension/CARRYOVER.md`）。

| 機制 | 結論 |
|---|---|
| 編排模組擁有「有店不能停權」 | 併入停權處置（`internal/handle`）：唯一的呼叫方是本模組 |
| 先鎖帳號列、再不鎖定讀店家 | 保留：停權與開店靠帳號列序列化 |
| 停權、解除事件由編排模組發出 | 改由 identity 發：只有它知道帳號狀態有沒有改變 |
| 一個帳號一筆未解除的停權 | 改為每個來源一筆（ADR `docs/adr/2026-12-26-unified-moderation-cases-and-buyer-restrictions.md`） |
| 解除的編排入口 | 不搬：解除停權就是撤銷停權措施（`RevokeMeasure`），不需要另一個入口 |

## 架構審查步驟 11-8 S8：舊店家通報規則盤點

來源：`backend/docs/modules/moderation/governance.md` §7、§9、`governance_integration_test.go`、`internal/governance` 與 `httpapi/seller` 的通報 handler。

| 舊規則 | S8 的結論 |
|---|---|
| 只有曾公開過的店能被檢舉，從沒公開過與不存在回同一個 NotFound | 沿用；S8 由 `TestOwnAndNeverPublicTargetsCannotBeReported` 守 |
| 不能檢舉自己的店（帳號比對） | 沿用並含自己店的商品；S8 由 `TestOwnAndNeverPublicTargetsCannotBeReported` 守 |
| 檢舉人是登入的買家，只記買家 ID，不留聯絡資料 | S8 只收買家身分（`TestOwnAndNeverPublicTargetsCannotBeReported`）；登入入口由 S9 接上：`TestModerationAppRequiresALogin`、`TestSubmitReportCountsTheAccountQuotasOfSubmitReport` |
| 可選類別 12 類（沒有平台濫用與社群四類） | 依 ADR `2026-12-27-unified-moderation-case-rules`「類別、對象與凍結」刪除：改由適用表推導（`TestValidateAcceptsExactlyTheApplicableCategoriesOfTheTarget`） |
| 食安 4 小時、其他 72 小時 | 依 ADR `2026-12-27`「期限」刪除固定兩級：改由類別的預設嚴重度決定；食安 4 小時由 `TestFoodSafetyFromAProductOrAStoreIsFourHoursAndNotPaused` 守 |
| 嚴重度不由檢舉人選 | S8：輸入沒有嚴重度欄位，案件嚴重度由類別推導（`TestFoodSafetyFromAProductOrAStoreIsFourHoursAndNotPaused`） |
| 說明 1 到 2000 字必填 | 沿用（每次送出）；S8 由 `TestOwnAndNeverPublicTargetsCannotBeReported`、`TestValidateCapsTheDescription` 守 |
| 商品 ID 與訂單編號是不核對的 1 到 64 字字串 | 依 ADR `2026-12-27`「類別、對象與凍結」刪除：商品是獨立對象，訂單要是本人的（`TestReportOrderNumberMustBeTheReportersOwnOrderOfThatStore`） |
| 店家通報與內容檢舉分表 | 依 ADR `2026-12-26-unified-moderation-cases-and-buyer-restrictions` 刪除；舊表已由 migration 刪除，開發資料一併清掉不搬移 |
| 同一買家、店家、類別、台北日只有一筆，重送變補充並回 Notice | 依 ADR `2026-12-27`「補充、次數上限與冪等」刪除：一案一人一檢舉，進行中再送是補充（`TestProductAndStoreReportsFreezeTheOwnersEvidence`） |
| 每筆至多補充 10 次，有結果後開新檢舉 | 沿用既有補充路徑，不另寫：`TestConcurrentResendsOfTheTenthSupplementBothSucceed` |
| 補充已讀標記（`supplements_seen_seq`、`MarkReportSupplementsSeen`） | 依統一案件設計 1.13 刪除：沒有已讀標記；補充讓案件版本前進，帶舊版本的決定回衝突（`TestSupplementSkipsTheQuotaAndMakesAStaleDecisionConflict`） |
| 檢舉自身的狀態、五種結果、分案、移動、逐筆結案 | 依統一案件設計 1.13 與第 3 節刪除（舊 RPC、權限、資料表與程式已刪）；結果只由案件決定推導（`TestThirtyReportsShareOneOpenCaseAndOutcomesFollowTheDecision`、`TestConcurrentCloseHasExactlyOneWinner`） |
| 檢舉與案件的版本與 etag | S8 用案件版本（`TestProductTakedownUsesTheChosenSubmissionOfItsOwnCase`）；統一案件的後台指令帶案件 etag（`TestMarkReportIsAuditedVersionedAndClearable`、`TestChangeCaseSeverityWritesANoteAndOnlyWhileOpen`）；舊契約已刪除 |
| 每次送出發事件，事件失敗整筆回滾 | 沿用既有 `ReportReceived`：`TestSubmitPublishesReportReceivedForEachSubmissionButNotForResends`、`TestSubmitEventFailureRollsBackTheReport`；舊事件已停發停訂（S9 B 段） |
| 附件在送出的 transaction 內確認、只收 secure、每次至多 5 個 | 沿用，另加每筆累計 20 個；S8 由 `TestReportAttachmentsAreFivePerSubmissionAndTwentyPerReport` 守 |
| 舊通報附件從不刪除 | 依 ADR `2026-12-27`「保留與清除」刪除該做法：只在保存期滿時清掉，帳號刪除與店家退場不提前清（`TestReportAttachmentsAreClearedOnlyByTheRetentionPeriod`、`TestARetiredStoreReportersAttachmentsAreKept`） |
| 讀取佐證留 `evidence_accesses`、只有後台能讀 | S9 A 段：附件讀取改讀 `submission_evidence`，先寫紀錄、只有後台能讀（`TestReadingAReportAttachmentLeavesARecordAndClearedOnesAreNotFound`、`TestEvidenceReadIsRecordedBeforeTheBytesAreRead`） |
| 已作為處分依據的通報不能判不成立、來源通報至多 20 筆 | 依統一案件設計 1.7 與第 3 節刪除舊 finding 表與 `source_report_ids`：檢舉來源由認定的 `case_id` 推導，不再挑通報，上限與「不成立的通報不能當依據」一併取消（`TestTakedownUsesTheSnapshotStoreAndRecordsTheMeasure`、`TestProductTakedownUsesTheChosenSubmissionOfItsOwnCase`） |
| 短時限流 5 次／10 分鐘、10 次／小時（帳號） | 搬到 `httpapi/moderation`：`TestSubmitReportCountsTheAccountQuotasOfSubmitReport`、`TestFirstProductAndStoreReportsCountAgainstTheRateLimit`、`TestSubmitReportAndAddReportSupplementShareOneQuota`（送出與補充共用一份額度） |
| 舊店家通報沒有每日上限 | 依 ADR `2026-12-27`「補充、次數上限與冪等」刪除：併入每日 20 筆共用額度（`TestResendingAReportWithAttachmentsReturnsTheFirstResult`） |
| 已退場的店不能以店家身分操作（`LockNotRetired`） | 店家身分不能檢舉商品與店家；聊天檢舉沿用（`TestRetiredStoreCannotSubmitAsReporter`） |
| 冪等鍵 `request_id`，先於限制重播，內容不同回錯 | 沿用；S8 由 `TestResendingAReportWithAttachmentsReturnsTheFirstResult` 守 |
| 後台清單 keyset | S9 A 段：開案時間或期限加 id（`TestCaseListPagesByDeadlineAndByOpeningWithoutGapsOrRepeats`） |

## 架構審查步驟 11-9 S10：停權通知與申覆影響範圍

| 沿用項目 | 結論 |
|---|---|
| 由店家進出停權（`StoreSuspended`／`StoreUnsuspended`）發通知 | 刪除通知訂閱：已停權的店再被停權會收不到通知而申覆期限已起算；改為每筆措施各一次（`TestMeasureCreatedIntentPicksTheTypeByKind`、`TestEndingASuspensionSaysWhetherTheStoreIsStillSuspended`） |
| 到期通知只有買家措施 | 停權措施併入同一支到期工作、查詢與欄位（`TestAnExpiredSuspensionIsAnnouncedOnceWithTheStateOfTheStore`、`TestTheSweepSchedulesTheEndNoticeOfASuspensionThatLostItsJob`） |
| 「一筆申覆影響哪些案件」分在送出、撤銷與可清判斷三處 | 併為 `AppealCaseLinks` 一支查詢（`TestAnAppealOnTheSourceMeasureCoversTheCasesOfDerivedMeasures`） |

## 架構審查步驟 11-10：模組內設計修正

| 沿用項目 | 結論 |
|---|---|
| 每 5 分鐘掃描已結束措施的待處理解除請求 | 刪除：到期工作自己有 `end_notified_at` 與補排，結案併在它的 transaction；其他結束路徑各自在交易內結案（`TestTheEndNoticeClosesAPendingRemediationOfTheExpiredMeasure`） |
| 到期工作是否一併結案待處理申覆 | 不結案：已結束的措施仍可申覆（`TestTheEndNoticeLeavesAPendingAppealOpen`） |
| 三個工作沿用 `seller.` 前綴 | 改為 `moderation.termination_effect`、`moderation.reconcile_terminations`（掃描工作已刪）；系統未上線，不留舊名 |
| 讀本模組的措施與認定失敗走 `seller` 的錯誤轉換 | 改用本模組的錯誤；`seller` 在自己的公開方法內轉換 |
| 檔案型別與錯誤沿用 `seller.Media` | 直接用 `media` 介面與本模組的 `FileContent`、`ErrFileMissing` |
| 買家措施自寫冪等雜湊 | 改用 `platform/idempotency`（`TestRequestHashCoversEveryRequestField`） |
| 解除內容比對的下架一律只放行這一件（寫放行紀錄），不問原因 | 解除等於「這件沒有違規」 | 不成立：也可能是樣本本身錯了 | 審核工具要管理員分清是內容還是比對庫判錯（ADR `2026-12-29-wrong-samples-are-disabled-with-memory.md`） | 改：三個解除入口收原因；「樣本錯了」停用樣本、重新比對、記不可變的判錯紀錄 |
