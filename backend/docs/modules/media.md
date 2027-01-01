# media 模組行為規格

本文是單體 `media` 模組行為的唯一來源：公開圖片與機敏檔案的暫存上傳、處理、確認、刪除與回收，以及機敏資產的串流上傳與讀取。上傳的 wire 契約在 `api/hawkr/media/v1alpha1/`；決策在 ADR `docs/adr/2026-11-21-media-b1-execution-decisions.md` 與其「相關」列出的 media ADR（計畫已刪除，取回：`git show 9298c8054:./backend/docs/plans/2026-11-21-b1-media.md`）。

## 1. 範圍與公開介面

- 實作在 `internal/modules/media`，自己的 `media` schema 與 migration，登記在 `internal/app/modules.go` 的 `modules()`。組裝點（`internal/app/media.go`）提供物件儲存（`MEDIA_STORAGE`）與 KEK 金鑰環（`MEDIA_KEKS`），把 `media.Queues()`、`AddWorkers`、`PeriodicJobs` 接進 worker；缺設定或 KEK 格式錯誤時啟動失敗，不退回 fake。
- 擁有媒體的模組（buyer、seller、content、social、review、im、moderation）直接依賴 `*media.Module` 的方法子集，不經轉接層。
- 根套件公開 `Uploader`、`ConfirmedAsset`、`PutPublicResult` 等別名與 `ErrNotSecure`、`ErrNoTransaction`、`ErrInTransaction`、`ErrNoKeyring`；`ConfirmFields`、`ConfirmField` 是擁有者確認 token 時把不合格的 token 指到欄位錯誤的共用函式；`RetiredAssets`、`AssetIDs` 是擁有者算「寫入前的資產減寫入後的資產」交給 `MarkDeleted` 的共用 helper（B1-D23）。`ImageFingerprints(ctx, q, assetIDs)` 用呼叫端的 `db.DBTX` 唯讀取已確認且未刪除的 PUBLIC 指紋，可在呼叫端 transaction 內使用。
- 測試用的記憶體內替身（`mediatest/`）：`Fake`（`mediatest.NewFake`，擁有者模組的 `Confirm`、`MarkDeleted`、`ReadSecure`、`CopyPublic`）與 `MemoryStore`（物件儲存）。
- 模組內依賴圖的唯一來源是 `internal/arch/modules.go` 的 `InternalDependencies`。

## 1a. object key 與圖片 URL

- 圖片與檔案欄位只存資產 ID 或 object key；完整 URL、預簽 URL、staged token 不寫進資料庫、事件、job 參數或快取。第三方的外部圖片（例如登入供應商的頭像）存它的外部 URL。
- 對外 API 的圖片一律由傳輸層（`internal/httpapi`）組成 `Image.uri_template`（`{MEDIA_ORIGIN}/i/{preset}/{key}`），模組只處理 key（ADR `docs/adr/2026-09-25-api-image-uri-template.md`）。
- client 只把樣板的 `{preset}` 換成 preset 名稱，不持有媒體網域、不從 URL 反推 key、不另拼 URL 或加參數。
- preset 只定義在 `backend/workers/image-gateway/src/presets.ts`，URL 契約見 `backend/workers/image-gateway/README.md`；不接受 width、height、quality、format 等自由參數。
- 機敏資產沒有公開 URL，只經擁有者授權的端點讀取（§4）。

## 2. 暫存與確認

- client 以 `BeginUpload` 取得預簽 PUT 與只出現一次的 token（資料表只存雜湊），上傳後 `CompleteUpload`，`GetUpload` 輪詢到 `READY` 或 `REJECTED`（`RejectReason`）。機敏檔案走 `BeginSecureUpload` 與 `PutSecureChunk` 分段上傳；伺服器內部以 `PutPublic`、`PutSecure` 直接寫入，同樣得到 `READY` 的 token。
- 擁有者在寫入業務列的 transaction 內呼叫 `Confirm(ctx, uploader, token, want)`：只接受 `READY`、未過期、上傳者相符、可見性等於 `want`（公開圖片或機敏檔，必填）的暫存，可見性不符回 InvalidInput 且不寫認領，回傳 `ConfirmedAsset`（資產 UUID、object key、可見性、型別、大小）。只在同一個 transaction 內重入冪等（回同一個資產）；token 已在別的 transaction 確認過回 FailedPrecondition（B1-D23），避免一個資產被兩個擁有者共用、一方 `MarkDeleted` 弄壞另一方，所以擁有者以全部欄位的前後差集決定 `MarkDeleted`，client 不重送未變的 token。確認與業務列一起提交或回滾；回滾時認領列一起消失、暫存仍是 `READY`，同一個 token 可以重送。確認只在擁有者的 transaction 內 INSERT 一列 `media.upload_claims`（`CONFIRMED`），不更新 media 既有的列（B1-D25；單體規則 4 的鎖順序檢查器不允許擁有者 transaction 鎖 media 的既有列）。與 GC 搶同一個唯一鍵 `upload_id`：先插入的一方擁有這筆暫存，輸給 GC 的 Confirm 讀到 `RECLAIMED` 回「已過期」。
- `Confirm` 回 NotFound（不存在或不屬於上傳者，兩者無法分辨）、FailedPrecondition（處理中、被拒、過期）、InvalidInput（可見性不符）時，擁有者以 `ConfirmFields` 轉成指向該 token 欄位的 InvalidInput，其他錯誤原樣回傳。
- `CompleteUpload`、`GetUpload` 的 token 格式不對、不存在或屬於別人，回同一個 invalid_argument，違規欄位 `staged_token`；機敏檔案的讀取路由維持 not_found。
- `Uploader` 由呼叫方傳入：`AccountID` 與 `AdminID` 恰好一個有值，代行營運另帶被代行的店家 `Store`（只能配 `AdminID`），token 的每個動作都要帶同一個值。`staged_uploads` 以 `uploader_account_id`、`uploader_admin_id` 兩欄儲存（CHECK 恰好一欄有值），比對擁有者時兩欄與店家都要相同，管理員不能取用帳號上傳的 token，反過來也一樣。
- 沒有被確認的暫存與資產由 GC 回收：GC 以 `RECLAIMED` 認領過期暫存，每列各用一個 `lock_timeout`（100ms）的 transaction，撞上擁有者還沒提交的認領就跳過、留給下一輪，所以 GC 與多 token 的擁有者 transaction 之間不會死結、也不會被拖住。
- 狀態由 SQL 推導（B1-D25），列上的 `assets.state` 只記物理生命週期（`STAGED`、`DELETING`、`DELETED`）：

| 狀態 | 推導 |
|---|---|
| 暫存 STAGED／READY／REJECTED | 暫存列 `state` 對應值且沒有任何認領 |
| 暫存 CONFIRMED | 有 `CONFIRMED` 認領（列上的 `CONFIRMED` 是 settle 事後物化，只為讓 GC 索引不累積） |
| 資產 ACTIVE | `state='STAGED'` 且有 `CONFIRMED` 認領且沒有刪除請求 |
| 資產 DELETING | `state='DELETING'`，或 `state='STAGED'` 且有刪除請求 |
| 資產 DELETED | `state='DELETED'` |

  推導的唯一定義是 `GetAssetView` 加 `model.DeriveAssetState`；讀取、確認重入與測試 helper（`media.AssetStateOf`）都經它。

## 2a. 店主與代行共用的 `MediaAppService`（B4-7c，D74）

- 一般上傳的三個方法（`BeginUpload`、`CompleteUpload`、`GetUpload`）同時服務登入的買家賣家與代行營運；沒有 `MediaDelegatedService`。請求帶 `X-Delegation-Session`（加管理員的 Bearer）就是代行，宣告在 `internal/httpapi/media/app.go` 的 `DelegatedDeclaration`，三個方法都要代行能力 `media.upload`、稽核動作 `MEDIA_UPLOAD`（上傳只產生會過期的暫存，成功不寫稽核，被拒絕的請求寫一列 `FAILED`）。機敏上傳 `BeginSecureUpload` 只收身分與申覆文件，不可代行。
- 代行的上傳者是 session 的管理員並綁定被代行的店（`Uploader{AdminID: 管理員, Store: 店家}`）；staged token 只有同一家店的有效代行 session 能續用。代行請求以管理員身分登入，和後台其他請求共用同一個管理員限流額度。
- 上傳方法沒有 `request_id`：每次呼叫本來就建立一筆新的暫存，沒有「重送回第一次的結果」的語意，冪等層（鍵含被操作的店家）也不適用沒有店家的買家上傳；`CompleteUpload` 本身可重送。

## 3. 刪除

- 擁有者在自己的 transaction 內以 `MarkDeleted(ctx, assetIDs)` 請求刪除不再被指著的資產（換圖、終態）：只 INSERT `media.asset_deletion_requests`（B1-D25），不更新既有列、不在 transaction 內排 job；冪等，未確認、不存在的 ID 忽略。同 transaction 內 `Confirm` 後 `MarkDeleted`，推導狀態立刻是 `DELETING`（再 Confirm 回 `MediaAssetUnavailable`）。
- 流程是「請求 → 套用 job → 物理刪除」：`media.apply_deletions`（River 週期 job，`ApplyInterval` = 30 秒）在 media 自己的 transaction 內把請求所指的資產標為 `DELETING`（冪等，`FOR UPDATE SKIP LOCKED`），同一個 job 隨後做三段式實體刪除（commit → 刪物件 → 標 `DELETED`），並 settle 已確認的暫存列。擁有者 commit 到物件被刪最多 `ApplyInterval` 加一輪刪除；期間推導狀態已是 `DELETING`，`ReadSecure`、`CopyPublic` 已拒絕。
- 物理刪除完成的同一個 transaction 刪掉刪除請求列，並把認領改成 `RECLAIMED`。認領、暫存與資產列都保留作墓碑（只有 ID 與狀態，沒有檔案內容），同一個 token 不能再確認。
- 治理佐證只 `Confirm`，從不 `MarkDeleted`；moderation 的證據快照以 `CopyPublic` 複製成自己確認的新資產，來源被刪也不影響快照。
- `PublicProcess` 與 `PutPublic` 在 libvips 解碼時以 sRGB 像素計算 PDQ；透明像素先合成白底，動圖使用第一格。品質即使低於比對門檻仍保存；PDQ 不接受小於 5×5 的影像，因此此類資產的 `pdq_hash`、`pdq_quality` 為 NULL。`CopyPublic` 複製這兩欄。既有與 SECURE 資產欄位為 NULL。

## 4. 讀取機敏資產

- `ReadSecure(ctx, assetID)` 回傳機敏資產（`SECURE` 且推導為 `ACTIVE`）解密後的串流與上傳時記下的型別；公開資產回 `ErrNotSecure`，其餘 NotFound。
- 授權與存取紀錄由擁有者先做（KYC 證件、治理佐證在 seller）；media 不認識業務。在 DB transaction 之外呼叫。

## 5. 不變式

- `Confirm` 與 `MarkDeleted` 必須在帶 transaction 的 ctx 內（`ErrNoTransaction`）；會碰物件儲存的呼叫不得在 transaction 內（`ErrInTransaction`）。
- 資產由確認它的擁有者擁有；media 不記引用，也不認識 ref 型別。
- 擁有者的 transaction 內只 INSERT `upload_claims`、`asset_deletion_requests` 並 SELECT（B1-D25）；`CopyToSecure` 另 INSERT SECURE 副本的 `assets`、`staged_uploads`、`upload_claims` 與 `asset_copy_requests`。owner evidence snapshot 擁有其 SECURE copy；`preservation` 模組是唯一的法律保全登記處。Owner cleanup 在同一 transaction 刪除 snapshot 並對其副本呼叫 `MarkDeleted`。media 不提供 hold API 或 hold table。物理 `DELETING` 的已確認資產一定有刪除請求。守門：`appendonly_integration_test.go` 的 tracer 測試與 `TestOrphanDeletingInvariantHoldsAndTheCheckIsNotVacuous`。
- `CopyToSecure` 非同步讀取公開來源。若來源已有刪除請求，`ApplyDeletionRequest` 會等所有 `asset_copy_requests` 完成或失敗後才套用刪除，避免複製期間刪掉來源物件；這只依賴既有請求列，不是 hold registry。複製結果可能失敗：`CopyStatus(copyID)` 回 `PENDING`、`COMPLETED` 或 `FAILED`（未知 ID 回 `ErrAssetNotFound`），`FAILED` 時 media 已用一般刪除流程請求刪除內部副本，擁有者可重新請求複製。複製中途放棄或提交結果不明而刪不掉的物件記入 `orphan_objects`，刪除 job 先確認沒有 `secure_chunks` 引用才重試刪除。
- 沒有 KEK 金鑰環時，機敏資產的上傳與讀取拒絕執行，不寫任何物件。
