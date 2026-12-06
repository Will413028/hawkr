# 收款通道手續費：gross-up 由 payment adapter 負責，domain 只給目標淨額

| 項目 | 值 |
|---|---|
| 狀態 | superseded by `docs/adr/2026-11-13-payment-onboarding-provider-port-stripe.md`（D1、D20 修訂：收款改為 Stripe separate charges and transfers，PayUni `agent_fee` 與 `BalType` 加成隨 PayUni 金流刪除；Stripe 手續費由平台帳戶負擔（Stripe 文件 [Separate charges and transfers](https://docs.stripe.com/connect/separate-charges-and-transfers)；未在 sandbox 量測），物流費代收已隨 `docs/adr/2026-11-15-fulfillment-seller-managed-shipping.md` 刪除）；原為 accepted |
| 領域 | payment |
| 日期 | 2026-09-12 |
| 影響範圍 | payment-service 收款 adapter |

- **脈絡（兩條已定案規則在實作面看似互鎖）**：
  - PayUni 代理商 API 文件明載 `BalType=1`（正向）＝「扣合作商店款項，**扣 1% 手續費後**撥款給代理商」
    ⇒ 賣家被扣 `Amt`、平台只收到 `Amt × (1−r)` ⇒ **手續費的現金負擔落在平台**
  - `2026-09-11-payuni-channel-fee-bearer.md` 定案「手續費**由賣家負擔**」⇒ 要讓平台淨收 `C`，送出額必須大於 `C`
  - 同一則 ADR 又明令「**不得把 1% 寫成商業常數**」
  🔴 **該禁令的範圍是「business domain 不得硬編費率」，不是「整個系統不准知道費率」**：
  費率是**通道的技術參數**，它本來就該住在 payment adapter 的組態裡（可依合約調整），
  而不是散落在物流財務的業務規則中。

## 考慮過的方案 A：不做 gross-up，以實際值後收（否決）

把禁令讀成「domain 與 adapter 都不准知道費率」之後的繞道做法：
送出 `Amt_n = C_n + D_{n-1}`、`D_n = 實際 Fee_n`，缺口結轉下一筆。
逐期追蹤**平台的真實現金**（付給 provider `C`、從通道收到 `Amt−Fee`），`C=120`／`r=1%`：

| 期 | 送出 `Amt` | `Fee` | 平台實收 | 付 provider | 本期淨 | **累計淨** | 期末未收 |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 1 | 120.0000 | 1.2000 | 118.8000 | 120 | −1.2000 | **−1.2000** | 1.2000 |
| 2 | 121.2000 | 1.2120 | 119.9880 | 120 | −0.0120 | **−1.2120** | 1.2120 |
| 3 | 121.2120 | 1.2121 | 119.9999 | 120 | −0.0001 | **−1.2121** | 1.2121 |
| … | 121.2121 | 1.2121 | 120.0000 | 120 | 0 | **−1.2121** | 1.2121 |

🔴 **穩態送出額確實收斂到 `C/(1−r)`，但平台的累計現金永久短少 `Cr/(1−r)`**，
而那個數字**恰好等於期末那筆一直被結轉、從未真正收到的應收**。
⇒ 本方案把「送出額收斂到正確值」當成了「平台收足了」。**兩者不是同一件事。**

**而那筆殘留無法用同一個通道收回**：

| 輪 | 送出 | `Fee` | 平台收到 | 仍欠 |
|---:|---:|---:|---:|---:|
| 1 | 1.212121 | 0.012121 | 1.200000 | 0.012121 |
| 2 | 0.012121 | 0.000121 | 0.012000 | 0.000121 |
| 3 | 0.000121 | 0.000001 | 0.000120 | 0.000001 |

⇒ **每一輪都再生一筆新的 fee，是幾何級數，數學上永不到 0。** 這就是 fee-on-fee 遞迴。
🔴 **而在真實世界它連第一輪都走不完**：PayUni 的 `Amt` 是 **`Int`、值域 `1~9999999`**
⇒ 殘留 `1.21` 元只能送 `1` 元，剩下的 `0.21` **小於最小可送金額，永遠送不出去**。

❌ **否決。**

## 決定：gross-up，放在 payment adapter 層


```
business domain（物流財務結算）
  │  只說一句：我要淨收 Collection Target Net = N
  ▼
payment collection adapter（PayUni 專屬）
  │  依 verified fee policy / contract configuration 反推
  │  Gross Amount G  s.t.  G − fee(G) ≥ N
  ▼
agent_fee(Amt = G)
  ▼
agent_fee_query → Actual Fee F、Agent Net Proceeds P = G − F
  ▼
Collection Residual R = N − P     （正負皆可）
```

**六個量，缺一個就會把不同性質的錢混在一起**：

| 量 | 意義 | 誰知道 |
|---|---|---|
| **Seller Base Liability** | 賣家的物流本金責任（成本 − 平台補貼 ± 責任調整） | domain |
| **Collection Target Net** | 這次要讓平台**淨收**多少 | domain（＝本金 ＋ 前期 residual） |
| **AgentFee Gross Amount** | 實際送給通道的 `Amt` | 🔴 **adapter**（domain 不得知道它怎麼算出來） |
| **PayUni Actual Fee** | 通道實扣，來自 `agent_fee_query` | adapter 回報 |
| **Agent Net Proceeds** | `Gross − Actual Fee` ＝ 平台真正收到 | adapter 回報 |
| **Collection Residual** | `Target Net − Net Proceeds` | domain（進 reconciliation） |

🔴 **不變式**：`Agent Net Proceeds` 最終必須覆蓋 `Collection Target Net`。
**未覆蓋 ⇒ 產生 Residual，不得標記為已收訖。**

## 🔴 Residual 不是「再收一次 fee」

**這是本決定與方案 A 唯一的、也是關鍵的差別：**

| | 方案 A（錯） | 本決定（對） |
|---|---|---|
| 下一筆送什麼 | 本期成本 ＋ **上期的 fee** | **（本期成本 ＋ 上期 residual）整體再 gross-up** |
| 形狀 | fee → fee of fee → … | target net 變大一次，gross-up 仍是一次 |
| 收斂 | 幾何級數，永不到 0；且尾差 < 1 元送不出去 | residual 每期乘以 `(r_act−r_est)/(1−r_est)`，**費率估準時直接為 0** |

**實測（預估 1%、實際 1.5%）**：residual 從 0.6061 → 0.6091 → 0.6091 收斂，且**每期平台淨收都精準打平**。
⚠️ **費率估得準時 residual 恆為 0**——它只吸收「預估與實際的差」，不吸收手續費本身。

- **後果**：
  1. ✅ 平台每期淨收 ＝ 目標淨額（**費率估準時**實測累計淨 `+0.000000`；**估不準時累計淨 ＝ −residual**，那筆錢確實還沒收到，兩側相等即為正確）；賣家穩態負擔 `C/(1−實際費率)` ⇒ **符合 `2026-09-11-payuni-channel-fee-bearer.md`**
  2. ✅ **domain 完全不出現費率**——「不得把 1% 寫成商業常數」的**真正落實**，
     比方案 A 更嚴格（方案 A 的 domain 還要知道「缺口＝實際 fee」這個通道語意）
  3. 🔴 **取整策略必須是「求解最小可行整數」，不得用單純進位**（2026-09-12 獨立驗證抓到）：
     `Amt` 是整數元 ⇒ adapter 要取 **滿足 `G − fee(G) ≥ N` 的最小整數 `G`**。
     ⚠️ **「無論進位、四捨五入或求解最小可行整數都不影響正確性」是錯的**：

     | 取整策略 | 每期 `residual`（`C=120`／`r=1%`） | 後果 |
     |---|---|---|
     | `ceil(N/(1−r))` | **−1（恆定）** | 🔴 平台每期多收 1 元，且因為「`residual ≠ 0` 不得標記已收訖」⇒ **每一筆應收永遠關不掉**，並持續觸發 `SETTLED` 卡住偵測 |
     | **求解最小可行整數** | **0** | ✅ |

     🔴 「取整隨便」與「residual≠0 不得結清」單獨看都對，合起來讓應收永不結清。
     ⇒ **取整策略是契約的一部分，不是實作細節。**
  4. 🔴 **費率未知時不得自行猜**：見下方 Enablement Gate
  5. `agent_fee_query` 的 `Fee` 是**事後帳務證據**，不是預估的替代品——兩者都要，用途不同

## 🔴 Enablement Gate（不是 Implementation Blocker）

正式啟用前若仍不知道以下任一項，**自動收款必須停用**
（`2026-09-11-payuni-channel-fee-bearer.md` 的 fail-closed 具體化）：

| 未知項 | 為什麼它會讓金額錯 |
|---|---|
| 正式 fee rate | gross-up 反推不出來 |
| rounding rule | 整數制下方向錯會系統性短收 |
| gross／net 語意 | 「扣 1% 後撥款」與「另外收 1%」差一個 `1/(1−r)` |
| minimum／maximum fee | 小額訂單的 fee 可能不是比例 |
| 賣家實際被扣多少 vs 平台實際收到多少 | 這兩個數字是不變式的兩端 |

🔴 **停用的是「自動收款」這一條路徑，不是整個 Uber 實作**——
設計、schema、狀態機、對帳都可以先做完，缺的只是「可以自動送出」這個開關。

- **已落實於**：70 詳設 **§2（維度 4）**／§3.1／§3.3／§3.8／§4.4／§4.5／§5／§11；70 基設 §4.2／§8／§9；65A **§0.4**；
  66 詳設 §11.2 `UP-16` ②（該項從「查證費率以供對帳核對」升級回 **enablement 前置**）。

## 修訂：設計書 65A、66、68、69 已刪除（2026-10-29）

物流履約前端實作規格（65A）、Uber Direct 整合（66）、7-ELEVEN 大宗寄倉（68）、商家自有出貨（69）的詳細與基本設計書已刪除：65A、68、69 未實作且不在任何計畫內，66 的 Uber 已由 ADR `2026-10-27-general-ecommerce-scope-cut.md` D4 決定刪除。本文中「65A」「66」「68」「69」號設計書與它們的章節編號指向已刪除的文件，內容見 git 歷史。設計書 65 只保留已實作的部分。

物流商已依 `2026-11-15-fulfillment-seller-managed-shipping.md` 退場（Java shipping、`payuni-webhook-service` 與 Uber 程式於 B3 刪除）；本檔提到的物流商只作歷史脈絡。
