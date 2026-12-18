# Spike：Stripe 跨幣別結算的事實（B8 2b5a3b）

2026-12-17 在 Stripe sandbox（hawkr-dev）以 REST API 直接實測，不經產品程式。每一條標明「量到」（貼原始回應的欄位）或「文件」（附網址，未實測）。金額都是 Stripe API 的整數欄位原值。

## 環境

```
GET /v1/account
{"id":"acct_1UXPj9RPCx5baPmE","country":"US","default_currency":"usd","type":"standard"}
```

兩個收款帳戶（connected account）都是 US、`default_currency=usd`、`capabilities.transfers=active`：A `acct_1Ube4FRCeiuh2SHH`、B `acct_1UbdzlI76fNujGUW`。付款方式一律 `pm_card_visa`（美國卡），`transfer_group=spike-2b5a3b-1797516184`。

## F1 TWD 收款金額是兩位小數表示法（量到）

`POST /v1/payment_intents`，`currency=twd`、`confirm=true`：

| 送出的 `amount` | 結果 |
|---|---|
| `10000` | `succeeded`，入帳 `302` usd |
| `10050` | `succeeded`，入帳 `303` usd |
| `33300` | `succeeded`，入帳 `1005` usd |
| `100` | `amount_too_small`：`Amount must convert to at least 50 cents. $1.00 TWD converts to approximately $0.03 USD.` |
| `1000` | `amount_too_small`：`Amount must convert to at least 50 cents. $10.00 TWD converts to approximately $0.30 USD.` |

- `amount=10000` 是 NT$100：100 × 0.0301918 = 3.019 → `302`。若 TWD 是零小數位，`10000` 會是 NT$10,000（約 US$302），與入帳 US$3.02 不符。
- `amount=10050`（NT$100.50）被接受：Stripe 不要求 TWD 收款金額是 100 的倍數。平台幣別表的 TWD 小數位是 0，所以 adapter 送出的值一定是 100 的倍數。
- 最低收款額以入帳幣別計：換算後不到 US$0.50 就拒絕，依當日匯率約 NT$17 以下的付款建不起來（NT$10 被拒是量到的，NT$17 是由匯率推算）。
- 文件（docs.stripe.com/currencies）：「Stripe treats TWD as a zero-decimal currency for payouts, even though you can charge two-decimal amounts.」

## F2 入帳幣別、金額、匯率與手續費（量到）

PaymentIntent 確認成功的回應裡，`latest_charge.balance_transaction` 是 `null`；約 5 秒後 `GET /v1/charges/{id}?expand[]=balance_transaction` 才有值：

```
{"id":"ch_3UnfGuRPCx5baPmE1ooUji6k","amount":10000,"currency":"twd","bt":{"id":"txn_3UnfGuRPCx5baPmE1Jt45m4d","amount":302,"currency":"usd","fee":42,"net":260,"exchange_rate":0.0301918,"status":"pending","available_on":1798070400,"fee_details":[{"amount":39,"currency":"usd","description":"Stripe processing fees","type":"stripe_fee"},{"amount":3,"currency":"usd","description":"Stripe currency conversion fee","type":"stripe_fee"}]}}
{"id":"ch_3UnfGvRPCx5baPmE0EQXEEn6","amount":10050,"currency":"twd","bt":{"id":"txn_3UnfGvRPCx5baPmE0rGiblhF","amount":303,"currency":"usd","fee":42,"net":261,"exchange_rate":0.0301918,"status":"pending","fee_details":[{"amount":39,"description":"Stripe processing fees"},{"amount":3,"description":"Stripe currency conversion fee"}]}}
{"id":"ch_3UnfGyRPCx5baPmE0dxHlKSY","amount":33300,"currency":"twd","bt":{"id":"txn_3UnfGyRPCx5baPmE0lWypnmu","amount":1005,"currency":"usd","fee":69,"net":936,"exchange_rate":0.0301918,"status":"pending","fee_details":[{"amount":59,"description":"Stripe processing fees"},{"amount":10,"description":"Stripe currency conversion fee"}]}}
```

- 入帳幣別是 `usd`；`amount` 是換匯後的毛額，`exchange_rate` 是每 1 TWD 換多少 USD。
- 手續費兩筆都以 usd 計：處理費（2.9% ＋ 30 分：1005 → 59）與換匯費（毛額的 1%：1005 → 10）。
- 入帳金額在付款成功當下讀不到，要之後再讀。文件（docs.stripe.com/payments/payment-intents/asynchronous-capture，2026-12-18 讀取，未實測）：`balance_transaction` 填入時發 `charge.updated`，Stripe 承諾在付款確認成功後 1 小時內送出。

## F3 以 `source_transaction` 轉帳的幣別與上限（量到）

對 `ch_3UnfGyRPCx5baPmE0dxHlKSY`（33300 twd，毛額 1005、淨額 936 usd）依序送出：

| 請求 | 結果 |
|---|---|
| `amount=10000` `currency=twd` → A | 拒絕：`The currency of source_transaction's balance transaction (usd) must be the same as the transfer currency (twd)` |
| `amount=1006` `currency=usd` → A | 拒絕：`Transfers using this transaction as a source must not exceed the source amount of $10.05.` |
| `amount=600` `currency=usd` → A | 成功 `tr_3UnfGyRPCx5baPmE0xjZQKD9` |
| `amount=406` `currency=usd` → B | 拒絕：`…must not exceed the source amount of $10.05. (There is already a transfer using this source, amounting to $6.00.)` |
| `amount=405` `currency=usd` → B | 成功 `tr_3UnfGyRPCx5baPmE0HIu2k3e` |
| `amount=100` `currency=usd` → A，不帶 `source_transaction` | 拒絕 `balance_insufficient` |

- 轉帳幣別必須是入帳幣別（2026-11-23 的實測重測後仍成立）。
- 同一筆收款的轉帳總額上限是入帳**毛額**（1005），不是扣掉手續費的淨額（936）。把毛額全數轉出時，手續費 69 由平台餘額負擔：轉出後平台 `pending` 是 452 = 260 ＋ 261 ＋ 936 − 600 − 405。
- 收款還在 `pending` 時就能建立帶 `source_transaction` 的轉帳；不帶的要有可用餘額（補款走這條路）。
- 部分退款後上限跟著降。對另一筆 33300 twd 的收款 `ch_3UnfI7RPCx5baPmE1BIHtVBU`：先轉 300，退款 11100 twd（入帳 −335）後，再轉 371 被拒（`…must not exceed the source amount of $6.70. (Source available amount change could be linked to partial/complete refunds of the charge. And there are already 1 transfers using this source, amounting to $3.00.)`），轉 370 成功。上限＝毛額 − 已退款的入帳金額 − 已轉帳金額。
- 全額退款後再轉帳被拒：`…must not exceed the source amount of $0.00.`

## F4 TWD 退款後的入帳金額（量到）

對 `ch_3UnfGyRPCx5baPmE0dxHlKSY`（33300 twd，毛額 1005 usd）：

```
POST /v1/refunds amount=11100
{"id":"re_3UnfGyRPCx5baPmE0gNNLXgU","amount":11100,"currency":"twd","status":"succeeded","bt":{"amount":-335,"currency":"usd","fee":0,"net":-335,"exchange_rate":0.0301918,"type":"refund","fee_details":[]}}
POST /v1/refunds amount=3333
{"id":"re_3UnfGyRPCx5baPmE08N94IWg","amount":3333,"currency":"twd","status":"succeeded","bt":{"amount":-101,"currency":"usd","fee":0,"net":-101,"exchange_rate":0.0301918,"type":"refund","fee_details":[]}}
POST /v1/refunds amount=20000
{"error":{"message":"Refund amount ($200.00) is greater than unrefunded amount on charge ($188.67)"}}
POST /v1/refunds（不帶 amount）
{"id":"re_3UnfGyRPCx5baPmE0EFymwVw","amount":18867,"currency":"twd","status":"succeeded","bt":{"amount":-570,"currency":"usd","fee":0,"net":-570,"exchange_rate":0.0301918,"type":"refund","fee_details":[]}}
```

對 `ch_3UnfGuRPCx5baPmE1ooUji6k`（10000 twd，毛額 302）全額退款：入帳 `-302`。

- 退款以收款幣別（twd）指定，上限以 twd 計；平台餘額以 usd 扣。
- 每筆退款各自換匯並四捨五入：三筆部分退款合計扣 335 ＋ 101 ＋ 570 = **1006**，比收款毛額 1005 多 1 分。一次全額退款則剛好等於毛額（302）。
- 手續費不退：退款的 `fee` 是 0，收款時的處理費與換匯費都留在 Stripe。全額退款一筆 NT$333 的付款，平台淨損 69 分（多筆部分退款時再加捨入差）。文件（docs.stripe.com/refunds）：「Stripe's processing fees from the original transaction aren't returned.」
- 這一節所有退款的 `exchange_rate` 都等於收款時的 0.0301918，但收款與退款相隔不到 5 分鐘，匯率沒有變；匯率變動後的退款見 F6。

## F5 轉帳撤回與退款的關係（量到）

- 退款不會撤回轉帳。上面三筆退款把收款全額退完後：

  ```
  {"id":"tr_3UnfGyRPCx5baPmE0xjZQKD9","amount":600,"amount_reversed":0,"reversed":false}
  {"id":"tr_3UnfGyRPCx5baPmE0HIu2k3e","amount":405,"amount_reversed":0,"reversed":false}
  ```

  此時平台餘額 `pending` 是 −856 usd（452 − 335 − 101 − 570 − 302）：退款全由平台先墊。
- 撤回是獨立的呼叫，以入帳幣別計，上限是該筆轉帳尚未撤回的金額；收款已全額退款後仍可撤回：

  ```
  POST /v1/transfers/tr_3UnfGyRPCx5baPmE0xjZQKD9/reversals amount=200
  {"id":"trr_1UnfHsRPCx5baPmENELpVjir","amount":200,"currency":"usd","bt":{"amount":200,"currency":"usd","type":"transfer_refund","exchange_rate":null}}
  POST …/reversals amount=500
  {"error":{"message":"This transfer only has ($4.00) remaining to reverse. We cannot reverse ($5.00)."}}
  POST …/reversals（不帶 amount）
  {"id":"trr_1UnfHuRPCx5baPmEDKfyRWm9","amount":400,"currency":"usd"}
  ```

- 撤回沒有匯率（`exchange_rate: null`）：轉帳與撤回都在入帳幣別內，不換匯。

## F6 匯率變動後的退款用退款當下的匯率（量到）

2026-12-17 16:11 UTC（F1–F5 之後約 2 小時）新建一筆 10000 twd 的收款，匯率已經不同：

```
{"id":"ch_3UnhGsRPCx5baPmE0fpTBBDD","amount":10000,"currency":"twd","bt":{"amount":302,"currency":"usd","fee":42,"exchange_rate":0.0301815}}
```

接著對 F3 留下的 `ch_3UnfI7RPCx5baPmE1BIHtVBU`（收款匯率 0.0301918，當時 `amount_refunded=11100`）退兩筆：

```
POST /v1/refunds amount=11100
{"id":"re_3UnfI7RPCx5baPmE1H3ZKgi9","amount":11100,"currency":"twd","status":"succeeded","bt":{"id":"txn_3UnfI7RPCx5baPmE1MGnZOFl","amount":-335,"currency":"usd","fee":0,"net":-335,"exchange_rate":0.0301815,"type":"refund"}}
POST /v1/refunds amount=11081
{"id":"re_3UnfI7RPCx5baPmE1Mi9kHdi","amount":11081,"currency":"twd","status":"succeeded","bt":{"id":"txn_3UnfI7RPCx5baPmE1M6iqjwW","amount":-334,"currency":"usd","fee":0,"net":-334,"exchange_rate":0.0301815,"type":"refund"}}
```

- 退款的 `exchange_rate` 是退款當下的匯率（0.0301815），不是收款時的（0.0301918）。
- 扣款金額也照當下匯率：11081 是刻意挑的金額，收款匯率會得 335（11081 × 0.0301918 = 334.56），當下匯率得 334（11081 × 0.0301815 = 334.44）；量到 −334。第一筆 11100 在兩個匯率下都是 335，分不出來。
- 匯差方向：退款時 TWD 比收款時貴（匯率上升），平台被扣的 usd 比當初入帳的多；TWD 變便宜則少扣。這次匯率下降 0.034%，平台少扣。
- 文件（docs.stripe.com/payments/currencies/localize-prices「Conversions on disputes and refunds」）與量到的一致：退款以當下匯率換算，從餘額扣的金額可能比原付款多或少，顧客一律拿回原幣別的原金額。爭議款（dispute）同一規則，沒有實測。
- 量到的範圍：兩筆退款、匯率變動 0.034%、相隔 2 小時。沒有量：隔日或更大的匯率變動（機制相同，幅度不同）。

## F7 `charge.updated` 在收款後 3 秒送達，帶 `balance_transaction` 的 ID（量到）

2026-12-17 16:45 UTC（2b5a3d1 開工補測）新建三筆 33300 twd 的收款，付款方式依序是 `pm_card_pendingRefund`、`pm_card_refundFail`、`pm_card_visa`，`transfer_group=spike-2b5a3d1`。確認付款的回應裡 `latest_charge.balance_transaction` 是 `null`；6 秒後重讀三筆都有值（毛額 1005 usd、手續費 69、匯率 0.0301815）。

```
GET /v1/events?type=charge.updated
{"id":"evt_3UnhnzRPCx5baPmE0OQRJ3ge","created":1797525926,"ch":"ch_3UnhnzRPCx5baPmE0eID9EGE","ch_created":1797525923,"bt":"txn_3UnhnzRPCx5baPmE07Vck8SD","prev":{"balance_transaction":null,"receipt_url":"…"}}
{"id":"evt_3Unho0RPCx5baPmE0ufxB0Zu","created":1797525927,"ch":"ch_3Unho0RPCx5baPmE0c527IMX","ch_created":1797525924,"bt":"txn_3Unho0RPCx5baPmE0Pd22elC","prev":{"balance_transaction":null,"receipt_url":"…"}}
{"id":"evt_3Unho1RPCx5baPmE1wMZwNaN","created":1797525928,"ch":"ch_3Unho1RPCx5baPmE1sCFz8on","ch_created":1797525925,"bt":"txn_3Unho1RPCx5baPmE1fC0ki98","prev":{"balance_transaction":null,"receipt_url":"…"}}
```

- 三筆都在收款建立後 3 秒發出 `charge.updated`，`previous_attributes.balance_transaction` 是 `null`。F2、F6 當時的四筆收款在事件列表裡也各有一筆，同樣是 3 秒。
- 事件裡的 `balance_transaction` 只有 ID，沒有金額；入帳金額要再讀一次收款並展開 `balance_transaction`。
- 量到的範圍：sandbox、卡片付款、7 筆。正式環境的延遲沒有量；文件承諾的上限是 1 小時（F2）。事件是從事件列表讀的，沒有經 webhook 端點收。

## F8 `pending` 的退款在建立的回應裡就有入帳金額，轉成 `succeeded` 後不變（量到）

對 `pm_card_pendingRefund` 的收款 `ch_3UnhnzRPCx5baPmE0eID9EGE` 退 11081 twd：

```
POST /v1/refunds amount=11081   （16:45:45 UTC）
{"id":"re_3UnhnzRPCx5baPmE0tbVqWl7","amount":11081,"currency":"twd","status":"pending","bt":{"id":"txn_3UnhnzRPCx5baPmE0pKDfJg3","amount":-334,"currency":"usd","net":-334,"exchange_rate":0.0301815,"type":"refund","status":"pending"}}
GET /v1/refunds/re_3UnhnzRPCx5baPmE0tbVqWl7   （16:47:54 UTC）
{"id":"re_3UnhnzRPCx5baPmE0tbVqWl7","amount":11081,"currency":"twd","status":"succeeded","bt":{"id":"txn_3UnhnzRPCx5baPmE0pKDfJg3","amount":-334,"currency":"usd","net":-334,"exchange_rate":0.0301815,"type":"refund","status":"pending"}}
POST /v1/transfers amount=672 source_transaction=ch_3UnhnzRPCx5baPmE0eID9EGE
"Transfers using this transaction as a source must not exceed the source amount of $6.71. …"
```

- 退款還在 `pending` 時，回應裡已經有 balance transaction（−334 usd、匯率 0.0301815）；約 2 分鐘後轉成 `succeeded`（事件 `refund.updated`，16:47:47 UTC），balance transaction 的 ID、金額、匯率都沒變。
- 來源額度在退款建立時就扣掉：1005 − 334 = 671。
- 量到的範圍：一筆、測試卡模擬的 `pending`。真實卡片網路的 `pending` 退款沒有量。

## F9 退款失敗後來源額度恢復，失敗的入帳金額等於當初扣的金額（量到）

對 `pm_card_refundFail` 的收款 `ch_3Unho0RPCx5baPmE0c527IMX` 退 11100 twd，退款先是 `succeeded`，約 2 分鐘後轉 `failed`：

```
POST /v1/refunds amount=11100   （16:45:47 UTC）
{"id":"re_3Unho0RPCx5baPmE0jYjW1Md","amount":11100,"currency":"twd","status":"succeeded","bt":{"id":"txn_3Unho0RPCx5baPmE05y0sf0b","amount":-335,"currency":"usd","exchange_rate":0.0301815,"type":"refund"},"fbt":null}
POST /v1/transfers amount=1005 source_transaction=ch_3Unho0RPCx5baPmE0c527IMX   （退款失敗前）
"Transfers using this transaction as a source must not exceed the source amount of $6.70. …"
GET /v1/refunds/re_3Unho0RPCx5baPmE0jYjW1Md   （16:47:54 UTC；事件 refund.failed 在 16:47:53）
{"id":"re_3Unho0RPCx5baPmE0jYjW1Md","status":"failed","failure_reason":"expired_or_canceled_card","bt":{"id":"txn_3Unho0RPCx5baPmE05y0sf0b","amount":-335,"currency":"usd","exchange_rate":0.0301815,"type":"refund"},"fbt":{"id":"txn_1UnhqPRPCx5baPmEqK0q0vzB","amount":335,"currency":"usd","net":335,"exchange_rate":null,"type":"refund_failure"}}
GET /v1/charges/ch_3Unho0RPCx5baPmE0c527IMX
{"amount":33300,"amount_refunded":0,"refunded":false}
POST /v1/transfers amount=1005 source_transaction=ch_3Unho0RPCx5baPmE0c527IMX   （退款失敗後）
{"id":"tr_3Unho0RPCx5baPmE09zBgYKb","amount":1005}
```

補差額的情境（退款已算進轉帳而少轉，之後退款失敗）另開一筆收款 `ch_3UnhqrRPCx5baPmE03YUkyqH`，退款 `re_3UnhqrRPCx5baPmE0fVrNDHs`（11100 twd，扣 335）：

```
POST /v1/transfers amount=670   （退款失敗前）  → {"id":"tr_3UnhqrRPCx5baPmE0XkZ7DXa","amount":670}
POST /v1/transfers amount=1     （退款失敗前）  → "… must not exceed the source amount of $6.70. (… there are already 1 transfers using this source, amounting to $6.70.)"
退款轉 failed（16:50:35 UTC 讀到），fbt {"id":"txn_1Unht0RPCx5baPmEh3JJCEjr","amount":335,"type":"refund_failure","exchange_rate":null}
POST /v1/transfers amount=336   （退款失敗後）  → "… must not exceed the source amount of $10.05. (There is already a transfer using this source, amounting to $6.70.)"
POST /v1/transfers amount=335   （退款失敗後）  → {"id":"tr_3UnhqrRPCx5baPmE0VlVodx7","amount":335}
```

- 退款失敗後來源額度回到入帳毛額（1005）；已轉 670 之後，帶來源的補轉上限正好是 335，補差額照原數補回可以成立。
- 失敗時多一筆 `failure_balance_transaction`（型別 `refund_failure`），金額 ＋335 等於當初扣的 335，沒有匯率欄：兩次量到的都是原數退回，不是以失敗當下的匯率重算。兩次的失敗都與退款同一個匯率（相隔 2 分鐘），匯率變動後才失敗的退款退回多少沒有量。
- 收款的 `amount_refunded` 在失敗後回到 0。
- 量到的範圍：兩筆、測試卡模擬的失敗（先 `succeeded` 後 `failed`）。

## F10 轉帳被撤回後，來源額度回來（量到）

對 `ch_3Unho1RPCx5baPmE1sCFz8on`（33300 twd，毛額 1005）在 2026-12-17 16:53 UTC 依序送出：

| 請求 | 結果 |
|---|---|
| 轉 335 → A | 成功 `tr_3Unho1RPCx5baPmE1PUVKMTG` |
| 退款 11100 twd | `re_3Unho1RPCx5baPmE11Zd1LoN`，入帳 −335 |
| 轉 336 → B | 拒絕：`…must not exceed the source amount of $6.70. (… there are already 1 transfers using this source, amounting to $3.35.)` |
| 撤回 `tr_3Unho1RPCx5baPmE1PUVKMTG` 335 | 成功 `trr_1UnhwDRPCx5baPmE8dx8Jg2z` |
| 轉 671 → B | 拒絕：`…must not exceed the source amount of $6.70.` |
| 轉 670 → B | 成功 `tr_3Unho1RPCx5baPmE1Z2C9ouO` |

- 來源額度＝入帳毛額 − 非失敗退款的入帳金額 −（已轉帳 − 已撤回）。一張訂單轉帳後退款並撤回，不佔用同一筆付款其他訂單的額度。
- 量到的範圍：一筆、全額撤回。

## F11 同一筆收款連續四筆帶來源的轉帳都成立，上限仍是來源額度（量到）

2026-12-18 對 `ch_3UntHNRPCx5baPmE0G1kyEoL`（33300 twd，毛額 1006，匯率 0.0302031，手續費 69，款項還在 `pending`）連續轉給 B：300、300、300、106 都成功；第 5 筆 105 與 1 都被拒：`Transfers using this transaction as a source must not exceed the source amount of $10.06. (There are already 4 transfers using this source, amounting to $10.06.)`

- 筆數沒有量到上限（4 筆成立）；合計上限是入帳毛額。
- 這次的匯率 0.0302031 高於 F2、F6 的 0.0301815 與 0.0301918：sandbox 匯率會變動。

## F12 跨多筆轉帳依序撤回都成立，每次撤回後來源額度回來（量到）

接 F11 的四筆轉帳（`T1`–`T4`）：

| 請求 | 結果 |
|---|---|
| 撤回 `T1` 300（全額） | 成功 `trr_1UntHuRPCx5baPmEtNvakN6n` |
| 轉 301 | 拒絕：`…(There are already 4 transfers using this source, amounting to $7.06.)` |
| 撤回 `T2` 200（部分） | 成功 `trr_1UntHvRPCx5baPmEXiwnwz4M` |
| 撤回 `T4` 106（最後一筆，全額） | 成功 `trr_1UntHwRPCx5baPmEVWQzbpI8` |
| 轉 607 | 拒絕：`…amounting to $4.00.` |
| 轉 606 | 成功 `tr_3UntHNRPCx5baPmE0ELKGCgM` |
| 撤回 `T2` 101（剩餘 100） | 拒絕：`This transfer only has ($1.00) remaining to reverse. We cannot reverse ($1.01).` |

- 撤回的順序不受限（先撤最早的、再撤中間的、再撤最後的都成立）；每筆的上限是它自己的剩餘。
- 來源額度照 F10 的算式逐次回來；拒絕訊息裡的「已用金額」是扣掉撤回後的淨額。

## F13 收款的款項變成可用之後，帶來源的轉帳還要平台餘額夠（量到）

對 `ch_3UntI7RPCx5baPmE1IGjovYo`（33300 twd，毛額 1006，淨額 937；用 `pm_card_bypassPending` 收款，balance transaction 一建立就是 `available`）帶 `source_transaction` 轉給 A：

| 平台餘額（available／pending） | 請求 | 結果 |
|---|---|---|
| 937／−306 | 轉 1000 | 拒絕：`You have insufficient available funds in your Stripe account.` |
| 937／−306 | 轉 937 | 拒絕（同上） |
| 937／−306 | 轉 100、轉 1 | 成功 |
| 836／−306 | 轉 531 | 拒絕（同上） |
| 836／−306 | 轉 530 | 成功，之後平台餘額 306／−306 |

- F3、F9–F11 的轉帳都是在收款還在 `pending` 時送的，只受來源額度限制、不看平台餘額。收款的款項可用之後，同樣帶來源的轉帳多了一個上限：量到的門檻等於平台的 available 加上 pending（836 − 306 = 530）。
- 這筆收款的來源額度是 1006，但淨額只有 937：手續費由平台吸收（S3）時，平台沒有別的收入就湊不滿毛額。pending 的 −306 是先前幾次實測裡平台吸收的手續費與匯差。
- 量到的範圍：一筆收款、測試卡讓款項立即可用；正式環境款項幾天後才可用（文件），沒有等一筆一般收款自然變成可用再量。門檻是「available ＋ pending」只由這一組數字推得（530 成功、531 被拒）。

## F14 賣家帳戶可用餘額是 0 時，撤回成功、賣家帳戶變成負餘額（量到）

接 F13：A 的餘額是 available 631、pending 2680。先以 A 的身分出金 631（`po_1UntImRCeiuh2SHHTlIPoph9`，`pending`），A 的 available 變 0；再撤回 `tr_3UntI7RPCx5baPmE1Z0dJt3A` 的 530：成功 `trr_1UntIqRPCx5baPmEqoEUANZS`，A 的餘額變成 available −530、pending 2680，平台餘額回到 836／−306。

- 撤回不因賣家帳戶可用餘額不足被拒，賣家帳戶的 available 變負。
- A 的設定：`controller.losses.payments=application`（損失由平台負責）、`requirement_collection=application`、沒有 Stripe 後台、`debit_negative_balances=false`、每日出金、延遲 2 天。
- 量到的範圍：A 還有 2680 的 pending，合計仍是正的；合計也是負的時候（賣家帳戶完全沒有錢）沒有量。損失由 Stripe 負責的帳戶型態沒有量。

## 對 2b5a3c 設計的含意（推論，不是量到的）

1. adapter 的 Stripe 小數位表：TWD 是 2；送出時訂單金額（元）× 100。
2. 付款列要存入帳幣別、入帳毛額、手續費與匯率，而且是付款成功之後另一次讀取才拿得到；在那之前不能排轉帳金額。
3. 多張訂單的分攤基數要選：分攤毛額（手續費由平台負擔）或分攤淨額。Stripe 的轉帳上限是毛額，兩種都做得到。
4. 部分退款的入帳金額不能由「訂單金額 × 收款匯率」自行算出後當成事實：退款用當下匯率（F6），逐筆捨入也會讓合計偏離毛額，要讀每筆退款的 balance transaction。撤回金額要另外決定（退款的入帳金額、或依比例），兩者的差額與不退的手續費要有歸屬。
5. 平台結帳要擋掉換算後不到 US$0.50 的付款，或把 `amount_too_small` 當成永久錯誤呈現。

## 未量到

- 匯率上升時的退款：2026-12-17 16:45 UTC 補測時 sandbox 匯率仍是 0.0301815，與 F6 相同，量不到；方向只有文件與 F6 反方向的推論。
- 匯率變動後才失敗的退款，`failure_balance_transaction` 是否仍等於當初扣的金額（F9 兩筆都在同一個匯率下）。
- 轉帳撤回的上限在退款匯差下的行為：退款扣的 usd 多於當初入帳時，可撤回的仍只有已轉出的金額，差額一定落在平台；沒有實測（由 F5「撤回上限是該筆轉帳尚未撤回的金額」推論）。
- 收款帳戶端收到的款項（`destination_payment`）沒有讀；兩個帳戶都是 usd，與轉帳同幣別，沒有第二次換匯。入帳幣別與收款帳戶幣別不同的情況沒有測（sandbox 沒有非 usd 的收款帳戶）。
- 真實匯率的波動幅度與 sandbox 匯率是否即時：沒有查。

## 留在 sandbox 的測試物件

平台餘額 `pending` 在最後一次讀取時是 −559 usd，之後又有一筆收款（淨額 936）、兩筆轉帳（300、370）、一筆退款（−335）與一筆撤回（＋405），最後這段的餘額沒有再讀。F6 又加一筆收款 `ch_3UnhGsRPCx5baPmE0fpTBBDD`（未退）與兩筆退款；`ch_3UnfI7RPCx5baPmE1BIHtVBU` 剩 19 twd 未退。F7–F9（2026-12-17 16:45 UTC）再加四筆 33300 twd 的收款（`transfer_group=spike-2b5a3d1`）、三筆退款（一筆成功、兩筆失敗）與三筆轉到帳戶 A 的轉帳（1005、670、335）；F10 再加一筆退款、一筆轉帳與撤回（A，335）、一筆轉帳（B，670）。F11–F14（2026-12-18）再加兩筆 33300 twd 的收款（`transfer_group=spike-2b5a3d1a-f11`、`spike-2b5a3d1a-f13`）、轉到 B 的五筆轉帳與三筆撤回、轉到 A 的三筆轉帳（100、1、530）與一筆撤回（530）、A 的一筆出金（631）；A 的 available 留在 −530。都是測試模式的物件，不需要清除。
