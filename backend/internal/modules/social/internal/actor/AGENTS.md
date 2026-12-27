# social/internal/actor

推導互動者、店家封鎖與買家限制檢查。

## 不變量

- 買家身分的寫入一律經 `actor.Resolver` 的 `ForWrite`／`ForAuthor`／`ForBuyerWrite` 檢查店家封鎖；`Deps.Sellers` 缺了 `New` 就 panic。守門：`TestNewNamesEveryMissingDependency`（`social`）、`TestBuyerBlockingAStoreHidesItsContentAndStopsWrites`。規格：§5。
- 買家身分的寫入（含分享）在 `requireBuyer` 檢查買家限制。守門：`TestRestrictedBuyerCannotInteractButItsStoreCan`（`social`）。
