# seller/internal/closing

關店與恢復營業。規格：`backend/docs/modules/seller/lifecycle.md`。

## 不變量

- 關店只走 `closing.close()`，紀錄只在 `store_closures`，自己關店先查未結訂單。守門：`TestEveryClosePathRecordsWhoClosedTheStore`。規格：§11。
