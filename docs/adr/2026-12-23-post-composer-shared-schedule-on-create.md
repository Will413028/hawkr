# 店主與代行共用一套發文流程，建立貼文時可直接排程，刪除貼文可另行授權代行

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-23） |
| 領域 | social-content |
| 日期 | 2026-12-23 |
| 影響範圍 | `api/hawkr/social`、`api/hawkr/delegation`、`backend/internal/modules/social`、`backend/internal/modules/delegation`、website 的發文頁與動態列表、admin 的授權與稽核文字 |
| 相關 | `2026-12-11-delegated-workspace-same-pages-no-per-write-confirm.md`（共用頁不讀代行模式，仍有效）、`2026-12-10-delegated-access-same-resource-service.md`（同一支方法，仍有效）、`2026-12-08-delegation-module-consolidated.md`（排程的授權重驗，仍有效） |

## 脈絡

後端讓店主與代行都能存草稿與排程，但店主的發文頁只有立即發布，代行的發文頁三種都有。代行先建立草稿再呼叫一次排程，第二步失敗會留下草稿，重送又多一篇。兩邊的畫面都沒有改期與取消排程，代行也沒有取消的權限。代行不能刪除貼文，卻能在另外授權後刪除商品。

約束：
- 共用頁不讀代行模式（已決，ADR 2026-12-11）。
- 刪除後無法復原（讀程式：`social.posts` 以 `deleted_at` 標記，沒有還原入口）。
- 系統未上線，契約可以直接改（external 事實）。

## 選項

- **A：代行也只留立即發布。** 改動最小；代價是刪掉已完成且同類產品普遍提供的草稿與排程。
- **B（業界基線）：同一個發文頁提供發布、排程、草稿，建立時就能指定排程時間。** Facebook Pages API 建立貼文的請求帶 `scheduled_publish_time`；WordPress 建立文章時以 `status=future` 加日期排程，並把刪除列為獨立能力。代價是店主畫面要改，契約與權限要加。
- **C：只統一畫面，排程仍分兩次呼叫。** 不改契約；代價是部分失敗與重複草稿留著，要靠前端補救。

## 決策

選 B：

- **D1 建立即排程**：`CreatePost` 的發布方式三選一：不指定是草稿、立即發布、指定發布時間。建立與排程在同一個 transaction，`request_id` 涵蓋整個動作。
- **D2 排程可改期與取消**：店主與代行都可以。改期沿用 `SchedulePost`（新的取代舊的）；`CancelPostSchedule` 開放代行，能力是 `POSTS_PUBLISH`，稽核動作 `POST_SCHEDULE_CANCEL`，取消原因與店主取消分開記。
- **D3 刪除貼文**：新增能力 `POSTS_DELETE` 與高風險稽核動作 `POST_DELETE`，規則與 `PRODUCTS_DELETE` 相同，不在預設能力內。
- **D4 列表**：店主的貼文列表可只列已排程或只列沒有排程的貼文，由伺服器篩選。
- **D5 代行結束後的排程**：不變，保留排程，到點時重驗授權。

## 理由

一套流程只要維護一次。把建立與排程放進同一個 transaction，部分失敗就不會發生，不需要補償。取消與排程是同一種權力的兩面，拆成兩個能力只會讓人排得了卻收不回。刪除不可逆，所以和發布分開授權；交換條件是能力與稽核動作各多一個值。

## 預期結果

- website 不再有代行專用的發文流程，`delegatedCommands` 為 0。
- 排程失敗時不留下草稿。

## 後續

- 分步與進度在 `backend/docs/plans/2026-12-22-a10-delegation.md` 步驟 7。

## 撤銷條件

- 刪除貼文改成可還原：重新評估是否仍需獨立能力與高風險標記。
- 需要發布前審核（草稿送審）：重訂草稿與發布的關係。

## 相關

- Facebook Pages API：https://developers.facebook.com/documentation/pages-api/posts
- WordPress Roles and Capabilities：https://wordpress.org/documentation/article/roles-and-capabilities/
- WordPress REST API Posts：https://developer.wordpress.org/rest-api/reference/posts/
