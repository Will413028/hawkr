# 隱藏買家內容就是內容下架，存成同一種處分

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-28） |
| 領域 | architecture |
| 日期 | 2026-12-28 |
| 影響範圍 | `backend/internal/modules/moderation`、`social`、`review`、`im`、`reviewqueue`，`api/`、website、admin |
| 取代 | ADR `docs/adr/2026-12-27-buyer-enforcement-as-measures.md` 的「隱藏內容仍由內容擁有者記錄」一條；設計 `backend/docs/plans/2026-12-23-architecture-review-fixes/unified-moderation-design.md` 的「隱藏的申覆掛在認定上」 |

## 背景

- 賣家內容的下架、買家的警告、限制與停權，都是 `moderation.measures` 的一筆處分，有理由、版本、撤銷與申覆。只有隱藏買家內容不是：`moderation` 只在違規認定上記一個指向內容模組的編號，理由存在 `social`、`review`、`im` 的 `hides`。
- 為了讓隱藏也能申覆，申覆紀錄要能指向兩種對象，申覆的送出與裁定、案件保存期限、撤銷、後台待辦各多一套分支；後台待辦因此出現兩個同名的「裁定申覆」。
- `social`、`review`、`im` 已有 `content_takedowns`，留言、評價回覆與訊息的下架和隱藏在讀取規則裡永遠成對出現。

## 選項

1. **只改待辦的名稱或合併待辦種類**：改動最小，但兩套申覆、撤銷與保存規則都留著，之後每次改規則要改兩處。
2. **新增一種處分「隱藏」**：申覆與撤銷共用，但內容模組仍有 `hides` 與 `content_takedowns` 兩種意思相同的狀態。
3. **隱藏就是 `CONTENT_TAKEDOWN`，對象是買家**（採用）：處分與內容狀態都只剩一種。代價是要刪三張表與一組 RPC，改契約與前後台。

Mastodon 把刪除貼文與停權記成同一種處分（`AccountWarning`，只差 `action`），申覆一律指向那筆處分，後台只有一個申覆清單（<https://github.com/mastodon/mastodon/blob/main/app/models/account_warning.rb>）；Bluesky 的 Ozone 也不依處分種類分開申覆（<https://github.com/bluesky-social/atproto/blob/main/lexicons/tools/ozone/moderation/queryStatuses.json>）。

## 決定

- 對買家內容的隱藏是 `kind = CONTENT_TAKEDOWN`、`buyer_id` 有值的處分，依據是違規，沒有期限。每筆認定都由一筆處分產生，每筆申覆都指向一筆處分。
- 內容是否看得到仍由內容模組記錄，只記在 `content_takedowns`；理由只存在處分的 `statement`。`hides` 三張表與 `Hide`、`Restore` 介面刪除。
- 評價本文與商家回覆可以各自下架，互不影響。
- 買家內容的下架不登記內容比對，也不衍生其他處分；比對仍只用於賣家內容。
- 解除與申覆裁定只在「措施與申覆」詳情頁；案件頁顯示處分並連過去。後台待辦只有一種申覆。
- 使用者看到的用語不變：買家內容仍寫「隱藏」。

## 後果

- 申覆、撤銷、保存期限、刪帳號與通知各只剩一條流程。
- 理由長度、版本與修改規則改用處分的同一套，不再是隱藏自己的。
- 解除隱藏一律通知當事人，文字只說隱藏已解除，不宣稱內容看得到（Will 2026-12-28）。

## 何時重新評估

- 需要一種不經認定、可自動到期的暫時隱藏（例如檢舉量觸發）時，要先決定它是處分還是審查中的狀態。
