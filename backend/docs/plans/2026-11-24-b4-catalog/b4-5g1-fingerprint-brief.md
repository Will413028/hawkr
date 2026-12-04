# B4-5g1 圖片指紋在哪裡算：決策簡報

狀態：已決，Will 2026-12-04 選 A、動圖取第一格（D53）。擋住 B4-5g1 的登記與比對。D49 定了指紋種類（PDQ、品質 ≤ 49 不用），沒定新內容的指紋在哪個模組、什麼時候算。

## 前提題：要改的程式是否排定要重寫或搬移？

否。media（B1）、catalog、social 都已在單體；B4-6 只換 client、刪 gateway 路由，不動 media 的處理 job 或 catalog、social 的寫入路徑（`2026-11-24-b4-catalog.md` B4-6 範圍）。沒有被後續步驟丟棄的重工。

## 現況（實測：讀 repo，commit 945fcb711）

- 公開圖片上傳後由 media 的處理 job 解碼、經 libvips 重新編碼才進 `READY`：`internal/modules/media/internal/upload/public_process.go:33`（`PublicProcess` 讀暫存物件 → `image.Sanitize` → 寫 `public/<uuid>`）。另一條解碼路徑是 `PutPublic`（`public_put.go:45`，內部直接寫入，經同一個 `sanitizePublic`）；`CopyPublic`（`module.go:270`，moderation 快照）只複製不解碼。目前兩者在 media 外都沒有呼叫者（`rg '\.PutPublic\(|\.CopyPublic\(' internal` 只命中 module.go）。`image.Sanitize` 回的是重新編碼後的位元組（`image.go:84`），不是像素。
- 依賴：catalog → media、social → media 已宣告（`internal/arch/modules.go:23`、`:33`），A 不新增模組依賴。
- catalog 商品圖片是 `catalog` schema 的 `asset_id`（`catalog/db/schema.sql:145`）；social 貼文是 `posts.image_asset_id`（`social/db/schema.sql:11`）。兩者都引用 media 資產。
- `platform/contentmatch/pdq` 只吃已解碼的 RGB／luma buffer，不解碼（`b4-5g0-spike/README.md`「實作」）。
- media 不變量：不記引用、不認識業務；擁有者 transaction 內只 INSERT 與 SELECT media 的列（`media/AGENTS.md`）。碰物件儲存的呼叫不得在 transaction 內。
- 比對時機（計畫 B4-5g1 範圍）：商品切 `ACTIVE`、已上架商品改圖或改標題；貼文建立與改圖。登記時機：`MeasureCreated`（同步 bus，在措施 transaction 內）。

## 業界基準

- Meta HMA（Hasher-Matcher-Actioner）：Hasher 在內容進入系統時算一次雜湊並存下，Matcher 拿存好的雜湊比 bank；比對不重新讀原檔。來源：<https://github.com/facebook/ThreatExchange/wiki>（HMA 架構）。
- Microsoft PhotoDNA、Cloudflare CSAM Scanning Tool 同樣在上傳或快取管線上算雜湊，不在業務動作時回頭讀檔。
- 共通形狀：指紋是內容的衍生中繼資料，跟著上傳管線算一次，存在資產旁邊。

## 選項

| 選項 | 做法 | 失敗條件 | 可逆性 |
|---|---|---|---|
| A media 處理時算（建議） | 在 `sanitizePublic`（`PublicProcess` 與 `PutPublic` 共用）內，`image` 套件把 libvips 已解碼的 sRGB 像素交給 PDQ（改 `image.Result` 多帶指紋，不做第二次解碼）；`CopyPublic` 複製來源資產的指紋。算 PDQ（透明像素先合成白底，同 spike），存 `media.assets.pdq_hash BYTEA NULL`、`pdq_quality SMALLINT NULL`（只限 PUBLIC 靜態圖；動圖取第一格或不算，見下）；`Module` 加唯讀 `ImageFingerprints(ctx, q, assetIDs) map[id]Fingerprint`。catalog、social 登記與比對時只讀欄位 | 指紋演算法改版時要重算全部資產（以 job 收斂重算，冪等鍵是資產 ID＋演算法版本）；media 多一個業務以外的衍生欄位 | 高：之後改成其他位置只是搬欄位 |
| A2 READY 後另一個 job 算 | 處理完成後 enqueue 指紋 job | `READY` 到指紋寫入之間有空窗，賣家可在空窗內上架而不被比對；要嘛上架等指紋（多一個狀態），要嘛接受空窗 | 高 |
| B 比對時現場下載 | catalog、social 在 transaction 外讀物件、解碼、算 PDQ，再開 transaction | 同步請求多一次物件讀取與解碼（每張數十到數百 ms，未量）；`MeasureCreated` 登記在 transaction 內，不能讀物件，要另開非同步登記 → 下架後到登記完成之間有空窗；解碼要在 catalog、social 各接 libvips，違反「libvips 只在 media」 | 中 |
| C 擁有者 Confirm 時自算 | catalog、social 在 Confirm 圖片前讀物件算指紋存自己的表 | 同 B 的解碼重複兩份；Confirm 路徑變慢；圖片上傳前的資產（自 B 起）沒有指紋 | 中 |

## 限制帳

| 限制 | 類別 | 來源 |
|---|---|---|
| 物件儲存不得在 transaction 內呼叫 | REAL（既有不變量，理由是鎖持有時間） | `media/AGENTS.md` |
| media 不認識業務 | REAL 但不擋 A：指紋是內容衍生資料，不是引用或業務狀態 | `media/AGENTS.md` |
| libvips 只在 media | SELF-IMPOSED（`media/AGENTS.md` 只寫「依賴 libvips」，沒有禁止別的模組用）；B、C 的主要代價仍是解碼重複與交易內不能讀物件（後者 REAL） | `media/AGENTS.md` |
| 上線前，既有資產無需相容回填 | REAL（未上線） | repo `AGENTS.md`「上線前不受相容性約束」 |

## 建議

A。只有限制帳裡的 SELF-IMPOSED 項推離基準。細節（實作者照做，不另拍板）：

- 動圖（GIF 等，`Limits.AnimatedPixels` 支援）：**另交 Will 決定**——(a) 取第一格算（D49 未量動圖，第一格可被換掉繞過）或 (b) 不算，列為已接受的缺口；建議 (a)，成本只是多取一格。
- 新對外方法 `ImageFingerprints` 加進 `appendonly_integration_test.go` 的 tracer 測試（`media/AGENTS.md`）。
- 品質 ≤ 49 仍存（品質欄讓呼叫端依 D49 略過），避免門檻改了要重算。
- 既有 dev 資料不回填（未上線）；欄位 NULL 的資產不登記不比對。
- 演算法版本：欄位名綁 PDQ，不另設版本欄；改演算法時新增欄位（必要條件：只有一種演算法）。

推翻條件：若量到 `PublicProcess` 加 PDQ 使單張處理時間增加超過一倍（未量，spike 只量了準確度），改為處理後另一個 job 算。

## 終點與觸發

終點：所有可被下架的公開圖片在上傳管線都有指紋。觸發 embedding（D49）時，同樣在 media 處理管線加欄位。
