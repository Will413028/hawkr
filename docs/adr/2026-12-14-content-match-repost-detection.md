# 重新上架偵測：平台共用指紋庫、兩級命中、非同步比對加統一可見性閘門

| 項目 | 值 |
|---|---|
| 狀態 | accepted（Will，2026-12-04 至 2026-12-08；整合 D47–D56、D58）；待審與比對工作歸屬由 `2026-12-28-moderation-owns-review-and-enforcement-consolidated.md` 取代；比對時機與低信心的可見性由 `2026-12-29-hold-high-confidence-reposts-at-save.md` 取代 |
| 領域 | social-content |
| 日期 | 2026-12-14 |
| 影響範圍 | `backend/internal/platform/contentmatch`（含 `pdq`、`textsim`）、`backend/internal/modules/media`（指紋）、`backend/internal/modules/seller`（措施、待審、`pub_open_match_reviews`）、`backend/internal/modules/catalog`、`backend/internal/modules/social`、`api/hawkr/admin/seller/v1alpha1`、admin 措施與待審畫面、`backend/docs/modules/contentmatch.md`、`backend/docs/modules/catalog.md` §6、§10 |
| 相關 | ADR `2026-12-14-evidence-snapshots-owner-module-and-preservation-registry.md`、`2026-12-14-product-restriction-measures-visibility-and-categories.md`、`2026-12-06-seller-governance-consolidated.md`；原 B4 計畫 D47–D56、D58（計畫已刪除，經 `git show 73f1ed967:./backend/docs/plans/2026-11-24-b4-catalog.md` 查歷史） |

## 脈絡

內容因政策被下架後，賣家可能用同一張圖或同一標題重新上架。要偵測這件事，並讓處置和既有的措施、申覆、累犯升級、證據保全接在一起。

- 外部：業界基準是 Meta HMA（hasher-matcher-actioner）：平台層的 bank（已移除內容的指紋）、各內容來源送指紋比對、命中動作依 bank 設定；PDQ 是 Meta 的圖片感知雜湊，參考實作 BSD、建議距離門檻 31、品質低於 50 不採用；eBay、Amazon 以賣家帳號為單位，禁止重刊並處分帳號，跨賣家比對依附權利人提交的資料；Amazon 的違規窗口 180 天。DSA 第 20(6) 條：申覆不得完全自動決定。
- 繼承：模組只經 `pub_*` 函式讀別的模組、平台套件不能依賴模組（`internal/arch`）、鎖順序表（`platform/lockorder`）；仍成立。
- 繼承：Go 沒有 Meta 官方 PDQ 實作，社群移植未保證與參考實作位元一致；新增依賴須經同意且發佈滿兩週。

## 考慮過的方案

| 方案 | 代價 | 判定 |
|---|---|---|
| 基準：通用 bank 在平台層（`platform/contentmatch`），擁有內容的模組登記並比對 | 只有一種內容用時是多一層抽象 | 採用（D47）；接 catalog（商品）與 social（貼文），review、im 觸發：營運回報同類重貼 |
| catalog 專屬比對 | social 或 review 要重做一次，兩套門檻與動作 | 否決 |
| 比對範圍全平台 | 缺權利人白名單與通報流程（資料不存在）；共用官方圖的合法經銷商大量誤判 | 否決（D48）；觸發：開放權利人通報，bank 加 `GLOBAL` 條目 |
| 指紋：dHash | 無品質分數、抗變形較差、非業界標準 | 否決 |
| 指紋：加 embedding | 需外部模型與費用 | 延後（D49）；觸發：審核顯示裁切或浮水印成為主要繞道 |
| 指紋：用社群 PDQ 套件 | 未保證與參考實作位元一致，要新增依賴 | 否決：手寫移植（不新增依賴，縮圖用既有 libvips 繫結），以參考實作測試向量驗收 |
| 命中動作：全部送審 | 人力隨量線性增加，明顯重刊也要等人 | 否決（D50） |
| 命中動作：全部自動下架 | 誤判直接處分合法賣家 | 否決 |
| 待審放新商品狀態 `PENDING_REVIEW` | 動到四端狀態機與可見性單一條件 | 否決（D52） |
| 待審留在 contentmatch，判定 RPC 由 httpapi 協調 | 結案狀態與措施狀態分屬兩處，三條結案路徑要互相通知 | 否決（D55）：待審搬到 seller |
| 待審用 moderation 案件 | moderation 依賴 seller，反過來 seller 查不到；檢舉案件是 DSA Art.16 通報流程，語意不同 | 否決 |
| 衍生措施：補丁（`CONTENT_MATCH` 進 `source_measure_id` 的 CHECK 加 `match_event_id`） | 欄位語意與 `LINKED_ACCOUNT` 綁同一個 CHECK，每種衍生一段連帶程式 | 否決（D55）；邊表多 parent 也否決：沒有多 parent 的需求 |
| 連帶撤銷：每種衍生一個原因值 | 每加一種衍生就改 proto 與三端，原因值重複表示 `derivation` | 否決（D55） |
| 作者：「管理員 ID 空字串＝系統」平行欄位 | 延續空字串語意，請求的系統結案仍無表達 | 否決（D54） |
| 寫入請求內同步比對，低信心 4xx 擋狀態轉換（D52 原案） | 編輯與評分之間內容可被換掉；4xx 擋轉換造成賣家意圖與狀態不一致 | 取代（2026-12-07 修訂） |
| 指紋：比對時現場下載、或擁有者 Confirm 時自算 | 各接一份 libvips 解碼，違反「libvips 只在 media」；下架到登記之間有空窗 | 否決（D53） |

## 決策

- **架構（D47、D48、D56）**：`platform/contentmatch` 保存 bank（被下架內容的 PDQ、標題、owner 帳號、措施參照與根來源、適用內容種類、關聯帳號快照、`ends_at`），提供候選查詢與不可變命中事件；比對範圍是同一帳號加處分當下的 KYC 關聯帳號；條目的 `applicable_kinds` 是根措施主認定類別適用的種類與條目自己內容種類的聯集，比對只取適用新內容種類的條目（不在確認時開例外）。
- **指紋（D49、D53）**：圖片 PDQ 手寫移植，標題 NFKC 小寫去空白標點後的字元 bigram Jaccard。media 處理公開圖片時用已解碼像素算 PDQ 存在資產旁（動圖取第一格，`CopyPublic` 帶過）。門檻經 B4-5g0 在合成樣本量測：PDQ 距離至 17 為高信心（樣本 0/85 誤判，最近的不同內容距離 22）；18–31 且標題 Jaccard 至少 0.50 為低信心；其餘不處理；品質不大於 49 不登記也不比對。PDQ 對裁切（裁 10% 距離 92–154）與多數浮水印無效、標題相似度單獨誤判 13/20，列為已接受的限制（Will 2026-12-04）。
- **命中動作（D50、D51）**：兩級。高信心自動下架：系統作者（`system_cause = CONTENT_MATCH`）建立措施、標明自動化，不新增認定、不借用他人或跨類別認定；未確認時 `basis = CONTRACT`、`derivation = CONTENT_MATCH`、`derived_from_measure_id = 根措施`；管理員確認時才建新認定並升為 `VIOLATION`（點數需人確認，避免無人參與的升級）。低信心進待審。推翻條件：高信心門檻實際出現誤判則全部送審。
- **措施與撤銷（D54、D55）**：作者型別化 `MeasureActor`（管理員 ID 或系統原因），只限措施家族；衍生型別化（`derived_from_measure_id` 加 `derivation`，一律指回根措施，不成鏈）；撤銷原因單一 `CASCADED` 加根措施，措施與認定共用，撤銷者型別化；`automated` 拆偵測與決定兩欄，對齊 DSA 透明度資料庫欄位。待審與判定歸 seller，contentmatch 只留 bank、比對與不可變命中事件。確認高信心措施是在該措施上追加認定，放行以 `ADMIN_CORRECTION` 撤銷；確認低信心待審則建新措施。放行中間措施時，重開命中它的衍生措施的待審，由人重判，不自動連帶。
- **有效期（D52）**：bank 條目隨措施生效登記，撤銷移除，措施正常到期後保留 180 天，只供原 owner 比對。待審 `due_at` 為 2 個工作天，逾期不自動放行，只在待辦標為逾期。推翻條件：待審量使期限常態逾期，改「先公開、事後審」。
- **比對的時機與可見性（D52、D55 的 2026-12-07 修訂）**：統一可見性閘門：賣家的上架、發佈、編輯寫入都正常完成並回成功，賣家 `status` 只表達意圖；seller 的 `pub_open_match_reviews()` 併入 catalog 與 social 的標準可見性條件，`OPEN` 待審期間內容不可見，放行即恢復。只有對已有 `OPEN` 待審的內容重送明確上架、發佈或排程時才回 `failed_precondition`＋`CONTENT_MATCH_REVIEW_PENDING`。比對走 transactional outbox：6 個入口在原本的交易內排 River 篩選 job，worker 在交易外讀最新內容並比對，命中時先在擁有模組的交易內凍結被計分的那份內容（含 PDQ），再與 `seller.AssessRepostInTx` 同一交易；證據因此就是評分當下的內容。使用者文字（商品「這件商品正在審核中，審核完成前暫時無法上架」、貼文「這則貼文正在審核中，審核完成前暫時無法發布或排程」，zh-TW 與 en）由伺服器擁有，client 顯示伺服器訊息，不另寫對照。
- **鎖順序**：不鎖列讀取、先呼叫下層、再鎖自己並重檢；contentmatch 在鎖序中排在最後的 preservation 之前。

## 後果

- 接受：PDQ 無法對抗裁切與多數浮水印；標題相似度只作為低信心的加強條件；比對是非同步的，重新上架到命中之間內容照賣家狀態可見。
- 接受：bank 條目只記關聯帳號的處分當下快照，之後的 KYC 變化不回溯。
- 重新評估：開放權利人通報（加 `GLOBAL` 條目、跨賣家）；審核顯示裁切或浮水印成為主要繞道（加 embedding）；review、im 出現同類重貼；待審量使 2 個工作天常態逾期。
