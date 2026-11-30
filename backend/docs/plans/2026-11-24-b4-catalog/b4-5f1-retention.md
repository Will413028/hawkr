# B4-5f1 保存理由表與擁有模組證據快照

程式只有型別化的表：`backend/internal/platform/retention`（所有模組都可 import）。本檔放法源與每列的依據；改列時兩邊一起改，`internal/arch` 的 `TestNoRetentionPeriodOutsideTheReasonTable` 守住「表以外沒有保存期限常數」。

## 理由表

`retain_until` 取各適用理由「起算點加期限」的最晚日期（`retention.Until`）。期限一律用固定時數：184 天（4416 小時）是任何連續六個曆月的最大長度，所以不論起算日都不短於「六個月」。

| 理由（`retention.Reason`） | 期限 | 起算點 | 依據 |
|---|---|---|---|
| `APPEAL` | 4416 小時 | 決定（措施撤銷、案件結案）日 | DSA 第 20(1) 條：內部申訴機制在決定通知後至少 6 個月。`AppealWindow` 是終止合作的申覆期限，`seller` 的 `AppealWindow` 引用同一個值（`retention.AppealPeriod`；平台套件不能 import seller，所以方向是 seller 引用表）。 |
| `CHILD_SAFETY_REPORT` | 8784 小時（366 天） | 通報日 | 18 U.S.C. §2258A(h)：通報後保存 1 年（未於調查中讀原文，見 D34）。 |
| `TERROR_CONTENT_REMOVAL` | 4416 小時 | 下架日 | 歐盟 TERREG 2021/784 第 6 條：下架後 6 個月，主管機關可延長（延長走來函列）。 |
| `AUTHORITY_ORDER` | 4416 小時 | 收文日 | 來函保存預設值：詐欺犯罪危害防制條例的六個月與草案 180 日取較長者；來函可指定較長期限。 |
| `STORE_CLOSURE` | 4416 小時 | 關店日 | 詐欺犯罪危害防制條例第 37 條第 1 項：關店後 6 個月，註冊、身分與連線資料才可清。 |
| `IDENTITY_HASH` | 43824 小時（1826 天） | 關店日 | 防詐身分 blind index：關店後 5 年（收款開通 ADR D3；法源未確認，上線前與條款一起核對）。 |

被取代的常數：seller `ContentSnapshotRetention`、`StoreRetention`、`AuthorityHold`、`IdentityHashRetention`，moderation `SnapshotRetention`，catalog 對 seller 常數的引用。`IdentityHashRetention` 不在計畫列出的取代對象裡，因為 arch 守門要求表以外沒有保存期限常數，所以也成為一列（D41 的同一個理由）。

## 擁有模組的證據快照

social（POST、COMMENT、FORUM_ENTRY）、im（CHAT_MESSAGE）、review（REVIEW_REPLY）各有 `evidence_snapshots`，形狀比照 catalog：

- 鍵 `(source, source_id, content_kind, content_id)`，`source` 是 `MEASURE`（措施當下，`source_id` 是措施 ID）或 `REPORT`（檢舉當下，B4-5f2 使用）。
- 內容寫入後不改，只有 `retain_until` 會設定：措施生效中是 NULL（保全中）；撤銷時設為 `Until(APPEAL 起算於撤銷時間)` 與現有值的較晚者。
- 圖片（social 貼文、im 圖片訊息）以 `CopyToSecure` 複製後只對副本 `Hold`，原圖照一般流程。review 回覆是純文字。
- 凍結入口：`MeasureCreated` 訂閱者（seller transaction 內，在原有的歸屬核對與隱藏之後）與 `FreezeEvidence`（檢舉當下，同 transaction，B4-5f2 接線）。
- 清除：每日 `cleanup_evidence_snapshots` job 刪 `retain_until` 已過者並釋放保全；作者刪除與店家退場的清除只刪「未保全」（`retain_until` 已過）的快照，保全中的不動。

## 過渡入口（B4-5f2 刪除）

moderation 下架仍經 `seller.TakedownContent.CaseSnapshotID` 轉交案件快照參照（`measure_contents.case_snapshot_id`、`MeasureCreated.CaseSnapshots`）：帶參照的對象，擁有模組不在措施當下凍結，讀取時 `httpapi/seller` 從 moderation 的案件快照讀。f2 讓檢舉當下凍結後，刪這三處與 `moderation.CaseSnapshotView`。
