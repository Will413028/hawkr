# social/internal/sanction

內容的隱藏紀錄與歸屬讀取。警告是 moderation 的措施。

## 不變量

- 隱藏與還原先鎖目標內容列。守門：`TestDirectHideRowRacingADeleteCountsOnce`。規格：§8。
- 處分事件（D24）：新增隱藏發 `ContentHidden`、還原發 `ContentRestored`，都在同一個 transaction 內，只帶參照與列舉（隱藏紀錄 ID、內容參照、作者、`policy.Category`、`SourceRef`、`policy.AppealPath`），不帶管理員說明文字；冪等的重複隱藏不發。守門：`TestHideEventFailureRollsBackTheHide`、`TestRestoreEventFailureRollsBackTheRestore`。
