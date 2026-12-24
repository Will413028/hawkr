# 交易閉包的副作用盤點（步驟 5 第一部分）

快照：`f3801f43dd54fd065037cc62edf58c7dbf0a82fc`。下文路徑相對 `backend/`。只做靜態分析與讀碼，沒有執行任何測試；「後果」欄是讀碼推論，不是量測。

## 必須和寫入一起成敗、又搬不出交易的副作用

0 筆。交易內沒有外部呼叫；入列與 `pg_notify` 都走交易的連線；唯一的 goroutine 只做讀取，可以移到交易外。

## 開自動重試前要先處理

| 項目 | 原因 |
|---|---|
| 第 3 類「累加」11 個閉包 | 重跑會重複或沿用第一次算的值 |
| 第 3 類「沿用舊值」中第一次賦值後還有 SQL 的幾筆 | 死結可能落在賦值之後 |
| 守門用的 arch 測試要認得以函式值傳遞的 `InTx` | `platform/evidence/evidence.go:60`、`modules/imageai/imageai.go:133,136`；只比對呼叫名稱會漏 8 個呼叫點 |
| `apperr.WithCause` 的錯誤鏈不含原因 | `platform/apperr/apperr.go:207` 的 `Unwrap` 只回 `public`，重試判斷用 `errors.As` 找 `*pgconn.PgError` 會找不到。目前沒找到交易內用它包資料庫錯誤的路徑，是潛在風險 |

## 總數

| 項目 | 數量 |
|---|---|
| 呼叫點 | 380（依名稱 372：`InTx` 369、`InSavepoint` 3；以函式值呼叫 8） |
| 解析到的閉包 | 382 |
| 往下走訪到的模組函式 | 6416（VTA 呼叫圖的上界，含多解出的邊） |
| 1 外部呼叫 | 0 |
| 2 程序內狀態 | 2 |
| 3 累加 | 11 個閉包 |
| 3 沿用舊值或覆蓋輸入 | 見該表（34 列） |
| 3 根閉包內單純賦值（安全） | 175 |
| 4 消耗一次性輸入 | 0 |
| 5 吞掉或改包資料庫錯誤 | 實際 1、輕微 3、潛在 1 |
| 6 自己做重試 | 5 |
| 7 不用交易連線的入列 | 0 |
| 8 error log 呼叫點 | 11 |
| 閉包內產生 UUID／取現在時間 | 183／311 個呼叫點（上界）；提交前傳到外部 0 |

### 產生方式

分析工具是 `/private/tmp/claude-501/s/588119667119/scratchpad/intxscan/`（獨立 module，`golang.org/x/tools v0.53.0` 的 `go/packages`、SSA、VTA 呼叫圖；暫存目錄，重開機可能消失）。

```
cd <intxscan>
GOWORK=off GOFLAGS=-mod=mod GOPROXY=off GOSUMDB=off go build -o intxscan .
./intxscan <worktree>/backend > out.tsv
```

範圍是 `./internal/...`、`./cmd/...` 的非測試檔。事件以型別實參對到 `Subscribe`／`SubscribeNamed` 的 handler（含 `notification` 的 `notify`／`erase` 包裝）。

### 工具追不到的部分

- `notification/internal/registry` 的 `Entry` 以函式欄位保存 `Load`、`render`、`text`、`deepLink`、`aggregationKey`，呼叫圖解不到目標。以 `rg` 查 `go`、channel、`sync`、`atomic`、`http`、`slog`、`.Send(` 沒有命中；沒有逐一讀完每個函式。
- river、pgx、go-jet 等函式庫內部不走訪（例如 river `InsertTx` 內部的記憶體狀態沒有查）。
- 第 5 類的自動掃描只看 `if ... err ...` 與丟棄回傳值；`switch` 型的轉換另用 `rg` 查 `case err != nil` 與收 `error` 參數的轉換函式，非逐行證明。「只寫 `if errors.Is(err, X)`、之後不再檢查 `err`」的寫法沒有掃。
- 第 3 類經指標參數修改外層物件，靠「非區域記憶體寫入」清單與 `append`／`+=` 掃描找，清單中的正規化函式（改自己的輸入、結果固定）沒有逐筆列出。
- `InReadSnapshot` 的閉包不在範圍（唯讀，且本步驟只重試 `InTx`）。

## 1 外部呼叫

0。查法：走訪到的函式中比對 `net/http`、`net`、`net/smtp`、`os`、`os/exec`、aws-sdk、stripe-go、firebase、genai 等套件的呼叫。命中的 6 筆都是呼叫圖誤解（`slices.IndexFunc` 對到 `net/http.adjustNextProtos`、`http.Get` 對到同名方法、`os/exec` 的閉包、river 的 `os.Getenv`）。物件儲存（`media` 的 `Store.Put`）與金流 `Provider` 的網路方法都不在任何閉包的呼叫路徑上；`CopyToSecure`（事件訂閱者會呼叫）只寫資料庫列，實際複製由 `ProcessCopies` 在交易外做。`Provider.Capabilities`／`Name` 只回靜態值。

## 2 程序內狀態

| 檔案:行 | 函式 | 做了什麼 | 重跑的後果 | 建議處置 |
|---|---|---|---|---|
| `internal/httpapi/social/public.go:609-622` | `(*presenter).toPosts`，經 `owner.go` 的 `respond`／`ownPost` 在冪等交易內呼叫 | 啟動 goroutine 查商品卡片，經 channel 收回；goroutine 的 ctx 帶著交易 | 主 goroutine 出錯提早回傳時沒有等它，重跑開新交易時舊 goroutine 仍在用舊交易。另見第 5 類：它和主 goroutine 同時使用同一個 `pgx.Tx`，這是與重試無關的既有問題（讀碼推論，未重現） | 搬到交易後：冪等交易只回寫入結果，呈現層在提交後組回應；若回應必須存進冪等列，改成交易內循序查詢 |
| `internal/modules/coupon/internal/voucher/voucher.go:119` | `(*Service).Claim` | `qualifier := s.d.Qualify.PerRequest()` 在閉包外建立，閉包內的 `Check` 寫它的 `map` 快取（`qualify.go:57,77`） | 重跑沿用回滾那次讀到的店家事實與消費紀錄，不重讀 | 開頭重設：`PerRequest()` 移進閉包（閉包外的前置檢查另用一份） |

`metrics`、`atomic`、寫 cache 服務：0。`readcache.Bust*` 是入列 river job，不是程序內 cache。`sync.Mutex` 只出現在 `inbox` 的來源查表（唯讀）與 `account.Fake`。事件 payload 的 `EvidenceSnapshots` map 由訂閱者以固定鍵覆寫，重跑結果相同。

## 3 對外層變數累加

### 累加

| 檔案:行 | 函式 | 做了什麼 | 重跑的後果 | 建議處置 |
|---|---|---|---|---|
| `internal/modules/catalog/internal/stock/stock.go:200-210` | `(*Service).Restore` | `len(items) == 0` 時依 `want` 填入捕捉到的 `items` | 重跑看到 `items` 非空，不重算：併發的部分回補提交後，用舊數量檢查而回 `ErrRestoreExceedsDeduction`，或回補少於全部；`replay` 也收到填過的 `items` | 開頭重設：閉包內用區域副本 |
| `internal/platform/evidence/evidence.go:74`（游標在 `:96`） | `Retention.sweep` → `batch` | `*after` 推進到本批最後一筆 | 重跑從下一批開始，回滾的那批本輪被跳過；`scanned` 可能小於批次大小而提早結束。下一輪排程會再掃到 | 開頭重設：閉包用區域游標，成功後才寫回 |
| `internal/modules/coupon/internal/expiry/expiry.go:99` | `(*Service).process` | `ids = append(ids, v.ID)`（具名回傳值） | id 重複；`Run` 以 `len(ids) < BatchSize` 判斷結束、逐張退路會重複處理 | 開頭重設 `ids = ids[:0]` |
| `internal/modules/social/internal/purge/purge.go:195-213` | `(*Service).PurgeBuyer` | `b.touch.*`、`b.likedComments`、`b.bust`、`b.bustStores` 追加（`b` 在閉包外建立） | 多鎖上一輪的列、job 帶重複或多餘的標籤；`b.n` 是覆蓋，不受影響 | 開頭重設：`b` 在閉包開頭重新配置 |
| `internal/modules/social/internal/purge/purge.go:306-327` | `(*Service).PurgeStore` | 同上 | 同上 | 同上 |
| `internal/modules/social/internal/stats/stats.go:99,106` | `(*Service).Reevaluate` | `changed += int(n)` | 回傳筆數重複累加 | 開頭重設 |
| `internal/modules/social/internal/stats/stats.go:284` | `recountPosts` | `rep.add` 累加外層 `Report` 的 `Drifted`、`Drifts` | 漂移報告重複、數字偏高 | 閉包內收區域清單，成功後 `add` |
| `internal/modules/social/internal/stats/stats.go:301` | `recountComments` | 同上 | 同上 | 同上 |
| `internal/modules/social/internal/stats/stats.go:318` | `recountForumEntries` | 同上 | 同上 | 同上 |
| `internal/modules/seller/internal/profile/first_exposed.go:41` | `StampFirstExposed` | `stamped += int(n)` | 回傳筆數偏高 | 閉包內賦值區域數，成功後累加 |
| `internal/modules/seller/internal/kyc/hashes.go:93` | `rehashBatchFor` | `last = max(last, row.StoreID)`（具名回傳值） | 重跑時若高位的列已被別人補完，`last` 仍是舊的大值，本輪游標跳過中間的店 | 開頭重設 `last = 0` |

讀過後確認安全、不列入的同形寫法：`UnpublishMany` 的 `out`（開頭 `make`）、`ResetPayment` 的 `row`（同閉包先重讀）、各列表查詢的 `out.X = append`（`InReadSnapshot`）。

### 沿用舊值（條件賦值）與覆蓋輸入

重跑走到成功但不賦值的分支時，外層留著回滾那次的值。「僅 COMMIT」指賦值後到回傳之間沒有其他 SQL，只有提交本身失敗才會觸發，READ COMMITTED 下機率很低。處置一律是閉包開頭重設（下表「處置」欄只寫例外）。

| 檔案:行 | 函式 | 留下的值 | 重跑的後果 | 觸發 | 處置 |
|---|---|---|---|---|---|
| `internal/modules/social/internal/stats/stats.go:124` | `MarkAuthorInactive` | `inserted = true` | 別人已寫入時仍回「本次新增」 | 之後有多個鎖列 SQL | 開頭重設 |
| `internal/modules/coupon/internal/campaign/campaign.go:271` | `End` | `res.Voided` | 活動已被別人結束時仍回作廢張數 | 之後有 `InsertLog` | |
| `internal/modules/coupon/internal/voucher/voucher.go:617,640` | `Release` | `res.Released`、`Voided` | 其實沒釋放卻回已釋放 | 之後有 `logOp` | |
| `internal/modules/payment/internal/charge/movement.go:238` | `acceptMovement` | `late` | 多記一筆「遲到成功」log | 之後有 publish 與對平入列 | |
| `internal/modules/payment/internal/charge/refund.go:315,319,325` | `acceptRefund` | `reversed`、`orphan`、`late` | 錯誤的 error log | 之後有 SQL | |
| `internal/modules/payment/internal/charge/legacy_reads.go:196` | 排入讀取 | `queued` | 沒入列卻回已入列 | 之後有入列 | |
| `internal/modules/notification/internal/reach/reach.go:187` | `Resend` | `out.HasMore` | 回應與稽核列寫出舊的 `has_more` | 之後有稽核寫入 | |
| `internal/modules/social/internal/stats/takedown.go:119` | 下架套用 | `set = live`（覆蓋捕捉的輸入） | 重跑只在第一次篩過的子集內再篩 | 之後有多個 SQL | 閉包內用區域副本 |
| `internal/modules/seller/internal/purge/purge.go:94,96,126` | 退場清理 | `candidateCount`、`last`、`retiredCount` | 空批重跑時留舊游標與筆數 | 之後有大量 SQL | |
| `internal/modules/seller/internal/purge/purge.go:253,255,287` | 清除已退場店 | `candidateCount`、`last`、`purgedCount` | 同上 | 同上 | |
| `internal/modules/seller/internal/purge/purge.go:339,356` | 清過期雜湊 | `last`、`deleted` | 同上 | 之後有 DELETE | |
| `internal/platform/idempotency/store.go:153` | `(*Store).Run` | `kept = doErr` | 重跑若讀到別人已存的同鍵結果，回傳重播內容又附第一次的錯誤 | 僅 COMMIT | |
| `internal/modules/coupon/internal/voucher/voucher.go:161` | `Claim` | `res.Created = true` | 券已存在仍回新建 | 僅 COMMIT | |
| `internal/modules/identity/internal/account/account.go:354` | `UnsuspendAccount` | `rec`、`released` | 沒解除卻回已解除並記 log | 僅 COMMIT | |
| `internal/modules/payment/internal/charge/create.go:128` | `acceptCreated` | `out.clientSecret` | 列已不是待付款仍回 client secret | 僅 COMMIT | |
| `internal/modules/payment/internal/charge/movement.go:291` | `markMovementCalled` | `row` | 認領沒成立仍回列，呼叫端會去呼叫金流商 | 僅 COMMIT | 開頭重設（金流路徑，建議優先） |
| `internal/modules/payment/internal/charge/refund.go:444` | `markRefundCalled` | `row` | 同上 | 僅 COMMIT | 同上 |
| `internal/modules/payment/internal/account/service.go:247` | `markCalled` | `row`、`ok` | 同上 | 僅 COMMIT | 同上 |
| `internal/modules/payment/internal/account/service.go:313` | `storeExternal` | `stored` | 沒寫入卻回已寫入 | 僅 COMMIT | |
| `internal/modules/payment/internal/account/service.go:456` | `replay` | `rowGone` | 重跑讀得到列時仍呼叫 `closeOrphan` | 僅 COMMIT（該列刪除後不會回來，不確定能否發生） | |
| `internal/modules/payment/internal/account/sync.go:80,100` | `syncRow` | `again` | 多同步一次 | 僅 COMMIT | |
| `internal/modules/payment/internal/charge/settlement.go:142` | `SettlementWait` | `marked` | 多一筆 error log | 僅 COMMIT | |
| `internal/modules/payment/internal/charge/settlement.go:209` | `RefundSettlementWait` | `marked` | 同上 | 僅 COMMIT | |
| `internal/modules/media/internal/reclaim/reclaim.go:212` | `reclaimUpload` | `won` | 回收計數偏高 | 僅 COMMIT | |
| `internal/modules/media/internal/upload/copy_secure.go:188,208` | `copyOne` | `abandoned`、`won` | 沒贏卻不刪物件（孤兒物件）、多一筆 log | 僅 COMMIT | |
| `internal/modules/seller/internal/closing/termination.go:83` | `effect` | `storeID` | 後續對不該處理的店呼叫 `closeTerminated`（它會重新鎖列） | 僅 COMMIT | |
| `internal/modules/seller/internal/kyc/registrycheck.go:233,241` | 認領工商查核 | `out`、`ok` | 沒認領到仍呼叫外部查核 | 僅 COMMIT | |
| `internal/modules/discovery/internal/ranking/recompute.go:210` | 重算分數 | `written` | 回報已寫 | 僅 COMMIT | |
| `internal/modules/social/internal/schedule/schedule.go:115,144` | 取消排程 | `out` | 回傳實際沒取消的貼文 id | 僅 COMMIT | |
| `internal/modules/social/internal/engage/engage.go:239` | 瀏覽計數 | `counted` | 回報已計數 | 僅 COMMIT | |
| `internal/modules/procurement/internal/quote/shortlist.go:58` | `DeleteShortlist` | `out.Version` | 回舊版本號 | 僅 COMMIT | |
| `internal/modules/seller/internal/views/rollup.go:75` | 瀏覽彙總 | `applied` | 筆數偏高 | 僅 COMMIT | |
| `internal/modules/im/internal/purge/purge.go:162`、`internal/modules/review/internal/purge/purge.go:152` | 清除批次 | `n` | 多跑一輪空批 | 僅 COMMIT | |
| `internal/modules/moderation/internal/handle/handle.go:126` | `Decide` | `res`（經 `&res` 寫入） | 同一輸入走同一分支，實務上覆蓋；列出供重設 | 不確定 | |

## 4 消耗一次性的輸入

0。查法：閉包呼叫路徑上找 `io.Reader` 讀取、channel 接收、`select`、捕捉的 `rows`。命中的只有 `media/internal/secure` 讀亂數（每次重新產生）與第 2 類 `toPosts` 自建的 channel。上傳的 `body` 在開交易前就寫進物件儲存（`media/internal/upload/direct.go`）。一次性的 staged token 在資料庫確認，回滾即還原。

## 5 吞掉資料庫錯誤

逐筆讀過自動掃到的 62 處「錯誤分支沒有帶回原錯誤」與 41 處「只處理 `err == nil`」。絕大多數是先比對 `pgx.ErrNoRows` 或特定 `apperr` 種類，其他錯誤照原樣回傳。`InSavepoint` 的 3 處（`voucher.go:432`、`orderno.go:77`、`idempotency/store.go:136`）只接特定衝突或業務錯誤，40P01／40001 會傳到外層。

| 程度 | 檔案:行 | 函式 | 做了什麼 | 重跑的後果 | 建議處置 |
|---|---|---|---|---|---|
| 實際 | `internal/httpapi/social/public.go:662`（經 `:609`） | `postProducts` | 任何查詢錯誤只記 warn、回 `nil`；在交易內時用同一個 `pgx.Tx` 與主 goroutine 併發查詢 | 該查詢遇到錯誤會讓交易進入中止狀態，之後看到的是 25P02 或提交失敗，原錯誤代碼遺失，不重試。併發使用連線還可能回 `conn busy`：輸的是這支就漏掉商品且把缺漏回應存進冪等列，輸的是另一支就整個寫入失敗（讀碼推論，未重現） | 搬到交易後 |
| 輕微 | `internal/modules/coupon/internal/voucher/voucher.go:556` | `Redeem` | 重讀的 `checkErr` 丟掉，回 `NotFound` | 純讀取，不預期死結 | 保留並說明，或回 `checkErr` |
| 輕微 | `internal/modules/ordering/internal/checkout/checkout.go:817` | `mapStockError` | 重查庫存的 `snapErr` 丟掉，回缺貨 | 原本就是業務錯誤路徑，不需重試 | 保留並說明 |
| 輕微 | `internal/modules/accountdeletion/internal/request/request.go:113-114` | `snapshot` | `aerr` 丟掉；`brokenInvariant` 以 `%s` 組訊息不包原錯誤 | 只在「帳號沒有買家」的異常路徑 | 回 `aerr` |
| 潛在 | `internal/platform/apperr/apperr.go:207` | `causedError.Unwrap` | 只回 `public` | 之後任何人在交易內用 `WithCause` 包資料庫錯誤就不會重試 | `Unwrap() []error` 同時回 `public` 與 `cause`，或在 `InTx` 端另記錄交易上最後的 `PgError` |

`fmt.Errorf` 用 `%v`／`%s` 包資料庫錯誤：非測試碼 0（`rg` 只命中 `testdb`）。

## 6 自己做重試

| 檔案:行 | 做法 | 與自動重試的關係 | 建議處置 |
|---|---|---|---|
| `internal/modules/identity/internal/login/login.go:101` | `errRace` 時整個交易重跑 | 正交（唯一鍵競爭）；最壞次數相乘 | 保留並說明 |
| `internal/modules/moderation/internal/report/report.go:105` | `errRetry` 時整個交易重跑 | 同上 | 保留並說明 |
| `internal/modules/coupon/internal/expiry/expiry.go:55-78` | 批次失敗後逐張各開交易重做 | 自動重試用盡才走到；要先修第 3 類的 `ids` | 保留並說明 |
| `internal/modules/ordering/internal/orderno/orderno.go:68-92` | 交易內以 savepoint 重試訂單號碰撞 | 死結不在此重試，傳到外層 | 保留 |
| `internal/modules/delegation/internal/session/session.go:162` | 交易內迴圈重產 `display_code`（`ON CONFLICT`） | 同上 | 保留 |

river job 本身的重試與 `platform/stripe` 的 HTTP 重試不在交易內。

## 7 River 入列

0 筆在交易外。依據：`internal/platform/jobs/jobs.go:75-87`（`EnqueueReport` 在 `db.TxFrom(ctx)` 有交易時呼叫 `river.InsertTx`）、`:89-101`（`EnqueueJob` 同）、`:119-133`（`CancelJob` 用 `JobCancelTx`）。閉包路徑上沒有 `db.WithoutTx`、`Pool()` 或 `context.Background()`（`delegation` 的 `recordFailure` 用 `WithoutTx`，在冪等交易回傳後才呼叫）。`pg_notify` 經 `stream.notify` 走 `db.Conn`。

## 8 log

閉包路徑上 `slog` error 等級呼叫點 11 個（`accountdeletion` 1、`ordering` 3、`payment` 7）。重跑時走到的話會重複寫。第 3 類裡依旗標在交易後寫的 log 不在此數。

## 重跑產生的新值

閉包內 `uuid.New*` 與 `time.Now` 每次重跑得到新值。交易內沒有外部呼叫，所以舊值不會在提交前送出；回傳給呼叫端的是成功那次的值。閉包外先產生、閉包內使用的 id（例如 `procurement` 的 run id、`media` 直傳的 asset）重跑時不變。
