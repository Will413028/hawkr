# imageai 模組行為規格

本文是單體 `imageai` 模組行為的唯一來源：賣家的 AI 修圖、修圖配額與後台風格管理。A9-4a 完成資料表、圖片模型、配額與併發上限；A9-4b 完成賣家的 `TransformImage`、`ListAiStyles`（use case、handler 與掛載）；A9-4c 完成後台 8 支（`ImageAiAdminService`：權限與稽核宣告、同 transaction 稽核、縮圖 media 引用、etag 與 update_mask、掛載）。

## 1. 範圍與公開介面

- 來源是 ai-service；搬遷決定見 ADR `docs/adr/2026-11-19-ai-service-monolith-scope.md`（邊界 A9-D3）與 `docs/adr/2026-11-20-ai-service-a9-execution-decisions.md`（其餘 A9-D 編號）。
- 依賴：seller、media。
- 目前的公開方法：`Transform`、`ListStyles`、`CurrentUsage`（唯讀，不扣額度）、`ConsumeQuota`、`RefundQuota`、`AcquireTransformSlot`、`OnStoreRetired`；後台的 `ListStylesForAdmin`、`ReadStyleForAdmin`、`CreateStyle`、`UpdateStyle`、`DeleteStyle`、`GetQuota`、`UpdateQuota`、`DeleteQuota`（§7）與縮圖引用的 `SyncMedia`、`SweepMedia`、`AddWorkers`、`PeriodicJobs`；`ReadConfig` 讀設定。`Deps` 帶 `Seller`（確認店家未退場）、`Images`（`llm.ImageGenerator`）；後台另需 `Stores`（`seller.Store`，確認店家存在）、`Media`、`Jobs`、`NewID`。

## 2. 資料

schema `imageai`，三張業務表，沒有預約表（A9-D9）（`styles.thumbnail_asset_id` 是 media 資產的 UUID，沒有縮圖的 seed 預設風格為 NULL；做法同 `content` 的 banner，B1-D23）：

| 表 | 內容 |
|---|---|
| `styles` | 風格。主鍵 UUIDv7；`(category, name)` 唯一；每個用途最多一個預設（partial unique index）；`prompt` 1 到 500 字元（以 Unicode 字元計）；`version` 是 etag；縮圖用 `thumbnail_key` 與 `thumbnail_asset_id`，空字串表示沒有 |
| `quotas` | 個別設定的每週額度，`store_id` 為主鍵，`weekly_limit >= 0`，`version` 是 etag |
| `usage` | 每店一列（主鍵 `store_id`）：`period_start` 是計數所屬的週，`used` 計數器 `>= 0`；新的一週由扣額度的 UPSERT 重設 |

- migration seed 每個用途（`PRODUCT`、`POST`）一筆中性預設風格（A9-D39）；伺服器沒有寫死的後備提示詞。預設風格不可刪（`failed_precondition`，不新增 ErrorReason）；`default_style` 是 OUTPUT_ONLY，換預設只有自訂方法 `SetDefaultAiStyle`（AIP-136）。
- `store_id` 是 bigint 外部鍵，沒有跨 schema FK。店家退場（`seller.StoreRetired`）時，同 transaction 刪該店的 `quotas` 與 `usage` 列，冪等。

## 3. 額度

- 週期是週一 00:00 Asia/Taipei 起算的一週，`period_start` 存該時刻；重置時間是下週一 00:00。
- 預設每週 10 次（`DefaultWeeklyLimit`），後台能設定的上限是 1000（`MaxWeeklyLimit`）。兩個數字是模組常數，不是 config；`quotas.weekly_limit` 的上限由寫入端檢查，資料庫只擋負數。
- 上限的取法：該店有 `quotas` 列就用它，否則用預設。
- 扣額度是單一條件 UPSERT：`INSERT ... ON CONFLICT (store_id) DO UPDATE ... WHERE period_start < 本週 OR (period_start = 本週 AND used < limit)`，列屬於較舊的一週時 `used` 重設為 1，回 0 列就是用完。上限為 0 時不建用量列。
- 退額度是 `used = used - 1 WHERE period_start = 該週 AND used > 0`，不會變負，回 0 列回 `ErrNothingToRefund`；走連線池（不加入呼叫端 transaction），使用 `context.WithoutCancel` 加 5 秒 deadline，請求被中斷或呼叫端回滾後仍會退。
- 已知限制（A9-D38）：扣額度之後、退額度之前伺服器程序終止，該次額度不退回。不建預約表或 job 收尾。

## 4. 圖片模型

- 修圖的模型由 `internal/platform/llm` 的 `ImageAI` 角色建構，預設 `gemini-2.5-flash-image`，可用 `LLM_IMAGEAI_MODEL` 改成登記表內的圖片模型；金鑰共用 `GEMINI_API_KEY`。
- 回傳的是供應商型別 `llm.ImageModel`：一張原圖加提示詞進、圖片加 `FinishReason`、`BlockReason` 出，直接呼叫 `genai` client（ADK 只用於買家助理，見 `docs/adr/2026-11-19-ai-service-monolith-scope.md` D5 修訂）。
- 每次呼叫有 60 秒 deadline，只設在 `internal/platform/llm`（模組不另設）。模組內不得出現 Gemini 的端點字串（`internal/arch` 的守門測試）。

## 5. 同時修圖上限

- 每個 pod 一個計數 semaphore，`AcquireTransformSlot` 不等待，滿了回 `ok=false`；跨 pod 不協調。
- 上限 N 由環境變數 `IMAGEAI_MAX_CONCURRENT` 讀（`ReadConfig`），預設 21，至少 1。21 沿用舊版 byte 預算推得的數字（256 MiB 除以 2 MiB 乘 6），沒有量測過；以記憶體量測校正前不當成容量保證。

## 6. 修圖（`Transform`）

`ImageAiAppService.TransformImage` 需要賣家能力 `CAP_PRODUCT_MANAGE`，在進入點檢查：沒有店家回 `permission_denied`；停權的店家回 `permission_denied` 與 `SELLER_SUSPENDED`；關店處理中回 `failed_precondition` 與 `SELLER_REQUIREMENT_MISSING`。被擋下時不佔名額、不扣額度。通過後模組依序做：

1. 驗證輸入，任一項不合回 `invalid_argument` 帶欄位（`image_data`、`mime_type`、`prompt`），不佔名額、不扣額度：原圖 1 byte 到 2 MiB（A9-D37）；提示詞去頭尾空白（`trimtext.Trim`）後 1 到 500 個 rune（A9-D40）；`mime_type` 在 `image/jpeg`、`image/png`、`image/webp` 白名單內，而且伺服器以 `http.DetectContentType` 判斷的內容格式與它相同（不信任 client 宣告）。
2. 先佔同時修圖的名額：滿了回 `resource_exhausted`，帶 `RetryInfo`（10 秒）、沒有 reason，不扣額度。名額在函式結束時一律釋放。
3. 一個 transaction 內 `seller.LockNotRetired`（`FOR KEY SHARE`，已退場回 `permission_denied`，不重建用量列）再 `ConsumeQuota`；用完回 `resource_exhausted` 與 `IMAGE_QUOTA_EXCEEDED`，metadata `remaining`（`0`）與 `resetTime`（RFC 3339 UTC）。transaction 在呼叫模型之前提交，模型呼叫不在 transaction 內。
4. 呼叫圖片模型（每次呼叫 60 秒 deadline，由 `platform/llm` 設定）。沒有產出圖片時：`BlockReason` 非空且不是 `BLOCKED_REASON_UNSPECIFIED`，或結束原因是安全類（`IMAGE_SAFETY`、`IMAGE_PROHIBITED_CONTENT`、`SAFETY`、`PROHIBITED_CONTENT`、`BLOCKLIST`、`SPII`）回 `invalid_argument` 與 `IMAGE_SAFETY_BLOCKED`；`IMAGE_RECITATION`、`RECITATION` 回 `invalid_argument` 與 `IMAGE_RECITATION_BLOCKED`；其餘（`NO_IMAGE`、`IMAGE_OTHER`、`STOP`、空）重試一次，仍沒有回 `unavailable` 與 `IMAGE_NOT_PRODUCED`。供應商錯誤回 `unavailable`（沒有 reason；停用也是），HTTP 429 回 `resource_exhausted` 帶 `RetryInfo`（30 秒）、沒有 reason。呼叫端自己取消則回原錯誤。
5. 扣額度之後的任何失敗都以 `Usage.PeriodStart` 退回（`RefundQuota`，不隨呼叫端取消）；退回失敗只記 error log，原錯誤照回。成功回圖與扣後的 `weekly_usage`、`weekly_limit`。

`ListAiStyles` 只要求呼叫者有店家，不需要賣家能力，停權的店家仍可讀。用途沒設是 `PRODUCT`，`UNSPECIFIED` 回 `invalid_argument`（`category`）。一個查詢取該用途啟用中的風格，依 `display_order`、`name` 排序；預設風格只提供 `default_prompt`、不在清單；用途沒有啟用中的預設風格是不變量被破壞（內部錯誤）。不快取。本週用量走唯讀的 `CurrentUsage`，資料庫錯誤往上回。縮圖是 `hawkr.common.v1alpha1.Image`，`thumbnail_key` 空字串時不設。

`ImageAiAppService` 單獨把 Connect 讀取上限設成 3 MiB（A9-D42，〈API 設計規範（Connect）〉§十），其他 service 維持 2 MiB。

## 7. 後台（`ImageAiAdminService`）

8 支方法在 `internal/modules/imageai/internal/admin`，handler 在 `internal/httpapi/imageai/admin.go`。權限：`imageai.ai_styles.{list,create,update,set_default,delete}`、`imageai.ai_quotas.{get,update,delete}`（`adminperm`）；讀 2 支宣告 `readOnly`，寫 6 支宣告 `audited`，每個寫入在同一個 transaction 內呼叫 `adminaudit.Record`（目標種類 `ai_style`、`ai_quota`；detail 不放提示詞與備註）。

- 風格：etag 是 `version`。`UpdateAiStyle` 必須帶 etag（沒帶 `invalid_argument` 指向 `ai_style.etag`），不符 `aborted` 與 `VERSION_CONFLICT`；`DeleteAiStyle` 的 etag 選填，帶了就檢查。handler 以 `update_mask` 把欄位套在目前的風格上（規則同 content 後台：沒帶 mask 是有設值的欄位，`name`、`category` 是 IMMUTABLE，與目前不同回 `invalid_argument`）再交給模組。名稱在用途內重複回 `already_exists`。
- 縮圖：只收 staged token（新增必填，修改空字串沿用）。新縮圖在鎖住風格列之後的 transaction 內 `media.Confirm(…, VisibilityPublic)`，與業務列寫入、被換掉資產的 `MarkDeleted`（`media.RetiredAssets` 集合差）與稽核同一個 transaction，任何一步失敗整筆回滾、新圖仍是暫存。刪除風格在同一個 transaction 內把縮圖 `MarkDeleted`。沒有縮圖的風格（migration seed 的預設風格）沒有資產，不標記刪除。
- 預設風格（A9-D39，改由 A9-D43 取代）：`AiStyle.default_style` 是 OUTPUT_ONLY：`CreateAiStyle` 忽略它（新增的風格都不是預設），`UpdateAiStyle` 的 `update_mask` 列了它也略過、不回錯。換預設只有 `SetDefaultAiStyle(id, etag?)`：先鎖住該用途的全部風格列（依 id 排序，同用途的 SetDefault 因此串行，不會撞部分唯一索引），同 transaction 取消原本的預設再標記目標，目標的 etag 加一、原預設的 etag 也加一；只寫目標的一筆稽核，detail 的 `previous_default` 是原預設的 id。目標停用 `failed_precondition`、不存在 `not_found`、帶了 etag 不符 `aborted`（`VERSION_CONFLICT`）；目標已經是預設時成功、什麼都不改、不寫稽核，仍回傳該風格。刪除預設風格、經 `UpdateAiStyle` 停用目前的預設風格都是 `failed_precondition`。DB 的 `styles_default_per_category`、`styles_default_enabled_check` 照舊。
- 提示詞：去頭尾空白（`trimtext.Trim`）後 1 到 500 個 rune（A9-D40，與修圖同一條規則）；`label`、`name` 去空白後不可空白。
- 額度：`GetAiQuota` 先經 `seller.Store` 確認店存在（A9-D41），不存在 `not_found`；沒有個別設定回預設額度、`custom=false`、沒有 etag。`UpdateAiQuota` 在 transaction 內經 `seller.LockNotRetired` 確認店家存在且未退場（不為已退場的店重建額度列，與修圖的守門同理），不存在或已退場 `not_found`。`DeleteAiQuota` 不查店家：只刪除、不會留下殘列，沒有個別設定列（含店家不存在、退場清理已清掉）回 `not_found`，列還在就可以刪。`UpdateAiQuota`：沒有個別設定且沒帶 etag 建立；有個別設定卻沒帶 etag `already_exists`（`VERSION_CONFLICT`）；etag 過期、或帶了 etag 但個別設定已被刪除 `aborted`；`weekly_limit` 0 到 1000，超出 `invalid_argument`；建立（目前沒有個別設定）時 `weekly_limit` 必填：在 `update_mask` 內，沒有 mask 時要非零，否則 `invalid_argument` 指向 `ai_quota.weekly_limit`（handler 檢查）；`memo` 去頭尾空白。沒帶 mask 的更新只套有設值的欄位，所以要把上限改成 0 必須在 mask 列 `weekly_limit`。`DeleteAiQuota` 沒有個別設定 `not_found`。
