# coupon 模組行為規格

本文收進 coupon 對外契約（`api/hawkr/coupon/v1alpha1`、`api/hawkr/admin/coupon/v1alpha1`）的語意，原本寫在 proto 檔頭（ADR `docs/adr/2026-12-09-api-semantics-in-module-specs.md`）。模組其他行為見 `backend/internal/modules/coupon/CARRYOVER.md`。

## 1. 模型與身分

- 活動（Campaign）是折抵規則、總量與資格；券（Voucher）是買家持有的一張。領券、指定發放都只是建立一張券；每位買家在同一個活動至多持有一張。
- 到期從活動的 `end_time` 推導（`Voucher.expired`），不是狀態。
- 可領活動在 `CouponPublicService.ListClaimableCampaigns`，未登入也能讀；買家與店家共用 `CouponAppService`，身分由方法決定：`ListMyVouchers`、`ClaimCoupon` 以呼叫者的買家身分（賣家帳號用它的買家身分）；`CreateCampaign`、`ListCampaigns`、`GetCampaign`、`EndCampaign` 以呼叫者此刻的店，店家不由請求指定。
- 後台可以看到平台與店家的所有活動，但只能建立與發布平台的活動；店家的活動由店家自己管理，後台對它們的動作只有作廢單張券；提前結束與指定發放只能用在平台的活動。後台寫入都留後台動作紀錄（與領域變更同一個 transaction），唯讀方法不留。
- 買家停用（刪帳，`BuyerDeleted`）只作廢該買家 AVAILABLE 的券：不能再用、不發到期提醒；列保留。`BuyerErasable` 後由 `coupon.purge_buyer` 刪指定名單（`coupon.purge_sweep` 每 15 分鐘補排）；買家帳號被保留時全部保留，店家被保留時保留該店活動的名單。
- 受限的買家（`backend/docs/modules/buyer.md` §6a）重領已持有的券回原券，領新券回 `BUYER_RESTRICTED`。
- 領券與指定發放在自己的 transaction 裡先鎖買家（`buyer.LockExisting`）、再鎖活動，和刪帳互斥：已關閉的買家領不到券。
- 賣家看指定名單時不列已停用的買家；營運後台不隱藏。

## 2. ID

活動與券是 UUID，買家與店家是過渡期的十進位整數字串；client 不解析、不轉數字（ADR `docs/adr/2026-09-25-row-identity-by-data-kind.md` D5）。

## 3. 金額與幣別

- 金額欄位都是 `google.type.Money`，幣別是活動的幣別：活動的折抵金額、門檻、折抵上限與由它建立的每張券，都用這一種幣別，不換算。
- 賣家活動的幣別等於店家幣別；平台活動的幣別取自請求。
- 訂單幣別與活動幣別不同時，券不適用（`COUPON_NOT_APPLICABLE_TO_STORE`）。

## 4. 資格

- `ALL` 是所有買家；`DESIGNATED` 是指定名單內的買家。
- `MEMBER` 只限店家活動：買家在該店至少有一張已完成且未全額退款的訂單（「未收到」已同意視為全額退款）。消費紀錄不存複本：領券用呼叫當下讀的（交易重跑沿用）；結帳鎖券由 ordering 在同一個交易再查一次，以那次為準。定義在 `backend/docs/modules/ordering/contract.md`。
- `ClaimCoupon` 的回應不透露看不到的活動：草稿活動、`DESIGNATED` 而呼叫者不在名單也沒有持有券，和活動不存在相同（not_found 與 `COUPON_CAMPAIGN_NOT_FOUND`），早於店家、買家限制與其他資格的檢查。`MEMBER` 不符仍回 `COUPON_NOT_ELIGIBLE`；公開但已結束、不在時間窗或已額滿照各自的狀態原因；已持有券的人重領回原券。

## 5. 列出可領活動（`CouponPublicService.ListClaimableCampaigns`）

- 列出現在領得到的活動，新到舊：進行中、在時間窗內、還有名額、發行店家未停權也不在關閉中、呼叫者符合資格、而且還沒有這個活動的券；判定與 `ClaimCoupon` 是同一份。
- 未登入、管理員與停權帳號視為訪客：只列對象是 `ALL` 的活動。已登入的帳號（含賣家）以它的買家身分判定。
- `store_id` 有值時只列該店與全平台的活動。`page_size` 預設 20、上限 100，負數回 `INVALID_ARGUMENT`。
- `page_token` 只能用在同一個 `store_id` 與同一個呼叫者身分（訪客與登入者不互通）。
- 帶憑證的回應是 `private, no-store`，不帶憑證的是 `public, no-cache`。

## 6. 列出持有的券（`ListMyVouchers`）

- 只列呼叫者（買家）持有的券，新到舊。`statuses` 為空是全部狀態；到期的券仍是 `AVAILABLE`，以 `expired` 呈現。`page_size` 預設 20、上限 100，負數回 `INVALID_ARGUMENT`。
- 帶 `checkout` 是結帳情境：`statuses` 必須為空或只含 `AVAILABLE`。`checkout.stores` 是各店的訂單金額（商品小計），1 到 100 筆（與結帳的店數上限相同），`store_id` 不重複，幣別一致，每筆大於 0 且各店合計不超過金額上限；違反回 `INVALID_ARGUMENT`，欄位是 `checkout.stores` 或 `checkout.stores[i].store_id`／`.order_amount`。
- 結帳情境只回現在用得上的券，判定與結帳預覽、鎖券是同一份：狀態、時間窗、店家停權、資格、店家範圍、幣別、門檻、折抵大於 0。店家券只看清單裡該店的金額（清單沒有該店就不回）；平台券以各店合計判定。
- 每張附 `estimated_discount`：店家券是該店的折抵，平台券是整次結帳的折抵總額（各店分攤前）。
- `page_token` 只能用在同一組 `statuses` 與 `checkout`；`checkout` 以整份清單綁定，與順序無關。
