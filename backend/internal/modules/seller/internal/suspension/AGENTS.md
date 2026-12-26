# seller/internal/suspension

限制的寫入與停權事件的重算。規格：`backend/docs/modules/seller/restrictions.md`。

## 不變量

- `stores.suspension_id` 只由 `suspension.Recompute` 寫，先鎖再讀。守門：`TestRecomputeReadsMeasuresAfterLockingTheStores`。規格：§5。
- 身分雜湊快照只在這裡刪，刪之前查帳號與它全部店家的依法保留（`expiryIdentityHolds`、`reconcileIdentityHolds`）；保留中不刪，限制、事件與權限照常。守門：`TestHeldAccountOrStoreKeepsTheIdentitySnapshotUntilReconcileAfterRelease`。
