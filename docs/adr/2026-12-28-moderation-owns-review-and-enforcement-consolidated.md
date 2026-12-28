# 審查與處分的歸屬（整合版）：`moderation` 決定，狀態留在被影響的模組

| 項目 | 值 |
|---|---|
| 狀態 | accepted（整併 2026-12-23 到 2026-12-27 已定案的決定，取代下表列出的舊段落，不新增決定） |
| 領域 | architecture |
| 日期 | 2026-12-28 |
| 影響範圍 | `backend/internal/modules/{moderation,seller,buyer,identity,contentmatch,catalog,social,review,im}`、`api/`、website、admin、ios |
| 取代 | 部分取代，逐條見「取代範圍」：`docs/adr/2026-12-06-seller-governance-consolidated.md`、`docs/adr/2026-10-29-account-suspension-and-moderation.md`、`docs/adr/2026-12-14-content-match-repost-detection.md`、`docs/adr/2026-12-06-seller-suspension-and-business-identity-consolidated.md`、`docs/adr/2026-12-24-moderation-winddown-restrictions-and-screening.md` |

## 脈絡

審查與處分原本分在三處：店家的通報、案件與處分在 `seller`，社群內容的檢舉在 `moderation`，帳號停權在編排模組 `accountsuspension`。合併與重切的決定分散在 `docs/adr/2026-12-23-module-boundaries-by-writer-and-transaction.md`、`2026-12-24-moderation-winddown-restrictions-and-screening.md`、`2026-12-26-unified-moderation-cases-and-buyer-restrictions.md`、`2026-12-26-module-dependencies-as-concrete-types.md`、`2026-12-27-unified-moderation-case-rules.md` 與 `2026-12-27-buyer-enforcement-as-measures.md`（同在 `docs/adr/`）。讀舊 ADR 的人需要一處就知道哪些段落已經不是現況。

約束逐條標來源：

- 繼承：舊 ADR 的結論不改，只加取代連結（`docs/adr/README.md`）；現在仍成立的理由：決策是已經發生的事實。

## 考慮過的方案

| 方案 | 代價 | 判定 |
|---|---|---|
| 基準：一份整合 ADR 寫明現況與取代範圍，舊檔只加連結（`docs/adr/README.md` 的整合慣例） | 多一份要維護的檔案 | 採用 |
| 在每份舊 ADR 文末各加一則修訂 | 同一個歸屬要讀五份才拼得出來；部分舊檔的修訂段已多 | 否決 |

## 決策

以本檔為審查與處分「由誰擁有」的現況入口。各題目的理由在引用的原 ADR，行為規格在 `backend/docs/modules/`。

### 1. 歸屬

- `moderation` 是唯一的決定者，擁有檢舉、案件、認定、措施、申覆與解除請求、主管機關來函、案件詢問、重刊比對待審與它們的待辦（2026-12-23、2026-12-24）。
- 狀態留在被影響的模組：店家限制與停權推導在 `seller`，買家限制在 `buyer`，帳號停權在 `identity`，內容下架與待審中的狀態在內容擁有者 `catalog`、`social`、`review`、`im`（2026-12-23、2026-12-24、2026-12-26）。
- `moderation` 在同一個交易裡直接呼叫下層模組的公開方法（2026-12-23、`2026-12-26-module-dependencies-as-concrete-types.md`）。
- `contentmatch` 是內容模組之下的一般模組，只回報命中；擋下、下架與送審由呼叫端執行（2026-12-24）。
- 重刊比對的工作由 `moderation` 擁有：`catalog`、`social` 在內容寫入時發事件並提供比對與凍結方法，`moderation` 入列、比對並建立待審或下架（2026-12-24 的「決定者」與「呼叫端執行」；落地方式見 `backend/docs/modules/moderation.md` §9）。

### 2. 檢舉與案件

- 一個對象同時最多一個進行中案件，第一筆檢舉自動開案，沒有分案與移案；類別記在認定上（2026-12-26、`2026-12-27-unified-moderation-case-rules.md`）。
- 同一案內同一檢舉人再送算補充；每位檢舉人每天共用 20 筆；一律凍結對象內容（2026-12-26）。
- 結果預設由案件決定推導，管理員可對單筆另標重複、內容不足或濫報（2026-12-26）。期限、類別、保存與詢問的規則見 `2026-12-27-unified-moderation-case-rules.md`。

### 3. 限制、停權與處分

- 限制與停權每個來源一列，各自解除；買家限制與帳號停權是兩種範圍。沒有店家的帳號可直接停權，有店家的帳號用買家限制，要停止營業用店家處分（2026-12-24、2026-12-26）。
- 停權與解除由 `moderation` 執行，停權事件由 `identity` 發布；沒有獨立的編排模組（2026-12-24、`2026-12-27-unified-moderation-case-rules.md`）。
- 店家與買家的處分是同一種紀錄，期限、通知、申覆與受限時開店見 `2026-12-27-buyer-enforcement-as-measures.md`。

## 取代範圍

| 舊 ADR | 不再適用 | 仍然有效 |
|---|---|---|
| `docs/adr/2026-12-06-seller-governance-consolidated.md` | 治理歸 `seller` 模組；「同店同類別一案」、分案與移案、通報的去重與額度 | 認定與措施分開、效果由措施推導、來函、詢問、申覆、終止合作、內容下架與佐證的規則（擁有者改為本檔第 1 節） |
| `docs/adr/2026-10-29-account-suspension-and-moderation.md` | A7-D14 的同案同檢舉人去重；A7-D15 停權的單一入口與 `accountsuspension` 模組；A7-D20 的「檢舉不存結果」；步驟 A7-1d′ 的「同一帳號未解除的紀錄最多一筆」 | 一個對象一個進行中案件、結案是終態、受限登入 |
| `docs/adr/2026-12-14-content-match-repost-detection.md` | D55 的「待審與判定歸 `seller`」；比對工作與 `contentmatch` 在舊位置的歸屬 | 指紋庫、兩級命中、非同步比對與可見性閘門、措施與撤銷的衍生規則 |
| `docs/adr/2026-12-06-seller-suspension-and-business-identity-consolidated.md` | §3 的「帳號層停權由 `accountsuspension` 擁有」 | 賣家停權檢查、能力授權與業務身分傳遞；帳號停權不會對店家建立措施 |
| `docs/adr/2026-12-24-moderation-winddown-restrictions-and-screening.md` | 「店家與帳號的限制存在 `seller`」不適用於買家限制（改存 `buyer`） | 其餘全部 |

`docs/adr/2026-09-30-account-deletion-module.md` 的歸屬已由 `docs/adr/2026-12-24-offboarding-process-manager-consolidated.md` 取代，不在本檔範圍。

## 後果與重新評估

- 換到：一套案件與處分，歸屬只有一處要查。
- 付出：`moderation` 依賴多個下層模組，單一交易跨多個模組。
- 重新評估：沿用引用 ADR 的撤銷條件。

## 相關

- `backend/docs/modules/moderation.md` 與 `backend/docs/modules/moderation/`。
