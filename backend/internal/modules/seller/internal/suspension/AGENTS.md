# seller/internal/suspension

限制的寫入與停權事件的重算。規格：`backend/docs/modules/seller/measures.md`。

## 不變量

- `stores.suspension_id` 只由 `suspension.Recompute` 寫，先鎖再讀。守門：`TestRecomputeReadsMeasuresAfterLockingTheStores`。規格：§5。
