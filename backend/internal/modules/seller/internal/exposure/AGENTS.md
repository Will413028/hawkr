# seller/internal/exposure

店家可曝光狀態的計算（`Classify`）。規格：`backend/docs/modules/seller/lifecycle.md`。

## 不變量

- 可曝光現算自 `seller.pub_exposable_stores(at)`，沒有持久化的公告。守門：`TestExposureRuleAgreesBetweenSQLAndGoOnADataset`。規格：§12。
