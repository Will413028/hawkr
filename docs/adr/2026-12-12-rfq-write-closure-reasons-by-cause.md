# 詢價停止寫入依原因拆成各自的 ErrorReason，讀取面以 enum 暴露關閉原因

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-12） |
| 領域 | contract |
| 日期 | 2026-12-12 |
| 影響範圍 | `api/hawkr/common/v1alpha1/error_reason.proto`、`api/hawkr/procurement/v1alpha1/procurement.proto`、procurement 的 `sellerside`、`quote`、`reply`、`httpapi/sellerprocurement`、`httpapi/buyerprocurement`、website 採購助理 |
| 相關 | 原 B4 計畫（已刪除，歷史見 `git show 73f1ed967:./backend/docs/plans/2026-11-24-b4-catalog.md`） D84、B4-6b2a3c2；ADR `2026-12-12-error-sentence-belongs-to-reason.md` |

## 脈絡

ADR `2026-12-12-error-sentence-belongs-to-reason.md` 讓每個 `ErrorReason` 恰好一句。它的選項 B 寫明失敗條件「同一個 reason 需要本質不同的句子」，`RFQ_RECIPIENT_CLOSED` 正好觸發：

- `sellerside.checkWritable` 四種原因回同一個 reason，原因只寫在中文字串：賣家已婉拒、買家已刪除、回價期限已過、需求已有進行中的成交；`quote/accept.go` 買家接受報價時賣家已婉拒也回它。
- 讀取面：`SellerResponseClosure.write_closed_reason` 是 `string`（DB CHECK 只允許 `DECLINED`）；`SellerPublicationListItem` 沒有「能不能回價、為什麼」，賣家送出後才從錯誤得知。
- 當初合成一個的理由是 client 對每種原因都做同一件事（停用編輯），文字由伺服器在 message 裡區分；句子改屬於 reason 後這個理由不成立。

約束：系統未上線（external 事實），proto 與 DB 可直接改。「c2 範圍不含 proto」是計畫分段（self-imposed）。程式沒有排定重寫，返工 0。

## 選項

- **A（業界基線）：每個原因一個 reason，句子不分讀者；讀取面以 enum 暴露關閉原因。** Google AIP-193：reason 是直接原因的識別碼；Stripe 每種情況一個 error code；AIP-216／AIP-126：狀態與原因以 enum 在讀取時暴露，寫入錯誤只是競態的後備。失敗條件：同一原因給兩種讀者時找不到雙方都通的句子。
- **A′：只拆 reason，讀取面另開一步。** 失敗條件：賣家仍要送出後才知道原因。
- **A″：依讀者拆（賣家端、買家端各一個「已婉拒」）。** 否決：reason 識別原因，不識別讀者；讀者由 RPC 已知。
- **B：一個 reason＋metadata 原因代碼選句子。** 失敗條件：client 依原因分支要解析字串；觸發上游 ADR 的撤銷條件。
- **C：一句籠統的話。** 失敗條件：賣家永遠看不到原因。

## 決策

選 A：

1. 新 reason `RFQ_DECLINED_BY_SELLER`（賣家寫入與買家接受報價共用，一句雙方都通的句子）、`RFQ_REQUESTER_DELETED`、`RFQ_RESPONSE_DEADLINE_PASSED`（回價期限 `response_deadline`；與既有 `RFQ_RESPONSE_EXPIRED`，即某份報價的有效期，是不同原因）；賣家端「需求已有進行中的成交」沿用 `RFQ_CHECKOUT_ALREADY_ACTIVE`，不帶 `orderNo`。刪除 `RFQ_RECIPIENT_CLOSED`，reserve 號碼與名稱。
2. 多個原因同時成立時依序回第一個：婉拒、買家已刪除、期限已過、進行中的成交；順序寫進模組規格，是對外契約。
3. `write_closed_reason` 改成 enum；賣家詢價清單與詳情帶「寫入已關閉＋原因 enum」，值與寫入檢查同一個函式算出（含期限已過），讀取與寫入錯誤永遠指向同一個原因。賣家自填的 `reason_code`（婉拒、撤回的備註）用途不同，不動。
4. 同批處理 `UnverifiableFact.reason`：讀程式後確認它已在讀取時依請求語系由模組 `internal/text` 組字（`search/read.go` → `reply.CandidateFacts`），符合多語系 ADR；缺陷只在欄位名 `reason` 讓人以為是機器代碼。改名為表示顯示文字的名稱，語意寫進模組規格。

## 理由

A 是業界基線，偏離它的約束都是 self-imposed。未上線時拆 reason 與改欄位型別只動 proto、一個 DB CHECK 與 website 一處對照；上線後拆分或合併 reason 都是破壞性變更，現在做最便宜。A″ 把讀者編進 reason，會讓同一原因有多個值。

## 預期結果

每個停止寫入的原因有自己的 reason 與一句；賣家在清單上就看到不能回價與原因；寫入錯誤只在讀取後狀態才改變時出現。

## 後續

- 實作排在計畫 B4-6b2a3c2 procurement 批次內的子步驟（見計畫 D84）。

## 撤銷條件

- 出現某個原因在雙方讀者下找不到共通句子：再評估是否依讀者分句（仍不拆 reason）。

## 相關

- 簡報在本機 scratchpad（未進版控），經一輪獨立審查（7 項，全修進簡報）。
- ADR `2026-12-12-error-sentence-belongs-to-reason.md`、`2026-12-06-multi-locale-architecture-consolidated.md`。

## 修訂（2026-12-12，Will）

同一原則套用到 c2 batch 4（原 B4 計畫（已刪除，歷史見 `git show 73f1ed967:./backend/docs/plans/2026-11-24-b4-catalog.md`） D88、D89）：

- D88：`CRM_TAG_LIMIT` 原本同時代表店家標籤上限與單一客戶標籤上限，兩者上限值與 client 的處置不同（刪店家標籤，或移除這位客戶的標籤）。拆成 `CRM_STORE_TAG_LIMIT`、`CRM_CUSTOMER_TAG_LIMIT`，舊值 reserved。不選：維持一個 reason 配不帶數字的中性句（client 無法分辨要清哪一邊）。
- D89：`REVIEW_NOT_REPLYABLE` 拆分，見 `2026-11-23-review-im-crm-a6-execution-decisions.md` 的修訂段。
- 同批另依此原則新增 `REVIEW_ITEM_HAS_NO_PRODUCT`，不再借用 `ORDER_NOT_REVIEWABLE`（`/code-review` 發現句子對該原因不成立）。


## 修訂（2026-12-13，Will）

c3 的缺句子守門抓到三個沒有句子的 reason（計畫 D90）。基準是 AIP-193：reason 區分 client 的不同動作，動態值放 metadata。

- `INSUFFICIENT_STOCK` 原本同時代表已售完與庫存不足兩種原因，文案不同，`cart.proto` 的購物車行狀態也已分開。拆出 `OUT_OF_STOCK`（已售完），`INSUFFICIENT_STOCK` 只留給要求數量大於剩餘（大於 0）並帶 `availableQuantity`。不選：一個 reason 依 metadata 分兩種句子（一個 reason 兩種原因，正是 D84 要消除的）。
- `ASSISTANT_TURN_FAILED` 維持一個 reason、一句中性句子；中斷與沒有輸出的細分只進伺服器 log（proto 原本的語意）。不選：拆成中斷與失敗兩個 reason（兩者使用者都只能重送，不構成不同的 client 動作）。
- 有 reason 卻產不出句子（例如缺佔位符需要的 metadata）視為程式錯誤：測試模式 panic，正式環境回通用句並記 log。不選：每個 reason 另立 metadata 宣告表（D85 否決過另立宣告來源；目前帶佔位符的 reason 句子只有兩句）。
- 簡報在本機 scratchpad（未進版控），經一輪獨立審查（11 項，blocking 4 項全修進簡報）。
- `VERSION_CONFLICT` 的單一原因是「送出的內容根據的是舊的狀態」，涵蓋更新時版本過時與 `Create` 時資料已存在（API 慣例：`Create` 不帶 etag）。句子依慣例的 client 處置（保留輸入、顯示最新版本）寫成「這筆資料已有較新的版本。請查看最新內容，確認後再送出。」（`/code-review` 指出「在你讀取之後已被變更」對 `Create` 不成立）。
