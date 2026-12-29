# 解除原因與停用樣本

`moderation` 模組規格的一部分（`backend/docs/modules/moderation.md` §9.1）。決策見 ADR `docs/adr/2026-12-29-wrong-samples-are-disabled-with-memory.md`。

- 原因是 `NO_VIOLATION` 或 `WRONG_SAMPLE`。解除內容比對衍生的下架（待審放行、接受申覆、直接撤銷，含貼文清單的恢復）必填，待審放行一律必填（沒有措施的待審也是）；其他措施、駁回申覆、確認待審帶了拒收。`Measure.lift_reason_required` 告訴後台要不要收。買家端的撤銷與申覆不收。
- `NO_VIOLATION`：寫放行紀錄，樣本保留。
- `WRONG_SAMPLE`：請求帶看過的樣本 ID（`ListSameImageSamples`，權限同撤銷）；鎖內重算，不同就回版本衝突（欄位 `correction.seen_sample_ids`）、不寫入。同一交易停用這些樣本、記「沒有問題」的判定，不寫放行紀錄。停用前鎖每個被停用樣本 owner 帳號的全部店家，與 `LockRepostParties`、`AssessRepostInTx` 的鎖內重讀互斥；鎖後範圍變了就整個重試。`contentmatch` 的更新在鎖商品或貼文之前。
- 觸發的內容在同一交易重新比對，不會先公開再補下架：交易外先比對（排除將停用的樣本與連帶撤銷措施的樣本），交易內解除舊措施後核對新來源仍有效、內容識別未變，再依下表處置；過期就重試。重新比對是替換既有處分，不是新增負擔：店家已結束合作（`CLOSED`、尚未清除）照樣建立替換的下架與待審，其他建立處分的路徑仍拒絕；店家已清除（`retired_at`）一律不動，鎖內重讀店家狀態。凍結內容與核對識別排在解除舊措施的內容之後（`contentmatch` 的更新與刪除都在鎖內容之前），識別已變就整筆重試。
- 重新比對的處置（同步與背景同一套）：

| 目前狀態 | 還有高信心命中 | 只有低信心命中 | 沒有命中 |
|---|---|---|---|
| 未經人確認的自動下架 | 換成新來源的自動下架與待審，中間不公開 | 撤銷下架、開待審 | 作廢待審、撤銷下架 |
| 只有待審 | 作廢舊的、開新來源的待審，不升級成下架 | 同左 | 作廢待審 |
| 已確認的下架（走待審） | 不看命中：每張選定的圖都和停用中的樣本是同一張時重開待審、下架保留（樣本取這個處分這件內容自己的停用樣本加這次停用的）；有其他選定圖或選了「沒有違規圖片」就不動 | 同左 | 同左 |
| 沒有待審的處分（直接下架、案件下架） | 系統不撤銷、不造待審，只告知管理員（見下） | 同左 | 同左 |

  觸發內容本身原本是已確認的下架時，管理員已決定解除，照自動下架兩列處理。背景工作不撤銷有待裁申覆的措施。
- 其他內容：有停用樣本時同一交易排 `moderation.rematch_content`，這個工作只分頁（50）把「命中事件指到這些樣本的內容，加上這些樣本自己登記的內容」排成一件一個的 `moderation.reassess_content`，並排下一頁。逐件工作各自重試（終止性錯誤取消，用完次數後每小時 snooze），一件出錯不擋其他件；只處理仍有效的待審（`OPEN`，或 `CONFIRMED` 且處分仍 `ENFORCED`）；未確認的自動下架與只有待審的仍只看命中事件是否指到停用樣本，取得帳號鎖後重讀「這次停用的樣本是否仍停用」，有任何一筆已重新啟用就重讀再做，全部啟用就不動。重跑結果相同；完成前維持原狀。快照已清除而判斷不了的已確認下架不動，記 warn log。
- 判錯紀錄 `match_corrections`（入口、原因、命中事件、措施、待審、停用的樣本 ID、判定 ID、管理員、時間）不更新；重新啟用另寫一列 `match_correction_reactivations`。停用中的樣本記住停用它的判錯紀錄（`bank_entries.disabled_by_correction_id`）。`ReactivateSamples`（以紀錄 ID）只啟用由該筆停用且仍停用的樣本、撤回判定、為這些樣本的措施排回掃（只開待審）；每筆紀錄只能做一次，重做回 `failed_precondition`。沒有這樣的樣本（樣本已刪除或改由另一筆停用）時仍可呼叫，只撤回判定，`reactivatable_sample_count` 為 0、後台按鈕寫「撤回判定」。沒有處分的待審，紀錄由 `GetMatchReview` 回傳。快照已清除的樣本仍列在 `ListSameImageSamples`（沒有圖片）、照樣可停用。
- `GetSampleCorrectionStats`（期間 `[start_time, end_time)`）只回分子分母：解除的內容比對措施數與其中「樣本錯了」的措施數（沒有措施的待審放行不計）；選了圖片的內容數與其中「沒有違規圖片」的數，期間按選擇當下（`measure_contents.images_chosen_at`），重新確認覆寫選擇與時間、只算最新一次。
- 沒有待審的處分：`ListSameImageSamples` 每筆帶來源處分與 `source_measure_needs_review`（列出的樣本全部停用後，該處分選定的圖全部沒有問題，且沒有待審可重開；正在解除的處分與其連帶撤銷的處分不算），後台解除對話框列出這些處分的連結。`GetMeasure` 的 `violating_images_cleared` 是同一個判斷按現況推導（該處分自己的停用樣本），不另存。
- 撤銷事件 `MeasureRevoked.ReplacedByMeasureID`：同一交易以新處分取代時帶新處分 ID。`notification` 對帶取代者的事件不發「措施已撤銷」，只由新下架的通知告知；改成待審是解除，照常通知。`MeasureRevoked` 的非測試訂閱者只有 `notification`。
- 違規圖片：管理員下架與確認有圖的商品、貼文時必帶圖片選擇，版本不符回版本衝突（`contentmatch.md` §2.1）。
- 鎖序：`seller` 店家列 → 內容列 → 處分列 → `contentmatch` → `preservation`。守門：`internal/app` 的 `TestProductionLifecycleEventsRespectLockOrder`。
