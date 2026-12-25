# seller/internal/purge

關店後的兩段清理。規格：`backend/docs/modules/seller/lifecycle.md`。

## 不變量

- 兩段清理與身分雜湊到期清除只在期滿且店家、帳號沒有有效保留列時做，候選鎖住後重判。守門：`TestPurgeRechecksTheAppealHoldAfterLockingTheCandidates`、`TestRegisteringAnOrderDuringTheIdentityHashExpiryWaits`。規格：§11。
