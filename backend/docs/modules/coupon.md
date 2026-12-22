# coupon 模組行為規格

本文收進 coupon 對外契約（`api/hawkr/coupon/v1alpha1`、`api/hawkr/admin/coupon/v1alpha1`）的語意，原本寫在 proto 檔頭（ADR `docs/adr/2026-12-09-api-semantics-in-module-specs.md`）。模組其他行為見 `backend/internal/modules/coupon/CARRYOVER.md`。

## 1. 模型與身分

- 活動（Campaign）是折抵規則、總量與資格；券（Voucher）是買家持有的一張。領券、指定發放、系統補償都只是建立一張券；每位買家在同一個活動至多持有一張。
- 到期從活動的 `end_time` 推導（`Voucher.expired`），不是狀態。
- 買家與店家共用 `CouponAppService`，身分由方法決定：`ListMyVouchers`、`ListClaimableCampaigns`、`ClaimCoupon` 以呼叫者的買家身分；`CreateCampaign`、`ListCampaigns`、`GetCampaign`、`EndCampaign` 以呼叫者此刻的店，店家不由請求指定。
- 後台可以看到平台與店家的所有活動（不含系統替買家建立的補償活動），但只能建立與發布平台的活動；店家的活動由店家自己管理，後台對它們的動作只有作廢單張券；提前結束與指定發放只能用在平台的活動。後台寫入都留後台動作紀錄（與領域變更同一個 transaction），唯讀方法不留。

## 2. ID

活動與券是 UUID，買家與店家是過渡期的十進位整數字串；client 不解析、不轉數字（ADR `docs/adr/2026-09-25-row-identity-by-data-kind.md` D5）。

## 3. 金額與幣別

- 金額欄位都是 `google.type.Money`，幣別是活動的幣別：活動的折抵金額、門檻、折抵上限與由它建立的每張券，都用這一種幣別，不換算。
- 賣家活動的幣別等於店家幣別；平台活動的幣別取自請求；補償券取店家幣別。
- 訂單幣別與活動幣別不同時，券不適用（`COUPON_NOT_APPLICABLE_TO_STORE`）。

## 4. 資格

- `ALL` 是所有買家；`DESIGNATED` 與補償券是指定名單內的買家。
- `MEMBER` 只限店家活動：買家在該店至少有一張已完成且未全額退款的訂單（「未收到」已同意視為全額退款）。領券與鎖券都當下向 ordering 查，不存複本，定義在 `backend/docs/modules/ordering/contract.md`。

## 5. 列出持有的券（`ListMyVouchers`）

- 只列呼叫者（買家）持有的券，新到舊。`statuses` 為空是全部狀態；到期的券仍是 `AVAILABLE`，以 `expired` 呈現。`page_size` 預設 20、上限 100，負數回 `INVALID_ARGUMENT`。
- 帶 `checkout` 是結帳情境：`statuses` 必須為空或只含 `AVAILABLE`。`checkout.stores` 是各店的訂單金額（商品小計），1 到 100 筆（與結帳的店數上限相同），`store_id` 不重複，幣別一致，每筆大於 0 且各店合計不超過金額上限；違反回 `INVALID_ARGUMENT`，欄位是 `checkout.stores` 或 `checkout.stores[i].store_id`／`.order_amount`。
- 結帳情境只回現在用得上的券，判定與結帳預覽、鎖券是同一份：狀態、時間窗、店家停權、資格、店家範圍、幣別、門檻、折抵大於 0。店家券只看清單裡該店的金額（清單沒有該店就不回）；平台券以各店合計判定。
- 每張附 `estimated_discount`：店家券是該店的折抵，平台券是整次結帳的折抵總額（各店分攤前）。
- `page_token` 只能用在同一組 `statuses` 與 `checkout`；`checkout` 以整份清單綁定，與順序無關。
