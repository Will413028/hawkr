# 清除資料與登記依法保留共用一把鎖

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-30） |
| 領域 | architecture |
| 日期 | 2026-12-30 |
| 影響範圍 | `backend/internal/modules/{preservation,moderation,notification,im}`、`backend/internal/platform/{retention,lockorder}` |
| 取代 | ADR `docs/adr/2026-12-24-moderation-winddown-restrictions-and-screening.md` 的「新增保留的一方先鎖同一個店家或帳號列，清除端鎖住該列後不上鎖重讀保留」；其餘不變 |

## 背景

- 讀保留後清除資料的地方有 43 處，檢查都經 `platform/retention`，互斥卻要每一處自己鎖店家或帳號列；35 處沒做（盤點見 `backend/docs/plans/2026-12-23-architecture-review-fixes/hold-gate-inventory.md`，讀程式得出，未做並行實驗）。
- 登記在清除讀完保留之後提交時，登記已成功，這次清除仍會刪資料。清除是硬刪，沒有可以救回的緩衝區。

## 決定

- 保證：登記或延長保留成功回傳之後，不再有受保留的資料被刪。清除先提交的不在保證內。這個強度是自選的，沒有查到法規要求到這個程度。
- 互斥收進 `preservation`，全系統一把交易層級的 advisory lock。清除前讀保留（店家、帳號、快照）先取共享，再以下一句讀保留；登記店家或帳號保留與延長任何保留取獨占，在 commit 前執行。解除不取；只把期限提早、不會延長的設定也不取。
- 同一個交易不得先取共享再取獨占：兩個這樣的交易會互相等待。
- 快照的首次登記不取：它先鎖快照列，和清除快照的一方已在同一列上互斥。
- 查保留與刪除必須在同一個交易。
- 只供畫面或重開店判斷的讀取不取這把鎖。

## 沒有採用

| 選項 | 為什麼 |
|---|---|
| 逐處補鎖店家或帳號列 | 之後新增的清除會再漏；多數清除先鎖業務列，要重排順序 |
| 每個店家或帳號一把 advisory lock | 同一個交易會分次查不同對象，排序管不住死結；一批可能要數百把，advisory lock 共用有限的鎖記憶體 |
| 不鎖，接受極短空窗 | 沒有緩衝區補救，登記成功後仍可能刪除 |
| 先軟刪、過緩衝期再硬刪 | 每張個資表多一個狀態，刪帳承諾期限變長 |

## 業界對照

- [Microsoft Purview](https://learn.microsoft.com/en-us/purview/edisc-hold-create)：保留最長 24 小時才生效；另有可復原區與[解除後的 30 天延遲](https://learn.microsoft.com/en-us/purview/edisc-hold-manage)。
- [Amazon S3 Object Lock](https://docs.aws.amazon.com/AmazonS3/latest/userguide/object-lock.html)：由儲存層擋下指定版本的永久刪除，刪除方不必自己檢查。
- [PostgreSQL](https://www.postgresql.org/docs/current/explicit-locking.html)：交易層級的 advisory lock 在交易結束時自動釋放。

## 後果

- 登記要等進行中的清除批次結束；等待期間後來的清除也排隊。
- 清除端取共享鎖後還會鎖業務列，可能和登記端死結；由最外層 `db.InTx` 重試。`preservation` 不再單純是「全域最後一鎖」，鎖順序追蹤要認得這把鎖。

## 何時重新評估

- 單一清除批次超過 5 秒，或登記因等這把鎖而逾時：改成逐對象，並規定每個交易一次取齊。
