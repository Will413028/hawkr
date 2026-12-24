# Spike：Stripe 爭議的扣款與收回（B8 11g）

2026-12-24 在 Stripe sandbox（hawkr-dev）以 REST API 實測，不經產品程式。環境同 [stripe-cross-currency-spike.md](stripe-cross-currency-spike.md)；收款帳戶損失由平台負責、`debit_negative_balances=false`。付款 33300 twd，`pm_card_createDispute`，入帳毛額 1007 usd。

## G1 跨幣別爭議的扣款紀錄（量到）

`balance_transactions` 是入帳幣別：開立時一列 `reporting_category=dispute`、`amount=-1007`、`fee=1500`、`net=-2507`。費用另列在 `fee`，不在 `amount` 內。爭議物件的 `amount` 仍是付款幣別（33300 twd）。

## G2 爭議不減少同一筆收款還能轉出的額度（量到）

爭議開立後，同一筆收款再轉 706 成功（先前已轉 300），再轉 200 被拒：`must not exceed the source amount of $10.07`。上限仍是入帳毛額。輸掉後也一樣：收回 300 再轉 1006 被拒，訊息同樣是 `$10.07`；轉 300 成功。所以爭議不影響同一筆付款其他訂單的額度，也沒有 Stripe 端的保護：不扣住就轉得出去。

## G3 賣家帳戶合計為負時，收回仍成功（量到）

收款帳戶 available 0、pending 0（500 已出金且 `paid`），收回 500 成功 `trr_1Uq69bRPCx5baPmEpyozoOrh`，餘額變成 available −500、pending 0。

## G4 贏了的返還紀錄（量到）

`won` 時多一列 `reporting_category=dispute_reversal`、`amount=1007`、`fee=0`；爭議費 1500 沒有退。以約 0.6 秒間隔輪詢，`won` 與返還紀錄在同一次讀取出現，沒有看到先後。這不證明兩者一定同時，讀取端仍以 `won` 為準。

## G5 輸掉並收回後，可以用同一筆收款再轉（量到）

`lost` 後收回 300，再以同一筆收款為來源轉 300 成功。真正的 `lost` 改判 `won` 在 sandbox 模擬不出來，沒有量。

## 沒有量

部分金額的爭議、部分退款後的全額爭議、詢問階段、正式環境的時序。

測試物件留在 sandbox（`transfer_group=spike-11g-lose`、`spike-11g-win`、`spike-11g-neg`、`spike-11g-part`），帳戶 A 的 available 留在 −500，平台 available 有變動。
