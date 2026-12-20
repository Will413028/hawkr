# social、moderation 遷移 A7 的執行決定：不寫往舊服務的橋、封鎖依觀看者、公開讀取依憑證不快取、措施帶內容快照

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-10-18 至 2026-11-19 分次決定） |
| 領域 | social-content |
| 日期 | 2026-11-19 |
| 影響範圍 | `backend/internal/modules/{social,moderation,buyer,seller,accountsuspension,content}`、`backend/internal/httpapi`、`api/hawkr/{social,moderation,seller}`、website、admin、buyer-app、seller-app |
| 相關 | A7-D6、D22、D24–D27 在 `2026-09-27-delegation-module.md`（另見 `2026-09-18-adm-delegation-*`）；A7-D7、D13（社群類別）在 `2026-10-18-seller-governance-consolidated.md`；A7-D8 在 `2026-10-20-admin-review-queue.md`；A7-D9、D14–D18、D20 在 `2026-10-29-account-suspension-and-moderation.md`；A7-D10 在 2026-09-18-sse-push-platform-architecture（已刪除，見 git 歷史）；A7-D11 與 D-sync 在 `2026-10-23-social-counts-in-stats-tables.md`；A7-D19 在 `2026-10-30-identity-self-hosted-federated-login.md`；跨模組讀寫（`pub_*`、D4 收窄）在 `2026-09-24-go-modular-monolith.md` 2026-10-18 修訂段；A7-D23 O5、A7-D28 第 7 點在同檔的依賴表；A7-D1–D5′ 在 A3 計畫的 `step10d-a7-social-brief.md`。本檔不重複 |
| 執行計畫 | A7 計畫與附件（已刪除，取回：`git show 6647cbfdc:./backend/docs/plans/2026-10-18-a7-social.md`，附件同目錄 `2026-10-18-a7-social/`：`decision-brief.md` S1–S4、Q1–Q6、D6–D13 選項；`block-brief.md` 封鎖對照；`step-2-decision-brief.md` O1–O7；`4c2-state-brief.md` A7-D30；`a7-1d-*-brief.md`、`step-1f-decision-brief.md`、`counts-brief.md`、`d3-read-model-brief.md`；盤點 `domain-inventory.md` 缺陷 SD1–SD27、`interface-inventory.md`、`client-inventory.md`；`dod-social.md`、`dod-moderation.md`） |
| related-commits | A7-4e `cb9ad1ca`；A7-5 `a7fa358e`、`90dbbf85`、`8414c3ec`；PR #389、#391、#392 |

## 脈絡

social-service（34 支 RPC、10 張表、14 列事件、40 條社群 REST 與 6 條代行貼文路由）搬進單體，檢舉拆成新模組 moderation，帳號停權改經 `accountsuspension`。各機制已有 ADR；這份收其餘在執行中拍板的決定：遷移的切法、封鎖語意、公開讀取的快取、後台與措施的資料形狀、client 的狀態結構。約束：

- external：notification-service 到 A8 前只收舊 wire（`pkg/mq/events.go`）；im、review 到 A6 前讀 Redis 的 `pkg/blocklist`；App Store 審查規則 1.2 要求 UGC 可檢舉與封鎖。
- inherited，仍成立：依賴表單向（delegation、moderation 依賴 social；buyer、seller 互不依賴）；措施是店家處分效果的唯一來源且可申覆（A7-D5′）；單體規則 2–5。
- inherited，不再成立：舊 social 的封鎖以 Redis 為唯一來源、分頁後過濾（SD14、SD15）；Public 回應不依觀看者，所以 `public, no-cache` 一律可共用（A7-D4 的 `viewer_*` 讓它不成立）。
- 系統未上線：舊資料不搬，本機缺口可接受，契約可直接改。

## 決定

| 計畫編號 | 決定 | 否決的方案與理由 |
|---|---|---|
| S3（a1）、Q1 (i) | A7 不寫往舊 im／review 的橋，A6 緊接 A7、排在 A4、A5、A8 前；聊天與評價的封鎖、檢舉按鈕照留，A7-4e 到 A6 之間本機會失敗 | 寫橋（「是否封鎖」RPC、im／review 的 port、legacy SocialService）：約 2 session 的白做工，A6 要拆，且駁回時還原對聊天、評價先缺。缺口期間先藏按鈕：UI 改動，系統未上線不值得 |
| S1（a2） | 代行貼文 6 條路由在 A7 改走單體 Connect；legacy SocialService 不寫，`api/proto/social`、`pkg/proto/social` 在 A7-5 刪 | 留到 A10：A7 少約 1.5 session，但要寫 legacy SocialService 的代行方法，舊契約活到 A10，且代行寫入的稽核有 PENDING 窗口 |
| S4（a3） | 留 `socialrelay` 轉舊 wire 給 notification，A8 不提前 | A8 提前：社群推播會缺過 A7＋A6 約 30 session；relay 只有 6 個 key、有 sellerrelay 前例 |
| 封鎖（Will 2026-10-23） | 封鎖依觀看者、不影響計數；被封鎖者的頂層留言或討論區頂層連同回覆對觀看者整則不出現、不留佔位；讀寫檢查都帶觀看者本人；店主以店家身分讀自己的店不套個人封鎖；封鎖雙方之間不送互動通知。個人封鎖在 buyer 分兩張表（買家→買家有 FK、買家→店），social 查詢內 join `buyer.pub_blocked_buyers()`、`pub_blocked_stores()`；店家封鎖在 seller、只擋寫入，經 seller API 查，不發布 `pub_*`。基準：Bluesky v2、Mastodon、Lemmy | 留佔位（Bluesky v1）：佔位是 ignore 的軟性語意。第三方封鎖全域隱藏（Bluesky）：D2 是雙方互不可見，不要求第三人。(kind, id) 多型單表：舊理由是舊 social 不知道號碼屬於哪個空間，新系統不成立，且建不了 FK |
| A7-D9 細節（Q2 (ii)、Q6 (i)） | 買家的社群處分紀錄在 social：型別初始 `WARNING`、理由是 `PolicyCategory` 加說明、moderation 案件以不透明參照記錄；作者讀得到自己的處分與被隱藏內容的理由，別人看不到被隱藏的內容，作者不能編輯；A7 只做 API，畫面等 UI 稿、推播等 A8 | 只有隱藏與 BAN：一則垃圾留言只能用停掉整個帳號處理。A7 就加推播：要在舊 notification-service 加範本，違反舊服務只維持運作 |
| A7-D12（Q5′） | website 新增封鎖名單頁（重用列表元件） | 不做：website 上的封鎖無法解除 |
| A7-D23 O1 | 每個 Public procedure 宣告是否依觀看者；依觀看者且請求帶憑證時回 `private, no-store`，其餘 `public, no-cache`＋ETag；Public GET 一律 `Vary: Authorization, Cookie, Accept-Encoding` | 觀看者狀態搬到 App 的批次端點：解不了封鎖造成的列表過濾。依「ctx 有沒有呼叫者」判斷：停權與無效 token 以訪客執行，會被誤判成可共用。帶憑證一律不快取：website 同源反代每個請求都帶 cookie，登入者全部失去快取 |
| A7-D23 O2–O4、O6、O7 | 本週主題另開不分頁、只取前 N 筆的熱門方法；停權者瀏覽計為匿名；「買家封鎖自己的店」等跨身分規則放 handler 的單一函式，第二個入口出現再升成編排模組；申覆延後；建立型 POST 帶 `request_id`（AIP-155），重送回第一次結果 | `ListPosts` 的 `order_by` 熱度：分數在窗內變動，keyset 翻頁重複或漏。現在就做封鎖編排模組：只有一個入口時多一層 |
| A7-D28 第 1–6、8 點 | 店主讀自己的貼文帶下架它的措施 ID（理由經 seller 讀，social 不複製）；被內容下架的貼文店主不能編輯、發布；檢舉的同人同 `request_id` 一律回第一次結果，未結案時同人同目標回原檢舉；收件確認不露案件 ID；moderation Admin 以案件為單位、不做 Reopen；`SocialAdminService.ListPosts` 可篩下架、檢舉數只算未結案 | `RestorePost` 與 `social.posts.restore`：貼文沒有平台隱藏，還原會成為繞過申覆檢查的第二個撤銷入口；還原走 seller `RevokeMeasure` |
| 4b（Will 2026-11-17） | 同一則內容至多一個生效中的內容下架措施（DB 唯一索引＋`CONTENT_TAKEDOWN_ACTIVE`），案件遇到既有措施就綁定、不另記認定；`Case` 帶 `report_count`、`measure_id`、`store_id`，`DecideCase` 用快照的店家；admin 不做受限登入 | 允許重疊措施：撤銷一個仍被另一個下架，複本與對帳要處理多對一 |
| A7-D29 | 措施的內容快照由建立措施的入口傳入（moderation 用案件最近一份快照，後台在核對歸屬處取 social 快照），存在 `measure_contents`、必填；不存圖片只存張數；撤銷後 184 天清空，未撤銷一直保留；店家刪帳或退場清空；賣家看 120 rune 摘要、admin 看全文；討論區發言連到新增的單一討論串網址。基準：DSA 第 17、20 條、YouTube、Amazon 以處分當下的版本為準 | seller 建立時呼叫 social 取快照：錯過檢舉後的編輯，且 social 依賴 seller，反向呼叫要加注入介面。讀取時直接讀 social：內容會變。措施參照 moderation 案件：後台直接下架沒有案件，184 天清理要跨模組同步 |
| A7-D31 | social 的下架複本由 partial UNIQUE 守「每則內容至多一列」；每日對帳補漏經 seller `pub_lock_content_takedowns` 鎖措施列、與撤銷互斥（seller 先於 social）；「刪多」保留為漂移偵測 | 讀取端取最新一列修補：補漏與並行撤銷仍會留下已撤銷的下架 |
| A7-D21 | 檢舉人說明文字在結案 184 天後與快照一起清；檢舉人刪帳時（accountdeletion 同 transaction）清說明文字與每日計數列，檢舉列與 `reporter_buyer_id` 保留。圖片保全的 media 標記已由 `2026-11-21-media-b1-execution-decisions.md` D20 取代（moderation 自持複本） | 刪帳時刪檢舉列：案件的檢舉數與證據鏈斷掉 |
| A7-D13 對映 | 舊檢舉原因：`SPAM`、`HARASSMENT`、`FRAUD`、`OTHER` 直接對映，`SEXUAL` → `SEXUAL_CONTENT`，`POLITICAL` → `OTHER`，`FAKE_NEWS` → `MISLEADING_INFO`，`FOOD_SAFETY` 留在社群檢舉人可選子集 | 為政治內容設專屬類別：沒有對應的處置規則 |
| SD26、SD27（Will 2026-11-16） | 沒有店與未公開的貼文對越權者回 `not_found`；別家店寫已發布貼文回 `permission_denied`；對外 `DeletePost` 沒刪到回 `not_found`（AIP-135），模組內軟刪仍冪等 | 照舊一律 `permission_denied`：可探測未公開貼文是否存在 |
| A7-D18 修訂（2026-11-17） | 舊 gateway 的停權 403 在 envelope 帶 reason `ACCOUNT_SUSPENDED`；停權者可 `DELETE` 推播 device token | client 收到 403 再補打 `GetSession`：多一次往返。擋 device token 刪除：停權者登出後仍收推播 |
| A7-D30 | buyer-app 社群畫面不在 widget 持有伺服器狀態：每則貼文一份以 postId 定址的實體，列表只存 id；留言、討論區各一個以 key 定址的 notifier；共用 base 依觀看者世代丟棄過期結果，寫入集中、以 id 樂觀更新與回滾。基準：TanStack Query、Apollo、Relay、Riverpod AsyncNotifier + family | 在 widget 狀態上補序號：三輪審查 29 項中 14 項是時序或殘留狀態、每輪出在不同路徑。換帳號重建整個 App：只解決換帳號 |
| 4a-2d（Will 2026-11-18） | website 留言分頁與送出改 TanStack `useInfiniteQuery`／`useMutation` 的官方樂觀更新做法，失敗只回滾該筆 | 自建「剛送出」對帳：五輪審查每輪冒出新邊界 |
| 4c-3、4d-5 | buyer-app 留言與討論區加「檢舉」「封鎖此人」（App Store 1.2）；seller-app 拿掉店主的檢舉入口與「我的檢舉」頁（moderation 只收買家檢舉，店主管自己的店用刪除與封鎖），A6 以 `ListMyReports` 補回 | 店主也能檢舉：moderation 的檢舉人鍵是 `reporter_buyer_id` |
| 討論區按讚 | 拿掉（舊 client 拿討論區 id 打貼文留言讚的端點，從未生效） | 補做討論區讚：social 沒有這個資源，屬新功能 |
| 特性測試 | social 的 REST driver、`legacy.sh` 與 `backend-characterization.yml` 在 A7-4e 提前刪（舊端已不可能執行），情境只在 Connect driver 跑；moderation 不做特性測試（Will 2026-11-19） | 保留到最後一個 `legacy.sh`：刪路由後 job 必然失敗。moderation 補特性測試：沒有舊服務可比，只會重複 handler 與 integration 測試 |

預設（計畫列為沒有真正替代方案）：social、moderation 的實體用 UUIDv7、讚表用複合自然鍵；檢舉對象每種型別一個欄位加「恰好一欄」CHECK，不用 `target_id TEXT`；留言與討論區不存作者名稱快照；髒字詞典放 `internal/platform/textfilter` 由所有寫入路徑共用；hashtag 數量讀取時計算；分頁 keyset 不回總數；隱私權政策加匿名瀏覽計數的一句（Q4，文字 Will 2026-11-17 核可）。

## 理由

- S1、S3 的共同判準：系統未上線，本機缺口可接受；橋貴而且白做就不寫，便宜而缺口長（S4）就寫。
- 封鎖與 O1 是同一件事的兩面：一旦回應依觀看者（欄位或過濾），共享快取就必須依憑證分開；選擇以憑證而不是解析後的身分判斷，代價是帶過期 cookie 的匿名者也失去快取。
- A7-D28、4b、A7-D29、A7-D31 都在守「措施是下架的唯一來源、可申覆」：沒有第二個撤銷入口，每則內容一個生效措施，處分依據凍結在措施上。
- A7-D30 與 4a-2d 用函式庫的標準快取結構換掉手寫時序檢查；代價是改動面大，換來每個非同步路徑只在一處守。

## 結果

- A7-0 至 A7-5 完成（2026-11-19），`backend/services/social-service`、gateway 40 條社群路由與 6 條代行貼文路由、`SocialClient`、`api/proto/social` 已刪；`maxRESTOperations` 419 → 379。
- 驗證：`ls backend/services | rg -c social` 為 0；`backend/internal/modules/{social,moderation,accountsuspension}` 存在；完成定義 `dod-social.md`、`dod-moderation.md`（moderation 13 成立、5 不適用）。
- 觀察：A7-1a 的效能（p95 ≤ 300 ms @ 50）在 load 20–78 的共用機器上量，絕對值偏高、以計畫形狀為準。

## Followup

延後項已在 A7-5 搬回主計畫 A7 段，觸發條件在該段，本檔不重列。

## 撤銷條件

- 平台在 EU 營運，或使用者回報需要申覆管道：O6 的申覆延後失效。
- 營運出現「封鎖後舊回覆被拿來騷擾」的檢舉：改採第三方封鎖的全域隱藏。
- 量到登入者的公開讀取占比高且 CDN 命中是成本瓶頸：重評 O1。
- 部署前：Cloudflare 對帶 cookie 或 Authorization 的請求不走快取的規則要設定並驗證（`Vary` 是否讓 CDN 分開快取未查證）。
