# shipping 模組

## 職責

賣家的運送設定（設定檔、區域、寄送選項、費率）與運費報價。行為規格的唯一來源是 `backend/docs/modules/shipping.md`。

## 擁有的資料

schema `shipping`（`db/schema.sql`）：`shipping_profiles`、`shipping_zones`、`shipping_zone_members`、`store_shipping_options`、`shipping_rates`。`store_id` 沒有跨 schema 外鍵。讀取模型：無。

## 發布的讀取介面

無。

## 模組內部結構

- 根套件只保留 `Module`、`New`、`Migrations`、轉呼叫方法、對外型別別名與事件。
- `internal/shipprofile` 是設定檔、選項與報價的 use case；`internal/zone` 是區域驗證、目的地解析與平台範本；`internal/model` 放對外型別與單一費率計價；`internal/devseed` 寫開發種子；`internal/text` 是句子目錄；`internal/store` 是 sqlc 的查詢套件。
- 依賴圖的唯一來源是 `internal/arch/modules.go` 的 `InternalDependencies`。只依賴 `seller`（`Store`、`Authorize`、`StoreOpened`）。

## 不變量

- 寫入者先取依店家的交易層級 advisory lock（`LockStoreShipping`）：每店上限、唯一預設、至少一個選項、區域不得沒有費率、費率引用本店選項。守門：`TestConcurrentProfileCreatesCannotExceedTheStoreLimit`、`TestConcurrentDefaultCreatesLeaveExactlyOneDefault`、`TestDeletingAnOptionWhileAProfileStopsUsingTheOtherCannotEmptyAZone`。
- 顯示與計價順序依 `position` 欄，不依 ID 或建立時間（規則見模組規格）。守門：`TestShippingOptionsAndProfilesKeepTheirPositionWhenCreatedInTheSameMillisecondWithDescendingIDs`。
- 報價是一句 SQL，只看到一個已提交的版本。守門：`TestAQuoteIsReadWithOneStatement`、`TestAQuoteDuringAnUncommittedSaveReadsTheCommittedVersionWithoutWaiting`。
- 引用已不存在的設定檔時用店家預設檔。守門：`TestGroupLinesFallsBackToTheDefaultForAProfileThatNoLongerExists`。
- 開店與預設寄送選項在同一個交易。守門：`TestOpeningAStoreCreatesOneDefaultShippingOptionInTheSameTransaction`（internal/app）。
- 刪除設定檔以 `PublishRequired` 要求 catalog 放開引用。守門：`TestShippingProfileDeleteFailsAndKeepsTheRowsWhenNoCatalogSubscriberIsWired`。
- 鎖順序：advisory lock、本模組的列、catalog 的列（經 `ShippingProfileDeleted`）。

## 不負責

- 店家身分、狀態與權限：`seller`。
- 商品引用哪個設定檔：`catalog`。
- 買家選哪個寄送方式、訂單快照：`cart`、`ordering`。
- Connect 方法與能力宣告：`internal/httpapi/seller`。

## 決策紀錄

沿用的機制與理由在同目錄的 `CARRYOVER.md`。相關 ADR：`docs/adr/2026-12-26-shipping-settings-own-module.md`、`docs/adr/2026-12-20-shipping-profiles-seller-zones-money-consolidated.md`。
