# seller/internal/exposure

可曝光規則的套用與首次公開時間的寫入。規格：`backend/docs/modules/seller/lifecycle.md`。

## 不變量

- 可曝光只由 `seller.pub_exposable_stores(at)` 判定；`first_exposed_at` 只經 `exposure.StampFirstExposed` 寫入、不覆寫。守門：`TestFirstExposedAtIsStampedWhenTheStoreBecomesExposableAndNeverOverwritten`。規格：§12。
