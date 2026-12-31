# review 模組行為規格

本文是單體 `review` 模組中 `ReplyReview`、建立評價的拒絕原因與商品圖行為的唯一來源；模組其他行為尚未收進本檔，見 `backend/internal/modules/review/CARRYOVER.md`。決策見 ADR `docs/adr/2026-11-23-review-im-crm-a6-execution-decisions.md` 5b 與其 2026-12-12 修訂。

## 1. ReplyReview

- 回覆一則評價，已有回覆時覆蓋。店家由評價所屬的店推導，請求不帶 `store_id`。需要賣家能力 `CAP_MARKETING`。
- 評價不存在回 not_found。
- 呼叫者不是那間店的店主（包含沒有店）：評價公開可讀回 permission_denied，評價不公開（被隱藏、作者已離開）回 not_found，和評價不存在是同一個錯誤（`review.NotFound`；由拒絕測試 `ReplyReview_review_id` 守住），不洩漏存在性。
- 店主回覆此刻不能回覆的評價，依下列順序判斷，第一個成立的就是回應：
  1. 作者已停用（離開）：not_found，不帶 reason。
  2. 評價本文被下架（隱藏內容）：failed_precondition 與 `REVIEW_HIDDEN`。
  3. 店家自己的回覆被措施下架（`REVIEW_REPLY` 內容下架）：failed_precondition 與 `REVIEW_REPLY_TAKEN_DOWN`。
- 評價本文與商家回覆同時下架時回 `REVIEW_HIDDEN`。
- 診斷在鎖住評價列的同一個 transaction 內讀取，三個事實來自 `GetReviewForDiagnosis`；`ReplyToReview` 沒有更新到列但三個事實都不成立時是內部錯誤。

## 2. CreateReview 的拒絕原因

每個 reason 只有一個原因，句子在 `httpapi/internal/text`（`docs/adr/2026-12-12-error-sentence-belongs-to-reason.md`）：

- 訂單不是已完成，或已全額退款（含「未收到」同意；事實由 `OrderForReview` 帶出）：`ORDER_NOT_REVIEWABLE`。這個限制只看送出當下：評價送出後訂單才全額退款的，評價照常顯示並計入評分（買家確實買過；不計分等於讓賣家用退款消掉負評）。
- 超過評價期限：`REVIEW_WINDOW_EXPIRED`。
- 訂單項目沒有商品（沒有商品 ID）：`REVIEW_ITEM_HAS_NO_PRODUCT`，不併入 `ORDER_NOT_REVIEWABLE`（訂單已完成時「完成後才能評價」會誤導）。
- 同一個訂單項目已有評價：`REVIEW_ALREADY_EXISTS`。
- 訂單明細的評價狀態（`Module.ItemStates`，給展示層批次讀）沿用上列判斷：已有評價（含被下架）是已評價；否則訂單已完成且沒有全額退款、在期限內、有商品、作者帳號有效才是可評價。詢價訂單的項目沒有商品，依「沒有商品」那一條是不可評價。
- 訂單項目 ID 是 `ordering.order_items.id`（UUID）；`order_item_id` 不是 UUID 時回 invalid_argument。`ListMyReviews` 不帶 `order_item_id` 時不篩選。

## 3. 評價上的商品圖

- 評價回應的 `item_image` 是評價商品此刻的 catalog 主圖，不存下單或評價當下的圖（`docs/adr/2026-12-21-ordering-item-images-read-live-catalog.md`）。
- 商品目前買家看不到（已刪除、未上架、平台下架、重刊待審、店家不可曝光；條件是 catalog 的可見性定義）或沒有圖時，不帶 `item_image`。
- 同一頁的評價以商品 ID 批次讀一次 catalog；讀取方法讀不到 catalog 時整個請求失敗。`CreateReview`、`ReplyReview` 的寫入已經成立，讀不到 catalog 時仍回成功、不帶 `item_image`，並記 log。

## 買家刪帳與清除

- 停用（`BuyerDeletionRequested`、`BuyerDeleted`）只隱藏：公開讀取、統計與作者自己的列表立刻排除，評價列不刪；`review.hide_author` job 把附圖改指向加密副本、公開檔標記刪除、重算商品評分並失效快取。`object_key` 保留原值，後台只能經加密副本取圖。
- 清除只由 `BuyerErasable` 排入 `review.purge_author`；`review.purge_sweep` 只讀 `buyer.pub_erasable_buyers()`。
- `review.hide_sweep`（每 15 分鐘）重排停用作者中還有附圖沒下架（`review_images.public_withdrawn`）的人；它只列出並排隱藏工作，不刪任何資料。
- 買家帳號有未到期保留時一則都不刪；店家或店主帳號有保留時不刪那家店的評價，由補清 job 重試。
