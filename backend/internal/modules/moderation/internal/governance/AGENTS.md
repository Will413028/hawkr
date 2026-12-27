# moderation/internal/governance

案件詢問、主管機關來函與佐證讀取。規格：`backend/docs/modules/moderation/governance.md`。

## 不變量

- 佐證先寫讀取紀錄才讀。守門：`TestEvidenceReadIsRecordedBeforeTheBytesAreRead`。規格：§7、§9。
- 詢問只掛在主體是店家的統一案件，鎖序店家列 → 案件列；暫停與恢復走 `model.Clock`（`TestOnlyStoreSubjectCasesCanBeInquired`、`TestInquiryPausesTheDeadlineAndReplyOrWithdrawalResumesIt`）。因此本套件依賴 `view`、`store`。
