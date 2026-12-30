# preservation 模組

## 職責

依法保留與證據保全的 hold 登記：誰因為什麼理由保住哪一個對象、到什麼時候。行為規格的唯一來源是 `backend/docs/modules/preservation.md`。

## 擁有的資料

schema `preservation`（`db/schema.sql`）只有一張 `holds`。鍵是（`subject_kind`、`owner_module`、`subject_id`、`holder_kind`、`holder_id`）；`until` 為 NULL 代表不定期。對象是證據快照、店家或帳號。

## 發布的讀取介面

無 `pub_*`。跨模組讀寫一律走 `*preservation.Module`：使用的模組在 `Deps` 收具體型別，由 `internal/assembly` 組裝一份傳入，依賴表各登記一條邊。

## 模組內部結構

- 根套件放 `Deps`、`Module`、`New`、`Migrations`、轉呼叫方法與對外型別別名。
- `internal/register` 是登記的 use case；`internal/store` 是 sqlc 的查詢套件。
- 不依賴任何模組；依賴圖的唯一來源是 `internal/arch/modules.go`。

## 不變量

- 所有讀寫要求呼叫端的 transaction。守門：`TestHeldPartiesKeepsStoreAndAccountHoldsApart`。
- 快照的 hold 列只在快照刪除時、於同一 transaction 一起刪。守門：`TestSweepRemovesTheHoldRowsOfTheSnapshotsItDeletes`、`TestSweepRollbackKeepsSnapshotsAndHoldRows`。
- `until` 已過的 hold 不算保留。守門：`TestHeldPartiesKeepsStoreAndAccountHoldsApart`。
- 本模組的列鎖排全域最後（`internal/platform/lockorder`），條件是只寫自己的 `holds`、不依賴任何模組。守門：`TestLockOrderIsBottomUpOverTheDependencyTable`。
- 保留登記鎖（規格 §3）：清除前讀取取共享，`PlaceSubject`、`SetUntil`、`SetIndefinite` 取獨占；不在全域列鎖順序內。守門：`TestClearingWaitsForASubjectHoldBeingPlaced`、`TestRegisteringAHoldWaitsForAClearingInProgress`、`TestTwoClearingsDoNotWaitForEachOther`。
- 登記端取獨占之後不得再等其他模組的列鎖。守門：`TestCheckerFlagsARowLockWaitedForAfterTheExclusiveRegistryLock`。
- 同一個交易不得先取共享再取獨占；清除交易裡提早期限用 `ShortenUntil`。守門：`TestCheckerFlagsUpgradingTheRegistryLockFromSharedToExclusive`、`TestShorteningAHoldDoesNotWaitForAClearingAndNeverExtends`。
- 清除端只用 `*ForClearing`；`Peek*` 只供判斷。守門：`TestModulesReadHoldsOnlyThroughTheirDeclarations`。

## 不負責

- 什麼情況要保留、保多久：放置 hold 的模組（`moderation`、`seller`、證據的擁有模組）。
- 證據快照本身與副本：內容的擁有模組。
- 清除前要查哪些當事人：各清除工作旁的 `retention.Policy`。

## 決策紀錄

沿用的機制與理由在同目錄的 `CARRYOVER.md`。ADR `docs/adr/2026-12-30-module-boundaries-and-transaction-rules-consolidated.md`、`docs/adr/2026-12-26-module-dependencies-as-concrete-types.md`。
