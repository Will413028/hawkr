# prospect 模組

## 職責

站外業者的 BD 名單（潛在賣家），給營運後台（`SellerProspectAdminService`）。行為規格的唯一來源是 `backend/docs/modules/prospect.md`。

## 擁有的資料

schema `prospect`（`db/schema.sql`）：`prospects`、`prospect_contacts`、`prospect_distinct_pairs`、`prospect_categories`。讀取模型：無。

## 發布的讀取介面

無。

## 模組內部結構

- 根套件只保留 `Module`、`New`、轉呼叫方法與對外型別別名。
- `internal/lead` 是名單的 use case；`internal/model` 放對外型別與正規化、比對鍵；`internal/text` 是句子目錄；`internal/store` 是 sqlc 的查詢套件。
- 依賴圖的唯一來源是 `internal/arch/modules.go` 的 `InternalDependencies`。依賴 `seller`（`CurrentStoreExists`、`TaxIDStores`）與 `media`。

## 不變量

- 統編在未封存業者間唯一：partial unique `prospects_tax_id`，寫入前以統編取 advisory lock 回報持有者。守門：`TestTaxIDIsUniqueAmongLiveProspects`、`TestConcurrentTaxIDWritesQueueOnTheTaxIDLockAndTheSecondSeesTheHolder`。
- 某類型有聯絡方式時恰好一個主要的。守門：`TestExactlyOnePrimaryContactPerKindIsEnforcedByTheDatabase`。
- 寫入帶版本，過期的版本不寫入。守門：`TestStaleEtagAfterArchiveMergeAndConvertConflicts`。
- 只能轉成未關閉的店家，一店最多被一個業者認領。守門：`TestConvertProspectToStore`。
- 統編對帳跨批次與掃描上限不漏、不重複。守門：`TestTaxIDMatchesPageAcrossBatchesAndTheScanLimit`。

## 不負責

- 店家與 KYC 申請（含統編）：`seller`。
- 圖片檔案與回收：`media`。

## 決策紀錄

沿用的機制與理由在同目錄的 `CARRYOVER.md`。相關 ADR：`docs/adr/2026-10-04-prospect-contact-points-and-matching.md`、`docs/adr/2026-09-25-optimistic-concurrency-etag.md`。
