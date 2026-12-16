# 物流成本採實支實付：暫估先行、月結依實際成本補收或退還

| 項目 | 值 |
|---|---|
| 狀態 | accepted |
| 領域 | fulfillment |
| 日期 | 2026-09-11 |
| 影響範圍 | payment-service 物流成本結算 |

- **脈絡**：Uber 的結帳報價是**鎖定給買家看的價**，而平台最終付給 Uber 的是**月帳單上的實際金額**
  （另含取消費、等待費、退回費、供應商調整、帳單調整）。
  若把報價或暫估值當成賣家的最終負擔，差額就會**無聲地落在平台身上**。

## 決定

**核心原則：Uber 物流採實支實付。賣家最終物流負擔的基礎是「物流商實際成本」，
不是買家配送費、不是結帳報價、也不是初始暫估值。**

```
賣家最終物流負擔（Seller Logistics Liability）
   ＝ Uber 物流商實際成本（provider actual cost）
   ＋ 賣家負擔的收款通道實際手續費（seller-borne PayUni collection fee，`2026-09-11-payuni-channel-fee-bearer.md`）
   − 平台補貼（platform subsidy，`2026-09-11-free-shipping-subsidy-attribution.md`）
   ± 責任歸屬調整（responsibility adjustment，`2026-09-11-responsibility-based-cost-attribution.md`）
   ± 對帳調整（reconciliation adjustment，本 ADR 步 4)
```

⚠️ **實際公式以 provider／payment 的真實資料為準**——上式是概念層的維度分解，
各項的取值來源（Uber statement 的哪個欄位、`agent_fee_query` 的哪個欄位）
屬 Scoped Review 的查證範圍。
🔴 **「這幾項必須各自獨立」是本 ADR 的定案，不得壓回單一 `shipping_fee`。**

**收斂鏈（機制已定，逐步皆可施工）**：

| 步 | 動作 | 時點 |
|---|---|---|
| 1 | 結帳取得報價，**鎖定買家配送費**（付款後不補收） | 結帳當下 |
| 2 | 送達完成 ⇒ 應收成立（`2026-09-11-uber-logistics-fee-charge-trigger.md`），金額取**暫估** | 送達當下 |
| 3 | Uber 月結帳單 ⇒ 🔴 **實際成本在此確定** | 每月 |
| 4 | 逐筆對帳：**實際 > 暫估 ⇒ 對賣家補收差額**；**實際 < 暫估 ⇒ 對賣家退還／沖減差額** | 對帳後 |
| 5 | 再扣平台補貼、再加減責任歸屬調整 ⇒ 最終負擔 | 同上 |

🔴 **為什麼步 2 不等帳單**：等帳單等於賣家要等幾週才知道自己要付多少。
先行金額 ＋ 一次差額結算，比「延後告知」對賣家友善，也讓應收與配送事件同時發生（便於對帳）。

✅ **收款通道手續費已定案由賣家負擔（`2026-09-11-payuni-channel-fee-bearer.md`）⇒ 它是上式的第二項。**
🔴 **但仍必須與物流商實際成本分帳**——兩者要對到不同的對象
（`120` 對 Uber 月帳單、`1.2` 對 PayUni 收付紀錄），
合成之後**兩邊都對不起來**，而且再也拆不回來。
⚠️ 手續費一律以 `agent_fee_query` 回來的**實際金額**記帳，**不得用預估值（含 1%）冒充**。

## 🔴 True-up：兩個方向都是義務，不是選項（2026-09-11 收斂原 UP-15）

| 情形 | 例 | 處置 | 硬規則 |
|---|---|---|---|
| **實際 > 暫估** | 暫估 120、實際 128 | **賣家追加應收 8**，平台向賣家補收 | 🔴 **不得默默由平台吸收** |
| **實際 < 暫估** | 暫估 120、實際 115 | **賣家貸記（credit）5**，應退還／沖減 | 🔴 **不得吞掉差額、不得當平台 margin** |

🔴 **少收要補、多收必須還——這是財務不變式，不是流程偏好。**

## 🔴 Seller Logistics Credit 的處理原則

若支付工具沒有簡單的反向退費能力，**可以**採「**賣家物流貸記**」優先抵扣下一筆物流應收。
但下列四條是**該貸記的最低保證**：

| # | 保證 | 為什麼 |
|---|---|---|
| 1 | **永久可追蹤** | 抵扣是暫時的形式，債務不是 |
| 2 | 🔴 **不得無故過期** | 過期等於平台單方免除自己的債務 |
| 3 | 🔴 **不得因賣家後續無交易就消失** | 沒有下一筆可抵扣不代表不用還 |
| 4 | **平台最終仍欠賣家該金額** | 抵扣不成立時要有現金返還的路 |

⚠️ **用哪支 PayUni API、是否可 reversal、是否走下期 offset、最終現金返還流程**
⇒ **技術設計**屬 Scoped Review。
🔴 **這不是 business decision pending**——商業原則已定：**多收就必須還**。

## 🔴 Reconciliation 不得改買家端（本 ADR 最硬的一條）

provider 的實際調整**不得修改**：

```
❌ Buyer Shipping Charge
❌ Buyer Order Total
❌ 買家的商品本金
```

**為什麼**：買家已確認的結帳金額是**另一條資金線**（線 A），它在付款那一刻就結清了。
只有**原本的買家退款／折讓業務事件**才能改動買家的財務結果。
🔴 **Provider reconciliation 本身不是 buyer repricing。**

## 後果

1. **必須承載三個值**：暫估、實際、差額。只存一個「金額」欄就做不到步 4。
2. 🔴 **帳單上有我方沒有紀錄的費用 ⇒ 建差異案件由人處理**，不自動改金額、不自動補列。
3. ✅ **差額處理已完全定案**（本節的 true-up 與 credit 原則）
   ——**不再有「等 Scoped Review 決定要不要補收退還」這種 pending**。
   留給 Scoped Review 的是**技術路徑**（用哪支 API、能否 reversal、offset 形式）
   與**每一筆調整的責任歸屬**（走 `2026-09-11-responsibility-based-cost-attribution.md` 的四成因表）。
4. **與 `2026-09-11-responsibility-based-cost-attribution.md` 的分工**：本 ADR 管**金額怎麼收斂**（暫估→實際→差額），
   `2026-09-11-responsibility-based-cost-attribution.md` 管**那筆額外成本算誰的**。兩者是正交的兩個問題，不要混談。
5. 🔴 **未送達 ⇒ 不向賣家收「配送服務費」仍然成立**（`2026-09-11-responsibility-based-cost-attribution.md` 承接段）
   ——但**額外成本依 `2026-09-11-responsibility-based-cost-attribution.md` 的成因表歸屬**，不因為「沒送到」就沒有人負擔。

物流商已依 `2026-11-15-fulfillment-seller-managed-shipping.md` 退場（Java shipping、`payuni-webhook-service` 與 Uber 程式於 B3 刪除）；本檔提到的物流商只作歷史脈絡。
