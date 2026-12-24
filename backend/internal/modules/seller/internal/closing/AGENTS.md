# seller/internal/closing

關店與恢復營業。規格：`backend/docs/modules/seller/lifecycle.md`。

## 不變量

- 關店分兩段：各來源只在 `store_closing_reasons` 記原因、讓店家進入 `CLOSING`（不查訂單）；關閉只走 `closing.close()`，當時的全部原因移進 `store_closures`。守門：`TestEveryTerminationKeepsItsOwnReasonUntilItIsRevoked`、`TestEveryClosePathRecordsWhoClosedTheStore`。規格：§11。
