# seller 模組的沿用盤點 — 曝光規則與 7c 結論

## A′(i)：曝光規則搬進 seller 的 SQL（2026-10-19）

依 ADR `2026-09-24-go-modular-monolith` 文末修訂（Will 2026-10-18）與簡報 `git show 6647cbfdc:./backend/docs/plans/2026-10-18-a7-social/d3-read-model-brief.md` §4.1 (i)：曝光規則唯一的家是 `seller.pub_exposable_stores(at)`，Go 讀它。每個保留或改掉的機制：

| 沿用的機制 | 必要條件 | 今天是否成立 | 從零設計的做法 | 決定 |
|---|---|---|---|---|
| 規則的述詞寫在 Go（`model.met`：`Status`、`TrimSpace(店名)`、logo、鄉鎮市區、`flow == APPROVED`） | 一個家、所有消費端同一個答案 | 不成立：上層模組（social A7-1a、catalog B4）要在 SQL 裡篩選，Go 的規則它們讀不到 | 擁有者發布 SQL 的讀取介面，擁有者的 Go 讀同一份 | 刪除。述詞在 `store_requirement_flags`（view）與 `effective_measures(at)`；Go 的 `Store.Conditions` 由 `stint.WithConditions` 讀出，`met` 只做對應 |
| 店名條件 `TrimSpace(store_name) != ""` | 空白店名不算有店名 | 由 DB 保證（2026-10-19 審查修正）：`stores_store_name_check` 拒絕頭尾是 Unicode White_Space 的值（與 Go `unicode.IsSpace` 同一組 25 個碼位，正則只列明確碼位，與 collation、locale 無關；定義在 `platform/trimtext`，見下一列），加上長度 ≥1，有值就不是空白；只有個資清理過的列是 NULL。原本的一參數 `btrim` 只去 U+0020，tab、換行、NBSP、U+3000 等 24 個碼位會通過（審查實測） | 有值就是 NOT NULL，「不是空白」由 CHECK 守 | 改成 `store_name IS NOT NULL`。`TestStoreNameCheckRejectsEveryUnicodeSpaceAtEitherEnd` 以 SQL 直接寫入每個 `unicode.IsSpace` 碼位（單獨、開頭、結尾），都被這條 CHECK 擋下 |
| 其他文字欄位的 CHECK 用一參數 `btrim`（`stores.contact_name`、`kyc_applications.real_name`、`prospects.display_name`、`prospect_contacts.value`），名稱比對的索引與 query 用 `lower(btrim(display_name))` | DB 是寫入端 `TrimSpace` 的後備 | 不成立：`btrim` 只去 U+0020，與寫入端的集合不同（第二次審查） | 整個單體一個定義，各模組的 CHECK 寫同一個展開並機械檢查（規則 2 不允許共用 domain 或函式） | 改用 `platform/trimtext.Check`（migration `seller_trimmed_text_unicode_space`，Atlas 產生），寫入端改呼叫 `trimtext.Trim`；欄位已保證頭尾沒有空白，名稱比對改成 `lower(display_name)`（索引同步重建），參數由呼叫端去空白。identity、accountdeletion、agent 的同類 CHECK 在各自的 migration 一起改。`internal/app` 的 `TestTrimmedTextChecksUseTheCanonicalPattern`（migration 後每個 CHECK 與索引、每欄的 SQL 寫入）與 `internal/arch` 的 `TestModuleSQLDoesNotTrim` |
| 「全部條件的 AND」 | 過濾（SQL）與解釋（Go 的缺項） | 成立：兩者都要 | 簡報 (i)：SQL 與 Go 各寫一次，資料集測試鎖住 | 保留兩處：`pub_exposable_stores` 與 `needs[CapPublicListing]`，`TestExposureRuleAgreesBetweenSQLAndGoOnADataset` 鎖住。終局觸發：Go 不再需要缺項（不會發生，賣家要知道缺什麼），所以兩處是終局 |
| KYC 的「已核准」在 Go 的 `DeriveKYCFlow` | 給賣家與後台看的流程狀態（11 種） | 顯示成立；當作能力與曝光的條件不成立（規則要在 SQL） | 條件在 SQL；顯示的狀態機可以留在 Go | 條件改讀 `onboarding_complete`（申請已核准且收款帳戶 `transfers_active`），資料集測試鎖住它與這個式子一致；`DeriveKYCFlow` 只給顯示，賣家看到的流程狀態仍以 PayUni 推導，步驟 8 換掉。觸發：第三個讀者需要流程狀態的 SQL 版時，把整個流程推導搬進 SQL |
| `KYCFlowSource`／`exposure.FlowSource`：`Authorize` 只在需要時才讀 KYC 流程 | 不為不取決於 KYC 的能力多讀兩次 | 不成立：條件一次查詢就帶上（view 走索引），沒有「不讀流程」的路徑要省 | 讀店家時一起帶上條件 | 刪除 |
| `Module.CapabilitiesOf(ctx, store)`（補讀 KYC 流程） | 店家沒有帶流程 | 不成立：`Store.Conditions` 已經帶上 | 純函式 | 刪除；呼叫方（`httpapi/seller`、`gatewayproxy`）用 `seller.CapabilitiesOf(store)` |
| `Store.Can` 對取決於 KYC 的能力 panic | `Store` 沒有 KYC 流程，回答會沒有根據 | 不成立（同上） | 同一個推導 | 刪除這個限制；非動作類能力仍 panic；`DependsOnKYC` 沒有呼叫方，刪除 |
| 「措施生效中」寫成兩支 SQL（`EffectiveMeasures`、`EffectiveMeasuresAll`） | 逐帳號與全部帳號兩種存取路徑 | 存取路徑成立；兩份定義不成立 | 一個 SQL 函式，兩支查詢從它選 | `effective_measures(at)`，單一 SELECT（`ends_at IS NULL OR ends_at > at`）：內聯後外層的帳號關聯條件是 `measures_enforced_suspension` 的 Index Cond，全部帳號由 BitmapOr 走兩個部分索引。原本的 UNION ALL 兩段讓 `pub_exposable_stores` 的關聯條件推不進去，每個探測重掃全平台生效中的措施（審查實測，量測見下一段）。回傳窄的 `effective_measure (id, account_id)`，不回傳 `SETOF seller.measures`：實測 measures 加任何欄位後回傳整列的函式在內聯時就失敗。`ScheduledMeasureIDs` 與 `model.StateOf` 是另外的寫法，照舊由既有資料集測試鎖住 |
| `store_exposures`、`StoreExposureChanged`、`seller.reconcile_exposure`（15 分鐘） | 通知行程外的消費者（legacy relay 餵 Java product、`ExposableStoreIDsByCounty`） | 不成立（B4-6d）：Java product-service 的消費者隨 B4 刪除，`ExposableStoreIDsByCounty` 改 join `pub_exposable_stores` | 行程內的消費者 join `pub_*`，不需要公告 | 已刪除（B4-6d）：`store_exposures`、`StoreExposureChanged`、`seller.reconcile_exposure`、relay 的 `seller.exposure.changed`、`make reannounce-exposures`；`rg -n "OnStoreExposureChanged" cmd` 為零；`first_exposed_at` 改在讓店變可曝光的寫入的同一個 transaction 內讀 `pub_exposable_stores(now)` 寫入，週期 job `seller.stamp_first_exposed` 只補處分到期的變化 |
| `ListPublicStores` 以公告值當候選再經 `classify` | keyset 分頁要有可以排序的候選 | 不成立（B4-6d）：公告列已刪除 | 直接以 `pub_exposable_stores($now)` 做 keyset | 已改（B4-6d）：`ExposedStoresAfter` 在 SQL 以 `pub_exposable_stores(at)` 加 `store_id > 游標` 做 keyset，每頁是滿的，剛變得可曝光的店馬上出現；`TestListPublicStoresPagesOverOnlyExposableStores` |

**`pub_exposable_stores` 的 join 量測（2026-10-19，PG 18-alpine，本機 Docker，暖快取）**：合成資料 20 萬家店（全部滿足與時間無關的條件，一成已關閉）、50 萬筆措施（生效中 1667 筆：固定期間 1000、開放式 667，其餘已結束、已撤銷或警告），`EXPLAIN (ANALYZE, BUFFERS)` 的 Execution Time。

| 查詢 | UNION ALL 兩段 | 單一 SELECT | 同形狀手寫的對照（`NOT EXISTS` 直接讀 measures、帶 account_id） |
|---|---|---|---|
| 49 筆商品 `EXISTS (… pub_exposable_stores(now()) e WHERE e.store_id = p.store_id)` | 282 ms（每個探測 Append 重掃 1667 筆） | 1.2 ms | 1.2 ms |
| 2000 筆商品，同上 | 630 ms | 23.7 ms | 25.0 ms |
| `ExposableStoreIDs`（Classify，100 家） | 82 ms | 0.64 ms | — |
| `EffectiveMeasuresAll` | 5.1 ms | 0.54 ms（BitmapOr） | — |

單一 SELECT 的計畫與手寫的對照相同（`measures_enforced_suspension` 上 `account_id = s.account_id` 的 Index Only Scan）；2000 筆的時間主要是 stores、KYC、PayUni 的逐筆探測（2.7 萬個 buffer），不是 measures。數字是合成資料、只當量級；鎖住的是計畫形狀：`TestExposableStoresJoinProbesRestrictionsByAccount`（6 萬筆歷史之上，標準 join 的 49、2000 筆兩種外層與 Classify，每個讀 measures 的節點都必須是 `measures_enforced_suspension` 且 Index Cond 有 account_id；改回 UNION ALL 時失敗）。

## 7c 審查後的結論

7c 的程式審查與設計審查之後，每一項的結論與重新評估的觸發（已經修掉的缺陷各有會失敗的測試，列在 `backend/docs/modules/seller.md` 對應的章節）。

| 項目 | 結論 | 重新評估的觸發 |
|---|---|---|
| sync job 的租約（`claimed_until`） | 移除：River 的唯一鍵（排隊中、執行中、等重試）已保證同一個店家同時只有一個 job，job 的 timeout（60 秒）遠小於 rescuer 判定卡住的時間；找不到 River 沒涵蓋的情境。`TestSyncJobIsUniquePerStoreInRiver` 證明執行中的 job 擋下新的 job | 唯一鍵的狀態集合改動，或 sync 在 River 之外被呼叫 |
| PayUni 會員層級拒絕之後重新送出再核准 | 舊 seller-service 的 relink 什麼都不送給 PayUni（`recoverFromExistingMerchant` 只認領）。`update_merchant` 只能改聯絡欄位與地址（其餘欄位 bind 之後固定，2026-09-10 實測），所以只有這兩組資料能送到 PayUni；店名、介紹與 KYC 的身分資料在註冊有 MerID 之後鎖住（見下方「身分欄位鎖」列），修正期間只能改聯絡資料與地址。重新核准不再 bind、不發 `PayUniForwarded`（人工決定是 `KYCApproved`），輪詢在 7 天（`resubmitPollWindow`）內繼續問；流程狀態在 PayUni 重審之前仍顯示 `PAYUNI_REJECTED`、`CanResubmit`（沒有「等重審」的狀態） | 第一次拿到 PayUni 的 sandbox（驗證重審多久、`update_merchant` 之後狀態怎麼變、能不能改店名）；步驟 8、10 的畫面要顯示「等重審」時，加狀態與 `resubmitted_at` 的推導 |
| 身分欄位鎖：註冊有 MerID 之後，PayUni 拒絕、申請改回草稿修正期間，店名與介紹也能改（舊實作 cert 回到 draft 就解鎖；7c 審查的修正把它放寬了） | 賣家修正被 PayUni 拒絕的資料時，外部限制為 `update_merchant` 只能改聯絡方式、地址與支付設定，核心身分欄位（`Name`、`UBN`、`MerName`、`MerEngName`、`MerURL`、`MerDesc`、`MerType`、`MerMCC`、`MCName`、`MCID` 等）由 `bind_merchant` 建立後不可變更（`backend/docs/third-party-integrations/payuni-reseller-api-overview.md` §8），放寬會讓我們的紀錄和 PayUni 分歧；因此從零設計採「以 bind 請求的欄位對照推導鎖，模組內強制（不只 UI）」。**7c 審查的修正**：註冊有 MerID 且 `bind_status` 不是 `FAILED`（`model.IdentityLockedBy`、`payuni.IdentityLocked`）時，對照 `payuni.bindRequest` 鎖住：店名（`MerName`）、介紹（`MerDesc`）、真實姓名或公司名稱（`Name`／`MCName`）、身分證號與負責人身分證號（`UBN`／`MCID`）、統編（`UBN`）、英文名稱（`MerEngName`）、官網（`MerURL`）、商品類型（`MerDesc` 的後備）、賣家型態（決定 `Name`／`UBN` 的來源）；`UpdateProfile`（店名、介紹）與 `SaveKYCDraft`（以寫入路徑回報的 `draftDiff` 判斷身分欄位有沒有變，比明文與正規化後的值）違反時回 `FailedPrecondition`，訊息不帶內部細節。`CancelKYC` 也是強制點：取消後店家能新建申請而繞過身分鎖（取消後查目前申請的語法排除已取消者，走 create 分支），所以身分已鎖定時回 `FailedPrecondition`；鎖順序是店家與申請（`lockOwn`）、再 PayUni 註冊列，食品登錄不因此加 `SUBJECT_CHANGED`（`TestIdentityStaysLockedWhileThePayUniRejectedApplicationIsBackInDraft`）。可改：聯絡信箱、聯絡手機、公司電話、店家地址（`update_merchant` 的欄位）與不送 PayUni 的資料（生日、證件資訊、銀行、公司型態與地址、食品登錄、證件圖片）。`KYCFlow.IdentityLocked` 供步驟 8 顯示；`CanResubmit` 在鎖住時只表示「聯絡與地址更正」，身分的錯誤只能關店、以新的 `store_code`（新 MerID）重新入駐。沒有 MerID（沒有註冊列）或綁定失敗時不鎖。`TestIdentityStaysLockedWhileThePayUniRejectedApplicationIsBackInDraft`、`TestIdentityIsEditableBeforeAnyMerIDExists` | 步驟 8 的畫面：PayUni 拒絕的原因是身分資料時，導向關店重新入駐；第一次拿到 sandbox 時確認 `update_merchant` 的欄位範圍與文件一致 |
| 只有一個 worker 程序 | `platform/payuni` 的限流器（`golang.org/x/time/rate`，burst 1）只在程序內；2 QPS 是 PayUni 對代理商帳號的限制 | 要跑第二個 worker（或 serve 也呼叫 PayUni）時，先換成共用的限流器（Redis 或資料庫） |
| 每帳號的限流計數只在 serve 程序的記憶體內 | `SubmitKYC` 與 `LookupBusinessRegistration` 的額度（宣告表上的 `limitedTo`）與登入通報 `CreateReport` 的兩個時間窗（`httpseller.ReportSubmitQuotas`）在每個 instance 各算一份：同一個帳號打到 n 個 instance 就有 n 倍額度；CDN 的 IP 限流擋不住同一個帳號換 IP，所以不能當它的補償 | monolith 跑超過一個 instance 時，先把帳號層的計數換成共用的（資料庫或 Redis）；其他 IP 層的級別（一般讀取、商品瀏覽打點）可以維持各 instance 自己計 |
| KYC 金鑰輪替 | 啟動檢查：資料庫參照的每一把 HMAC 金鑰（防詐保存的統編 hash、銀行 fingerprint hash、處分快照）都要在設定的金鑰環裡，缺了不啟動。輪替 HMAC 金鑰要有重算 hash 的 job（統編取自申請的明文欄位；快照沒有明文，只能由申請重算，已清理的申請的快照無從重算，舊金鑰要留到對應的處分結束）。**8b 取代**：加密金鑰（`KYC_ENCRYPTION_KEYS`）與解密後重寫的 job 隨密文欄位刪除，只剩 HMAC | 第一次輪替 KYC 的 HMAC 金鑰之前（job 先寫好，並演練）。identity 的憑證金鑰環有自己的檢查，不在這裡 |
| `seal` 的 AAD 格式 | **8b 刪除**：`platform/seal` 的加密、解密與舊格式相容路徑隨 KYC 密文刪除，只留算雜湊的 `MAC`（`ParseMAC`、`Sum`、`SumAll`）。此列原本的 AAD 規則不再適用 | 無 |
| 申請上的 hash 欄位（`*_hash`、`*_hash_key`）只用來組快照 | 保留：處分的 transaction 能在 SQL 內做快照、不必解密；比對時以金鑰環的每一把金鑰從明文重算 | 快照改在 Go 內組（解密再算） |
| PayUni 觀測的排序混用 PayUni 的 `ExecuteTime` 與我們的時鐘 | `ExecuteTime` 的格式與時區沒有對真實通知驗證，輪詢與 webhook 混用時假設兩邊時差遠小於狀態改變的間隔 | 步驟 9 接上 consumer，或第一次拿到 PayUni 的 sandbox：以一筆真實通知驗證格式、時區與時差 |
| 店家未結訂單檢查（`HasOpenStoreOrders`）由 UI 的 RPC 與自己的狀態集合組成 | 保留（舊服務只做讓它繼續運作所需的修改，不為單體加 RPC）；在 transaction 外問、之後與關店之間有時間窗 | 步驟 9 的 compose 驗收對真的 order-service 驗證，要在步驟 8 開放自行關店之前；ordering 搬進單體時換成它自己的判斷，同一個 transaction 檢查 |
| 商家名單的個資（INDIVIDUAL 業者的 `public_*`、`research_summary`）無限期保留 | 結論：這是公開刊登的商業聯絡資訊，用於 B2B 開發，目的在業者 ACTIVE 期間持續；封存之後仍留著（要查重複與還原） | BD 名單的法務審查時，或開發聯繫自動化時 |
| `product_views_daily.store_id` 參照 `seller.stores` | 店家由本模組擁有，FK 守住彙總的店家一定存在；列數不大 | 步驟 9d 已加 FK；商品 port 解析出來的店家不在 `seller.stores` 時，彙總把事件標成 UNRESOLVED（不計入、不重試），不讓整批失敗（`TestRollupMarksEventsOfUnknownStoresUnresolvedAndTheBatchContinues`） |
| KYC 審核佇列的搜尋索引（`AdminKYCApplications` 的姓名、公司名稱與統編 ILIKE） | 全表掃描，上線前的申請數在數千以內不是問題；狀態與送出時間的排序走 `kyc_applications_status_submitted`、`kyc_applications_submitted` | 申請超過 1 萬筆，或佇列搜尋 p95 超過 200 ms 時，三個欄位加 pg_trgm GIN（排序鍵不變） |
| 商家名單的搜尋索引 | ILIKE 全表掃描，名單在數千列以內不是問題 | 名單超過 1 萬列，或搜尋 p95 超過 200 ms 時加 pg_trgm GIN |
| 後台店家清單的搜尋索引（`AdminStores` 的店名與電話 ILIKE） | 全表掃描，上線前店家數在數千以內不是問題；帳號、KYC 與綁定狀態的篩選走既有的索引與 EXISTS | 店家超過 1 萬列，或清單搜尋 p95 超過 200 ms 時，店名與電話加 pg_trgm GIN（`stores_admin_list` 的 keyset 排序不變） |
| 停權篩選的帳號清單（`stint.SuspendedAccounts` 把全部生效中停權措施的帳號當陣列參數傳給清單） | 生效中的停權是少數（個位數到數百個帳號），但條款 21.3 的終止永不結束（只能撤銷），累計的終止也在生效集合裡、隨營運時間單調成長（見下一列），陣列參數仍比一份投影簡單，而且「生效中」的定義只在 `EffectiveMeasures`、`EffectiveMeasuresAll` 兩支查詢（存取路徑不同、定義相同，`TestEffectiveMeasuresReadsScaleWithTheEffectiveSetNotTheHistory` 比對兩者的結果） | 此刻生效中的停權帳號超過約 1 萬個，或 `EffectiveMeasuresAll` 的 p95 超過 200 ms 時，改成清單的 SQL 直接接同一個定義或讀取模型 |
| 生效集合（`EffectiveMeasures`、`EffectiveMeasuresAll`、`measures_active_open`）、每小時的終止對帳（`ReconcileTerminations`）與永遠進行中的 `suspension_periods` 只含「仍有效力」的措施 | 原本假設停權會到期或被結束、生效集合與歷史量級分開（索引註解寫「只隨仍有效力的措施成長」），此假設不成立於 21.3 終止：它沒有結束時間、只能撤銷，累計的終止永遠留在生效集合、對帳掃描與停權期間裡，隨營運時間單調成長（2c-3 簡報 T4 已接受，Will 2026-10-15）；HMAC 金鑰也要留到措施撤銷。從零設計會依「禁止入駐」另建讀取模型或索引，不把永久的限制放進「進行中」的集合；目前維持現狀，`TestEffectiveMeasuresReadsScaleWithTheEffectiveSetNotTheHistory` 鎖住歷史（已結束、已撤銷）不進集合 | **觸發（簡報 T4 已定義）**：21.3 累計數使終止對帳掃描超過 1 秒或 1 萬筆時，改成依「禁止入駐」另建索引 |

