# B4-5f1 保存理由表與集中證據保全

保存期限值由 `backend/internal/platform/retention` 提供，跨模組 holder 狀態由最低層的 `backend/internal/platform/preservation` 管理；兩者都不依賴業務模組。本檔放法源與每列的依據；改列時同步更新程式，`internal/arch` 的 `TestNoRetentionPeriodOutsideTheReasonTable` 守住「表以外沒有保存期限常數」。

## 理由表

`retain_until` 取各適用理由「起算點加期限」的最晚日期（`retention.Until`）。期限一律用固定時數：184 天（4416 小時）是任何連續六個曆月的最大長度，所以不論起算日都不短於「六個月」。

| 理由（`retention.Reason`） | 期限 | 起算點 | 依據 |
|---|---|---|---|
| `APPEAL` | 4416 小時 | 決定（措施撤銷、案件結案）日 | DSA 第 20(1) 條：內部申訴機制在決定通知後至少 6 個月。`AppealWindow` 是終止合作的申覆期限，`seller` 的 `AppealWindow` 引用同一個值（`retention.AppealPeriod`；平台套件不能 import seller，所以方向是 seller 引用表）。 |
| `AUTHORITY_ORDER` | 4416 小時 | 收文日 | 來函保存預設值：詐欺犯罪危害防制條例的六個月與草案 180 日取較長者；來函可指定較長期限。 |
| `STORE_CLOSURE` | 4416 小時 | 關店日 | 詐欺犯罪危害防制條例第 37 條第 1 項：關店後 6 個月，註冊、身分與連線資料才可清。 |
| `IDENTITY_HASH` | 43824 小時（1826 天） | 關店日 | 防詐身分 blind index：關店後 5 年（收款開通 ADR D3；法源未確認，上線前與條款一起核對）。 |

18 U.S.C. §2258A(h) 要求 NCMEC 通報資料保存一年；加入 NCMEC 通報流程時再加回保存理由（added back when the triggering flow exists）。歐盟 TERREG 2021/784 第 6 條要求下架後保存六個月，主管機關可延長；B4-5e 決定支援 TERREG 下架令時再加回保存理由（added back when the triggering flow exists）。

被取代的常數：seller `ContentSnapshotRetention`、`StoreRetention`、`AuthorityHold`、`IdentityHashRetention`，moderation `SnapshotRetention`，catalog 對 seller 常數的引用。`IdentityHashRetention` 不在計畫列出的取代對象裡，因為 arch 守門要求表以外沒有保存期限常數，所以也成為一列（D41 的同一個理由）。

## 擁有模組的證據快照與共用 holds

證據內容仍由 owner schema 保存：social（POST、COMMENT、FORUM_ENTRY）、im（CHAT_MESSAGE）、review（REVIEW、REVIEW_REPLY）、buyer（BUYER）、catalog（PRODUCT）。各 owner 的 `evidence_snapshots` 只保存不可變內容、`capture_id` 與對象資料，不保存 `source`、`source_id`、`retain_until`，也不建自己的 `evidence_holds`。唯一鍵依 `(capture_id, content_kind, content_id, content_sha256)`，所以同一個 capture 的同一內容版本只建立一份；過期 snapshot 不可重用。

`platform/preservation` 擁有 `preservation.holds`，鍵為 owner module、snapshot ID、holder kind 與 holder ID。Holder kind 是 `REPORT_CASE` 或 `MEASURE`；`until = NULL` 表示 indefinite，active 定義為 NULL 或晚於查詢時間。公開 API 是 `Place`、`SetUntil`、`Release`、`HeldSet`、`Unheld`，都使用呼叫方 transaction 的 `db.Conn(ctx)`。Place 必須驗證 snapshot 存在；owner 可提供存在函式，也可先鎖 snapshot row 再 Place。找不到 snapshot 回 typed NotFound。

報告以案件 ID 作 `capture_id`。Owner freeze 會在同一 transaction 建立 snapshot 並放第一個 `REPORT_CASE` hold；兩者必須原子提交。若首個 hold 失敗或 transaction rollback，snapshot 不會留下。重報同案、同內容版本重用 snapshot。直接管理員措施以 measure ID 作 `capture_id`，owner 在措施 transaction 建 snapshot 並放 `MEASURE` hold。由案件建立的措施沿用案件 snapshot ID，只增加同 snapshot 的 `MEASURE` hold。

案件結案時，moderation 將該案件所有 `REPORT_CASE` holds 設為結案時間加保存理由表適用理由的最晚期限。措施撤銷時，seller 將該措施的 `MEASURE` holds 設為撤銷時間加適用期限；StoreRetired 時 seller 只將自己 active measures 的 holds 設為退場時間加 `STORE_CLOSURE`。Seller 不更新 `REPORT_CASE` holds，因此店家退場不縮短仍開啟案件的保存期。Social 與 im 的 `StoreRetired` 訂閱仍排內容 purge job；它們不再改 evidence holds。內容 purge 與 buyer PII 清除都跳過有 active hold 的 snapshot，週期 sweep 作為排程遺失的 backstop。

每個 evidence snapshot 擁有其 SECURE 媒體副本。Media 不管理法律保全，也不提供 hold API；`platform/preservation` 是唯一的 hold registry。SetUntil、Release 或其他 holder 變更只影響 snapshot 是否可清，不直接操作 media。Owner cleanup 在同一 transaction 確認無 active preservation hold、刪除 snapshot，並對每個 SECURE copy 呼叫 `MarkDeleted`。

Cleanup 沒有 grace minimum。Snapshot 與第一個 preservation hold 同交易建立，所以沒有 active hold 的 snapshot 表示所有 holds 已到期或釋放；owner cleanup 立即以 `FOR UPDATE SKIP LOCKED` 認領並刪除這些 snapshot，並在同一 transaction 呼叫 `MarkDeleted` 標記 SECURE 媒體副本。作者 purge、店家 purge 與 buyer PII clearing 也只以 preservation active-hold 查詢判斷是否略過。

檢舉送出依序做無鎖 quota 預檢、取得 owner 列鎖並 freeze、再鎖或插入 moderation case 並重新檢查及 bump quota。超額時 rollback 包含 snapshot、SECURE media 副本與第一個 preservation hold。此順序使 owner row lock 先於 moderation case lock，符合 backend 全域底層到上層的鎖序。

讀取以 snapshot ID 為鍵；移除以 source/source_id 定址的 Snapshots、Excerpts 與 FreezeEvidence 讀取，保留 owner freeze 命令。Owner API 不讓 moderation 讀取 owner 內部資料。

## B4-5f2 過渡入口移除

D45 移除 `moderation.CaseSnapshotView`、`measure_contents.case_snapshot_id` 與 `MeasureCreated.CaseSnapshots`。案件、報告與措施都直接保存 owner snapshot ID；案件措施以共用 preservation hold 保全該 snapshot。

D46 決定 media 不設 hold registry 或刪除閘門；owner evidence snapshot 擁有其 SECURE copy，`platform/preservation` 是唯一 hold registry。
